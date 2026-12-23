package livebrowser

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSession_NewViewport_BoundsAFittedWindow(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		preset        string
		width, height int
		want          Viewport
	}{
		{preset: "phone", width: 9999, want: Viewport{Preset: "phone", Width: 390, Height: 844}},
		{preset: "desktop", want: Viewport{Preset: "desktop", Width: 1440, Height: 900}},
		{preset: "fit", width: 900, height: 700, want: Viewport{Preset: "fit", Width: 900, Height: 700}},
		{preset: "fit", width: 1, height: 100000, want: Viewport{Preset: "fit", Width: 240, Height: 2560}},
	} {
		got, err := NewViewport(tc.preset, tc.width, tc.height)
		assert.NoError(t, err, tc.preset)
		assert.Equal(t, tc.want, got, tc.preset)
	}

	_, err := NewViewport("huge", 1, 1)
	assert.ErrorContains(t, err, "unknown window size")
}
