package livebrowser

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/page"
	"github.com/sirupsen/logrus"
)

const (
	// framesInFlight is how many frames a viewer may have received and not acknowledged.
	framesInFlight = 2
	frameInterval  = 66 * time.Millisecond
	frameQuality   = 70
	maxInputText   = 16 * 1024
	maxAddress     = 8 * 1024
)

// Frame is one picture of the shown tab, a JPEG.
type Frame struct {
	ID     int64
	Data   []byte
	Width  int
	Height int
}

// Viewer is one user watching a session. It holds the newest frame only, so a slow one falls
// behind without piling frames up.
type Viewer struct {
	s     *Session
	ready chan struct{}

	mx       sync.Mutex
	pending  *Frame
	inFlight int
	ended    bool
}

// Watch adds a viewer; the screencast runs while there is one.
func (s *Session) Watch() *Viewer {
	v := &Viewer{s: s, ready: make(chan struct{}, 1)}

	s.mx.Lock()
	s.viewers[v] = struct{}{}
	v.pending = s.lastFrame
	closed := s.closed
	s.mx.Unlock()

	if closed {
		v.end()
		return v
	}
	if v.pending != nil {
		v.signal()
	}
	go s.cast()
	return v
}

// Ready receives when there may be a frame to Take, or when the session has ended.
func (v *Viewer) Ready() <-chan struct{} { return v.ready }

// Take returns the newest frame the viewer has not seen, unless it has too many unacknowledged.
func (v *Viewer) Take() (Frame, bool) {
	v.mx.Lock()
	defer v.mx.Unlock()
	if v.pending == nil || v.inFlight >= framesInFlight {
		return Frame{}, false
	}
	frame := *v.pending
	v.pending = nil
	v.inFlight++
	return frame, true
}

// Ack tells that the viewer has shown a frame.
func (v *Viewer) Ack() {
	v.mx.Lock()
	v.inFlight = max(v.inFlight-1, 0)
	v.mx.Unlock()
	v.signal()
}

// Close stops watching.
func (v *Viewer) Close() {
	v.s.mx.Lock()
	delete(v.s.viewers, v)
	v.s.mx.Unlock()
	go v.s.cast()
}

func (v *Viewer) offer(frame *Frame) {
	v.mx.Lock()
	v.pending = frame
	v.mx.Unlock()
	v.signal()
}

func (v *Viewer) end() {
	v.mx.Lock()
	v.ended = true
	v.mx.Unlock()
	v.signal()
}

func (v *Viewer) signal() {
	select {
	case v.ready <- struct{}{}:
	default:
	}
}

// cast makes the screencast run on the shown tab while someone watches, and nowhere else.
func (s *Session) cast() {
	s.mx.Lock()
	tabs := append([]*tab(nil), s.tabs...)
	var wanted *tab
	if len(s.viewers) > 0 && !s.closed {
		wanted = s.viewTab
	}
	size := s.viewport
	s.mx.Unlock()

	ctx, cancel := context.WithTimeout(s.ctx, commandTimeout)
	defer cancel()

	for _, t := range tabs {
		if err := t.setCasting(ctx, t == wanted, size); err != nil && s.ctx.Err() == nil {
			logrus.WithError(err).WithField("flow_id", s.flowID).Debug("failed to set the screencast of the live browser")
		}
	}
}

// recast restarts the screencast after the shown tab or the window size changed.
func (s *Session) recast() {
	s.mx.Lock()
	tabs := append([]*tab(nil), s.tabs...)
	s.lastFrame = nil
	s.mx.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(s.ctx, commandTimeout)
		defer cancel()
		for _, t := range tabs {
			_ = t.setCasting(ctx, false, Viewport{})
		}
		s.cast()
	}()
}

