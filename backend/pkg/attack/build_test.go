package attack

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuild_Build_AddsWhatFollowsFromAnEntity(t *testing.T) {
	for name, tc := range map[string]struct {
		entity Entity
		nodes  []string
		edges  []string
	}{
		"a service brings its port and host": {
			entity: Entity{Kind: "service", Host: "10.0.0.5", Port: 22, Name: "ssh"},
			nodes:  []string{"host:10.0.0.5", "port:10.0.0.5:22/tcp", "service:10.0.0.5:22/tcp"},
			edges: []string{
				"host:10.0.0.5 -has_port-> port:10.0.0.5:22/tcp",
				"port:10.0.0.5:22/tcp -runs_service-> service:10.0.0.5:22/tcp",
			},
		},
		"an endpoint loses query and user, and keeps a port that is not the default": {
			entity: Entity{Kind: "endpoint", URL: "HTTP://bob:pw@Example.COM:8080/admin/?token=abc#x"},
			nodes: []string{
				"endpoint:http://example.com:8080/admin", "host:example.com", "port:example.com:8080/tcp",
				"web_app:http://example.com:8080",
			},
			edges: []string{
				"host:example.com -has_port-> port:example.com:8080/tcp",
				"port:example.com:8080/tcp -hosts_app-> web_app:http://example.com:8080",
				"web_app:http://example.com:8080 -has_endpoint-> endpoint:http://example.com:8080/admin",
			},
		},
		"a vulnerability hangs on the port it names": {
			entity: Entity{Kind: "vulnerability", Name: "Weak Cipher", Host: "[2001:DB8::1]", Port: 443},
			nodes: []string{
				"host:2001:db8::1", "port:[2001:db8::1]:443/tcp",
				"vulnerability:weak cipher @ [2001:db8::1]:443/tcp",
			},
			edges: []string{
				"host:2001:db8::1 -has_port-> port:[2001:db8::1]:443/tcp",
				"port:[2001:db8::1]:443/tcp -has_vulnerability-> vulnerability:weak cipher @ [2001:db8::1]:443/tcp",
			},
		},
		"an access is on a host and as an account": {
			entity: Entity{Kind: "access", Host: "db01", Account: "Root", Level: "root"},
			nodes:  []string{"access:root@db01", "account:root@db01", "host:db01"},
			edges: []string{
				"access:root@db01 -as_account-> account:root@db01",
				"host:db01 -has_access-> access:root@db01",
				"host:db01 -has_account-> account:root@db01",
			},
		},
		"a privilege change leads from one access to another": {
			entity: Entity{Kind: "privilege_change", Host: "db01", Name: "sudo vim", FromAccount: "www", ToAccount: "root"},
			nodes: []string{
				"access:root@db01", "access:www@db01", "account:root@db01", "account:www@db01", "host:db01",
				"privilege_change:sudo vim @ db01",
			},
			edges: []string{
				"access:root@db01 -as_account-> account:root@db01",
				"access:www@db01 -as_account-> account:www@db01",
				"access:www@db01 -escalates_from-> privilege_change:sudo vim @ db01",
				"host:db01 -has_access-> access:root@db01",
				"host:db01 -has_access-> access:www@db01",
				"host:db01 -has_account-> account:root@db01",
				"host:db01 -has_account-> account:www@db01",
				"privilege_change:sudo vim @ db01 -escalates_to-> access:root@db01",
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			graph := Build(Facts{Entities: []Entity{tc.entity}})

			assert.Empty(t, graph.Rejected)
			assert.Equal(t, tc.nodes, keys(graph))
			assert.Equal(t, tc.edges, links(graph))
		})
	}
}

