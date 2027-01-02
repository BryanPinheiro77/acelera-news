package erasure

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

const secret = "synthetic erasure secret, 32+ bytes long"

func TestRecordsRoundTripThroughEveryLogFormat(t *testing.T) {
	recorder := NewRecorder(secret)
	for name, handler := range map[string]func(*bytes.Buffer) slog.Handler{
		"text": func(b *bytes.Buffer) slog.Handler { return slog.NewTextHandler(b, nil) },
		"json": func(b *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(b, nil) },
	} {
		var output bytes.Buffer
		previous := slog.Default()
		slog.SetDefault(slog.New(handler(&output)))
		recorder.Record(Entry{Kind: Account, Email: "Reader@Example.test", ID: "7"},
			Entry{Kind: Newsletter, Email: "other@example.test", ID: "0123456789abcdef0123456789abcdef", Generation: 4})
		slog.SetDefault(previous)
		if strings.Contains(strings.ToLower(output.String()), "example.test") {
			t.Fatalf("%s: the address reached the log: %s", name, output.String())
		}
		records, err := ReadRecords(&output)
		if err != nil || records.Count(Account) != 1 || records.Count(Newsletter) != 1 {
			t.Fatalf("%s: records %v: %v", name, records, err)
		}
		if got := recorder.Lookup(records, Account, "reader@example.test"); len(got) != 1 || got[0] != (Identity{ID: "7"}) {
			t.Fatalf("%s: account identity %v", name, got)
		}
		if got := recorder.Lookup(records, Newsletter, "other@example.test"); len(got) != 1 || got[0] != (Identity{ID: "0123456789abcdef0123456789abcdef", Generation: 4}) {
			t.Fatalf("%s: newsletter identity %v", name, got)
		}
		if recorder.Lookup(records, Newsletter, "reader@example.test") != nil {
			t.Fatalf("%s: a kind leaked into another", name)
		}
	}
}

// The default logger (log package format) is what the API writes to journald.
func TestReadRecordsFromTheDefaultLogger(t *testing.T) {
	recorder := NewRecorder(secret)
	key := recorder.Key("reader@example.test")
	log := "2027/01/02 10:00:00 INFO API listening address=0.0.0.0:8080\n" +
		"2027/01/02 10:01:00 INFO erasure recorded kind=account key=" + key + " id=7 generation=0\n" +
		"2027/01/02 10:02:00 WARN erasure not recorded: ERASURE_SECRET is not set kind=account\n"
	records, err := ReadRecords(strings.NewReader(log))
	if err != nil || records.Count(Account) != 1 || len(recorder.Lookup(records, Account, "reader@example.test")) != 1 {
		t.Fatalf("records %v: %v", records, err)
	}
}

// A line that looks like a record but cannot be read stops the replay instead
// of being skipped (#229 review).
func TestMalformedRecordsAreErrors(t *testing.T) {
	key := NewRecorder(secret).Key("reader@example.test")
	for name, line := range map[string]string{
		"unknown kind":          "INFO erasure recorded kind=other key=" + key + " id=1 generation=0",
		"short key":             "INFO erasure recorded kind=account key=abc id=1 generation=0",
		"missing id":            "INFO erasure recorded kind=account key=" + key + " generation=0",
		"newsletter generation": "INFO erasure recorded kind=newsletter key=" + key + " id=0123456789abcdef0123456789abcdef generation=0",
		"hex account id":        "INFO erasure recorded kind=account key=" + key + " id=deadbeef generation=0",
		"zero account id":       "INFO erasure recorded kind=account key=" + key + " id=0 generation=9",
		"account generation":    "INFO erasure recorded kind=account key=" + key + " id=7 generation=1",
		"padded account id":     "INFO erasure recorded kind=account key=" + key + " id=07 generation=0",
		"short subscription id": "INFO erasure recorded kind=newsletter key=" + key + " id=f generation=2",
		"truncated":             "2027/01/02 10:01:00 INFO erasure recorded kind=acc",
		"bad json":              `{"msg":"erasure recorded","kind":`,
	} {
		if _, err := ReadRecords(strings.NewReader("2027/01/02 10:01:00 " + line + "\n")); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestKeysDependOnTheSecret(t *testing.T) {
	if NewRecorder("short") != nil {
		t.Fatal("a short secret was accepted")
	}
	other := NewRecorder(strings.Repeat("x", MinSecretBytes))
	if NewRecorder(secret).Key("reader@example.test") == other.Key("reader@example.test") {
		t.Fatal("keys do not depend on the secret")
	}
}

func TestNilRecorderStillLogsWithoutAKey(t *testing.T) {
	var output bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&output, nil)))
	defer slog.SetDefault(previous)
	var recorder *Recorder
	recorder.Record(Entry{Kind: Account, Email: "reader@example.test", ID: "1"})
	if !strings.Contains(output.String(), "erasure not recorded") || strings.Contains(output.String(), "example.test") {
		t.Fatalf("log: %s", output.String())
	}
}
