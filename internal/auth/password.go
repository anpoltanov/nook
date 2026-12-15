// Package auth covers passwords, session secrets, and account rules.
// The database stores only hashes. Callers pass the hash into the store.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Params are argon2id settings stored inside the hash, so a later change
// still verifies older passwords.
type Params struct {
	Memory  uint32
	Time    uint32
	Threads uint8
	KeyLen  uint32
	SaltLen uint32
}

// Recommended is the OWASP argon2id baseline: 19 MiB, two iterations, one lane.
// The memory is used only while hashing, not held for the life of the process.
func Recommended() Params {
	return Params{Memory: 19 * 1024, Time: 2, Threads: 1, KeyLen: 32, SaltLen: 16}
}

// FastParams is for tests. It is not used for passwords that leave a test database.
func FastParams() Params {
	return Params{Memory: 8, Time: 1, Threads: 1, KeyLen: 32, SaltLen: 16}
}

// Hash returns a PHC-style argon2id string.
func Hash(password string, p Params) (string, error) {
	if password == "" {
		return "", errors.New("empty password")
	}
	if p.Memory < 8*uint32(p.Threads) || p.Time < 1 || p.Threads < 1 || p.KeyLen < 16 || p.SaltLen < 8 {
		return "", errors.New("invalid argon2 params")
	}
	salt := make([]byte, p.SaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	sum := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, p.KeyLen)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		p.Memory, p.Time, p.Threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(sum),
	), nil
}

// Verify checks a password against a hash produced by Hash.
// A hash that asks for more than 64 MiB, or more than four iterations, is rejected
// so a rewritten row cannot pin the process.
func Verify(password, encoded string) bool {
	if password == "" || len(password) > 1024 || encoded == "" {
		return false
	}
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" {
		return false
	}
	var memory, iterations uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &threads); err != nil {
		return false
	}
	if memory == 0 || memory > 64*1024 || iterations == 0 || iterations > 4 || threads == 0 || threads > 4 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) < 16 || len(want) > 64 {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, iterations, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}
