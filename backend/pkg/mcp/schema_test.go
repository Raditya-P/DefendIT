package mcp

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSchema_SimplifySchema_KeepsWhatEveryProviderUnderstands(t *testing.T) {
	for name, tt := range map[string]struct{ in, want string }{
		"a plain property": {`{"type":"string","description":"a host"}`, `{"type":"string","description":"a host"}`},
		"an optional value": {
			`{"anyOf":[{"type":"integer"},{"type":"null"}],"default":null,"title":"V"}`,
			`{"type":"integer"}`,
		},
		"a list of types":        {`{"type":["null","number"]}`, `{"type":"number"}`},
		"several forms":          {`{"oneOf":[{"type":"string"},{"type":"integer"}]}`, `{"type":"string","description":"(other forms are accepted too)"}`},
		"an array without items": {`{"type":"array"}`, `{"type":"array","items":{"type":"string"}}`},
		"a list of words":        {`{"type":"string","enum":["a","b"]}`, `{"type":"string","enum":["a","b"]}`},
		"a list of numbers":      {`{"type":"integer","enum":[1,2]}`, `{"type":"integer","description":"(one of [1,2])"}`},
		"limits and defaults": {
			`{"type":"integer","description":"a port","default":443,"minimum":1}`,
			`{"type":"integer","description":"a port (default: 443; minimum: 1)"}`,
		},
		"an extra keyword": {`{"type":"object","additionalProperties":false}`, `{"type":"object","properties":{}}`},
		"no type":          {`{}`, `{"type":"string"}`},
		"not a schema":     {`true`, `{"type":"string"}`},
	} {
		t.Run(name, func(t *testing.T) {
			in := json.RawMessage(`{"type":"object","properties":{"v":` + tt.in + `}}`)
			got, err := json.Marshal(SimplifySchema(in))
			require.NoError(t, err)
			assert.JSONEq(t, `{"type":"object","properties":{"v":`+tt.want+`}}`, string(got))
		})
	}
}

func TestSchema_SimplifySchema_FollowsReferencesAndEndsAtALoop(t *testing.T) {
	got := SimplifySchema(json.RawMessage(`{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"type": "object",
		"required": ["target", "unknown", 3],
		"properties": {"target": {"$ref": "#/$defs/Target"}, "tree": {"$ref": "#/$defs/Node"}, "loop": {"$ref": "#/$defs/Loop"}},
		"$defs": {
			"Target": {"type": "object", "properties": {"host": {"type": "string"}}, "required": ["host"]},
			"Node": {"type": "object", "properties": {"child": {"$ref": "#/$defs/Node"}}},
			"Loop": {"$ref": "#/$defs/Loop"}
		}
	}`))

	properties := got["properties"].(map[string]any)
	assert.Equal(t, map[string]any{
		"type":       "object",
		"properties": map[string]any{"host": map[string]any{"type": "string"}},
		"required":   []string{"host"},
	}, properties["target"])
	assert.Equal(t, []string{"target"}, got["required"])
	assert.NotContains(t, got, "$defs")
	assert.NotContains(t, got, "$schema")
	assert.Equal(t, "object", properties["loop"].(map[string]any)["type"])

	encoded, err := json.Marshal(properties["tree"])
	require.NoError(t, err)
	assert.Less(t, len(encoded), 1000)
}

func TestSchema_SimplifySchema_AlwaysReturnsAnObject(t *testing.T) {
	for _, in := range []string{``, `null`, `[]`, `{"type":"string"}`, `{"properties":null}`} {
		got, err := json.Marshal(SimplifySchema(json.RawMessage(in)))
		require.NoError(t, err)
		assert.JSONEq(t, `{"type":"object","properties":{}}`, string(got), in)
	}
}
