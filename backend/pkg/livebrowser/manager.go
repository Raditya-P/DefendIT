package livebrowser

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"sync"
	"time"

	"defendit/pkg/config"
	"defendit/pkg/database"
	"defendit/pkg/docker"
	"defendit/pkg/graph/model"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/remote"
	"github.com/sirupsen/logrus"
)

// Status is what a flow's browser is doing.
type Status string

const (
	StatusDisabled    Status = "disabled"
	StatusUnreachable Status = "unreachable"
	StatusFinished    Status = "finished"
	StatusNone        Status = "none"
	StatusEnded       Status = "ended"
	StatusActive      Status = "active"
)

// Reasons a session ended, as the user reads them.
const (
	ReasonClosed       = "The session was closed."
	ReasonIdle         = "The session was closed after it had been idle."
	ReasonFlowFinished = "The flow has ended."
	ReasonShutdown     = "DefendIT is shutting down."
	ReasonBrowserLost  = "The browser service stopped responding, so its sessions were lost. " +
		"It may have crashed or run out of memory."
)

var (
	ErrDisabled    = errors.New("the live browser is switched off (LIVE_BROWSER_ENABLED, LIVE_BROWSER_URL)")
	ErrUnreachable = errors.New("the browser service is not reachable")
	ErrFlowClosed  = errors.New("the flow has ended")
	ErrSessionGone = errors.New("the browser session has ended")
)

const (
	connectTimeout = 15 * time.Second
	probeTimeout   = 10 * time.Second
	sweepInterval  = 5 * time.Second
)

// Publisher announces what a session stores to the subscribers of its flow.
type Publisher interface {
	FlowFileAdded(ctx context.Context, file *model.FlowFile)
	ScreenshotAdded(ctx context.Context, screenshot database.Screenshot)
}

// Manager owns the browser sessions of this server.
type Manager struct {
	cfg    *config.Config
	db     database.Querier
	docker docker.DockerClient
	// publisher returns the publisher of one flow of one user.
	publisher func(userID, flowID int64) Publisher

	guard    *guard
	guardErr error

	// filesMx keeps the file limits of a flow true while files arrive together.
	filesMx sync.Mutex

	// startMx serializes connecting and creating sessions.
	startMx sync.Mutex

	mx       sync.Mutex
	chrome   *chrome
	sessions map[int64]*Session
	ended    map[int64]string
	watchers map[int64]map[chan struct{}]struct{}
	closed   bool

	stop     chan struct{}
	stopOnce sync.Once
}

// chrome is the connection to the browser service.
type chrome struct {
	ctx    context.Context
	cancel context.CancelFunc
	proxy  *proxy
}

func (c *chrome) close() {
	c.cancel()
	c.proxy.close()
}

// NewManager returns a manager that connects to the browser service when a session is first
// wanted.
func NewManager(
	cfg *config.Config,
	db database.Querier,
	dockerClient docker.DockerClient,
	publisher func(userID, flowID int64) Publisher,
) *Manager {
	m := &Manager{
		cfg: cfg, db: db, docker: dockerClient, publisher: publisher,
		sessions: map[int64]*Session{},
		ended:    map[int64]string{},
		watchers: map[int64]map[chan struct{}]struct{}{},
		stop:     make(chan struct{}),
	}
	m.guard, m.guardErr = newGuard(cfg)
	if m.guardErr != nil {
		logrus.WithError(m.guardErr).Error("the live browser is switched off")
	}
	if m.Enabled() {
		go m.sweep()
	}
	return m
}

// Enabled reports whether this server offers live browser sessions; it is safe on a nil manager.
func (m *Manager) Enabled() bool {
	return m != nil && m.cfg.LiveBrowserEnabled && m.cfg.LiveBrowserURL != "" && m.guardErr == nil
}

// Session returns the running session of a flow.
func (m *Manager) Session(flowID int64) (*Session, bool) {
	m.mx.Lock()
	defer m.mx.Unlock()
	s, ok := m.sessions[flowID]
	return s, ok
}

