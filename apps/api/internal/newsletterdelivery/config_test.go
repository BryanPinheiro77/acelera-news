package newsletterdelivery

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestLoadConfigEnablesMailOnlyWhenComplete(t *testing.T) {
	complete := map[string]string{
		"NEWSLETTER_ENABLED": "true", "NEWSLETTER_SECRET": strings.Repeat("s", MinSecretBytes),
		"NEWSLETTER_FROM": "Acelera News <newsletter@news.fixture.invalid>", "RESEND_API_KEY": "synthetic-key",
		"SITE_URL": "https://fixture.invalid/",
	}
	load := func(change map[string]string) (Config, error) {
		values := map[string]string{}
		for k, v := range complete {
			values[k] = v
		}
		for k, v := range change {
			values[k] = v
		}
		return LoadConfig(func(name string) (string, bool) { v, ok := values[name]; return v, ok })
	}
	cfg, err := load(nil)
	if err != nil || !cfg.Enabled || cfg.Warning != "" || cfg.Origin != "https://fixture.invalid" || string(cfg.Secret) != complete["NEWSLETTER_SECRET"] {
		t.Fatalf("complete configuration: %+v %v", cfg, err)
	}
	for name, change := range map[string]map[string]string{
		"short secret": {"NEWSLETTER_SECRET": strings.Repeat("s", MinSecretBytes-1)},
		"bad sender":   {"NEWSLETTER_FROM": "not an address"},
		"no key":       {"RESEND_API_KEY": ""},
		"plain http":   {"SITE_URL": "http://fixture.invalid"},
		"by address":   {"SITE_URL": "https://fixture.invalid/feed"},
	} {
		cfg, err := load(change)
		if err != nil || cfg.Enabled || cfg.Warning == "" || cfg.ResendKey != "" || cfg.Secret != nil {
			t.Fatalf("%s: %+v %v", name, cfg, err)
		}
		for _, secret := range []string{"synthetic-key", complete["NEWSLETTER_SECRET"]} {
			if strings.Contains(cfg.Warning, secret) {
				t.Fatalf("%s: warning leaks a value", name)
			}
		}
	}
	for _, off := range []string{"", "false"} {
		if cfg, err := load(map[string]string{"NEWSLETTER_ENABLED": off}); err != nil || cfg.Enabled || cfg.Warning != "" {
			t.Fatalf("off %q: %+v %v", off, cfg, err)
		}
	}
	if _, err := load(map[string]string{"NEWSLETTER_ENABLED": "yes"}); err == nil {
		t.Fatal("a mistyped switch was accepted")
	}
}

func TestProductionServiceFollowsTheConfiguration(t *testing.T) {
	pool := &pgxpool.Pool{}
	if NewProduction(pool, Config{Warning: "off"}, noopTransport{}).Enabled() {
		t.Fatal("a disabled configuration enabled mail")
	}
	on := Config{Enabled: true, Secret: []byte(strings.Repeat("s", MinSecretBytes)), Origin: "https://fixture.invalid"}
	if !NewProduction(pool, on, noopTransport{}).Enabled() || NewProduction(pool, on, nil).Enabled() || New(pool, on.Secret, on.Origin).Enabled() {
		t.Fatal("mail enabled without the production constructor and a sender")
	}
}

type noopTransport struct{}

func (noopTransport) Send(context.Context, Message) (Receipt, error) { return Receipt{}, nil }
