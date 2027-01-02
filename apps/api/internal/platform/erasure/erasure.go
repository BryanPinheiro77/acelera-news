// Package erasure records account and newsletter erasures in the API log so a
// restored database dump can have them redone (issue #229, ADR 0070). A record
// holds a keyed pseudonym of the address, never the address itself, and lives
// as long as the host journal keeps it: 7 days, the same as the dumps.
package erasure

import (
	"bufio"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
)

// MinSecretBytes is the shortest accepted ERASURE_SECRET.
const MinSecretBytes = 32

// Kinds of erasure. An account deletion that also cancels the newsletter
// records both.
const (
	Account    = "account"
	Newsletter = "newsletter"
)

// message marks a record in the log; ReadRecords looks only at these lines.
const message = "erasure recorded"

// Recorder writes erasure records. A nil Recorder (no secret configured) still
// lets every erasure happen, and logs that it could not be recorded.
type Recorder struct {
	secret []byte
}

// NewRecorder returns nil when the secret is shorter than MinSecretBytes.
func NewRecorder(secret string) *Recorder {
	if len(secret) < MinSecretBytes {
		return nil
	}
	return &Recorder{secret: []byte(secret)}
}

// Key is the pseudonym of an address: hex HMAC-SHA256 under the secret.
func (r *Recorder) Key(email string) string {
	mac := hmac.New(sha256.New, r.secret)
	_, _ = mac.Write([]byte("erasure-v1\x00" + strings.ToLower(strings.TrimSpace(email))))
	return hex.EncodeToString(mac.Sum(nil))
}

// Record logs an erasure that has already been committed.
func (r *Recorder) Record(kind, email string) {
	if r == nil {
		slog.Warn("erasure not recorded: ERASURE_SECRET is not set", "kind", kind)
		return
	}
	slog.Info(message, "kind", kind, "key", r.Key(email))
}

// Records holds the keys read from a log, by kind.
type Records map[string]map[string]bool

// Has reports whether the address's key was recorded for kind.
func (r *Recorder) Has(records Records, kind, email string) bool {
	return records[kind][r.Key(email)]
}

// ReadRecords collects erasure records from log lines, such as
// `journalctl -o cat` output. The API logs through slog's default logger
// ("... INFO erasure recorded kind=account key=<hex>"); slog's text and JSON
// handler formats are read too. Other lines, and records with an unknown kind or a malformed key, are
// skipped.
func ReadRecords(input io.Reader) (Records, error) {
	records := Records{Account: {}, Newsletter: {}}
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 64*1024), 1<<20)
	for scanner.Scan() {
		kind, key, ok := parse(scanner.Text())
		if !ok {
			continue
		}
		keys, known := records[kind]
		if decoded, err := hex.DecodeString(key); !known || err != nil || len(decoded) != sha256.Size {
			continue
		}
		keys[key] = true
	}
	return records, scanner.Err()
}

func parse(line string) (kind, key string, ok bool) {
	if strings.HasPrefix(line, "{") {
		var entry struct {
			Msg  string `json:"msg"`
			Kind string `json:"kind"`
			Key  string `json:"key"`
		}
		if json.Unmarshal([]byte(line), &entry) != nil || entry.Msg != message {
			return "", "", false
		}
		return entry.Kind, entry.Key, true
	}
	// The default logger writes "INFO erasure recorded k=v"; slog's text
	// handler writes `msg="erasure recorded" k=v`.
	_, fields, found := strings.Cut(line, " INFO "+message+" ")
	if !found {
		_, fields, found = strings.Cut(line, `msg="`+message+`" `)
	}
	if !found {
		return "", "", false
	}
	for _, field := range strings.Fields(fields) {
		name, value, _ := strings.Cut(field, "=")
		switch name {
		case "kind":
			kind = value
		case "key":
			key = value
		}
	}
	return kind, key, kind != "" && key != ""
}

// Count is the number of distinct keys read.
func (r Records) Count() int {
	return len(r[Account]) + len(r[Newsletter])
}
