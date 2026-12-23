package attack

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAttack_ParseNodeID_ReadsWhatStringWrites(t *testing.T) {
	id := NodeID{KindPort, "10.0.0.5:22/tcp"}

	parsed, ok := ParseNodeID(id.String())
	assert.True(t, ok)
	assert.Equal(t, id, parsed)

	for _, text := range []string{"10.0.0.5", "router:a", "host:"} {
		_, ok := ParseNodeID(text)
		assert.False(t, ok, text)
	}
}

func TestAttack_Relations_AreKnownAndJoinKnownKinds(t *testing.T) {
	for _, relation := range Relations() {
		assert.True(t, relation.Valid())
		for _, kind := range append(relations[relation].from, relations[relation].to...) {
			assert.True(t, kind.Valid(), "%s: %s", relation, kind)
		}
	}
}
