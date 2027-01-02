// Package erasure records account and newsletter erasures in the API log so a
// restored database dump can have them redone (issue #229, ADR 0070). A record
// holds a keyed pseudonym of the address, never the address itself, and the
// identity of the erased row, so a replay erases that row and never a newer
// account or consent for the same address. Records live as long as the host
// journal keeps them: up to 7 days, the same as the dumps. This is best effort:
// a record is written after the commit and the journal can drop lines.
package erasure

import (
	"bufio"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strconv"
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

// Entry is one committed erasure. ID is the account or subscription id;
// Generation is the subscription generation after the erasure (0 for
// accounts, whose ids are never reused).
type Entry struct {
	Kind       string
	Email      string
	ID         string
	Generation int64
}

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

// Record logs erasures that have already been committed.
func (r *Recorder) Record(entries ...Entry) {
	for _, entry := range entries {
		if r == nil {
			slog.Warn("erasure not recorded: ERASURE_SECRET is not set", "kind", entry.Kind)
			continue
		}
		slog.Info(message, "kind", entry.Kind, "key", r.Key(entry.Email), "id", entry.ID, "generation", entry.Generation)
	}
}

// Identity is the erased row a record names.
type Identity struct {
	ID         string
	Generation int64
}

// Records holds the identities read from a log, by kind and key.
type Records map[string]map[string][]Identity

// Lookup returns the identities recorded for an address.
func (r *Recorder) Lookup(records Records, kind, email string) []Identity {
	return records[kind][r.Key(email)]
}

// Count is the number of records read, by kind.
func (r Records) Count(kind string) int {
	n := 0
	for _, identities := range r[kind] {
		n += len(identities)
	}
	return n
}

// ReadRecords collects erasure records from log lines, such as
// `journalctl -o cat` output. The API logs through slog's default logger
// ("... INFO erasure recorded kind=account key=<hex> id=7 generation=0");
// slog's text and JSON handler formats are read too. Other lines are skipped,
// but a line that carries the record marker and cannot be read is an error:
// a replay must not silently miss a record.
func ReadRecords(input io.Reader) (Records, error) {
	records := Records{Account: {}, Newsletter: {}}
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 64*1024), 1<<20)
	for number := 1; scanner.Scan(); number++ {
		line := scanner.Text()
		if !strings.Contains(line, message) {
			continue
		}
		kind, key, identity, err := parse(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", number, err)
		}
		records[kind][key] = append(records[kind][key], identity)
	}
	return records, scanner.Err()
}

func parse(line string) (string, string, Identity, error) {
	fields := map[string]string{}
	if strings.HasPrefix(line, "{") {
		var entry struct {
			Msg        string `json:"msg"`
			Kind       string `json:"kind"`
			Key        string `json:"key"`
			ID         string `json:"id"`
			Generation int64  `json:"generation"`
		}
		if err := json.Unmarshal([]byte(line), &entry); err != nil || entry.Msg != message {
			return "", "", Identity{}, fmt.Errorf("unreadable erasure record")
		}
		fields["kind"], fields["key"] = entry.Kind, entry.Key
		fields["id"], fields["generation"] = entry.ID, strconv.FormatInt(entry.Generation, 10)
	} else {
		// The default logger writes "INFO erasure recorded k=v"; slog's text
		// handler writes `msg="erasure recorded" k=v`.
		_, rest, found := strings.Cut(line, " INFO "+message+" ")
		if !found {
			_, rest, found = strings.Cut(line, `msg="`+message+`" `)
		}
		if !found {
			return "", "", Identity{}, fmt.Errorf("unreadable erasure record")
		}
		for _, field := range strings.Fields(rest) {
			name, value, _ := strings.Cut(field, "=")
			fields[name] = value
		}
	}
	kind, key := fields["kind"], fields["key"]
	if kind != Account && kind != Newsletter {
		return "", "", Identity{}, fmt.Errorf("unknown erasure kind %q", kind)
	}
	if decoded, err := hex.DecodeString(key); err != nil || len(decoded) != sha256.Size {
		return "", "", Identity{}, fmt.Errorf("malformed erasure key")
	}
	id := fields["id"]
	generation, err := strconv.ParseInt(fields["generation"], 10, 64)
	if err != nil {
		return "", "", Identity{}, fmt.Errorf("malformed erasure generation")
	}
	// Accounts: a canonical positive id and generation 0. Subscriptions: the
	// 32-character hex id newID writes and a positive generation.
	switch {
	case kind == Account && (!canonicalPositive(id) || generation != 0),
		kind == Newsletter && (!subscriptionID(id) || generation <= 0):
		return "", "", Identity{}, fmt.Errorf("malformed erasure identity")
	}
	return kind, key, Identity{ID: id, Generation: generation}, nil
}

func canonicalPositive(id string) bool {
	n, err := strconv.ParseInt(id, 10, 64)
	return err == nil && n > 0 && strconv.FormatInt(n, 10) == id
}

func subscriptionID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for _, c := range id {
		if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f') {
			return false
		}
	}
	return true
}
