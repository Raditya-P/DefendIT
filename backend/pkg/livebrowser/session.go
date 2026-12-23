package livebrowser

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/inspector"
	cdplog "github.com/chromedp/cdproto/log"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
	"github.com/sirupsen/logrus"
)

//go:embed page.js
var pageScript string

const (
	maxTabs         = 8
	commandTimeout  = 30 * time.Second
	actionTimeout   = 90 * time.Second
	loadTimeout     = 30 * time.Second
	settleDelay     = 250 * time.Millisecond
	maxNotes        = 20
	worldName       = "defendit"
	untitled        = "New tab"
	blankPage       = "about:blank"
	eventuallyClose = 5 * time.Second
)

var errDialogOpen = errors.New("a JavaScript dialog is open and the page waits for its answer")

var cdpEmpty = cdp.Empty{}

// Viewport is the size of the window of a session in CSS pixels.
type Viewport struct {
	Preset string `json:"preset"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Presets are the window sizes a session offers besides "fit", which takes the size of the viewer.
var Presets = map[string]Viewport{
	"desktop": {Preset: "desktop", Width: 1440, Height: 900},
	"laptop":  {Preset: "laptop", Width: 1280, Height: 720},
	"tablet":  {Preset: "tablet", Width: 768, Height: 1024},
	"phone":   {Preset: "phone", Width: 390, Height: 844},
}

const (
	minViewport = 240
	maxViewport = 2560
)

// NewViewport returns a preset, or the given size bounded to what a session accepts.
func NewViewport(preset string, width, height int) (Viewport, error) {
	if size, ok := Presets[preset]; ok {
		return size, nil
	}
	if preset != "fit" {
		return Viewport{}, fmt.Errorf("unknown window size %q: use fit, desktop, laptop, tablet or phone", preset)
	}
	return Viewport{
		Preset: preset,
		Width:  min(max(width, minViewport), maxViewport),
		Height: min(max(height, minViewport), maxViewport),
	}, nil
}

// Dialog is a JavaScript dialog a page waits on.
type Dialog struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	Default string `json:"default"`
}

// Tab is one tab of a session as a viewer sees it.
type Tab struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	URL     string `json:"url"`
	Active  bool   `json:"active"`
	Loading bool   `json:"loading"`
	Crashed bool   `json:"crashed"`
}

// State is what a viewer shows of the browser of a flow.
type State struct {
	Status   Status    `json:"status"`
	Reason   string    `json:"reason,omitempty"`
	Tabs     []Tab     `json:"tabs,omitempty"`
	Viewport *Viewport `json:"viewport,omitempty"`
	Dialog   *Dialog   `json:"dialog,omitempty"`
}

// Session is the browser context of one flow. The agents take it in turns; the user acts beside them.
type Session struct {
	m       *Manager
	flowID  int64
	userID  int64
	ctx     context.Context
	cancel  context.CancelFunc
	context cdp.BrowserContextID
	downDir string

	// turn holds a token while an agent works in the session.
	turn chan struct{}

	// openMx serializes opening tabs, so a tab the page opened is told from one opened here.
	openMx sync.Mutex

	mx        sync.Mutex
	tabs      []*tab
	agentTab  *tab
	viewTab   *tab
	viewport  Viewport
	tabSeq    int
	active    time.Time
	busy      int
	closed    bool
	notes     []string
	downloads map[string]*download
	viewers   map[*Viewer]struct{}

	secrets secrets
	// origin is set by the agent that holds the turn.
	origin Origin

	lastFrame *Frame
	frameSeq  int64
	blind     string
	blindSeq  int
}

type tab struct {
	s        *Session
	id       string
	targetID target.ID
	ctx      context.Context
	cancel   context.CancelFunc
	target   *chromedp.Target

	// castMx serializes starting and stopping the screencast.
	castMx  sync.Mutex
	casting bool

	mx      sync.Mutex
	url     string
	title   string
	loading bool
	crashed bool
	dialog  *Dialog
	// opened is closed when a dialog opens and replaced when it is answered.
	opened   chan struct{}
	frames   map[cdp.FrameID]struct{}
	world    runtime.ExecutionContextID
	nextRef  int
	requests []*request
	byID     map[network.RequestID]*request
	reqSeq   int
	console  []string
}

func newSession(m *Manager, connection *chrome, flowID, userID int64) (*Session, error) {
	proxyServer := "http://" + connection.proxy.address()
	ctx, cancel := chromedp.NewContext(connection.ctx, chromedp.WithNewBrowserContext(
		func(p *target.CreateBrowserContextParams) {
			p.ProxyServer = proxyServer
			// Without this Chrome sends requests for its own machine past the proxy.
			p.ProxyBypassList = "<-loopback>"
		}))

	s := &Session{
		m: m, flowID: flowID, userID: userID, ctx: ctx, cancel: cancel,
		turn:      make(chan struct{}, 1),
		viewport:  Presets["laptop"],
		active:    time.Now(),
		downloads: map[string]*download{},
		viewers:   map[*Viewer]struct{}{},
	}

	// The context is held by a tab that is never listed, so that closing the last listed tab
	// does not dispose of it.
	timer := time.AfterFunc(connectTimeout, cancel)
	err := chromedp.Do(ctx, nothing)
	if !timer.Stop() || err != nil {
		cancel()
		return nil, fmt.Errorf("failed to create a browser context: %w", err)
	}
	s.context = chromedp.FromContext(ctx).BrowserContextID

	if err := s.setup(); err != nil {
		s.close()
		return nil, err
	}
	return s, nil
}

func (s *Session) setup() error {
	ctx, cancel := context.WithTimeout(s.ctx, commandTimeout)
	defer cancel()

	chromeConn := chromedp.FromContext(s.ctx).Browser
	if err := chromedp.ListenBrowser(s.ctx, s.onBrowserEvent); err != nil {
		return err
	}
	if _, err := cdp.Call(ctx, chromeConn, target.SetDiscoverTargets, target.SetDiscoverTargetsParams{Discover: true}); err != nil {
		return fmt.Errorf("failed to watch the tabs: %w", err)
	}
	if err := s.setupDownloads(ctx); err != nil {
		logrus.WithError(err).WithField("flow_id", s.flowID).Warn("downloads of the live browser are not kept")
	}

	_, err := s.openTab(ctx, blankPage)
	return err
}

func (s *Session) close() {
	s.mx.Lock()
	if s.closed {
		s.mx.Unlock()
		return
	}
	s.closed = true
	viewers := make([]*Viewer, 0, len(s.viewers))
	for v := range s.viewers {
		viewers = append(viewers, v)
	}
	s.mx.Unlock()

	// Disposing of the context closes its tabs; a browser that is gone must not hold this up.
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.cancel()
	}()
	select {
	case <-done:
	case <-time.After(eventuallyClose):
	}
	s.removeDownloads()

	for _, v := range viewers {
		v.end()
	}
}

// Done is closed when the session has ended.
func (s *Session) Done() <-chan struct{} { return s.ctx.Done() }

// openTab opens a tab, shows it and makes it the one the agents work in.
func (s *Session) openTab(ctx context.Context, address string) (*tab, error) {
	s.openMx.Lock()
	defer s.openMx.Unlock()

	if s.tabCount() >= maxTabs {
		return nil, fmt.Errorf("a session holds at most %d tabs: close one first", maxTabs)
	}
	tabCtx, cancel := chromedp.NewContext(s.ctx)
	t, err := s.attach(tabCtx, cancel)
	if err != nil {
		return nil, err
	}
	s.mx.Lock()
	s.agentTab, s.viewTab = t, t
	s.mx.Unlock()
	s.changed()

	if address != blankPage {
		if err := t.navigate(ctx, address); err != nil {
			return t, err
		}
	}
	return t, nil
}

// adopt takes over a tab that a page opened itself.
func (s *Session) adopt(id target.ID) {
	s.openMx.Lock()
	defer s.openMx.Unlock()

	if s.ctx.Err() != nil || s.tabByTarget(id) != nil {
		return
	}
	tabCtx, cancel := chromedp.NewContext(s.ctx, chromedp.WithTargetID(id))
	if s.tabCount() >= maxTabs {
		if err := chromedp.Do(tabCtx, nothing); err == nil {
			s.note("A page opened more tabs than a session holds; the new one was closed.")
		}
		cancel()
		return
	}
	t, err := s.attach(tabCtx, cancel)
	if err != nil {
		logrus.WithError(err).WithField("flow_id", s.flowID).Debug("a tab of a page went away before it could be followed")
		return
	}
	s.mx.Lock()
	s.viewTab, s.agentTab = t, t
	s.mx.Unlock()
	s.note(fmt.Sprintf("The page opened a new tab %s, which is now the current one.", t.id))
	s.changed()
}

func (s *Session) attach(tabCtx context.Context, cancel context.CancelFunc) (*tab, error) {
	t := &tab{
		s: s, ctx: tabCtx, cancel: cancel,
		url: blankPage, title: untitled,
		opened:  make(chan struct{}),
		frames:  map[cdp.FrameID]struct{}{},
		byID:    map[network.RequestID]*request{},
		nextRef: 1,
	}

	timer := time.AfterFunc(connectTimeout, cancel)
	defer timer.Stop()

	if err := chromedp.Listen(tabCtx, t.onEvent); err != nil {
		cancel()
		return nil, fmt.Errorf("failed to open a tab: %w", err)
	}
	connected := chromedp.FromContext(tabCtx)
	t.target, t.targetID = connected.Target, connected.Target.TargetID
	t.frames[cdp.FrameID(t.targetID)] = struct{}{}

	ctx, cancelSetup := context.WithTimeout(tabCtx, commandTimeout)
	defer cancelSetup()

	err := errors.Join(
		send(ctx, t, runtime.Enable, cdp.Empty{}),
		send(ctx, t, network.Enable, network.EnableParams{MaxPostDataSize: ptr(int64(maxBodyBytes))}),
		send(ctx, t, cdplog.Enable, cdp.Empty{}),
		send(ctx, t, inspector.Enable, cdp.Empty{}),
		send(ctx, t, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*"}}}),
		t.emulate(ctx, s.size()),
	)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("failed to prepare a tab: %w", err)
	}

	// A tab a page opened has moved on before anything listened to it.
	t.refresh()

	s.mx.Lock()
	s.tabSeq++
	t.id = fmt.Sprintf("t%d", s.tabSeq)
	s.tabs = append(s.tabs, t)
	s.mx.Unlock()

	if detached, err := chromedp.Detached(tabCtx); err == nil {
		go func() {
			select {
			case <-detached:
				s.drop(t)
			case <-tabCtx.Done():
			}
		}()
	}
	return t, nil
}

// drop forgets a tab the browser closed. A session always keeps one tab to show.
func (s *Session) drop(t *tab) {
	s.mx.Lock()
	i := slices.Index(s.tabs, t)
	if i < 0 || s.closed {
		s.mx.Unlock()
		return
	}
	s.tabs = slices.Delete(s.tabs, i, i+1)
	var next *tab
	if len(s.tabs) > 0 {
		next = s.tabs[min(i, len(s.tabs)-1)]
	}
	if s.agentTab == t {
		s.agentTab = next
	}
	if s.viewTab == t {
		s.viewTab = next
	}
	empty := next == nil
	s.mx.Unlock()

	go t.cancel()

	if empty {
		go func() {
			ctx, cancel := context.WithTimeout(s.ctx, commandTimeout)
			defer cancel()
			if _, err := s.openTab(ctx, blankPage); err != nil && s.ctx.Err() == nil {
				logrus.WithError(err).WithField("flow_id", s.flowID).Warn("failed to reopen a tab")
			}
		}()
	}
	s.changed()
}

func (s *Session) closeTab(ctx context.Context, t *tab) error {
	connected := chromedp.FromContext(s.ctx).Browser
	if _, err := cdp.Call(ctx, connected, target.CloseTarget, target.CloseTargetParams{TargetID: t.targetID}); err != nil {
		return fmt.Errorf("failed to close the tab: %w", err)
	}
	s.drop(t)
	return nil
}

func (s *Session) tabCount() int {
	s.mx.Lock()
	defer s.mx.Unlock()
	return len(s.tabs)
}

func (s *Session) tabByTarget(id target.ID) *tab {
	s.mx.Lock()
	defer s.mx.Unlock()
	for _, t := range s.tabs {
		if t.targetID == id {
			return t
		}
	}
	return nil
}

func (s *Session) tabByID(id string) (*tab, error) {
	s.mx.Lock()
	defer s.mx.Unlock()
	for _, t := range s.tabs {
		if t.id == id {
			return t, nil
		}
	}
	return nil, fmt.Errorf("there is no tab %q", id)
}

// current is the tab the agents work in.
func (s *Session) current() (*tab, error) {
	s.mx.Lock()
	defer s.mx.Unlock()
	if s.agentTab == nil || s.closed {
		return nil, ErrSessionGone
	}
	return s.agentTab, nil
}

// shown is the tab the user looks at.
func (s *Session) shown() (*tab, error) {
	s.mx.Lock()
	defer s.mx.Unlock()
	if s.viewTab == nil || s.closed {
		return nil, ErrSessionGone
	}
	return s.viewTab, nil
}

func (s *Session) size() Viewport {
	s.mx.Lock()
	defer s.mx.Unlock()
	return s.viewport
}

// Resize changes the window size of every tab.
func (s *Session) Resize(ctx context.Context, size Viewport) error {
	s.mx.Lock()
	if s.viewport == size {
		s.mx.Unlock()
		return nil
	}
	s.viewport = size
	tabs := slices.Clone(s.tabs)
	s.mx.Unlock()

	var errs []error
	for _, t := range tabs {
		errs = append(errs, t.emulate(ctx, size))
	}
	s.recast()
	s.changed()
	return errors.Join(errs...)
}

func (t *tab) emulate(ctx context.Context, size Viewport) error {
	mobile := size.Preset == "phone"
	return errors.Join(
		send(ctx, t, emulation.SetDeviceMetricsOverride, emulation.SetDeviceMetricsOverrideParams{
			Width: int64(size.Width), Height: int64(size.Height), DeviceScaleFactor: 1, Mobile: mobile,
		}),
		send(ctx, t, emulation.SetTouchEmulationEnabled, emulation.SetTouchEmulationEnabledParams{Enabled: mobile}),
	)
}

// State describes the session for a viewer.
func (s *Session) State() State {
	s.mx.Lock()
	defer s.mx.Unlock()

	size := s.viewport
	state := State{Status: StatusActive, Viewport: &size}
	for _, t := range s.tabs {
		t.mx.Lock()
		state.Tabs = append(state.Tabs, Tab{
			ID: t.id, Title: s.secrets.redact(t.title), URL: s.secrets.redact(t.url),
			Active: t == s.viewTab, Loading: t.loading, Crashed: t.crashed,
		})
		if t == s.viewTab && t.dialog != nil {
			dialog := *t.dialog
			state.Dialog = &dialog
		}
		t.mx.Unlock()
	}
	return state
}

func (s *Session) changed() {
	s.m.notify(s.flowID)
}

func (s *Session) note(text string) {
	s.mx.Lock()
	defer s.mx.Unlock()
	s.notes = append(s.notes, text)
	if len(s.notes) > maxNotes {
		s.notes = s.notes[1:]
	}
}

func (s *Session) takeNotes() []string {
	s.mx.Lock()
	defer s.mx.Unlock()
	notes := s.notes
	s.notes = nil
	return notes
}

func (s *Session) touch() {
	s.mx.Lock()
	defer s.mx.Unlock()
	s.active = time.Now()
}

func (s *Session) idleSince(now time.Time) time.Duration {
	s.mx.Lock()
	defer s.mx.Unlock()
	if s.busy > 0 {
		return 0
	}
	return now.Sub(s.active)
}

// take waits for the turn of one agent and returns the func that gives it back.
func (s *Session) take(ctx context.Context) (func(), error) {
	select {
	case s.turn <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.ctx.Done():
		return nil, ErrSessionGone
	}
	s.mx.Lock()
	s.busy++
	s.mx.Unlock()

	return func() {
		s.mx.Lock()
		s.busy--
		s.active = time.Now()
		s.mx.Unlock()
		<-s.turn
	}, nil
}

func (s *Session) onBrowserEvent(ev any) {
	switch e := ev.(type) {
	case *target.EventTargetCreated:
		info := e.TargetInfo
		if info.Type == "page" && info.BrowserContextID == s.context && info.OpenerID != "" {
			go s.adopt(info.TargetID)
		}
	case *target.EventTargetInfoChanged:
		if t := s.tabByTarget(e.TargetInfo.TargetID); t != nil && t.describe(e.TargetInfo) {
			go s.changed()
		}
	case *browser.EventDownloadWillBegin:
		s.downloadStarted(e)
	case *browser.EventDownloadProgress:
		s.downloadProgressed(e)
	}
}

// describe takes over the address and title of the tab and reports whether either changed.
func (t *tab) describe(info *target.Info) bool {
	title := info.Title
	if title == "" || title == blankPage {
		title = untitled
	}
	t.mx.Lock()
	defer t.mx.Unlock()
	changed := t.url != info.URL || t.title != title
	t.url, t.title = info.URL, title
	return changed
}

// refresh asks for the title, which the browser does not always announce.
func (t *tab) refresh() {
	ctx, cancel := context.WithTimeout(t.ctx, commandTimeout)
	defer cancel()

	res, err := cdp.Call(ctx, chromedp.FromContext(t.s.ctx).Browser, target.GetTargetInfo,
		target.GetTargetInfoParams{TargetID: t.targetID})
	if err == nil && t.describe(res.TargetInfo) {
		t.s.changed()
	}
}

// onEvent runs on the goroutine that reads the tab, so it must not send commands itself.
func (t *tab) onEvent(ev any) {
	switch e := ev.(type) {
	case *fetch.EventRequestPaused:
		go t.judge(e)
	case *page.EventJavascriptDialogOpening:
		t.mx.Lock()
		if t.dialog == nil {
			close(t.opened)
		}
		t.dialog = &Dialog{Type: string(e.Type), Message: e.Message, Default: e.DefaultPrompt}
		t.mx.Unlock()
		go t.s.changed()
	case *page.EventJavascriptDialogClosed:
		t.mx.Lock()
		if t.dialog != nil {
			t.dialog = nil
			t.opened = make(chan struct{})
		}
		t.mx.Unlock()
		go t.s.changed()
	case *page.EventFrameAttached:
		t.mx.Lock()
		t.frames[e.FrameID] = struct{}{}
		t.mx.Unlock()
	case *page.EventFrameStartedLoading:
		t.setLoading(e.FrameID, true)
	case *page.EventFrameStoppedLoading:
		t.setLoading(e.FrameID, false)
		if e.FrameID == cdp.FrameID(t.targetID) {
			go t.refresh()
		}
	case *page.EventFrameNavigated:
		t.mx.Lock()
		t.frames[e.Frame.ID] = struct{}{}
		if e.Frame.ParentID == "" {
			t.world = 0
		}
		t.mx.Unlock()
	case *page.EventScreencastFrame:
		t.s.onFrame(t, e)
	case *inspector.EventTargetCrashed:
		t.mx.Lock()
		t.crashed = true
		t.mx.Unlock()
		t.s.note(fmt.Sprintf("The page of tab %s crashed: open the address again.", t.id))
		go t.s.changed()
	default:
		t.record(ev)
	}
}

func (t *tab) setLoading(frame cdp.FrameID, loading bool) {
	if frame != cdp.FrameID(t.targetID) {
		return
	}
	t.mx.Lock()
	changed := t.loading != loading
	t.loading = loading
	if loading {
		t.crashed = false
	}
	t.mx.Unlock()
	if changed {
		go t.s.changed()
	}
}

// judge answers a paused request. The proxy refuses what a name resolves to; this refuses what
// never reaches a proxy, such as a file address.
func (t *tab) judge(e *fetch.EventRequestPaused) {
	ctx, cancel := context.WithTimeout(t.ctx, commandTimeout)
	defer cancel()

	err := t.s.m.guard.checkURL(e.Request.URL)
	if err == nil {
		_ = send(ctx, t, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: e.RequestID})
		return
	}
	t.log(fmt.Sprintf("[blocked] %s: %v", clipText(e.Request.URL, 200), err))
	_ = send(ctx, t, fetch.FailRequest, fetch.FailRequestParams{
		RequestID: e.RequestID, ErrorReason: network.ErrorReasonBlockedByClient,
	})
}

func (t *tab) openDialog() (*Dialog, <-chan struct{}) {
	t.mx.Lock()
	defer t.mx.Unlock()
	if t.dialog == nil {
		return nil, t.opened
	}
	dialog := *t.dialog
	return &dialog, t.opened
}

// run does work in a page that a dialog may hold up. It returns errDialogOpen as soon as one
// opens; the work goes on once the dialog is answered.
func (t *tab) run(ctx context.Context, work func(ctx context.Context) error) error {
	dialog, opened := t.openDialog()
	if dialog != nil {
		return errDialogOpen
	}

	workCtx, cancel := context.WithTimeout(t.ctx, actionTimeout)
	done := make(chan error, 1)
	go func() {
		defer cancel()
		done <- work(workCtx)
	}()

	select {
	case err := <-done:
		return err
	case <-opened:
		return errDialogOpen
	case <-ctx.Done():
		cancel()
		return ctx.Err()
	}
}

// eval runs an operation of page.js in the isolated world of the tab.
func (t *tab) eval(ctx context.Context, op string, arg map[string]any, out any) error {
	if arg == nil {
		arg = map[string]any{}
	}
	for attempt := 0; ; attempt++ {
		world, err := t.isolatedWorld(ctx)
		if err != nil {
			return err
		}
		t.mx.Lock()
		arg["nextRef"] = t.nextRef
		t.mx.Unlock()

		res, err := cdp.Call(ctx, t.target, runtime.CallFunctionOn, runtime.CallFunctionOnParams{
			FunctionDeclaration: pageScript,
			ExecutionContextID:  world,
			Arguments:           []*runtime.CallArgument{{Value: rawJSON(op)}, {Value: rawJSON(arg)}},
			ReturnByValue:       ptr(true),
		})
		if err != nil {
			t.mx.Lock()
			t.world = 0
			t.mx.Unlock()
			// The page navigated away under the call.
			if attempt == 0 && ctx.Err() == nil && strings.Contains(err.Error(), "context") {
				continue
			}
			return err
		}
		if res.ExceptionDetails != nil {
			return errors.New(exceptionText(res.ExceptionDetails))
		}

		var reply struct {
			Value   json.RawMessage `json:"value"`
			NextRef int             `json:"nextRef"`
		}
		if err := json.Unmarshal(res.Result.Value, &reply); err != nil {
			return fmt.Errorf("failed to read the answer of the page: %w", err)
		}
		t.mx.Lock()
		t.nextRef = max(t.nextRef, reply.NextRef)
		t.mx.Unlock()
		if out == nil {
			return nil
		}
		return json.Unmarshal(reply.Value, out)
	}
}

func (t *tab) isolatedWorld(ctx context.Context) (runtime.ExecutionContextID, error) {
	t.mx.Lock()
	world := t.world
	t.mx.Unlock()
	if world != 0 {
		return world, nil
	}

	res, err := cdp.Call(ctx, t.target, page.CreateIsolatedWorld, page.CreateIsolatedWorldParams{
		FrameID: cdp.FrameID(t.targetID), WorldName: worldName,
	})
	if err != nil {
		return 0, fmt.Errorf("failed to reach the page: %w", err)
	}
	t.mx.Lock()
	t.world = res.ExecutionContextID
	t.mx.Unlock()
	return res.ExecutionContextID, nil
}

func (t *tab) address() (url, title string) {
	t.mx.Lock()
	defer t.mx.Unlock()
	return t.url, t.title
}

// settle waits for a navigation an action may have started.
func (t *tab) settle(ctx context.Context) {
	deadline := time.After(loadTimeout)
	for {
		select {
		case <-ctx.Done():
			return
		case <-deadline:
			return
		case <-time.After(settleDelay):
		}
		t.mx.Lock()
		busy := t.loading && t.dialog == nil
		t.mx.Unlock()
		if !busy {
			return
		}
	}
}

// navigate opens an address and waits for the page to load.
func (t *tab) navigate(ctx context.Context, address string) error {
	if err := t.s.m.guard.checkURL(address); err != nil {
		return err
	}
	var failure string
	err := t.run(ctx, func(ctx context.Context) error {
		if err := t.s.m.guard.checkResolved(ctx, address); err != nil {
			return err
		}
		res, err := cdp.Call(ctx, t.target, page.Navigate, page.NavigateParams{URL: address})
		if err != nil {
			return err
		}
		failure = res.ErrorText
		return nil
	})
	if err != nil {
		return err
	}
	t.settle(ctx)
	// An aborted navigation is how a download shows itself.
	if failure != "" && failure != "net::ERR_ABORTED" {
		return fmt.Errorf("the page did not open: %s", failure)
	}
	return nil
}

func randomName() string { return strings.ToLower(rand.Text()) }

func ptr[T any](v T) *T { return &v }

func rawJSON(v any) []byte {
	raw, _ := json.Marshal(v)
	return raw
}

// send runs a command of a tab whose answer carries nothing.
func send[P, R any](ctx context.Context, t *tab, c cdp.Command[P, R], params P) error {
	if _, err := cdp.Call(ctx, t.target, c, params); err != nil {
		return fmt.Errorf("%s: %w", c.Method, err)
	}
	return nil
}
