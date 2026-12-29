package newsletterdelivery

import (
	"errors"
	"net/mail"
	"strings"
)

// MinSecretBytes is the shortest accepted NEWSLETTER_SECRET; it keys the
// recipient digests and credential hashes, so it must stay stable.
const MinSecretBytes = 32

// Config is the server configuration that turns newsletter mail on (ADR 0053).
// Anything missing keeps mail off with a warning, so a partial configuration
// never takes the API or the worker down.
type Config struct {
	Enabled   bool
	Secret    []byte
	From      string
	ResendKey string
	Origin    string
	Warning   string
}

// LoadConfig reads NEWSLETTER_ENABLED, NEWSLETTER_SECRET, NEWSLETTER_FROM,
// RESEND_API_KEY and SITE_URL. Values never appear in errors or warnings.
func LoadConfig(lookup func(string) (string, bool)) (Config, error) {
	value := func(name string) string {
		raw, _ := lookup(name)
		return strings.TrimSpace(raw)
	}
	switch value("NEWSLETTER_ENABLED") {
	case "", "false":
		return Config{}, nil
	case "true":
	default:
		return Config{}, errors.New("NEWSLETTER_ENABLED must be true or false")
	}
	cfg := Config{Secret: []byte(value("NEWSLETTER_SECRET")), From: value("NEWSLETTER_FROM"), ResendKey: value("RESEND_API_KEY")}
	origin, originErr := siteOrigin(value("SITE_URL"))
	_, fromErr := mail.ParseAddress(cfg.From)
	switch {
	case len(cfg.Secret) < MinSecretBytes:
		cfg.Warning = "newsletter disabled: NEWSLETTER_SECRET must have at least 32 characters"
	case fromErr != nil:
		cfg.Warning = "newsletter disabled: NEWSLETTER_FROM is not a mail address"
	case cfg.ResendKey == "":
		cfg.Warning = "newsletter disabled: RESEND_API_KEY is not set"
	case originErr != nil:
		cfg.Warning = "newsletter disabled: SITE_URL must be the site's https origin"
	default:
		cfg.Enabled, cfg.Origin = true, origin
		return cfg, nil
	}
	return Config{Warning: cfg.Warning}, nil
}
