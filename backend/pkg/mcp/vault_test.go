package mcp

import (
	"testing"

	"defendit/pkg/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVault_Open_ReturnsWhatWasSealedForTheUser(t *testing.T) {
	cfg := loopbackConfig()
	headers := map[string]string{"Authorization": "Bearer token-123"}

	sealed, err := Seal(cfg, 7, headers)
	require.NoError(t, err)
	assert.NotContains(t, string(sealed), "token-123")

	opened, err := Open(cfg, 7, sealed)
	require.NoError(t, err)
	assert.Equal(t, headers, opened)

	for name, open := range map[string]func() (map[string]string, error){
		"another user": func() (map[string]string, error) { return Open(cfg, 8, sealed) },
		"another salt": func() (map[string]string, error) { return Open(&config.Config{CookieSigningSalt: "x"}, 7, sealed) },
		"a changed byte": func() (map[string]string, error) {
			return Open(cfg, 7, append([]byte{sealed[0] ^ 1}, sealed[1:]...))
		},
	} {
		_, err := open()
		assert.ErrorIs(t, err, ErrUnreadable, name)
	}
}

func TestVault_Seal_RefusesUnderAKnownSalt(t *testing.T) {
	for _, salt := range []string{"", "salt"} {
		_, err := Seal(&config.Config{CookieSigningSalt: salt}, 7, map[string]string{"X-Key": "1"})
		assert.ErrorIs(t, err, ErrNoSecret)
	}

	sealed, err := Seal(&config.Config{}, 7, nil)
	require.NoError(t, err)
	assert.Nil(t, sealed)
}
