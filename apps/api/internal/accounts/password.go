package accounts

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const passwordVersion = "$argon2id$v=19$m=19456,t=2,p=1$"

func validPassword(password string) bool {
	return utf8.ValidString(password) && len(password) <= 1024 && utf8.RuneCountInString(password) >= 15
}

func derivePassword(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 2, 19*1024, 1, 32)
}

func hashPassword(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	encoding := base64.RawStdEncoding
	return passwordVersion + encoding.EncodeToString(salt) + "$" + encoding.EncodeToString(derivePassword(password, salt))
}

func verifyPassword(password, encoded string) bool {
	params, versionOK := strings.CutPrefix(encoded, passwordVersion)
	saltText, hashText, formatOK := strings.Cut(params, "$")
	salt, saltErr := base64.RawStdEncoding.DecodeString(saltText)
	hash, hashErr := base64.RawStdEncoding.DecodeString(hashText)
	if !versionOK || !formatOK || saltErr != nil || hashErr != nil || len(salt) != 16 || len(hash) != 32 {
		// Spend the same Argon2id work for unknown accounts without a usable hash.
		derivePassword(password, make([]byte, 16))
		return false
	}
	return subtle.ConstantTimeCompare(derivePassword(password, salt), hash) == 1
}
