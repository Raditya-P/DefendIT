// Package livebrowser drives the Chrome service that flows share: one browser context per flow,
// which the agents work in over many steps and the user watches and takes part in.
//
// Every request of a page leaves through a proxy of this process, so the addresses the browser
// may reach are decided here and not by the page.
package livebrowser

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"defendit/pkg/config"
)

// ErrRefused marks an address the browser is not allowed to reach.
var ErrRefused = errors.New("the browser does not open this address")

const serviceLookupTTL = 15 * time.Second

// The hostnames of the services of the compose files of DefendIT.
var serviceNames = []string{
	"browser", "cadvisor", "clickstore", "defendit", "grafana", "graphiti", "jaeger",
	"langfuse-clickhouse", "langfuse-minio", "langfuse-postgres", "langfuse-redis", "langfuse-web",
	"langfuse-worker", "loki", "neo4j", "node_exporter", "node-exporter", "otel", "otelcol",
	"pgexporter", "pgvector", "scraper", "victoriametrics",
}

// Cloud metadata services that are not already link-local.
var metadataAddresses = []netip.Addr{
	netip.MustParseAddr("100.100.100.200"),
	netip.MustParseAddr("168.63.129.16"),
	netip.MustParseAddr("192.0.0.192"),
	netip.MustParseAddr("fd00:ec2::254"),
	netip.MustParseAddr("fd20:ce::254"),
}

var metadataNames = []string{"metadata", "metadata.google.internal", "instance-data"}

var (
	nat64Prefix = netip.MustParsePrefix("64:ff9b::/96")
	sixToFour   = netip.MustParsePrefix("2002::/16")
)

type scopeRule struct {
	name    string
	network netip.Prefix
}

// guard decides which addresses the browser may reach. Private networks are allowed, because
// internal tests run there; DefendIT itself and the machine it runs on are not.
type guard struct {
	endpoints []endpoint
	scope     []scopeRule
	lookup    func(ctx context.Context, host string) ([]netip.Addr, error)
	local     func() (own, gateways []netip.Addr)

	mx       sync.Mutex
	services []netip.Addr
	ported   []netip.AddrPort
	resolved time.Time
}

// endpoint is one port of a host that DefendIT is configured to talk to.
type endpoint struct {
	host string
	port string
}

func newGuard(cfg *config.Config) (*guard, error) {
	scope, err := parseScope(cfg.LiveBrowserScope)
	if err != nil {
		return nil, err
	}
	g := &guard{
		endpoints: configuredEndpoints(cfg),
		scope:     scope,
		lookup: func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		},
		local: localAddresses,
	}
	return g, nil
}

func configuredEndpoints(cfg *config.Config) []endpoint {
	urls := []string{
		cfg.DatabaseURL, cfg.ScraperPrivateURL, cfg.ScraperPublicURL, cfg.GraphitiURL, cfg.TelemetryEndpoint,
		cfg.LangfuseBaseURL, cfg.SearxngURL, cfg.OllamaServerURL, cfg.LLMServerURL, cfg.EmbeddingURL,
		cfg.ProxyURL, cfg.LiveBrowserURL, cfg.PublicURL, cfg.DockerInsideHost, os.Getenv("DOCKER_HOST"),
	}
	defaults := map[string]string{"http": "80", "https": "443", "postgres": "5432", "postgresql": "5432"}

	var endpoints []endpoint
	for _, raw := range urls {
		if raw == "" {
			continue
		}
		if !strings.Contains(raw, "://") {
			raw = "tcp://" + raw
		}
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Hostname() == "" || parsed.Scheme == "unix" {
			continue
		}
		port := parsed.Port()
		if port == "" {
			port = defaults[parsed.Scheme]
		}
		if port != "" {
			endpoints = append(endpoints, endpoint{host: normalizeHost(parsed.Hostname()), port: port})
		}
	}
	return endpoints
}

