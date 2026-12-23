package auth

import (
	"encoding/hex"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Literals from an independent PBKDF2: a changed derivation signs out every issued token and cookie.
func TestSession_MakeJWTSigningKey_DerivesAStableKeyPerSaltApartFromTheCookieKeys(t *testing.T) {
	for range 2 {
		assert.Equal(t, "d8f23f5321b2127274d28b9dd6d0affc5ea323ae88c78dfd9dfda4469c1196cc",
			hex.EncodeToString(MakeJWTSigningKey("kat_salt")), "derived first, then served from the cache")
	}

	other := MakeJWTSigningKey("another_salt")
	assert.Len(t, other, 32)
	assert.NotEqual(t, MakeJWTSigningKey("kat_salt"), other)

	cookieKeys := MakeCookieStoreKey("kat_salt")
	assert.NotEqual(t, MakeJWTSigningKey("kat_salt"), cookieKeys[0])
	assert.NotEqual(t, MakeJWTSigningKey("kat_salt"), cookieKeys[1])
}

func TestSession_MakeCookieStoreKey_DerivesAStableAuthAndEncryptionKey(t *testing.T) {
	for range 2 {
		keys := MakeCookieStoreKey("kat_salt")
		require.Len(t, keys, 2)
		require.Len(t, keys[0], 64)
		require.Len(t, keys[1], 32)
		assert.Equal(t, "9d7f6fd827d1d6485df2f60e9b2e9b89", hex.EncodeToString(keys[0][:16]))
		assert.Equal(t, "ae59d9bff4340cf204e82f068ee56012", hex.EncodeToString(keys[1][:16]))
	}
}
