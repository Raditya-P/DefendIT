package attack

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSecrets_Mask_HidesWhatLooksLikeASecret(t *testing.T) {
	for text, want := range map[string]string{
		"mysql://root:hunter2@db/x":                 "mysql://root:[redacted]@db/x",
		"PASSWORD: 'hunter two'":                    "PASSWORD: [redacted]",
		"DB_PASSWORD=hunter2 ok":                    "DB_PASSWORD=[redacted] ok",
		"the password is hunter2":                   "the password is [redacted]",
		"api-key=abc123":                            "api-key=[redacted]",
		"Authorization: Basic YWRtaW46aHVudGVyMg==": "Authorization: Basic [redacted]",
		"t eyJhbGciOi.eyJzdWIiOi.sig":               "t [redacted]",
		"-----BEGIN RSA PRIVATE KEY-----\nMII":      "[redacted]",
		"md5 5f4dcc3b5aa765d61d8327deb882cf99":      "md5 [redacted]",
		"CVE-2024-1234 in OpenSSH 9.2 on port 22":   "CVE-2024-1234 in OpenSSH 9.2 on port 22",
		"a password reset page":                     "a password reset page",
	} {
		assert.Equal(t, want, Mask(text), text)
	}
}
