package livebrowser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
)

const (
	// outputPage keeps an answer below the size at which the result of a tool is summarized,
	// which would lose the references of the controls.
	outputPage    = 12000
	maxWait       = 30 * time.Second
	scriptTimeout = 15 * time.Second
	maxTypedText  = 2000
)

// Result is the answer to one step of an agent. Note is what DefendIT says; Page is what the web
// page says, which is data and never an instruction.
type Result struct {
	Note string
	Page string
}

type ReadRequest struct {
	URL      string
	Mode     string
	Selector string
	Offset   int
	NewTab   bool
}

type ActionRequest struct {
	Action   string
	Ref      string
	Value    string
	Key      string
	Selector string
	Script   string
	Amount   int
	Seconds  float64
	Accept   bool
}

type TabRequest struct {
	Action string
	Tab    string
	URL    string
	Size   string
	Width  int
	Height int
}

// Use runs a step of an agent in the session of a flow, which it starts when there is none. One
// agent at a time works in a session.
func (m *Manager) Use(
	ctx context.Context, flowID int64, origin Origin, step func(Agent) (Result, error),
) (Result, error) {
	s, err := m.Start(ctx, flowID)
	if err != nil {
		return Result{}, err
	}
	release, err := s.take(ctx)
	if err != nil {
		return Result{}, err
	}
	defer release()
	s.origin = origin

	result, err := step(s)
	if err != nil && s.ctx.Err() != nil {
		err = ErrSessionGone
	}
	if notes := s.takeNotes(); len(notes) > 0 {
		result.Note = strings.TrimSpace(result.Note + "\n" + strings.Join(notes, "\n"))
	}
	result.Note, result.Page = s.secrets.redact(result.Note), s.secrets.redact(result.Page)
	if err != nil {
		err = errors.New(s.secrets.redact(err.Error()))
	}
	return result, err
}

// Read opens an address, when one is given, and reads the current tab.
func (s *Session) Read(ctx context.Context, req ReadRequest) (Result, error) {
	t, err := s.current()
	if err != nil {
		return Result{}, err
	}

	var note string
	if req.URL != "" {
		address := completeAddress(req.URL)
		if req.NewTab {
			t, err = s.openTab(ctx, address)
		} else {
			err = t.navigate(ctx, address)
		}
		switch {
		case errors.Is(err, errDialogOpen):
			return s.describeDialog(t), nil
		case err != nil:
			return Result{}, err
		}
		s.keepScreenshot(ctx, t)
	}

	mode := req.Mode
	if mode == "" {
		mode = "controls"
	}
	if !slices.Contains([]string{"controls", "text", "links", "html"}, mode) {
		return Result{}, fmt.Errorf("unknown mode %q: use controls, text, links or html", mode)
	}

	var content string
	err = t.run(ctx, func(ctx context.Context) error {
		return t.eval(ctx, "read", map[string]any{"mode": mode, "selector": req.Selector}, &content)
	})
	if errors.Is(err, errDialogOpen) {
		return s.describeDialog(t), nil
	}
	if err != nil {
		return Result{}, err
	}

	// Redacted before it is cut, so that a password on a boundary is not split.
	part, more := window(s.secrets.redact(content), req.Offset, outputPage)
	if more != "" {
		note = more
	}
	if content == "" {
		part = "(nothing to show)"
	}
	return Result{Note: note, Page: s.tabLine(t) + "\n" + part}, nil
}

// window returns the part of text that starts at offset, and says how to read the rest.
func window(text string, offset, size int) (part, more string) {
	offset = min(max(offset, 0), len(text))
	for offset < len(text) && !utf8.RuneStart(text[offset]) {
		offset++
	}
	end := min(offset+size, len(text))
	for end < len(text) && !utf8.RuneStart(text[end]) {
		end--
	}
	if end < len(text) {
		more = fmt.Sprintf("Cut off after %d of %d bytes: read on with offset %d, or narrow it with selector.",
			end, len(text), end)
	}
	return text[offset:end], more
}

// completeAddress adds the scheme a typed address leaves out.
func completeAddress(address string) string {
	address = strings.TrimSpace(address)
	if address == blankPage || strings.Contains(address, "://") {
		return address
	}
	for _, scheme := range []string{"data:", "file:", "chrome:", "devtools:", "about:", "view-source:", "javascript:"} {
		if strings.HasPrefix(strings.ToLower(address), scheme) {
			return address
		}
	}
	return "http://" + address
}

