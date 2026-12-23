package livebrowser

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	proxyDialTimeout   = 15 * time.Second
	proxyHeaderTimeout = 30 * time.Second
	proxyIdleTimeout   = 90 * time.Second
)

// proxy is the only way out of the browser. It dials the address it has just checked, so a name
// that changes its address between the check and the connection gains nothing.
type proxy struct {
	guard *guard
	// admits reports whether a client is the browser service.
	admits func(client netip.Addr) bool

	server    *http.Server
	listener  net.Listener
	forward   *httputil.ReverseProxy
	transport *http.Transport

	mx      sync.Mutex
	tunnels map[net.Conn]struct{}
	closed  bool
}

func startProxy(g *guard, bind netip.Addr, admits func(netip.Addr) bool) (*proxy, error) {
	listener, err := net.Listen("tcp", netip.AddrPortFrom(bind, 0).String())
	if err != nil {
		return nil, fmt.Errorf("failed to listen for the browser: %w", err)
	}

	p := &proxy{guard: g, admits: admits, listener: listener, tunnels: map[net.Conn]struct{}{}}
	p.transport = &http.Transport{
		DialContext:        p.dial,
		DisableCompression: true,
		IdleConnTimeout:    proxyIdleTimeout,
		MaxIdleConns:       64,
	}
	p.forward = &httputil.ReverseProxy{
		Rewrite:       func(*httputil.ProxyRequest) {},
		Transport:     p.transport,
		FlushInterval: -1,
		ErrorLog:      log.New(io.Discard, "", 0),
		ErrorHandler:  func(w http.ResponseWriter, _ *http.Request, err error) { refuse(w, err) },
	}
	p.server = &http.Server{Handler: p, ReadHeaderTimeout: proxyHeaderTimeout, IdleTimeout: proxyIdleTimeout}
	go func() { _ = p.server.Serve(listener) }()

	return p, nil
}

func (p *proxy) address() string { return p.listener.Addr().String() }

func (p *proxy) close() {
	_ = p.server.Close()
	p.transport.CloseIdleConnections()

	p.mx.Lock()
	defer p.mx.Unlock()
	p.closed = true
	for conn := range p.tunnels {
		_ = conn.Close()
	}
}

func (p *proxy) dial(ctx context.Context, network, address string) (net.Conn, error) {
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return nil, fmt.Errorf("bad port %q: %w", portText, err)
	}

	ctx, cancel := context.WithTimeout(ctx, proxyDialTimeout)
	defer cancel()

	addrs, err := p.guard.resolve(ctx, host, uint16(port))
	if err != nil {
		return nil, err
	}
	var dialer net.Dialer
	for _, addr := range addrs {
		var conn net.Conn
		conn, err = dialer.DialContext(ctx, network, netip.AddrPortFrom(addr, uint16(port)).String())
		if err == nil {
			return conn, nil
		}
	}
	return nil, err
}

func (p *proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	client, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !p.admits(client.Addr().Unmap()) {
		http.Error(w, "this proxy serves the browser of DefendIT only", http.StatusForbidden)
		return
	}

	switch {
	case r.Method == http.MethodConnect:
		p.tunnel(w, r)
	case r.URL.IsAbs() && strings.EqualFold(r.URL.Scheme, "http"):
		p.forward.ServeHTTP(w, r)
	default:
		http.Error(w, "not a request to a proxy", http.StatusBadRequest)
	}
}

func refuse(w http.ResponseWriter, err error) {
	status := http.StatusBadGateway
	if errors.Is(err, ErrRefused) {
		status = http.StatusForbidden
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprintf(w, "DefendIT: %v\n", err)
}

// tunnel serves HTTPS and WebSockets, whose bytes pass through unread.
func (p *proxy) tunnel(w http.ResponseWriter, r *http.Request) {
	upstream, err := p.dial(r.Context(), "tcp", r.Host)
	if err != nil {
		refuse(w, err)
		return
	}
	defer upstream.Close()

	client, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		http.Error(w, "the connection cannot be tunneled", http.StatusInternalServerError)
		return
	}
	defer client.Close()

	if !p.track(client, upstream) {
		return
	}
	defer p.untrack(client, upstream)

	_ = client.SetDeadline(time.Time{})
	if _, err := io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.Copy(upstream, buffered)
		_ = upstream.Close()
	}()
	_, _ = io.Copy(client, upstream)
	_ = client.Close()
	<-done
}

func (p *proxy) track(conns ...net.Conn) bool {
	p.mx.Lock()
	defer p.mx.Unlock()
	if p.closed {
		return false
	}
	for _, conn := range conns {
		p.tunnels[conn] = struct{}{}
	}
	return true
}

func (p *proxy) untrack(conns ...net.Conn) {
	p.mx.Lock()
	defer p.mx.Unlock()
	for _, conn := range conns {
		delete(p.tunnels, conn)
	}
}
