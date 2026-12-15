package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
)

// NewSessionSecret returns the cookie value, its hash, and the CSRF token.
// The cookie value is the only copy of the session secret.
func NewSessionSecret() (cookie, hash, csrf string, err error) {
	cookie, err = randomToken(32)
	if err != nil {
		return "", "", "", err
	}
	csrf, err = randomToken(32)
	if err != nil {
		return "", "", "", err
	}
	return cookie, HashSecret(cookie), csrf, nil
}

// NewAPIToken returns the bearer secret (shown once), the stored prefix, and the hash.
// The prefix is the first twelve characters, including the nok_ marker.
func NewAPIToken() (full, prefix, hash string, err error) {
	body, err := randomToken(32)
	if err != nil {
		return "", "", "", err
	}
	full = "nok_" + body
	prefix = full
	if len(prefix) > 12 {
		prefix = prefix[:12]
	}
	return full, prefix, HashSecret(full), nil
}

// HashSecret is the database key for a session cookie or an API token.
func HashSecret(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func randomToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
