package attack

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRead_Chunks_PacksPiecesAndKeepsTheNewest(t *testing.T) {
	pieces := []string{"  ", "first"}
	for range 100 {
		pieces = append(pieces, "head "+strings.Repeat("é", 10_000)+" tail")
	}
	pieces = append(pieces, "newest")

	chunks, dropped := Chunks(pieces)

	require.Len(t, chunks, 12)
	assert.Positive(t, dropped)
	assert.Contains(t, chunks[11], "newest")
	for _, chunk := range chunks {
		assert.LessOrEqual(t, len(chunk), 41_000)
		assert.True(t, strings.HasPrefix(chunk, "head "), "a cut keeps the head")
		assert.Contains(t, chunk, "[cut]")
		assert.Contains(t, chunk, " tail")
		assert.NotContains(t, chunk, "�")
	}
}
