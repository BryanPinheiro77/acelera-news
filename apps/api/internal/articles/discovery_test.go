package articles

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestDiscoveryAreaCursorAndClassification(t *testing.T) {
	news, err := AreaFilter("news", []string{"security", "ai", "ai"})
	if err != nil || !news.Matches(Classification{Type: ContentSecurityAdvisory, Topics: []Topic{TopicSecurity}}) || news.Matches(Classification{Type: ContentPaper, Topics: []Topic{TopicAI}}) {
		t.Fatal("area mapping")
	}
	same, _ := AreaFilter("news", []string{"ai", "security"})
	token := EncodeCursor(news, Position{ID: 123})
	if id, err := DecodeCursor(same, token); err != nil || id.ID != 123 {
		t.Fatal("canonical cursor", id, err)
	}
	other, _ := AreaFilter("papers", []string{"ai", "security"})
	if _, err := DecodeCursor(other, token); err == nil {
		t.Fatal("cross-filter cursor accepted")
	}
	for _, bad := range []string{"!", strings.Repeat("a", 257), base64.RawURLEncoding.EncodeToString([]byte(`{"v":2,"before":123}`)), EncodeCursor(news, Position{ID: 0})} {
		if _, err := DecodeCursor(news, bad); err == nil {
			t.Fatal("invalid cursor accepted")
		}
	}
	// A date-order cursor carries its emitted date and never crosses orders.
	at := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	dated := EncodeCursor(news.ByDate(), Position{ID: 123, At: at})
	if position, err := DecodeCursor(same.ByDate(), dated); err != nil || position.ID != 123 || !position.At.Equal(at) {
		t.Fatal("date cursor", position, err)
	}
	if _, err := DecodeCursor(news, dated); err == nil {
		t.Fatal("date cursor accepted in ID order")
	}
	if _, err := DecodeCursor(news.ByDate(), token); err == nil {
		t.Fatal("ID cursor accepted in date order")
	}
	for _, value := range []Classification{{Type: ContentSecurityAdvisory}, {Type: "invented"}, {Topics: []Topic{"localized"}}} {
		if _, err := NormalizeClassification(value); err == nil {
			t.Fatal("invalid metadata accepted", value)
		}
	}
	value, err := NormalizeClassification(Classification{Type: ContentSecurityAdvisory, Topics: []Topic{TopicSecurity, TopicSecurity}})
	if err != nil || len(value.Topics) != 1 {
		t.Fatal("classification normalization")
	}
}
