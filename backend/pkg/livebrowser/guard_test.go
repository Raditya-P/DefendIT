package livebrowser

import (
	"context"
	"errors"
	"net/netip"
	"testing"

	"defendit/pkg/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func addresses(raw ...string) []netip.Addr {
	out := make([]netip.Addr, len(raw))
	for i, r := range raw {
		out[i] = netip.MustParseAddr(r)
	}
	return out
}

// testGuard resolves names from a table, on a machine with one address and one gateway.
func testGuard(t *testing.T, cfg *config.Config, names map[string][]string) *guard {
	t.Helper()
	g, err := newGuard(cfg)
	require.NoError(t, err)
	g.lookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if found, ok := names[host]; ok {
			return addresses(found...), nil
		}
		return nil, errors.New("no such host")
	}
	g.local = func() ([]netip.Addr, []netip.Addr) { return addresses("172.20.0.5"), addresses("172.20.0.1") }
	return g
}

func TestGuard_CheckURL_RefusesByTheSpelling(t *testing.T) {
	t.Parallel()

	g := testGuard(t, &config.Config{
		ScraperPrivateURL: "https://someuser:somepass@crawler.internal/",
		LLMServerURL:      "http://10.9.0.4:8080/v1",
	}, nil)

	refused := []string{
		"file:///etc/passwd", "FILE:///etc/passwd", "chrome://version", "devtools://devtools/bundled/inspector.html",
		"view-source:http://10.0.0.1/", "about:config", "javascript:alert(1)", "http://",
		"http://localhost/", "http://api.localhost:9222/", "http://LOCALHOST./",
		"http://127.0.0.1:9223/json", "http://127.9.9.9/", "http://0.0.0.0/", "http://[::1]:9222/",
		"http://[::ffff:127.0.0.1]/", "http://[64:ff9b::7f00:1]/", "http://[2002:7f00:1::]/",
		"http://169.254.169.254/latest/meta-data/", "http://[fd00:ec2::254]/", "http://100.100.100.200/",
		"http://168.63.129.16/", "http://[fe80::1%25eth0]/", "http://224.0.0.1/", "http://255.255.255.255/",
		"http://metadata.google.internal/", "ws://pgvector:5432/", "http://scraper/", "https://browser:9222/",
		"https://crawler.internal/", "https://crawler.internal:443/x", "http://10.9.0.4:8080/v1",
	}
	for _, address := range refused {
		assert.ErrorIs(t, g.checkURL(address), ErrRefused, address)
	}

	allowed := []string{
		"http://10.0.0.1/", "https://192.168.1.1:8443/admin", "http://172.16.0.9/", "http://[fd12:3456::1]/",
		"https://example.com/", "http://intranet.corp/", "wss://10.0.0.2/socket", "http://10.9.0.4:9090/",
		"http://crawler.internal:8080/", "about:blank", "data:text/html,hi", "blob:https://example.com/x",
	}
	for _, address := range allowed {
		assert.NoError(t, g.checkURL(address), address)
	}
}

func TestGuard_Resolve_JudgesTheResolvedAddresses(t *testing.T) {
	t.Parallel()

	g := testGuard(t, &config.Config{DatabaseURL: "postgres://u:p@db.internal:5432/x"}, map[string][]string{
		"target.lan":      {"10.0.0.7"},
		"two.lan":         {"10.0.0.7", "10.0.0.8"},
		"rebound.example": {"10.0.0.7", "127.0.0.1"},
		"sneaky.example":  {"169.254.169.254"},
		"mapped.example":  {"::ffff:169.254.169.254"},
		"alias.example":   {"172.20.0.9"},
		"self.example":    {"172.20.0.5"},
		"host.example":    {"172.20.0.1"},
		"pgvector":        {"172.20.0.9"},
		"db.internal":     {"10.1.1.1"},
		"dbalias.example": {"10.1.1.1"},
		"empty.example":   {},
	})

	for _, host := range []string{
		"rebound.example", "sneaky.example", "mapped.example", "alias.example", "self.example", "host.example",
		"pgvector", "PgVector.",
	} {
		_, err := g.resolve(t.Context(), host, 80)
		assert.ErrorIs(t, err, ErrRefused, host)
	}

	got, err := g.resolve(t.Context(), "two.lan", 80)
	require.NoError(t, err)
	assert.Equal(t, addresses("10.0.0.7", "10.0.0.8"), got)

	// The database is refused on its port only, under whatever name it is asked for.
	_, err = g.resolve(t.Context(), "dbalias.example", 5432)
	assert.ErrorIs(t, err, ErrRefused)
	_, err = g.resolve(t.Context(), "dbalias.example", 80)
	assert.NoError(t, err)

	for _, host := range []string{"unknown.example", "empty.example"} {
		_, err := g.resolve(t.Context(), host, 80)
		require.Error(t, err, host)
		assert.NotErrorIs(t, err, ErrRefused, host)
	}
}

func TestGuard_Resolve_HoldsToTheScope(t *testing.T) {
	t.Parallel()

	g := testGuard(t, &config.Config{LiveBrowserScope: "10.0.0.0/24, *.lab.example, app.example,192.168.7.7"},
		map[string][]string{
			"x.lab.example":  {"203.0.113.1"},
			"app.example":    {"203.0.113.2"},
			"inside.example": {"10.0.0.3"},
			"half.example":   {"10.0.0.3", "203.0.113.3"},
			"lab.example":    {"203.0.113.4"},
			"notlab.example": {"203.0.113.5"},
		})

	for _, host := range []string{"x.lab.example", "app.example", "inside.example", "10.0.0.200", "192.168.7.7"} {
		_, err := g.resolve(t.Context(), host, 443)
		assert.NoError(t, err, host)
	}
	for _, host := range []string{"half.example", "lab.example", "notlab.example", "10.0.1.1", "192.168.7.8"} {
		_, err := g.resolve(t.Context(), host, 443)
		assert.ErrorIs(t, err, ErrRefused, host)
	}
}

func TestGuard_ParseScope_RejectsWhatItCannotMatch(t *testing.T) {
	t.Parallel()

	for _, scope := range []string{"http://example.com", "example.com:443", "a*.example.com", "10.0.0.0/99", "two words"} {
		_, err := newGuard(&config.Config{LiveBrowserScope: scope})
		assert.ErrorContains(t, err, "LIVE_BROWSER_SCOPE", scope)
	}
}
