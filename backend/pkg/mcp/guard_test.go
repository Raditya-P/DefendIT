package mcp

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"defendit/pkg/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGuard_IsPublic_KnowsTheAddressesThatLeadInside(t *testing.T) {
	for address, want := range map[string]bool{
		"93.184.216.34": true, "2606:2800:220:1::1": true,
		"127.0.0.1": false, "10.1.2.3": false, "192.168.0.1": false, "169.254.169.254": false,
		"100.64.0.1": false, "0.0.0.0": false, "255.255.255.255": false, "224.0.0.1": false,
		"::1": false, "fe80::1": false, "fd00::1": false,
		"::ffff:10.0.0.1": false, "64:ff9b::a00:1": false, "2002:a00:1::": false,
	} {
		assert.Equal(t, want, isPublic(netip.MustParseAddr(address)), address)
	}
}

func TestGuard_Discover_RefusesAPrivateAddressNobodyAllowed(t *testing.T) {
	reached := false
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer server.Close()

	_, err := Discover(t.Context(), &config.Config{}, Endpoint{Transport: "streamable_http", URL: server.URL})

	assert.ErrorContains(t, err, "private address 127.0.0.1")
	assert.ErrorContains(t, err, "MCP_ALLOWED_PRIVATE_NETWORKS")
	assert.False(t, reached)
}

func TestGuard_Check_AllowsPlainHTTPOnlyInsideAllowedNetworks(t *testing.T) {
	allowed := config.Networks{netip.MustParsePrefix("10.8.0.0/24")}
	for _, tt := range []struct {
		scheme, address, want string
	}{
		{"https", "93.184.216.34", ""},
		{"https", "10.8.0.4", ""},
		{"https", "10.9.0.4", "private address 10.9.0.4"},
		{"http", "10.8.0.4", ""},
		{"http", "::ffff:10.8.0.4", ""},
		{"http", "93.184.216.34", "must use https"},
	} {
		client, err := newHTTPClient(&config.Config{MCPAllowedPrivateNetworks: allowed}, Endpoint{URL: tt.scheme + "://server.test/mcp"})
		require.NoError(t, err)

		err = client.Transport.(*transport).check(netip.MustParseAddr(tt.address))
		if tt.want == "" {
			assert.NoError(t, err, tt)
		} else {
			assert.ErrorContains(t, err, tt.want, tt)
		}
	}
}

func TestGuard_RoundTrip_SendsCredentialsToTheRegisteredServerOnly(t *testing.T) {
	stranger := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the request reached a server nobody registered")
	}))
	defer stranger.Close()
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("X-Api-Key")
		http.Redirect(w, r, stranger.URL, http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	client, err := newHTTPClient(loopbackConfig(), Endpoint{URL: server.URL, Headers: map[string]string{"X-Api-Key": "k-1"}})
	require.NoError(t, err)

	resp, err := client.Get(server.URL)
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusTemporaryRedirect, resp.StatusCode)
	assert.Equal(t, "k-1", got)

	_, err = client.Get(stranger.URL)
	assert.ErrorIs(t, err, errOtherHost)
}

func TestGuard_RoundTrip_ChecksTheTargetBehindAProxy(t *testing.T) {
	proxied := false
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		proxied = true
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer proxy.Close()

	client, err := newHTTPClient(&config.Config{ProxyURL: proxy.URL}, Endpoint{URL: "https://127.0.0.1:9/mcp"})
	require.NoError(t, err)
	_, err = client.Get("https://127.0.0.1:9/mcp")
	assert.ErrorContains(t, err, "private address 127.0.0.1")
	assert.False(t, proxied)

	client, err = newHTTPClient(&config.Config{ProxyURL: proxy.URL}, Endpoint{URL: "https://93.184.216.34/mcp"})
	require.NoError(t, err)
	_, err = client.Get("https://93.184.216.34/mcp")
	assert.ErrorContains(t, err, "Bad Gateway")
	assert.True(t, proxied)
}
