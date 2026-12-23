package mcp

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"

	"defendit/pkg/config"
)

var (
	ErrNoSecret   = errors.New("credentials cannot be stored until COOKIE_SIGNING_SALT is set to a secret value of your own")
	ErrUnreadable = errors.New("the stored credentials cannot be read, because COOKIE_SIGNING_SALT has changed; enter them again")
)

// Seal encrypts the headers of a server for the database. They can be opened for the same user only.
func Seal(cfg *config.Config, userID int64, headers map[string]string) ([]byte, error) {
	if len(headers) == 0 {
		return nil, nil
	}
	if cfg.CookieSigningSalt == "" || cfg.CookieSigningSalt == "salt" {
		return nil, ErrNoSecret
	}
	aead, err := newAEAD(cfg)
	if err != nil {
		return nil, err
	}
	plain, err := json.Marshal(headers)
	if err != nil {
		return nil, fmt.Errorf("failed to encode the headers: %w", err)
	}
	return aead.Seal(nil, nil, plain, owner(userID)), nil
}

func Open(cfg *config.Config, userID int64, sealed []byte) (map[string]string, error) {
	if len(sealed) == 0 {
		return nil, nil
	}
	aead, err := newAEAD(cfg)
	if err != nil {
		return nil, err
	}
	plain, err := aead.Open(nil, nil, sealed, owner(userID))
	if err != nil {
		return nil, ErrUnreadable
	}
	var headers map[string]string
	if err := json.Unmarshal(plain, &headers); err != nil {
		return nil, ErrUnreadable
	}
	return headers, nil
}

func newAEAD(cfg *config.Config) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, []byte(cfg.AuthSalt()), nil, "defendit mcp server credentials", 32)
	if err != nil {
		return nil, fmt.Errorf("failed to derive the key of the credentials: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("failed to prepare the key of the credentials: %w", err)
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func owner(userID int64) []byte {
	return binary.BigEndian.AppendUint64(nil, uint64(userID))
}
