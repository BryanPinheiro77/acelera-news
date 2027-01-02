package erasure

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

const secret = "synthetic erasure secret, 32+ bytes long"

func TestRecordsRoundTripThroughBothLogFormats(t *testing.T) {
	recorder := NewRecorder(secret)
	for name, handler := range map[string]func(*bytes.Buffer) slog.Handler{
		"text": func(b *bytes.Buffer) slog.Handler { return slog.NewTextHandler(b, nil) },
		"json": func(b *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(b, nil) },
	} {
		var output bytes.Buffer
		previous := slog.Default()
		slog.SetDefault(slog.New(handler(&output)))
		recorder.Record(Account, "Reader@Example.test")
		recorder.Record(Newsletter, "other@example.test")
		slog.SetDefault(previous)
		if strings.Contains(strings.ToLower(output.String()), "example.test") {
			t.Fatalf("%s: the address reached the log: %s", name, output.String())
		}
		records, err := ReadRecords(&output)
		if err != nil || records.Count() != 2 {
			t.Fatalf("%s: read %d records: %v", name, records.Count(), err)
		}
		if !recorder.Has(records, Account, "reader@example.test") || recorder.Has(records, Newsletter, "reader@example.test") ||
			!recorder.Has(records, Newsletter, "other@example.test") {
			t.Fatalf("%s: records %v", name, records)
		}
	}
}

// The default logger (log package format) is what the API writes to journald.
func TestReadRecordsFromTheDefaultLogger(t *testing.T) {
	recorder := NewRecorder(secret)
	key := recorder.Key("reader@example.test")
	log := "2027/01/02 10:00:00 INFO API listening address=0.0.0.0:8080\n" +
		"2027/01/02 10:01:00 INFO erasure recorded kind=account key=" + key + "\n" +
		"2027/01/02 10:02:00 INFO erasure recorded kind=unknown key=" + key + "\n" +
		"2027/01/02 10:03:00 INFO erasure recorded kind=newsletter key=short\n" +
		`{"msg":"erasure recorded","kind":"newsletter","key":"` + strings.Repeat("g", 64) + `"}` + "\n" +
		"2027/01/02 10:04:00 WARN something else kind=account key=" + recorder.Key("other@example.test") + "\n"
	records, err := ReadRecords(strings.NewReader(log))
	if err != nil || records.Count() != 1 || !recorder.Has(records, Account, "reader@example.test") {
		t.Fatalf("records %v: %v", records, err)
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
	recorder.Record(Account, "reader@example.test")
	if !strings.Contains(output.String(), "erasure not recorded") || strings.Contains(output.String(), "example.test") {
		t.Fatalf("log: %s", output.String())
	}
}
