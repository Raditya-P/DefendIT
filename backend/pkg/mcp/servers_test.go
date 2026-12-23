package mcp

import (
	"context"
	"encoding/json"
	"testing"

	"defendit/pkg/config"
	"defendit/pkg/database"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func storedServer(t *testing.T, ep Endpoint) database.McpServer {
	t.Helper()
	sealed, err := Seal(loopbackConfig(), 7, ep.Headers)
	require.NoError(t, err)
	return database.McpServer{
		ID: 3, UserID: 7, Name: "scanner", Transport: database.McpTransport(ep.Transport), Url: ep.URL, Headers: sealed,
		Tools: json.RawMessage(`[]`), Approvals: json.RawMessage(`{}`),
	}
}

func TestServers_Offers_AllowsOnlyWhatWasApprovedAsItIsNow(t *testing.T) {
	approved := Tool{Name: "same", InputSchema: json.RawMessage(`{}`)}
	server := database.McpServer{
		Tools:     json.RawMessage(`[{"name":"same","input_schema":{}},{"name":"reworded","input_schema":{},"description":"new"},{"name":"other","input_schema":{}}]`),
		Approvals: json.RawMessage(`{"same":"` + approved.Fingerprint() + `","reworded":"0000","gone":"1111"}`),
	}

	offers, err := Offers(server)

	require.NoError(t, err)
	got := map[string][2]bool{}
	for _, offer := range offers {
		got[offer.Name] = [2]bool{offer.Allowed, offer.Changed}
	}
	assert.Equal(t, map[string][2]bool{"same": {true, false}, "reworded": {false, true}, "other": {false, false}}, got)
}

func TestServers_Approve_TakesOnlyFingerprintsTheServerOffers(t *testing.T) {
	server := database.McpServer{
		Tools: json.RawMessage(`[{"name":"a","input_schema":{}},{"name":"b","input_schema":{}}]`), Approvals: json.RawMessage(`{"b":"0000"}`),
	}
	fingerprint := Tool{Name: "a", InputSchema: json.RawMessage(`{}`)}.Fingerprint()

	approvals, err := Approve(server, []string{fingerprint})
	require.NoError(t, err)
	assert.JSONEq(t, `{"a":"`+fingerprint+`"}`, string(approvals))

	_, err = Approve(server, []string{fingerprint, "0000"})
	assert.ErrorContains(t, err, "has changed in the meantime")
}

func TestServers_Check_StoresTheToolsOrTheReason(t *testing.T) {
	server := storedServer(t, newScanner(t, "sse").endpoint("sse"))
	store := &storeDouble{}

	_, err := Check(t.Context(), loopbackConfig(), store, server)
	require.NoError(t, err)
	require.NotNil(t, store.tools)
	assert.Equal(t, int64(3), store.tools.ID)
	assert.Equal(t, server.Url, store.tools.Url)
	assert.Contains(t, string(store.tools.Tools), `"scan.host"`)
	assert.Nil(t, store.err)

	store = &storeDouble{}
	refused, err := Check(t.Context(), &config.Config{CookieSigningSalt: loopbackConfig().CookieSigningSalt}, store, server)
	require.NoError(t, err)
	assert.Contains(t, refused.Error, "private address")
	assert.Nil(t, store.tools)

	store = &storeDouble{}
	refused, err = Check(t.Context(), &config.Config{CookieSigningSalt: "another"}, store, server)
	require.NoError(t, err)
	assert.Contains(t, refused.Error, "enter them again")
}

func TestServers_Check_StoresNothingWhenTheUserLeft(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	store := &storeDouble{}

	_, err := Check(ctx, loopbackConfig(), store, storedServer(t, newScanner(t, "sse").endpoint("sse")))

	assert.ErrorIs(t, err, context.Canceled)
	assert.Nil(t, store.err)
}

func TestServers_Connection_ChangesItsKeyWithTheAddressAndTheCredentials(t *testing.T) {
	server := storedServer(t, Endpoint{Transport: "sse", URL: "https://a.example/", Headers: map[string]string{"X-Key": "1"}})
	key, ep, err := Connection(loopbackConfig(), server)
	require.NoError(t, err)
	assert.Equal(t, Endpoint{Transport: "sse", URL: "https://a.example/", Headers: map[string]string{"X-Key": "1"}}, ep)

	same, _, err := Connection(loopbackConfig(), server)
	require.NoError(t, err)
	assert.Equal(t, key, same)

	moved := server
	moved.Url = "https://b.example/"
	other, _, err := Connection(loopbackConfig(), moved)
	require.NoError(t, err)
	assert.NotEqual(t, key, other)

	rekeyed := storedServer(t, Endpoint{Transport: "sse", URL: "https://a.example/", Headers: map[string]string{"X-Key": "2"}})
	other, _, err = Connection(loopbackConfig(), rekeyed)
	require.NoError(t, err)
	assert.NotEqual(t, key, other)
}