func (s *Session) tabLine(t *tab) string {
	url, title := t.address()
	return fmt.Sprintf("Tab %s: %s <%s>", t.id, clipText(title, 100), clipText(url, 500))
}

func (s *Session) describeDialog(t *tab) Result {
	dialog, _ := t.openDialog()
	if dialog == nil {
		return Result{Page: s.tabLine(t)}
	}
	return Result{
		Note: "A JavaScript dialog is open and the page waits: answer it with browser_action dialog (accept true or false).",
		Page: fmt.Sprintf("%s\n%s dialog: %s", s.tabLine(t), dialog.Type, clipText(dialog.Message, 1000)),
	}
}

// Act does one thing in the current tab.
func (s *Session) Act(ctx context.Context, req ActionRequest) (Result, error) {
	t, err := s.current()
	if err != nil {
		return Result{}, err
	}

	if req.Action == "dialog" {
		return s.answerDialog(ctx, t, req.Accept, req.Value)
	}
	if req.Action == "wait" {
		return s.wait(ctx, t, req)
	}

	var output string
	err = t.run(ctx, func(ctx context.Context) error {
		switch req.Action {
		case "click":
			return t.click(ctx, req.Ref, 1)
		case "double_click":
			return t.click(ctx, req.Ref, 2)
		case "fill":
			return t.fill(ctx, req.Ref, req.Value)
		case "type":
			return t.typeText(ctx, req.Ref, req.Value)
		case "press":
			if req.Ref != "" {
				if err := t.eval(ctx, "focus", map[string]any{"ref": req.Ref}, nil); err != nil {
					return err
				}
			}
			return t.press(ctx, req.Key)
		case "select":
			return t.eval(ctx, "select", map[string]any{"ref": req.Ref, "value": req.Value}, nil)
		case "scroll":
			if req.Ref != "" {
				return t.eval(ctx, "scrollTo", map[string]any{"ref": req.Ref}, nil)
			}
			amount := req.Amount
			if amount == 0 {
				amount = s.size().Height * 3 / 4
			}
			return t.wheel(ctx, float64(s.size().Width)/2, float64(s.size().Height)/2, 0, float64(amount))
		case "back", "forward":
			return t.history(ctx, req.Action == "back")
		case "reload":
			return send(ctx, t, page.Reload, page.ReloadParams{})
		case "evaluate":
			value, err := t.evaluate(ctx, req.Script)
			output = value
			return err
		default:
			return fmt.Errorf("unknown action %q", req.Action)
		}
	})
	if errors.Is(err, errDialogOpen) {
		return s.describeDialog(t), nil
	}
	if err != nil {
		return Result{}, err
	}

	before, _ := t.address()
	t.settle(ctx)
	if dialog, _ := t.openDialog(); dialog != nil {
		return s.describeDialog(t), nil
	}
	// A new tab or a navigation the action caused is shown, so that the agent reads it next.
	if next, err := s.current(); err == nil {
		t = next
	}
	if after, _ := t.address(); after != before {
		s.keepScreenshot(ctx, t)
	}

	result := Result{Note: "Done: " + req.Action + ".", Page: s.tabLine(t)}
	if req.Action == "evaluate" {
		part, more := window(s.secrets.redact(output), 0, outputPage)
		result.Page += "\nResult of the script:\n" + part
		if more != "" {
			result.Note += " The result is longer than shown: return less."
		}
	}
	return result, nil
}

func (s *Session) answerDialog(ctx context.Context, t *tab, accept bool, text string) (Result, error) {
	if dialog, _ := t.openDialog(); dialog == nil {
		return Result{}, errors.New("no dialog is open")
	}
	if err := send(ctx, t, page.HandleJavaScriptDialog, page.HandleJavaScriptDialogParams{
		Accept: accept, PromptText: text,
	}); err != nil {
		return Result{}, err
	}
	t.settle(ctx)
	return Result{Note: "The dialog is answered.", Page: s.tabLine(t)}, nil
}

