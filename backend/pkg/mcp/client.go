package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"defendit/pkg/config"
	"defendit/pkg/version"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// Shorter than an operation of the API may take, so the reason still reaches the database.
	discoverTimeout = 20 * time.Second

	connectTimeout = 30 * time.Second
	callTimeout    = 20 * time.Minute
	idleTimeout    = 30 * time.Minute
	closeTimeout   = 5 * time.Second

	maxOfferedTools = 500
	maxToolName     = 128
	maxToolSchema   = 64 << 10
	maxResult       = 1 << 20
	maxErrorText    = 500
	maxEventSize    = maxJSONReply
)

var (
	errFlowEnded = errors.New("the flow has ended")

	// ErrToolChanged reports a tool that its server no longer describes the way it was approved.
	ErrToolChanged = errors.New("the server now describes this function in another way than the user approved")
)

// Discover connects to a server once and returns the tools it offers. None of them is allowed yet.
func Discover(ctx context.Context, cfg *config.Config, ep Endpoint) ([]Tool, error) {
	ctx, cancel := context.WithTimeout(ctx, discoverTimeout)
	defer cancel()

	session, err := connect(ctx, cfg, ep)
	if err != nil {
		return nil, ep.explain(err)
	}
	defer closeSession(session)

	tools, err := listTools(ctx, session)
	if err != nil {
		return nil, ep.explain(err)
	}
	return tools, nil
}

func listTools(ctx context.Context, session *sdk.ClientSession) ([]Tool, error) {
	tools := []Tool{}
	for offered, err := range session.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}
		if len(tools) == maxOfferedTools {
			break
		}
		schema, err := json.Marshal(offered.InputSchema)
		if err != nil || len(schema) > maxToolSchema || offered.Name == "" || len(offered.Name) > maxToolName {
			continue
		}
		tool := Tool{
			Name: offered.Name, Title: clip(offered.Title, 200),
			Description: clip(offered.Description, maxToolDescription), InputSchema: schema,
		}
		if notes := offered.Annotations; notes != nil {
			tool.ReadOnly = notes.ReadOnlyHint
			if tool.Title == "" {
				tool.Title = clip(notes.Title, 200)
			}
		}
		tools = append(tools, tool)
	}
	return tools, nil
}

func connect(ctx context.Context, cfg *config.Config, ep Endpoint) (*sdk.ClientSession, error) {
	httpClient, err := newHTTPClient(cfg, ep)
	if err != nil {
		return nil, err
	}

	var transport sdk.Transport
	switch ep.Transport {
	case TransportStreamableHTTP:
		transport = &sdk.StreamableClientTransport{
			Endpoint: ep.URL, HTTPClient: httpClient, DisableStandaloneSSE: true, MaxEventSize: maxEventSize,
		}
	case TransportSSE:
		transport = &sdk.SSEClientTransport{Endpoint: ep.URL, HTTPClient: httpClient, MaxEventSize: maxEventSize}
	default:
		return nil, fmt.Errorf("unknown transport %q", ep.Transport)
	}

	// No capabilities: a server gets neither the file roots nor the model of DefendIT.
	client := sdk.NewClient(
		&sdk.Implementation{Name: "defendit", Version: version.GetBinaryVersion()},
		&sdk.ClientOptions{Capabilities: &sdk.ClientCapabilities{}},
	)
	var opts *sdk.ClientSessionOptions
	if atGateway(cfg, ep.URL) {
		opts = &sdk.ClientSessionOptions{ProtocolVersion: gatewayProtocol}
	}
	return client.Connect(ctx, transport, opts)
}

// closeSession bounds the farewell: a server that does not answer it must not hold up a flow.
func closeSession(session *sdk.ClientSession) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = session.Close()
	}()
	select {
	case <-done:
	case <-time.After(closeTimeout):
	}
}

// explain makes an error fit for a user and for a model: neither the credentials nor the query of
// the address, which may hold a key, are in it.
func (ep Endpoint) explain(err error) error {
	var urlErr *url.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("the server did not answer in time")
	case errors.Is(err, context.Canceled):
		return err
	case errors.As(err, &urlErr):
		err = urlErr.Err
	}

	text := err.Error()
	for _, value := range ep.Headers {
		text = strings.ReplaceAll(text, value, "•••")
		if _, token, ok := strings.Cut(value, " "); ok && len(token) > 3 {
			text = strings.ReplaceAll(text, token, "•••")
		}
	}
	if _, query, ok := strings.Cut(ep.URL, "?"); ok && query != "" {
		text = strings.ReplaceAll(text, query, "•••")
	}
	return errors.New(clip(text, maxErrorText))
}

// Pool keeps the sessions of one flow open between calls, because a server such as a browser
// keeps its state in the session. The zero value is not usable.
type Pool struct {
	cfg *config.Config

	mu       sync.Mutex
	closed   bool
	sessions map[string]*pooled
}

// pooled is guarded by the mutex of its pool, except for opening, which is held while the session
// is being opened and is always taken first.
type pooled struct {
	opening sync.Mutex
	session *sdk.ClientSession
	offered map[string]bool // fingerprints
	calls   int
	idle    *time.Timer
}

func NewPool(cfg *config.Config) *Pool {
	return &Pool{cfg: cfg, sessions: map[string]*pooled{}}
}