// localAddresses returns the addresses of this process's interfaces and, inside a container,
// the gateways of its networks, which are the machine that runs DefendIT.
func localAddresses() (own, gateways []netip.Addr) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, nil
	}
	contained := inContainer()
	for _, addr := range addrs {
		network, ok := addr.(*net.IPNet)
		if !ok {
			continue
		}
		ip, ok := netip.AddrFromSlice(network.IP)
		if !ok {
			continue
		}
		ip = ip.Unmap()
		own = append(own, ip)

		ones, bits := network.Mask.Size()
		if contained && ip.Is4() && bits == 32 && ones < 31 && !ip.IsLoopback() {
			gateways = append(gateways, netip.PrefixFrom(ip, ones).Masked().Addr().Next())
		}
	}
	return own, gateways
}

func inContainer() bool {
	for _, marker := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(marker); err == nil {
			return true
		}
	}
	return false
}

// parseScope reads the comma-separated scope of LIVE_BROWSER_SCOPE: hostnames, "*.domain",
// addresses and networks.
func parseScope(raw string) ([]scopeRule, error) {
	var rules []scopeRule
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if network, err := netip.ParsePrefix(entry); err == nil {
			rules = append(rules, scopeRule{network: network.Masked()})
			continue
		}
		if addr, err := netip.ParseAddr(strings.Trim(entry, "[]")); err == nil {
			rules = append(rules, scopeRule{network: netip.PrefixFrom(addr, addr.BitLen())})
			continue
		}
		name := normalizeHost(entry)
		if strings.ContainsAny(strings.TrimPrefix(name, "*."), "*/: ") {
			return nil, fmt.Errorf("LIVE_BROWSER_SCOPE: %q is not a hostname, *.domain, address or network", entry)
		}
		rules = append(rules, scopeRule{name: name})
	}
	return rules, nil
}

func normalizeHost(host string) string {
	return strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
}

// checkURL judges an address by its spelling alone; the proxy judges what its name resolves to.
func (g *guard) checkURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%w: it is not a URL", ErrRefused)
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https", "ws", "wss":
	case "data", "blob":
		return nil
	case "about":
		if parsed.Opaque == "blank" || parsed.Opaque == "srcdoc" {
			return nil
		}
		return fmt.Errorf("%w: only about:blank of the about: pages", ErrRefused)
	default:
		return fmt.Errorf("%w: only http and https addresses are opened, not %s: ones", ErrRefused, parsed.Scheme)
	}

	host := normalizeHost(parsed.Hostname())
	if host == "" {
		return fmt.Errorf("%w: it names no host", ErrRefused)
	}
	port := parsed.Port()
	if port == "" {
		port = "80"
		if parsed.Scheme == "https" || parsed.Scheme == "wss" {
			port = "443"
		}
	}
	return g.checkName(host, port)
}

func (g *guard) checkName(host, port string) error {
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return fmt.Errorf("%w: %s is the browser's own machine", ErrRefused, host)
	}
	if slices.Contains(metadataNames, host) {
		return fmt.Errorf("%w: %s is a cloud metadata service", ErrRefused, host)
	}
	if slices.Contains(serviceNames, host) || slices.Contains(g.endpoints, endpoint{host: host, port: port}) {
		return fmt.Errorf("%w: %s belongs to DefendIT itself", ErrRefused, host)
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		if reason := forbiddenRange(addr); reason != "" {
			return fmt.Errorf("%w: %s is %s", ErrRefused, host, reason)
		}
	}
	return nil
}

func forbiddenRange(addr netip.Addr) string {
	addr = addr.Unmap().WithZone("")
	if addr.Is6() {
		raw := addr.As16()
		switch {
		case nat64Prefix.Contains(addr):
			addr = netip.AddrFrom4([4]byte(raw[12:16]))
		case sixToFour.Contains(addr):
			addr = netip.AddrFrom4([4]byte(raw[2:6]))
		}
	}
	switch {
	case addr.IsLoopback():
		return "a loopback address"
	case addr.IsUnspecified() || addr.Is4() && addr.As4()[0] == 0:
		return "an address of the machine itself"
	case addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast():
		return "a link-local address"
	case addr.IsMulticast() || addr == netip.AddrFrom4([4]byte{255, 255, 255, 255}):
		return "not the address of one host"
	case slices.Contains(metadataAddresses, addr):
		return "a cloud metadata service"
	}
	return ""
}

