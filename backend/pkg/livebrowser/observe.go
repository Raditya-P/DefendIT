package livebrowser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/chromedp/cdproto/cdp"
	cdplog "github.com/chromedp/cdproto/log"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/cdproto/storage"
	"github.com/chromedp/chromedp"
)

const (
	maxRequests  = 200
	maxConsole   = 200
	maxBodyBytes = 64 * 1024
	listedRows   = 100
)

type request struct {
	seq      int
	id       network.RequestID
	method   string
	url      string
	kind     string
	status   int64
	mime     string
	failure  string
	sent     map[string]any
	received map[string]any
}

type StateRequest struct {
	What   string
	ID     int
	Filter string
	Offset int
}

// record keeps the latest requests and console lines of a tab.
func (t *tab) record(ev any) {
	switch e := ev.(type) {
	case *network.EventRequestWillBeSent:
		t.mx.Lock()
		defer t.mx.Unlock()
		if previous, ok := t.byID[e.RequestID]; ok && e.RedirectResponse != nil {
			previous.status = e.RedirectResponse.Status
			previous.received = map[string]any(e.RedirectResponse.Headers)
		}
		t.reqSeq++
		r := &request{
			seq: t.reqSeq, id: e.RequestID, method: e.Request.Method, url: e.Request.URL,
			kind: string(e.Type), sent: map[string]any(e.Request.Headers),
		}
		t.requests = append(t.requests, r)
		t.byID[e.RequestID] = r
		if len(t.requests) > maxRequests {
			if oldest := t.requests[0]; t.byID[oldest.id] == oldest {
				delete(t.byID, oldest.id)
			}
			t.requests = t.requests[1:]
		}
	case *network.EventResponseReceived:
		t.mx.Lock()
		defer t.mx.Unlock()
		if r, ok := t.byID[e.RequestID]; ok {
			r.status, r.mime = e.Response.Status, e.Response.MimeType
			r.received = map[string]any(e.Response.Headers)
		}
	case *network.EventLoadingFailed:
		t.mx.Lock()
		defer t.mx.Unlock()
		if r, ok := t.byID[e.RequestID]; ok {
			r.failure = e.ErrorText
		}
	case *runtime.EventConsoleAPICalled:
		parts := make([]string, 0, len(e.Args))
		for _, arg := range e.Args {
			parts = append(parts, remoteText(arg))
		}
		t.log(fmt.Sprintf("[%s] %s", e.Type, strings.Join(parts, " ")))
	case *runtime.EventExceptionThrown:
		t.log("[exception] " + exceptionText(e.ExceptionDetails))
	case *cdplog.EventEntryAdded:
		t.log(fmt.Sprintf("[%s] %s %s", e.Entry.Level, e.Entry.Text, e.Entry.URL))
	}
}

func remoteText(object *runtime.RemoteObject) string {
	var text string
	switch {
	case len(object.Value) > 0 && json.Unmarshal(object.Value, &text) == nil:
		return text
	case len(object.Value) > 0:
		return string(object.Value)
	case object.Description != "":
		return object.Description
	}
	return string(object.Type)
}

func (t *tab) log(line string) {
	// Redacted before it is cut, so that a password on the boundary is not split.
	line = clipText(t.s.secrets.redact(line), 1000)

	t.mx.Lock()
	defer t.mx.Unlock()
	t.console = append(t.console, line)
	if len(t.console) > maxConsole {
		t.console = t.console[1:]
	}
}

// Inspect reports what the current tab loaded and logged, and what the session stores.
func (s *Session) Inspect(ctx context.Context, req StateRequest) (Result, error) {
	t, err := s.current()
	if err != nil {
		return Result{}, err
	}

	var content string
	switch req.What {
	case "network":
		content = s.requestList(t, req.Filter)
	case "request":
		content, err = s.requestDetail(ctx, t, req.ID)
	case "console":
		t.mx.Lock()
		lines := slices.Clone(t.console)
		t.mx.Unlock()
		content = strings.Join(filterLines(lines, req.Filter), "\n")
	case "cookies":
		content, err = s.cookies(ctx, req.Filter)
	case "storage":
		err = t.run(ctx, func(ctx context.Context) error {
			content, err = t.evaluate(ctx, `JSON.stringify({origin: location.origin, `+
				`localStorage: {...localStorage}, sessionStorage: {...sessionStorage}}, null, 1)`)
			return err
		})
	default:
		return Result{}, fmt.Errorf("unknown state %q: use network, request, console, cookies or storage", req.What)
	}
	if errors.Is(err, errDialogOpen) {
		return s.describeDialog(t), nil
	}
	if err != nil {
		return Result{}, err
	}

	part, more := window(s.secrets.redact(content), req.Offset, outputPage)
	if content == "" {
		part = "(nothing recorded)"
	}
	return Result{Note: more, Page: s.tabLine(t) + "\n" + part}, nil
}

