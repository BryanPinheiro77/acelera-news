package articles

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestDiscoveryAreaCursorAndClassification(t *testing.T) {
	news, err := AreaFilter("news", []string{"security", "ai", "ai"})
	if err != nil || !news.Matches(Classification{Type: ContentSecurityAdvisory, Topics: []Topic{TopicSecurity}}) || news.Matches(Classification{Type: ContentPaper, Topics: []Topic{TopicAI}}) {
		t.Fatal("area mapping")
	}
	same, _ := AreaFilter("news", []string{"ai", "security"})
	token := EncodeCursor(news, 123)
	if id, err := DecodeCursor(same, token); err != nil || id != 123 {
		t.Fatal("canonical cursor", id, err)
	}
	other, _ := AreaFilter("papers", []string{"ai", "security"})
	if _, err := DecodeCursor(other, token); err == nil {
		t.Fatal("cross-filter cursor accepted")
	}
	for _, bad := range []string{"!", strings.Repeat("a", 257), base64.RawURLEncoding.EncodeToString([]byte(`{"v":2,"before":123}`)), EncodeCursor(news, 0)} {
		if _, err := DecodeCursor(news, bad); err == nil {
			t.Fatal("invalid cursor accepted")
		}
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
