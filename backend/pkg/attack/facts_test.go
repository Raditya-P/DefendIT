package attack

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFacts_ParseFacts_ReadsWhatModelsSend(t *testing.T) {
	facts, err := ParseFacts("Sure:\n```json\n" + `{"entities": [{"ref": "p", "kind": "port", "host": "a.b",
		"port": "8080/tcp", "confirmed": "false", "properties": [{"name": "os", "value": "linux"}]}],
		"relations": [{"from": "p", "relation": "targeted_by", "to": "x"}]}` + "\n```")

	require.NoError(t, err)
	require.Len(t, facts.Entities, 1)
	assert.Equal(t, 8080, facts.Entities[0].Port)
	require.NotNil(t, facts.Entities[0].Confirmed)
	assert.False(t, *facts.Entities[0].Confirmed)
	assert.Equal(t, []Property{{Name: "os", Value: "linux"}}, facts.Entities[0].Properties)
	assert.Equal(t, []Link{{From: "p", Relation: "targeted_by", To: "x"}}, facts.Links)

	_, err = ParseFacts("nothing here")
	assert.ErrorIs(t, err, errNoFacts)
	_, err = ParseFacts(`{"entities": [{"port": "http"}]}`)
	assert.ErrorContains(t, err, "not a number")
}