// serviceAddresses resolves the services of DefendIT, which may move when a container restarts.
func (g *guard) serviceAddresses(ctx context.Context) ([]netip.Addr, []netip.AddrPort) {
	g.mx.Lock()
	defer g.mx.Unlock()

	if !g.resolved.IsZero() && time.Since(g.resolved) < serviceLookupTTL {
		return g.services, g.ported
	}

	var (
		wg       sync.WaitGroup
		mx       sync.Mutex
		services []netip.Addr
		ported   []netip.AddrPort
	)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()

	for _, name := range serviceNames {
		wg.Go(func() {
			addrs, err := g.lookup(ctx, name)
			if err != nil {
				return
			}
			mx.Lock()
			defer mx.Unlock()
			for _, addr := range addrs {
				services = append(services, addr.Unmap())
			}
		})
	}
	for _, ep := range g.endpoints {
		wg.Go(func() {
			addrs, err := g.addressesOf(ctx, ep.host)
			port, portErr := net.LookupPort("tcp", ep.port)
			if err != nil || portErr != nil {
				return
			}
			mx.Lock()
			defer mx.Unlock()
			for _, addr := range addrs {
				ported = append(ported, netip.AddrPortFrom(addr.Unmap(), uint16(port)))
			}
		})
	}
	wg.Wait()

	g.services, g.ported, g.resolved = services, ported, time.Now()
	return services, ported
}

func (g *guard) addressesOf(ctx context.Context, host string) ([]netip.Addr, error) {
	if addr, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{addr}, nil
	}
	return g.lookup(ctx, host)
}

// resolve returns the addresses of host that may be dialed. A name that also resolves to a
// forbidden address is refused whole, so that no retry or second record can reach it.
func (g *guard) resolve(ctx context.Context, host string, port uint16) ([]netip.Addr, error) {
	host = normalizeHost(host)
	if err := g.checkName(host, fmt.Sprint(port)); err != nil {
		return nil, err
	}

	addrs, err := g.addressesOf(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("the name %s cannot be resolved: %w", host, err)
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("the name %s has no address", host)
	}

	own, gateways := g.local()
	services, ported := g.serviceAddresses(ctx)
	for i, addr := range addrs {
		addr = addr.Unmap().WithZone("")
		addrs[i] = addr
		if reason := forbiddenRange(addr); reason != "" {
			return nil, fmt.Errorf("%w: %s is %s", ErrRefused, host, reason)
		}
		if slices.Contains(own, addr) || slices.Contains(services, addr) ||
			slices.Contains(ported, netip.AddrPortFrom(addr, port)) {
			return nil, fmt.Errorf("%w: %s belongs to DefendIT itself", ErrRefused, host)
		}
		if slices.Contains(gateways, addr) {
			return nil, fmt.Errorf("%w: %s is the machine that runs DefendIT", ErrRefused, host)
		}
	}
	if !g.inScope(host, addrs) {
		return nil, fmt.Errorf("%w: %s is outside LIVE_BROWSER_SCOPE", ErrRefused, host)
	}
	return addrs, nil
}

func (g *guard) inScope(host string, addrs []netip.Addr) bool {
	if len(g.scope) == 0 {
		return true
	}
	for _, rule := range g.scope {
		suffix, wildcard := strings.CutPrefix(rule.name, "*")
		if rule.name != "" && (rule.name == host || wildcard && strings.HasSuffix(host, suffix)) {
			return true
		}
	}
	return !slices.ContainsFunc(addrs, func(addr netip.Addr) bool {
		return !slices.ContainsFunc(g.scope, func(rule scopeRule) bool {
			return rule.name == "" && rule.network.Contains(addr)
		})
	})
}

// checkResolved reports a refusal of an address before it is opened, so that the reason reaches
// whoever asked instead of the error page of the browser.
func (g *guard) checkResolved(ctx context.Context, address string) error {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil
	}
	port := parsed.Port()
	if port == "" {
		port = "80"
		if parsed.Scheme == "https" {
			port = "443"
		}
	}
	number, err := net.LookupPort("tcp", port)
	if err != nil {
		return nil
	}
	if _, err := g.resolve(ctx, parsed.Hostname(), uint16(number)); errors.Is(err, ErrRefused) {
		return err
	}
	return nil
}