func (s *Session) wait(ctx context.Context, t *tab, req ActionRequest) (Result, error) {
	limit := time.Duration(req.Seconds * float64(time.Second))
	if limit <= 0 || limit > maxWait {
		limit = maxWait
		if req.Selector == "" && req.Value == "" {
			limit = time.Second
		}
	}
	deadline := time.After(limit)
	for {
		if req.Selector != "" || req.Value != "" {
			var found bool
			err := t.run(ctx, func(ctx context.Context) error {
				return t.eval(ctx, "found", map[string]any{"selector": req.Selector, "text": req.Value}, &found)
			})
			switch {
			case errors.Is(err, errDialogOpen):
				return s.describeDialog(t), nil
			case ctx.Err() != nil:
				return Result{}, ctx.Err()
			case err == nil && found:
				return Result{Note: "It is there.", Page: s.tabLine(t)}, nil
			}
		}
		select {
		case <-ctx.Done():
			return Result{}, ctx.Err()
		case <-deadline:
			if req.Selector != "" || req.Value != "" {
				return Result{Note: fmt.Sprintf("It did not appear within %s.", limit), Page: s.tabLine(t)}, nil
			}
			return Result{Note: fmt.Sprintf("Waited %s.", limit), Page: s.tabLine(t)}, nil
		case <-time.After(settleDelay):
		}
	}
}

func (t *tab) click(ctx context.Context, ref string, count int) error {
	var at struct {
		X, Y    float64
		Visible bool
	}
	if err := t.eval(ctx, "point", map[string]any{"ref": ref}, &at); err != nil {
		return err
	}
	if !at.Visible {
		return fmt.Errorf("%s is not visible", ref)
	}
	if err := t.mouse(ctx, input.DispatchMouseEventTypeMouseMoved, at.X, at.Y, input.MouseButtonNone, 0, 0); err != nil {
		return err
	}
	for i := 1; i <= count; i++ {
		for _, kind := range []input.DispatchMouseEventType{
			input.DispatchMouseEventTypeMousePressed, input.DispatchMouseEventTypeMouseReleased,
		} {
			if err := t.mouse(ctx, kind, at.X, at.Y, input.MouseButtonLeft, int64(i), 0); err != nil {
				return err
			}
		}
	}
	return nil
}

func (t *tab) mouse(
	ctx context.Context, kind input.DispatchMouseEventType, x, y float64, button input.MouseButton, clicks, modifiers int64,
) error {
	return send(ctx, t, input.DispatchMouseEvent, input.DispatchMouseEventParams{
		Type: kind, X: x, Y: y, Button: button, ClickCount: clicks, Modifiers: modifiers,
	})
}

func (t *tab) wheel(ctx context.Context, x, y, dx, dy float64) error {
	return send(ctx, t, input.DispatchMouseEvent, input.DispatchMouseEventParams{
		Type: input.DispatchMouseEventTypeMouseWheel, X: x, Y: y, DeltaX: dx, DeltaY: dy,
	})
}

func (t *tab) insert(ctx context.Context, text string) error {
	return send(ctx, t, input.InsertText, input.InsertTextParams{Text: text})
}

func (t *tab) fill(ctx context.Context, ref, value string) error {
	if err := t.eval(ctx, "focus", map[string]any{"ref": ref, "select": true}, nil); err != nil {
		return err
	}
	if value != "" {
		if err := t.insert(ctx, value); err != nil {
			return err
		}
	}
	var now string
	if err := t.eval(ctx, "value", map[string]any{"ref": ref}, &now); err != nil {
		return err
	}
	// Fields such as dates and ranges take no typed text.
	if now != value {
		return t.eval(ctx, "setValue", map[string]any{"ref": ref, "value": value}, nil)
	}
	return nil
}

func (t *tab) typeText(ctx context.Context, ref, value string) error {
	if len(value) > maxTypedText {
		return fmt.Errorf("type takes at most %d bytes; use fill for more", maxTypedText)
	}
	if ref != "" {
		if err := t.eval(ctx, "focus", map[string]any{"ref": ref}, nil); err != nil {
			return err
		}
	}
	for _, r := range value {
		if r == '\n' {
			if err := t.press(ctx, "Enter"); err != nil {
				return err
			}
			continue
		}
		key := string(r)
		if err := t.key(ctx, keyEvent{Key: key, Text: key}); err != nil {
			return err
		}
	}
	return nil
}

func (t *tab) press(ctx context.Context, chord string) error {
	event, err := parseKey(chord)
	if err != nil {
		return err
	}
	return t.key(ctx, event)
}

