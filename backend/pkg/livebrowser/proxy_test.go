package livebrowser

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"defendit/pkg/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testProxy serves a proxy that takes the name "target.test" to the given server. The server
// listens on loopback, so that one name is let through past the judgement of the address.
func testProxy(t *testing.T, admit bool) (*proxy, *url.URL) {
	t.Helper()
	g := testGuard(t, &config.Config{}, map[string][]string{"rebound.test": {"127.0.0.1"}})
	p, err := startProxy(g, netip.MustParseAddr("127.0.0.1"), func(netip.Addr) bool { return admit })
	require.NoError(t, err)
	t.Cleanup(p.close)
	address, err := url.Parse("http://" + p.address())
	require.NoError(t, err)
	return p, address
}

func TestProxy_ServeHTTP_RefusesAForbiddenAddressAndAStranger(t *testing.T) {
	t.Parallel()

	reached := false
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	t.Cleanup(server.Close)
	port := server.URL[strings.LastIndex(server.URL, ":"):]

	for name, tc := range map[string]struct {
		admit  bool
		target string
		status int
	}{
		"a loopback address":       {admit: true, target: server.URL, status: http.StatusForbidden},
		"a name of one":            {admit: true, target: "http://rebound.test" + port, status: http.StatusForbidden},
		"an unknown name":          {admit: true, target: "http://nowhere.test/", status: http.StatusBadGateway},
		"a client but the browser": {admit: false, target: "http://example.test/", status: http.StatusForbidden},
	} {
		t.Run(name, func(t *testing.T) {
			_, address := testProxy(t, tc.admit)
			client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(address)}, Timeout: 10 * time.Second}

			response, err := client.Get(tc.target)

			require.NoError(t, err)
			defer response.Body.Close()
			assert.Equal(t, tc.status, response.StatusCode)
		})
	}
	assert.False(t, reached)
}

func TestProxy_Tunnel_RefusesAForbiddenAddress(t *testing.T) {
	t.Parallel()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	p, _ := testProxy(t, true)
	conn, err := net.DialTimeout("tcp", p.address(), 5*time.Second)
	require.NoError(t, err)
	defer conn.Close()
	require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))

	fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", listener.Addr(), listener.Addr())
	response, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodConnect})

	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, response.StatusCode)
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	assert.Contains(t, string(body), "loopback")
}
