package accounts

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const passwordVersion = "$argon2id$v=19$"

type passwordCost struct {
	memory     uint32
	iterations uint32
	threads    uint8
}

// 64 MiB and two passes: 81 ms per hash on the VPS (1 vCPU), measured 2026-12-30 (#235).
var currentPasswordCost = passwordCost{memory: 64 * 1024, iterations: 2, threads: 1}

func (cost passwordCost) String() string {
	return fmt.Sprintf("m=%d,t=%d,p=%d", cost.memory, cost.iterations, cost.threads)
}

func (cost passwordCost) derive(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, cost.iterations, cost.memory, cost.threads, 32)
}

func validPassword(password string) bool {
	return utf8.ValidString(password) && len(password) <= 1024 && utf8.RuneCountInString(password) >= 12
}

func hashPassword(password string) string {
	return currentPasswordCost.hash(password)
}

func (cost passwordCost) hash(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	encoding := base64.RawStdEncoding
	return passwordVersion + cost.String() + "$" + encoding.EncodeToString(salt) + "$" + encoding.EncodeToString(cost.derive(password, salt))
}

func parsePasswordHash(encoded string) (passwordCost, []byte, []byte, bool) {
	var cost passwordCost
	if len(encoded) > 128 || strings.ContainsAny(encoded, "\r\n") {
		return cost, nil, nil, false
	}
	payload, versionOK := strings.CutPrefix(encoded, passwordVersion)
	params, payload, paramsOK := strings.Cut(payload, "$")
	saltText, hashText, formatOK := strings.Cut(payload, "$")
	if !versionOK || !paramsOK || !formatOK {
		return cost, nil, nil, false
	}
	// Bound stored parameters before allocating memory or running Argon2id.
	n, err := fmt.Sscanf(params, "m=%d,t=%d,p=%d", &cost.memory, &cost.iterations, &cost.threads)
	if err != nil || n != 3 || params != cost.String() ||
		cost.memory < 19*1024 || cost.memory > 128*1024 ||
		cost.iterations < 2 || cost.iterations > 4 ||
		cost.threads < 1 || cost.threads > 2 {
		return cost, nil, nil, false
	}
	encoding := base64.RawStdEncoding.Strict()
	salt, saltErr := encoding.DecodeString(saltText)
	hash, hashErr := encoding.DecodeString(hashText)
	return cost, salt, hash, saltErr == nil && hashErr == nil && len(salt) == 16 && len(hash) == 32
}

func verifyPassword(password, encoded string) (passwordCost, bool) {
	cost, salt, hash, ok := parsePasswordHash(encoded)
	if !ok {
		// Spend the current Argon2id work for accounts without a usable hash.
		currentPasswordCost.derive(password, make([]byte, 16))
		return passwordCost{}, false
	}
	return cost, subtle.ConstantTimeCompare(cost.derive(password, salt), hash) == 1
}

func (cost passwordCost) upgradeHash(password string, stored passwordCost) string {
	if cost == stored || cost.memory < stored.memory ||
		cost.iterations < stored.iterations || cost.threads < stored.threads {
		return ""
	}
	return cost.hash(password)
}
