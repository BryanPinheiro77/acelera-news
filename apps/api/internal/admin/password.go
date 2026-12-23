// Package admin authenticates the single operator of the admin panel and
// reads the aggregates it shows (ADR 0060).
package admin

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

// PBKDF2-HMAC-SHA256 from the standard library, at the OWASP 2023 iteration
// count, avoids a new dependency for one server-held hash. The encoding has
// no "$", which Compose would interpolate in .env values.
const (
	hashScheme       = "pbkdf2-sha256"
	hashIterations   = 600_000
	maxIterations    = 2_000_000
	MinPasswordRunes = 16
	maxPasswordBytes = 1024
)

var ErrPassword = errors.New("admin password must be valid UTF-8 with 16 to 1024 bytes of characters")

func validPassword(password string) bool {
	return utf8.ValidString(password) && len(password) <= maxPasswordBytes &&
		utf8.RuneCountInString(password) >= MinPasswordRunes
}

// HashPassword encodes password as "pbkdf2-sha256:<iterations>:<salt>:<key>".
func HashPassword(password string) (string, error) {
	if !validPassword(password) {
		return "", ErrPassword
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	key, err := pbkdf2.Key(sha256.New, password, salt, hashIterations, 32)
	if err != nil {
		return "", err
	}
	encoding := base64.RawURLEncoding
	return hashScheme + ":" + strconv.Itoa(hashIterations) + ":" + encoding.EncodeToString(salt) + ":" + encoding.EncodeToString(key), nil
}

type credential struct {
	iterations int
	salt, key  []byte
	// digest identifies the configured hash in session rows.
	digest [32]byte
}

// parseHash bounds the stored parameters before any derivation runs.
func parseHash(encoded string) (credential, bool) {
	parts := strings.Split(encoded, ":")
	if len(encoded) > 160 || len(parts) != 4 || parts[0] != hashScheme {
		return credential{}, false
	}
	iterations, err := strconv.Atoi(parts[1])
	if err != nil || iterations < hashIterations || iterations > maxIterations || parts[1] != strconv.Itoa(iterations) {
		return credential{}, false
	}
	encoding := base64.RawURLEncoding.Strict()
	salt, saltErr := encoding.DecodeString(parts[2])
	key, keyErr := encoding.DecodeString(parts[3])
	if saltErr != nil || keyErr != nil || len(salt) != 16 || len(key) != 32 {
		return credential{}, false
	}
	return credential{iterations: iterations, salt: salt, key: key, digest: sha256.Sum256([]byte(encoded))}, true
}

func (c credential) matches(password string) bool {
	if len(password) > maxPasswordBytes || !utf8.ValidString(password) {
		return false
	}
	key, err := pbkdf2.Key(sha256.New, password, c.salt, c.iterations, 32)
	return err == nil && subtle.ConstantTimeCompare(key, c.key) == 1
}