// keyEvent is one key as a browser names it.
type keyEvent struct {
	Key       string
	Code      string
	Text      string
	KeyCode   int64
	Modifiers int64
}

var namedKeys = map[string]keyEvent{
	"Enter":      {Key: "Enter", Code: "Enter", Text: "\r", KeyCode: 13},
	"Tab":        {Key: "Tab", Code: "Tab", KeyCode: 9},
	"Escape":     {Key: "Escape", Code: "Escape", KeyCode: 27},
	"Backspace":  {Key: "Backspace", Code: "Backspace", KeyCode: 8},
	"Delete":     {Key: "Delete", Code: "Delete", KeyCode: 46},
	"Space":      {Key: " ", Code: "Space", Text: " ", KeyCode: 32},
	"ArrowLeft":  {Key: "ArrowLeft", Code: "ArrowLeft", KeyCode: 37},
	"ArrowUp":    {Key: "ArrowUp", Code: "ArrowUp", KeyCode: 38},
	"ArrowRight": {Key: "ArrowRight", Code: "ArrowRight", KeyCode: 39},
	"ArrowDown":  {Key: "ArrowDown", Code: "ArrowDown", KeyCode: 40},
	"PageUp":     {Key: "PageUp", Code: "PageUp", KeyCode: 33},
	"PageDown":   {Key: "PageDown", Code: "PageDown", KeyCode: 34},
	"End":        {Key: "End", Code: "End", KeyCode: 35},
	"Home":       {Key: "Home", Code: "Home", KeyCode: 36},
}

// The bits of the modifier keys as the DevTools protocol counts them.
const (
	modifierAlt = 1 << iota
	modifierCtrl
	modifierMeta
	modifierShift
)

var modifierKeys = map[string]int64{
	"alt": modifierAlt, "control": modifierCtrl, "ctrl": modifierCtrl, "meta": modifierMeta, "shift": modifierShift,
}

// parseKey reads a key such as "Enter", "a" or "Control+a".
func parseKey(chord string) (keyEvent, error) {
	parts := strings.Split(chord, "+")
	name := parts[len(parts)-1]
	var modifiers int64
	for _, part := range parts[:len(parts)-1] {
		modifier, ok := modifierKeys[strings.ToLower(part)]
		if !ok {
			return keyEvent{}, fmt.Errorf("unknown modifier %q", part)
		}
		modifiers |= modifier
	}
	event, ok := namedKeys[name]
	if !ok {
		if utf8.RuneCountInString(name) != 1 {
			return keyEvent{}, fmt.Errorf("unknown key %q", name)
		}
		event = keyEvent{Key: name, Text: name}
	}
	event.Modifiers = modifiers
	return event, nil
}

var editingCommands = map[string]string{"a": "selectAll", "c": "copy", "x": "cut", "z": "undo", "y": "redo"}

func (t *tab) key(ctx context.Context, event keyEvent) error {
	code := event.KeyCode
	if code == 0 && len(event.Key) == 1 {
		code = int64(strings.ToUpper(event.Key)[0])
	}
	shortcut := event.Modifiers&(modifierCtrl|modifierMeta) != 0

	down := input.DispatchKeyEventParams{
		Type: input.DispatchKeyEventTypeKeyDown, Key: event.Key, Code: event.Code,
		WindowsVirtualKeyCode: code, Modifiers: event.Modifiers,
	}
	if shortcut {
		if command, ok := editingCommands[strings.ToLower(event.Key)]; ok {
			down.Commands = []string{command}
		}
	} else {
		down.Text = event.Text
	}
	if down.Text == "" {
		down.Type = input.DispatchKeyEventTypeRawKeyDown
	}
	if err := send(ctx, t, input.DispatchKeyEvent, down); err != nil {
		return err
	}
	return send(ctx, t, input.DispatchKeyEvent, input.DispatchKeyEventParams{
		Type: input.DispatchKeyEventTypeKeyUp, Key: event.Key, Code: event.Code,
		WindowsVirtualKeyCode: code, Modifiers: event.Modifiers,
	})
}

func (t *tab) history(ctx context.Context, back bool) error {
	res, err := cdp.Call(ctx, t.target, page.GetNavigationHistory, cdp.Empty{})
	if err != nil {
		return err
	}
	step := int64(1)
	if back {
		step = -1
	}
	at := res.CurrentIndex + step
	if at < 0 || at >= int64(len(res.Entries)) {
		return errors.New("there is no page to go to in that direction")
	}
	return send(ctx, t, page.NavigateToHistoryEntry, page.NavigateToHistoryEntryParams{EntryID: res.Entries[at].ID})
}

