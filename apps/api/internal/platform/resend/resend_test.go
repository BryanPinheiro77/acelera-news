package resend

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/newsletterdelivery"
)

func TestDisabledEvenWithCredentials(t *testing.T) {
	c := New("synthetic-secret", "newsletter@fixture.invalid")
	_, err := c.Send(context.Background(), newsletterdelivery.Message{})
	if !errors.Is(err, newsletterdelivery.ErrDisabled) {
		t.Fatal(err)
	}
}
func TestProductionClientIsEnabledWithTheGivenSender(t *testing.T) {
	c := NewProduction("synthetic-secret", "Acelera News <newsletter@fixture.invalid>")
	if !c.enabled || c.endpoint != "https://api.resend.com/emails" || c.from != "Acelera News <newsletter@fixture.invalid>" {
		t.Fatalf("%+v", c)
	}
	if _, err := c.Send(context.Background(), newsletterdelivery.Message{}); !errors.Is(err, newsletterdelivery.ErrInvalid) {
		t.Fatalf("an invalid message reached the provider: %v", err)
	}
}

func TestSingleRecipientWireContractAndUnknownOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name              string
		status            int
		body              string
		unknown, rejected bool
	}{
		{"accept", 200, `{"id":"00000000-0000-4000-8000-000000000001"}`, false, false},
		{"refuse", 422, `{"message":"sensitive-data-must-not-escape"}`, false, true},
		{"uncertain", 500, `{"message":"sensitive-data-must-not-escape"}`, true, false},
		{"redirect", 307, `{}`, true, false},
		{"bad-id", 200, `{"id":"reader@fixture.invalid"}`, true, false},
		{"oversize", 200, strings.Repeat("x", 4097), true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != "POST" || r.URL.Path != "/emails" || r.Header.Get("Authorization") != "Bearer synthetic-secret" || r.Header.Get("Idempotency-Key") != strings.Repeat("a", 32) {
					t.Error("wire contract")
				}
				var payload map[string]json.RawMessage
				if json.NewDecoder(r.Body).Decode(&payload) != nil || len(payload) != 5 {
					t.Error("invalid payload")
				}
				var to []string
				if json.Unmarshal(payload["to"], &to) != nil || len(to) != 1 || to[0] != "reader@fixture.invalid" {
					t.Error("recipient leak")
				}
				w.Header().Set("Location", "https://must-not-follow.invalid")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			c := New("synthetic-secret", "newsletter@fixture.invalid")
			c.enabled = true
			c.endpoint = server.URL + "/emails"
			c.http = server.Client()
			c.http.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
			receipt, err := c.Send(context.Background(), newsletterdelivery.Message{Key: strings.Repeat("a", 32), To: "reader@fixture.invalid", Subject: "Synthetic only", HTML: "<p>Synthetic</p>", Text: "Synthetic"})
			if (err != nil) != tc.unknown || receipt.Rejected != tc.rejected || calls != 1 {
				t.Fatal("outcome/retry", receipt, err, calls)
			}
			if err != nil && strings.Contains(err.Error(), "sensitive") {
				t.Fatal("provider body leaked")
			}
		})
	}
}
