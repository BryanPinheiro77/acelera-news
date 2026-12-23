package admin

import (
	"strings"
	"testing"
)

const testPassword = "synthetic admin passphrase"

func TestHashedPasswordVerifiesOnlyItself(t *testing.T) {
	encoded, err := HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(encoded, "$") || strings.Contains(encoded, testPassword) {
		t.Fatalf("hash %q must not need Compose escaping or contain the password", encoded)
	}
	cred, ok := parseHash(encoded)
	if !ok || !cred.matches(testPassword) || cred.matches(testPassword+" ") || cred.matches("") {
		t.Fatal("hash does not verify exactly its password")
	}
	again, _ := HashPassword(testPassword)
	if again == encoded {
		t.Fatal("salt was reused")
	}
}

func TestShortPasswordsAreRefused(t *testing.T) {
	for _, password := range []string{"", "fifteen chars!!", "\xff" + strings.Repeat("a", 20), strings.Repeat("a", 1025)} {
		if _, err := HashPassword(password); err == nil {
			t.Errorf("accepted %q", password)
		}
	}
}

func TestMalformedHashesAreRejectedBeforeDerivation(t *testing.T) {
	valid, _ := HashPassword(testPassword)
	parts := strings.Split(valid, ":")
	for _, encoded := range []string{
		"",
		"$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$aGFzaA",
		strings.Join([]string{"pbkdf2-sha1", parts[1], parts[2], parts[3]}, ":"),
		strings.Join([]string{parts[0], "1000", parts[2], parts[3]}, ":"),      // too weak
		strings.Join([]string{parts[0], "999999999", parts[2], parts[3]}, ":"), // too costly
		strings.Join([]string{parts[0], "0600000", parts[2], parts[3]}, ":"),
		strings.Join([]string{parts[0], parts[1], "c2FsdA", parts[3]}, ":"),
		strings.Join([]string{parts[0], parts[1], parts[2], parts[3] + "A"}, ":"),
		valid + ":extra",
	} {
		if _, ok := parseHash(encoded); ok {
			t.Errorf("accepted %q", encoded)
		}
	}
	if _, err := NewAuth(nil, "malformed"); err == nil {
		t.Fatal("a malformed configuration must fail at startup")
	}
	if auth, err := NewAuth(nil, ""); err != nil || auth.Enabled() {
		t.Fatal("an empty configuration disables the panel")
	}
}

func TestClientKeyKeepsOnlyAddresses(t *testing.T) {
	for in, want := range map[string]string{"203.0.113.9": "203.0.113.9", "::ffff:203.0.113.9": "203.0.113.9",
		"2001:db8::1": "2001:db8::1", "": "unknown", "203.0.113.9, 198.51.100.1": "unknown", "evil": "unknown"} {
		if got := ClientKey(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