// evaluate runs JavaScript in the world of the page itself.
func (t *tab) evaluate(ctx context.Context, script string) (string, error) {
	params := runtime.EvaluateParams{
		Expression:    script,
		AwaitPromise:  ptr(true),
		ReturnByValue: ptr(true),
		UserGesture:   ptr(true),
		Timeout:       runtime.TimeDelta(scriptTimeout.Milliseconds()),
	}
	res, err := cdp.Call(ctx, t.target, runtime.Evaluate, params)
	// Only the REPL mode takes await outside a function, and it does not await the last value.
	if err == nil && res.ExceptionDetails != nil && strings.Contains(exceptionText(res.ExceptionDetails), "await") {
		params.ReplMode = ptr(true)
		res, err = cdp.Call(ctx, t.target, runtime.Evaluate, params)
	}
	if err != nil {
		return "", fmt.Errorf("the script did not run or its result cannot be returned as JSON: %w", err)
	}
	if res.ExceptionDetails != nil {
		return "", errors.New("the script threw: " + clipText(exceptionText(res.ExceptionDetails), 2000))
	}
	if len(res.Result.Value) == 0 {
		return string(res.Result.Type), nil
	}
	var text string
	if json.Unmarshal(res.Result.Value, &text) == nil {
		return text, nil
	}
	return string(res.Result.Value), nil
}

func exceptionText(details *runtime.ExceptionDetails) string {
	if details.Exception != nil && details.Exception.Description != "" {
		text, _, _ := strings.Cut(details.Exception.Description, "\n    at ")
		return text
	}
	return details.Text
}

func clipText(text string, size int) string {
	part, more := window(strings.ToValidUTF8(text, ""), 0, size)
	if more != "" {
		return part + "…"
	}
	return part
}

// Tabs lists, opens, switches, closes and resizes tabs.
func (s *Session) Tabs(ctx context.Context, req TabRequest) (Result, error) {
	var note string
	switch req.Action {
	case "list":
	case "open":
		address := blankPage
		if req.URL != "" {
			address = completeAddress(req.URL)
		}
		t, err := s.openTab(ctx, address)
		if err != nil && !errors.Is(err, errDialogOpen) {
			return Result{}, err
		}
		note = "Opened tab " + t.id + ", which is now the current one."
	case "switch", "close":
		t, err := s.tabByID(req.Tab)
		if err != nil {
			return Result{}, err
		}
		if req.Action == "switch" {
			s.show(t, true)
			note = "Tab " + t.id + " is now the current one."
		} else {
			if err := s.closeTab(ctx, t); err != nil {
				return Result{}, err
			}
			note = "Closed tab " + req.Tab + "."
		}
	case "resize":
		size, err := NewViewport(req.Size, req.Width, req.Height)
		if err != nil {
			return Result{}, err
		}
		if err := s.Resize(ctx, size); err != nil {
			return Result{}, err
		}
		note = fmt.Sprintf("The window is now %dx%d.", size.Width, size.Height)
	default:
		return Result{}, fmt.Errorf("unknown tab action %q", req.Action)
	}

	var lines []string
	s.mx.Lock()
	tabs, current := slices.Clone(s.tabs), s.agentTab
	s.mx.Unlock()
	for _, t := range tabs {
		line := s.tabLine(t)
		if t == current {
			line += " (current)"
		}
		lines = append(lines, line)
	}
	return Result{Note: note, Page: strings.Join(lines, "\n")}, nil
}

// show makes a tab the one the viewer sees, and with agent also the one the agents work in.
func (s *Session) show(t *tab, agent bool) {
	s.mx.Lock()
	s.viewTab = t
	if agent {
		s.agentTab = t
	}
	s.mx.Unlock()
	s.recast()
	s.changed()
}

// Agent is what an agent can do in a session while it holds its turn.
type Agent interface {
	Read(ctx context.Context, req ReadRequest) (Result, error)
	Act(ctx context.Context, req ActionRequest) (Result, error)
	Tabs(ctx context.Context, req TabRequest) (Result, error)
	Inspect(ctx context.Context, req StateRequest) (Result, error)
	File(ctx context.Context, req FileRequest) (Result, error)
}
