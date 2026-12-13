package translation

import (
	"crypto/sha256"
	"encoding/hex"
)

// OperationID identifies the provider budget reservation for a domain attempt.
// It conveys neither dispatch authority nor remote idempotency.
func OperationID(requestID string) (string, error) {
	if len(requestID) < 1 || len(requestID) > 128 {
		return "", ErrInput
	}
	for _, r := range requestID {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return "", ErrInput
		}
	}
	hash := sha256.Sum256([]byte(requestID))
	return "translation-" + hex.EncodeToString(hash[:]), nil
}