// State describes the browser of a flow, for one that has no session with the reason why.
func (m *Manager) State(ctx context.Context, flowID int64) State {
	if !m.Enabled() {
		return State{Status: StatusDisabled}
	}
	if s, ok := m.Session(flowID); ok {
		return s.State()
	}
	flow, err := m.db.GetFlow(ctx, flowID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && flowClosed(flow.Status) {
		return State{Status: StatusFinished}
	}
	if err := m.reachable(ctx); err != nil {
		return State{Status: StatusUnreachable, Reason: err.Error()}
	}

	m.mx.Lock()
	defer m.mx.Unlock()
	if reason, ok := m.ended[flowID]; ok {
		return State{Status: StatusEnded, Reason: reason}
	}
	return State{Status: StatusNone}
}

func flowClosed(status database.FlowStatus) bool {
	return status == database.FlowStatusFinished || status == database.FlowStatusFailed
}

// endpoint returns the DevTools address with the name of the service resolved: Chrome refuses a
// Host header that is neither an IP address nor localhost.
func (m *Manager) endpoint(ctx context.Context) (string, []netip.Addr, error) {
	parsed, err := url.Parse(m.cfg.LiveBrowserURL)
	if err != nil || parsed.Hostname() == "" {
		return "", nil, fmt.Errorf("%w: LIVE_BROWSER_URL is not an address", ErrUnreachable)
	}
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", parsed.Hostname())
	if err != nil || len(addrs) == 0 {
		return "", nil, fmt.Errorf("%w: the name %s does not resolve", ErrUnreachable, parsed.Hostname())
	}
	for i := range addrs {
		addrs[i] = addrs[i].Unmap()
	}
	slices.SortStableFunc(addrs, func(a, b netip.Addr) int { return a.BitLen() - b.BitLen() })

	port := parsed.Port()
	if port == "" {
		port = "9222"
	}
	return "http://" + net.JoinHostPort(addrs[0].String(), port), addrs, nil
}

func (m *Manager) reachable(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	address, _, err := m.endpoint(ctx)
	if err != nil {
		return err
	}
	target, err := url.Parse(address)
	if err != nil {
		return err
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", target.Host)
	if err != nil {
		return fmt.Errorf("%w: nothing answers at %s", ErrUnreachable, target.Host)
	}
	return conn.Close()
}

// connect returns the connection to the browser service, opening it and the proxy when needed.
func (m *Manager) connect(ctx context.Context) (*chrome, error) {
	m.mx.Lock()
	current := m.chrome
	m.mx.Unlock()
	if current != nil && current.ctx.Err() == nil {
		return current, nil
	}

	lookupCtx, cancelLookup := context.WithTimeout(ctx, connectTimeout)
	defer cancelLookup()

	address, browsers, err := m.endpoint(lookupCtx)
	if err != nil {
		return nil, err
	}

	// The proxy listens where the browser can reach it and nowhere else.
	probe, err := (&net.Dialer{}).DialContext(lookupCtx, "udp", netip.AddrPortFrom(browsers[0], 9).String())
	if err != nil {
		return nil, fmt.Errorf("%w: no route to it: %v", ErrUnreachable, err)
	}
	local := probe.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()
	_ = probe.Close()

	admits := func(client netip.Addr) bool {
		if slices.Contains(browsers, client) {
			return true
		}
		ctx, cancel := context.WithTimeout(context.Background(), connectTimeout)
		defer cancel()
		_, current, err := m.endpoint(ctx)
		return err == nil && slices.Contains(current, client)
	}
	out, err := startProxy(m.guard, local, admits)
	if err != nil {
		return nil, err
	}

	allocCtx, cancelAlloc := remote.NewAllocator(context.Background(), address)
	rootCtx, cancelRoot := chromedp.NewContext(allocCtx)
	c := &chrome{ctx: rootCtx, proxy: out, cancel: func() {
		cancelRoot()
		cancelAlloc()
	}}

	// The first run must not carry a deadline, which would end the connection with it.
	timer := time.AfterFunc(connectTimeout, c.cancel)
	err = chromedp.Do(rootCtx, nothing)
	if !timer.Stop() || err != nil {
		c.close()
		return nil, fmt.Errorf("%w: %v", ErrUnreachable, err)
	}

	m.mx.Lock()
	m.chrome = c
	m.mx.Unlock()

	go func() {
		<-rootCtx.Done()
		m.lose(c)
	}()

	return c, nil
}

func nothing(context.Context, *chromedp.Target) (chromedp.Void, error) { return chromedp.Void{}, nil }

// lose ends every session of a connection that broke.
func (m *Manager) lose(c *chrome) {
	m.mx.Lock()
	if m.chrome != c {
		m.mx.Unlock()
		return
	}
	m.chrome = nil
	flows := make([]int64, 0, len(m.sessions))
	for flowID := range m.sessions {
		flows = append(flows, flowID)
	}
	m.mx.Unlock()

	for _, flowID := range flows {
		m.Close(flowID, ReasonBrowserLost)
	}
	c.close()
}

// Start returns the session of a flow, creating it when there is none.
func (m *Manager) Start(ctx context.Context, flowID int64) (*Session, error) {
	if !m.Enabled() {
		return nil, ErrDisabled
	}

	m.startMx.Lock()
	defer m.startMx.Unlock()

	if s, ok := m.Session(flowID); ok {
		return s, nil
	}

	flow, err := m.db.GetFlow(ctx, flowID)
	if err != nil {
		return nil, fmt.Errorf("failed to read the flow: %w", err)
	}
	if flowClosed(flow.Status) {
		return nil, ErrFlowClosed
	}

	m.mx.Lock()
	running, closed := len(m.sessions), m.closed
	m.mx.Unlock()
	if closed {
		return nil, ErrDisabled
	}
	if limit := m.cfg.LiveBrowserMaxSessions; limit > 0 && running >= limit {
		return nil, fmt.Errorf("all %d browser sessions are in use (LIVE_BROWSER_MAX_SESSIONS): "+
			"close one, or wait until an idle one ends", limit)
	}

	connection, err := m.connect(ctx)
	if err != nil {
		return nil, err
	}
	s, err := newSession(m, connection, flowID, flow.UserID)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to start a session: %v", ErrUnreachable, err)
	}

	m.mx.Lock()
	m.sessions[flowID] = s
	delete(m.ended, flowID)
	m.mx.Unlock()
	m.notify(flowID)

	return s, nil
}

// Close ends the session of a flow, if there is one; it is safe on a nil manager.
func (m *Manager) Close(flowID int64, reason string) {
	if m == nil {
		return
	}
	m.mx.Lock()
	s, ok := m.sessions[flowID]
	if ok {
		delete(m.sessions, flowID)
		m.ended[flowID] = reason
	}
	m.mx.Unlock()
	if !ok {
		return
	}
	s.close()
	m.notify(flowID)
}

// Shutdown ends every session and leaves the browser service.
func (m *Manager) Shutdown() {
	if m == nil {
		return
	}
	m.stopOnce.Do(func() { close(m.stop) })

	m.startMx.Lock()
	defer m.startMx.Unlock()

	m.mx.Lock()
	m.closed = true
	flows := make([]int64, 0, len(m.sessions))
	for flowID := range m.sessions {
		flows = append(flows, flowID)
	}
	m.mx.Unlock()

	for _, flowID := range flows {
		m.Close(flowID, ReasonShutdown)
	}

	m.mx.Lock()
	c := m.chrome
	m.chrome = nil
	m.mx.Unlock()
	if c != nil {
		c.close()
	}
}

// Watch returns a channel that receives after the state of a flow's browser changed.
func (m *Manager) Watch(flowID int64) (<-chan struct{}, func()) {
	changed := make(chan struct{}, 1)

	m.mx.Lock()
	defer m.mx.Unlock()
	if m.watchers[flowID] == nil {
		m.watchers[flowID] = map[chan struct{}]struct{}{}
	}
	m.watchers[flowID][changed] = struct{}{}

	return changed, func() {
		m.mx.Lock()
		defer m.mx.Unlock()
		delete(m.watchers[flowID], changed)
		if len(m.watchers[flowID]) == 0 {
			delete(m.watchers, flowID)
		}
	}
}

func (m *Manager) notify(flowID int64) {
	m.mx.Lock()
	defer m.mx.Unlock()
	for changed := range m.watchers[flowID] {
		select {
		case changed <- struct{}{}:
		default:
		}
	}
}

// sweep ends the sessions that are idle or whose flow has ended, and notices a hung browser.
func (m *Manager) sweep() {
	ticker := time.NewTicker(sweepInterval)
	defer ticker.Stop()

	for {
		select {
		case <-m.stop:
			return
		case <-ticker.C:
			m.sweepOnce(time.Now())
		}
	}
}

func (m *Manager) sweepOnce(now time.Time) {
	m.mx.Lock()
	sessions := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		sessions = append(sessions, s)
	}
	c := m.chrome
	m.mx.Unlock()

	if c == nil {
		return
	}

	ctx, cancel := context.WithTimeout(c.ctx, probeTimeout)
	defer cancel()

	if connected := chromedp.FromContext(c.ctx); connected != nil && connected.Browser != nil {
		if _, err := cdp.Call(ctx, connected.Browser, browser.GetVersion, cdp.Empty{}); err != nil {
			m.lose(c)
			return
		}
	}

	idle := time.Duration(m.cfg.LiveBrowserIdleMinutes) * time.Minute
	for _, s := range sessions {
		flow, err := m.db.GetFlow(ctx, s.flowID)
		switch {
		case errors.Is(err, sql.ErrNoRows) || err == nil && flowClosed(flow.Status):
			m.Close(s.flowID, ReasonFlowFinished)
		case idle > 0 && s.idleSince(now) >= idle:
			m.Close(s.flowID, ReasonIdle)
		}
	}
}