func (t *tab) setCasting(ctx context.Context, on bool, size Viewport) error {
	t.castMx.Lock()
	defer t.castMx.Unlock()

	if on == t.casting {
		return nil
	}
	// A page held by a dialog answers no command until it is answered.
	if dialog, _ := t.openDialog(); dialog != nil {
		return nil
	}
	if !on {
		t.casting = false
		return send(ctx, t, page.StopScreencast, cdpEmpty)
	}
	width, height := int64(size.Width), int64(size.Height)
	quality := int64(frameQuality)
	err := errors.Join(
		send(ctx, t, page.BringToFront, cdpEmpty),
		send(ctx, t, page.StartScreencast, page.StartScreencastParams{
			Format: page.StartScreencastFormatJpeg, Quality: &quality, MaxWidth: width, MaxHeight: height,
		}),
	)
	t.casting = err == nil
	return err
}

func (s *Session) onFrame(t *tab, e *page.EventScreencastFrame) {
	s.mx.Lock()
	if t == s.viewTab {
		s.frameSeq++
		frame := &Frame{
			ID: s.frameSeq, Data: e.Data,
			Width: int(e.Metadata.DeviceWidth), Height: int(e.Metadata.DeviceHeight),
		}
		s.lastFrame = frame
		for v := range s.viewers {
			v.offer(frame)
		}
	}
	s.mx.Unlock()

	// The browser sends the next frame only after this answer, which bounds the frame rate.
	time.AfterFunc(frameInterval, func() {
		ctx, cancel := context.WithTimeout(t.ctx, commandTimeout)
		defer cancel()
		_ = send(ctx, t, page.ScreencastFrameAck, page.ScreencastFrameAckParams{SessionID: e.SessionID})
	})
}

// Event is something the user does in the viewer.
type Event struct {
	Type      string  `json:"type"`
	Action    string  `json:"action,omitempty"`
	X         float64 `json:"x,omitempty"`
	Y         float64 `json:"y,omitempty"`
	DeltaX    float64 `json:"deltaX,omitempty"`
	DeltaY    float64 `json:"deltaY,omitempty"`
	Button    string  `json:"button,omitempty"`
	Clicks    int64   `json:"clicks,omitempty"`
	Modifiers int64   `json:"modifiers,omitempty"`
	Key       string  `json:"key,omitempty"`
	Code      string  `json:"code,omitempty"`
	KeyCode   int64   `json:"keyCode,omitempty"`
	Text      string  `json:"text,omitempty"`
	URL       string  `json:"url,omitempty"`
	Tab       string  `json:"tab,omitempty"`
	Size      string  `json:"size,omitempty"`
	Width     int     `json:"width,omitempty"`
	Height    int     `json:"height,omitempty"`
	Accept    bool    `json:"accept,omitempty"`
}

var mouseKinds = map[string]input.DispatchMouseEventType{
	"move": input.DispatchMouseEventTypeMouseMoved,
	"down": input.DispatchMouseEventTypeMousePressed,
	"up":   input.DispatchMouseEventTypeMouseReleased,
}

var mouseButtons = map[string]input.MouseButton{
	"": input.MouseButtonNone, "left": input.MouseButtonLeft,
	"middle": input.MouseButtonMiddle, "right": input.MouseButtonRight,
}

// Input carries out what the user does. The caller passes one event at a time, in order.
func (s *Session) Input(ctx context.Context, e Event) error {
	s.touch()
	t, err := s.shown()
	if err != nil {
		return err
	}

	switch e.Type {
	case "navigate":
		if len(e.URL) > maxAddress {
			return errors.New("the address is too long")
		}
		err = t.navigate(ctx, completeAddress(e.URL))
	case "back", "forward":
		err = t.run(ctx, func(ctx context.Context) error { return t.history(ctx, e.Type == "back") })
	case "reload":
		err = t.run(ctx, func(ctx context.Context) error { return send(ctx, t, page.Reload, page.ReloadParams{}) })
	case "dialog":
		if dialog, _ := t.openDialog(); dialog == nil {
			return nil
		}
		err = send(ctx, t, page.HandleJavaScriptDialog, page.HandleJavaScriptDialogParams{
			Accept: e.Accept, PromptText: e.Text,
		})
		go s.cast()
	case "tab":
		err = s.userTab(ctx, e)
	case "viewport":
		var size Viewport
		if size, err = NewViewport(e.Size, e.Width, e.Height); err == nil {
			err = s.Resize(ctx, size)
		}
	case "mouse", "wheel", "key", "text":
		err = s.userInput(ctx, t, e)
	default:
		return fmt.Errorf("unknown event %q", e.Type)
	}
	if errors.Is(err, errDialogOpen) {
		return nil
	}
	if err != nil {
		return errors.New(s.secrets.redact(err.Error()))
	}
	return nil
}

