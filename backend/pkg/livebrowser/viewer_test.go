package livebrowser

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestViewer_Take_HoldsBackASlowViewerAndKeepsOnlyTheNewestFrame(t *testing.T) {
	t.Parallel()

	v := &Viewer{ready: make(chan struct{}, 1)}
	for id := int64(1); id <= 2; id++ {
		v.offer(&Frame{ID: id})
		frame, ok := v.Take()
		require.True(t, ok)
		assert.Equal(t, id, frame.ID)
	}

	for id := int64(3); id <= 9; id++ {
		v.offer(&Frame{ID: id})
	}
	_, ok := v.Take()
	assert.False(t, ok, "two frames are still unacknowledged")

	v.Ack()
	frame, ok := v.Take()
	require.True(t, ok)
	assert.Equal(t, int64(9), frame.ID)
	_, ok = v.Take()
	assert.False(t, ok)
}
