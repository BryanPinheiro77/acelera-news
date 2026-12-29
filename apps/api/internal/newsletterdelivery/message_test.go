package newsletterdelivery

import (
	"strings"
	"testing"
	"time"
)

func TestMondayCutoffUsesSaoPauloWallTime(t *testing.T) {
	for _, tc := range []struct{ now, want string }{
		{"2026-12-21T11:59:59Z", "2026-12-14T12:00:00Z"},
		{"2026-12-21T12:00:00Z", "2026-12-21T12:00:00Z"},
		{"2026-12-27T23:59:59Z", "2026-12-21T12:00:00Z"},
	} {
		now, _ := time.Parse(time.RFC3339, tc.now)
		got, err := ScheduledCutoff(now)
		if err != nil || got.Format(time.RFC3339) != tc.want {
			t.Fatal(tc, got, err)
		}
	}
}

func TestEmailAndLinkCredentialsAreConservative(t *testing.T) {
	for _, raw := range []string{"Person <person@example.com>", "person@example.com\r\nBcc: other@example.com", "invalid", "p@localhost", "á@example.com"} {
		if _, err := NormalizeEmail(raw); err == nil {
			t.Fatal("unsafe mailbox accepted", raw)
		}
	}
	if got, err := NormalizeEmail(" Person+tag@Example.COM "); err != nil || got != "Person+tag@example.com" {
		t.Fatal(got, err)
	}
	if string(recipientKey([]byte("synthetic"), "Person@example.com")) != string(recipientKey([]byte("synthetic"), "person@EXAMPLE.com")) {
		t.Fatal("casing bypassed recipient identity")
	}
	a, hash, err := newToken()
	if err != nil {
		t.Fatal(err)
	}
	got, err := tokenHash(a)
	if err != nil || got != hash {
		t.Fatal("token identity changed")
	}
	b, _, err := newToken()
	if err != nil || a == b {
		t.Fatal("token reused")
	}
	if _, err := tokenHash(a + "="); err == nil {
		t.Fatal("noncanonical token accepted")
	}
}

func TestMessagesEscapeUntrustedTextAndKeepTokensInFragments(t *testing.T) {
	token, _, _ := newToken()
	cutoff := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	m, err := editionMessage("https://news.example", "reader@example.com", "synthetic-key", token, cutoff, []Story{{ID: 1, Version: 1, Hash: [32]byte{1}, Title: "<script>synthetic</script>", Summary: "Synthetic <img onerror=attack>", SourceName: "Fictional <publisher>", OriginalURL: "https://publisher.example/item", Translated: true}})
	if err != nil || strings.Contains(m.HTML, "<script>") || strings.Contains(m.HTML, "<img onerror") || !strings.Contains(m.HTML, "Tradução por IA") || !strings.Contains(m.Text, "/articles/1") || !strings.Contains(m.Text, "#token="+token) || strings.Contains(m.Text, "?token=") {
		t.Fatal("unsafe or incomplete message", err)
	}
	confirmation, err := confirmationMessage("https://news.example", "reader@example.com", "synthetic-confirmation", token)
	if err != nil || !strings.Contains(confirmation.Text, "24 horas") || !strings.Contains(confirmation.Text, "#token="+token) {
		t.Fatal("confirmation incomplete", err)
	}
	// Both use the branded layout: the PNG wordmark from the site, the action
	// links with the token in the fragment, and no tracking.
	logo := `src="https://news.example/brand/acelera-news-email.png"`
	if !strings.Contains(confirmation.HTML, logo) || !strings.Contains(confirmation.HTML, `href="https://news.example/newsletter/confirm#token=`+token+`"`) ||
		!strings.Contains(m.HTML, logo) || !strings.Contains(m.HTML, `href="https://news.example/newsletter/unsubscribe#token=`+token+`"`) ||
		!strings.Contains(m.HTML, `href="https://news.example/articles/1"`) || strings.Contains(m.HTML+confirmation.HTML, "?token=") {
		t.Fatal("branded layout incomplete")
	}
}
