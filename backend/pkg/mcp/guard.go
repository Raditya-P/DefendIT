package mcp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"defendit/pkg/config"
	"defendit/pkg/system"
)

const (
	dialTimeout     = 15 * time.Second
	idleConnTimeout = 90 * time.Second
	maxJSONReply    = 10 << 20
)

var (
	errPlainHTTP  = errors.New("a server on a public address must use https://")
	errOtherHost  = errors.New("the server sent the connection to another address")
	errReplyLimit = fmt.Errorf("the answer of the server is larger than %d MiB", maxJSONReply>>20)
)

// Ranges that are neither private nor public by the rules of net/netip, yet lead to a machine
// that is not on the internet, or embed such an address.
var specialNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("2001::/32"),
}

func isPublic(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return false
	}
	for _, network := range specialNetworks {
		if network.Contains(addr) {
			return false
		}
	}
	return true
}

func privateAddressError(addr netip.Addr) error {
	return fmt.Errorf("the server is on the private address %s; an administrator can allow it with MCP_ALLOWED_PRIVATE_NETWORKS", addr)
}

// transport carries the credentials of one server and lets them go nowhere else.
type transport struct {
	origin  *url.URL
	headers map[string]string
	base    http.RoundTripper
	allowed config.Networks
	gateway bool
	proxied bool
}

func newHTTPClient(cfg *config.Config, ep Endpoint) (*http.Client, error) {
	origin, err := url.Parse(ep.URL)
	if err != nil {
		return nil, errors.New("the address of the server is not a URL")
	}
	shared, err := system.GetHTTPClient(cfg)
	if err != nil {
		return nil, err
	}
	base, ok := shared.Transport.(*http.Transport)
	if !ok {
		return nil, fmt.Errorf("unexpected HTTP transport %T", shared.Transport)
	}

	base.IdleConnTimeout = idleConnTimeout
	base.ForceAttemptHTTP2 = true

	t := &transport{origin: origin, headers: ep.Headers, base: base, allowed: cfg.MCPAllowedPrivateNetworks, gateway: atGateway(cfg, ep.URL)}
	if !t.gateway && origin.Scheme == "https" && cfg.ProxyURL != "" {
		t.proxied = true
	} else {
		base.Proxy = nil
		base.DialContext = (&net.Dialer{Timeout: dialTimeout, Control: t.checkDial}).DialContext
	}

	// A redirect would carry the call, and with it the arguments, to an address nobody registered.
	return &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}, nil
}

// checkDial sees the address a name was resolved to, so a name that changes its address between
// a check and the connection gains nothing.
func (t *transport) checkDial(_, address string, _ syscall.RawConn) error {
	target, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	return t.check(target.Addr())
}

func (t *transport) check(addr netip.Addr) error {
	addr = addr.Unmap().WithZone("")
	switch {
	case t.gateway, t.allowed.Contains(addr):
		return nil
	case !isPublic(addr):
		return privateAddressError(addr)
	case t.origin.Scheme == "http":
		return errPlainHTTP
	}
	return nil
}

// checkProxied stands in for checkDial behind a proxy, which resolves the name itself. A name
// that only the proxy can resolve passes.
func (t *transport) checkProxied(ctx context.Context) error {
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", t.origin.Hostname())
	if err != nil {
		return nil
	}
	for _, addr := range addrs {
		if err := t.check(addr); err != nil {
			return err
		}
	}
	return nil
}

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != t.origin.Scheme || !strings.EqualFold(req.URL.Host, t.origin.Host) {
		return nil, errOtherHost
	}
	if t.proxied {
		if err := t.checkProxied(req.Context()); err != nil {
			return nil, err
		}
	}

	req = req.Clone(req.Context())
	for name, value := range t.headers {
		req.Header.Set(name, value)
	}
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		resp.Body = &limitedBody{ReadCloser: resp.Body, left: maxJSONReply}
	}
	return resp, nil
}

type limitedBody struct {
	io.ReadCloser
	left int64
}

func (b *limitedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if b.left -= int64(n); b.left < 0 {
		return 0, errReplyLimit
	}
	return n, err
}