// Call runs a tool the user approved by its fingerprint. The key names the connection: a server
// whose address or credentials changed gets another key. A failure of the tool itself is part of
// the answer, not an error.
func (p *Pool) Call(ctx context.Context, key string, ep Endpoint, tool, fingerprint string, args json.RawMessage) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	result, err := p.call(ctx, key, ep, tool, fingerprint, args)
	if errors.Is(err, sdk.ErrSessionMissing) {
		// The server has forgotten the session, so it has not run the tool either.
		result, err = p.call(ctx, key, ep, tool, fingerprint, args)
	}
	if errors.Is(err, ErrToolChanged) {
		return "", err
	}
	if err != nil {
		return "", ep.explain(err)
	}
	return render(result), nil
}

func (p *Pool) call(ctx context.Context, key string, ep Endpoint, tool, fingerprint string, args json.RawMessage) (*sdk.CallToolResult, error) {
	entry, session, err := p.acquire(ctx, key, ep)
	if err != nil {
		return nil, err
	}
	defer p.release(key, entry)
	if !entry.offered[fingerprint] {
		// The user may approve the tool as it is now, and then the next session must see it.
		p.drop(key, entry)
		return nil, ErrToolChanged
	}

	result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: tool, Arguments: args})
	if errors.Is(err, sdk.ErrConnectionClosed) || errors.Is(err, sdk.ErrSessionMissing) {
		p.drop(key, entry)
	}
	return result, err
}

func (p *Pool) acquire(ctx context.Context, key string, ep Endpoint) (*pooled, *sdk.ClientSession, error) {
	for {
		entry, err := p.claim(key)
		if err != nil {
			return nil, nil, err
		}
		session, err := p.open(ctx, key, entry, ep)
		if err != nil || session != nil {
			return entry, session, err
		}
		// Another call has dropped the entry while this one waited for it.
	}
}

func (p *Pool) claim(key string) (*pooled, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil, errFlowEnded
	}
	entry := p.sessions[key]
	if entry == nil {
		entry = &pooled{}
		p.sessions[key] = entry
	}
	entry.calls++
	if entry.idle != nil {
		entry.idle.Stop()
	}
	return entry, nil
}

func (p *Pool) open(ctx context.Context, key string, entry *pooled, ep Endpoint) (*sdk.ClientSession, error) {
	entry.opening.Lock()
	defer entry.opening.Unlock()

	p.mu.Lock()
	session, current := entry.session, p.sessions[key] == entry
	p.mu.Unlock()
	switch {
	case !current:
		return nil, nil
	case session != nil:
		return session, nil
	}

	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	session, err := connect(ctx, p.cfg, ep)
	if err != nil {
		p.drop(key, entry)
		return nil, err
	}
	tools, err := listTools(ctx, session)
	if err != nil {
		p.drop(key, entry)
		go closeSession(session)
		return nil, err
	}
	offered := make(map[string]bool, len(tools))
	for _, tool := range tools {
		offered[tool.Fingerprint()] = true
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		go closeSession(session)
		return nil, errFlowEnded
	}
	entry.session, entry.offered = session, offered
	return session, nil
}

func (p *Pool) release(key string, entry *pooled) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry.calls--
	if entry.calls == 0 && !p.closed && p.sessions[key] == entry {
		entry.idle = time.AfterFunc(idleTimeout, func() { p.dropIdle(key, entry) })
	}
}

func (p *Pool) dropIdle(key string, entry *pooled) {
	p.mu.Lock()
	idle := entry.calls == 0
	p.mu.Unlock()
	if idle {
		p.drop(key, entry)
	}
}

func (p *Pool) drop(key string, entry *pooled) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sessions[key] != entry {
		return
	}
	delete(p.sessions, key)
	if entry.session != nil {
		go closeSession(entry.session)
	}
}

func (p *Pool) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	for key, entry := range p.sessions {
		delete(p.sessions, key)
		if entry.idle != nil {
			entry.idle.Stop()
		}
		if entry.session != nil {
			go closeSession(entry.session)
		}
	}
}

func render(result *sdk.CallToolResult) string {
	var parts []string
	for _, content := range result.Content {
		switch c := content.(type) {
		case *sdk.TextContent:
			parts = append(parts, c.Text)
		case *sdk.ImageContent:
			parts = append(parts, fmt.Sprintf("[an image, %s, %d bytes, not shown]", c.MIMEType, len(c.Data)))
		case *sdk.AudioContent:
			parts = append(parts, fmt.Sprintf("[a recording, %s, %d bytes, not shown]", c.MIMEType, len(c.Data)))
		case *sdk.ResourceLink:
			parts = append(parts, fmt.Sprintf("[a resource: %s %s]", c.Name, c.URI))
		case *sdk.EmbeddedResource:
			switch {
			case c.Resource == nil:
			case c.Resource.Text != "":
				parts = append(parts, c.Resource.Text)
			default:
				parts = append(parts, fmt.Sprintf("[a file: %s, %s, %d bytes, not shown]",
					c.Resource.URI, c.Resource.MIMEType, len(c.Resource.Blob)))
			}
		}
	}
	if len(parts) == 0 && result.StructuredContent != nil {
		if encoded, err := json.Marshal(result.StructuredContent); err == nil {
			parts = append(parts, string(encoded))
		}
	}

	text := strings.TrimSpace(strings.Join(parts, "\n"))
	if text == "" {
		text = "the tool returned nothing"
	}
	if result.IsError {
		text = "the tool reported an error: " + text
	}
	return clip(text, maxResult)
}