func filterLines(lines []string, filter string) []string {
	if filter == "" {
		return lines
	}
	needle := strings.ToLower(filter)
	return slices.DeleteFunc(lines, func(line string) bool { return !strings.Contains(strings.ToLower(line), needle) })
}

// requestList lists the newest requests last.
func (s *Session) requestList(t *tab, filter string) string {
	t.mx.Lock()
	lines := make([]string, 0, len(t.requests))
	for _, r := range t.requests {
		status := strconv.FormatInt(r.status, 10)
		if r.failure != "" {
			status = r.failure
		} else if r.status == 0 {
			status = "pending"
		}
		lines = append(lines, fmt.Sprintf("#%d %s %s %s %s %s",
			r.seq, r.method, status, r.kind, r.mime, clipText(s.secrets.redact(r.url), 300)))
	}
	t.mx.Unlock()

	lines = filterLines(lines, filter)
	if len(lines) > listedRows {
		lines = lines[len(lines)-listedRows:]
	}
	return strings.Join(lines, "\n")
}

func (s *Session) requestDetail(ctx context.Context, t *tab, seq int) (string, error) {
	t.mx.Lock()
	i := slices.IndexFunc(t.requests, func(r *request) bool { return r.seq == seq })
	var r request
	if i >= 0 {
		r = *t.requests[i]
	}
	t.mx.Unlock()
	if i < 0 {
		return "", fmt.Errorf("there is no request #%d in this tab", seq)
	}

	var out strings.Builder
	fmt.Fprintf(&out, "%s %s\nstatus: %d %s %s\n\nrequest headers:\n%s", r.method, r.url, r.status, r.mime, r.failure,
		s.headerLines(r.sent))

	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	if body, err := cdp.Call(ctx, t.target, network.GetRequestPostData,
		network.GetRequestPostDataParams{RequestID: r.id}); err == nil {
		fmt.Fprintf(&out, "\nrequest body:\n%s\n", clipText(s.secrets.redact(string(body.PostData)), 4000))
	}
	fmt.Fprintf(&out, "\nresponse headers:\n%s", s.headerLines(r.received))

	body, err := cdp.Call(ctx, t.target, network.GetResponseBody, network.GetResponseBodyParams{RequestID: r.id})
	switch {
	case err != nil:
		out.WriteString("\nresponse body: no longer held by the browser\n")
	case body.Base64encoded:
		fmt.Fprintf(&out, "\nresponse body: binary, about %d bytes\n", len(body.Body))
	default:
		fmt.Fprintf(&out, "\nresponse body:\n%s\n", clipText(s.secrets.redact(string(body.Body)), maxBodyBytes))
	}
	return out.String(), nil
}

func (s *Session) headerLines(headers map[string]any) string {
	var out strings.Builder
	for _, name := range slices.Sorted(maps.Keys(headers)) {
		value := fmt.Sprint(headers[name])
		// A Basic credential holds the password in a form that redaction cannot recognize.
		if strings.HasPrefix(strings.ToLower(value), "basic ") {
			value = "Basic " + hiddenSecret
		}
		fmt.Fprintf(&out, "  %s: %s\n", name, clipText(s.secrets.redact(value), 1000))
	}
	return out.String()
}

func (s *Session) cookies(ctx context.Context, filter string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	res, err := cdp.Call(ctx, chromedp.FromContext(s.ctx).Browser, storage.GetCookies,
		storage.GetCookiesParams{BrowserContextID: s.context})
	if err != nil {
		return "", fmt.Errorf("failed to read the cookies: %w", err)
	}
	lines := make([]string, 0, len(res.Cookies))
	for _, c := range res.Cookies {
		flags := []string{"domain=" + c.Domain, "path=" + c.Path}
		if c.HTTPOnly {
			flags = append(flags, "HttpOnly")
		}
		if c.Secure {
			flags = append(flags, "Secure")
		}
		if c.SameSite != "" {
			flags = append(flags, "SameSite="+string(c.SameSite))
		}
		if !c.Session {
			flags = append(flags, fmt.Sprintf("expires=%d", int64(c.Expires)))
		}
		lines = append(lines, fmt.Sprintf("%s=%s; %s", c.Name, clipText(s.secrets.redact(c.Value), 500), strings.Join(flags, "; ")))
	}
	return strings.Join(filterLines(lines, filter), "\n"), nil
}