func (s *Session) userTab(ctx context.Context, e Event) error {
	if e.Action == "new" {
		_, err := s.openTab(ctx, blankPage)
		return err
	}
	t, err := s.tabByID(e.Tab)
	if err != nil {
		return err
	}
	switch e.Action {
	case "switch":
		s.show(t, false)
		return nil
	case "close":
		return s.closeTab(ctx, t)
	}
	return fmt.Errorf("unknown tab action %q", e.Action)
}

func (s *Session) userInput(ctx context.Context, t *tab, e Event) error {
	if len(e.Text) > maxInputText || len(e.Key) > 32 {
		return errors.New("the input is too long")
	}
	move := e.Type == "wheel" || e.Type == "mouse" && e.Action == "move"
	// Read before and after: the event may submit the form that holds the password.
	if !move {
		s.watchPassword(ctx, t, Event{})
	}

	err := t.run(ctx, func(ctx context.Context) error {
		switch e.Type {
		case "mouse":
			kind, known := mouseKinds[e.Action]
			button, ok := mouseButtons[e.Button]
			if !known || !ok {
				return errors.New("unknown mouse event")
			}
			return t.mouse(ctx, kind, e.X, e.Y, button, min(e.Clicks, 3), e.Modifiers&15)
		case "wheel":
			return t.wheel(ctx, e.X, e.Y, e.DeltaX, e.DeltaY)
		case "text":
			return t.insert(ctx, e.Text)
		}
		event, ok := namedKeys[e.Key]
		if !ok {
			if utf8.RuneCountInString(e.Key) != 1 {
				return nil
			}
			event = keyEvent{Key: e.Key, Text: e.Key, Code: e.Code, KeyCode: e.KeyCode}
		}
		event.Modifiers = e.Modifiers & 15
		return t.key(ctx, event)
	})
	if err != nil {
		return err
	}
	if !move {
		s.watchPassword(ctx, t, e)
	}
	return nil
}

// watchPassword remembers what stands in the password field the user is in. A field in a frame
// of another origin cannot be read, so there the typed characters themselves are remembered.
func (s *Session) watchPassword(ctx context.Context, t *tab, typed Event) {
	if dialog, _ := t.openDialog(); dialog != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	var found struct {
		Field   string `json:"field"`
		Secret  string `json:"secret"`
		Foreign bool   `json:"foreign"`
	}
	if err := t.run(ctx, func(ctx context.Context) error { return t.eval(ctx, "typed", nil, &found) }); err != nil {
		return
	}
	switch {
	case found.Field != "":
		s.secrets.remember(t.id+"/"+found.Field, found.Secret)
	case found.Foreign:
		s.mx.Lock()
		if typed.Type == "text" {
			s.blind += typed.Text
		} else if typed.Type == "key" && utf8.RuneCountInString(typed.Key) == 1 && typed.Modifiers&(modifierCtrl|modifierMeta) == 0 {
			s.blind += typed.Key
		}
		key, value := fmt.Sprintf("blind/%d", s.blindSeq), s.blind
		if typed.Type == "key" && (typed.Key == "Enter" || typed.Key == "Tab") || typed.Type == "mouse" {
			s.blindSeq++
			s.blind = ""
		}
		s.mx.Unlock()
		s.secrets.remember(key, value)
	}
}