func TestBuild_Build_JoinsByRefAndStoredIdAndTurnsBackwardRelations(t *testing.T) {
	graph := Build(Facts{
		Entities: []Entity{
			{Ref: "v", Kind: "vulnerability", Name: "SQL injection", URL: "http://shop/search"},
			{Ref: "c", Kind: "credential", Account: "admin", Host: "shop", CredentialType: "hash"},
		},
		Links: []Link{
			{From: "c", Relation: "exposes", To: "v"},
			{From: "v", Relation: "yields_access", To: "access:admin@shop"},
			{From: "v", Relation: "has_port", To: "c"},
			{From: "nope", Relation: "exposes", To: "c"},
			{From: "v", Relation: "owns", To: "c"},
		},
	})

	assert.Contains(t, links(graph),
		"vulnerability:sql injection @ http://shop/search -exposes-> credential:hash:admin@shop")
	assert.Contains(t, links(graph),
		"vulnerability:sql injection @ http://shop/search -yields_access-> access:admin@shop")
	require.Len(t, graph.Rejected, 3)
	assert.Contains(t, graph.Rejected[0], "cannot join a vulnerability to a credential")
	assert.Contains(t, graph.Rejected[1], "neither a ref")
	assert.Contains(t, graph.Rejected[2], "unknown")
}

func TestBuild_Build_NeverKeepsASecret(t *testing.T) {
	var facts Facts
	require.NoError(t, json.Unmarshal([]byte(`{"entities": [
		{"kind": "credential", "account": "admin:Sup3rSecret!", "host": "10.0.0.5", "name": "Sup3rSecret!",
		 "credential_type": "password", "source": "password=Sup3rSecret! in /var/www/.env", "confirmed": "true",
		 "properties": {"password": "Sup3rSecret!", "ntlm_hash": "aad3b435b51404eeaad3b435b51404ee",
		 "note": "login is admin / Sup3rSecret!", "password_file": "/etc/shadow"}},
		{"kind": "vulnerability", "name": "Leaked key AKIAABCDEFGHIJKLMNOP", "url": "ftp-less",
		 "host": "10.0.0.5"},
		{"kind": "attempt", "name": "curl -H 'Authorization: Bearer abcdefgh12345678' and ssh://root:toor123@10.0.0.5",
		 "host": "10.0.0.5", "properties": [{"name": "output", "value": "$6$saltsalt$abcdefghijklmnop root"}]}
	]}`), &facts))

	graph := Build(facts)

	stored, err := json.Marshal(graph)
	require.NoError(t, err)
	for _, secret := range []string{
		"Sup3rSecret!", "aad3b435b51404eeaad3b435b51404ee", "abcdefgh12345678", "toor123", "$6$saltsalt",
	} {
		assert.NotContains(t, string(stored), secret)
	}
	credential := nodeByKey(graph, "credential:password:admin@10.0.0.5")
	assert.Equal(t, "password of admin", credential.Label)
	assert.Equal(t, "true", credential.Properties["confirmed"])
	assert.Equal(t, "/etc/shadow", credential.Properties["password_file"])
	assert.NotContains(t, credential.Properties, "password")
	assert.NotContains(t, credential.Properties, "ntlm_hash")
	assert.Positive(t, graph.Masked)
}

func TestBuild_Build_RejectsWhatCannotBePlaced(t *testing.T) {
	for name, tc := range map[string]struct {
		entity Entity
		reason string
	}{
		"an unknown kind":            {Entity{Kind: "router"}, "unknown kind"},
		"a port without its number":  {Entity{Kind: "port", Host: "a.b"}, "needs host and port"},
		"a host that is prose":       {Entity{Kind: "host", Host: "the login page"}, "neither an address"},
		"an address of another kind": {Entity{Kind: "web_app", URL: "ftp://a.b"}, "not an http"},
		"a port out of range":        {Entity{Kind: "port", Host: "a.b", Port: 70000}, "out of range"},
	} {
		t.Run(name, func(t *testing.T) {
			graph := Build(Facts{Entities: []Entity{tc.entity}})

			assert.Empty(t, graph.Nodes)
			require.Len(t, graph.Rejected, 1)
			assert.Contains(t, graph.Rejected[0], tc.reason)
		})
	}
}

func TestBuild_Build_BoundsTheBatchAndItsKeys(t *testing.T) {
	entities := make([]Entity, 201)
	for i := range entities {
		entities[i] = Entity{Kind: "attempt", Name: strings.Repeat("a", 600) + strings.Repeat("b", i)}
	}

	graph := Build(Facts{Entities: entities})

	assert.Len(t, graph.Nodes, 200)
	assert.Contains(t, graph.Rejected[0], "200 of 201")
	for _, node := range graph.Nodes {
		assert.LessOrEqual(t, len(node.Key), 500)
		assert.LessOrEqual(t, len([]rune(node.Label)), 200)
	}
}
