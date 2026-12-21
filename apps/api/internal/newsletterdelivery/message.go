// Package newsletterdelivery implements consent and bounded newsletter delivery.
// Email and ranking provider execution are separate, disabled runtime boundaries.
package newsletterdelivery

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"
)

var (
	ErrInvalid     = errors.New("invalid newsletter request")
	ErrUnavailable = errors.New("newsletter storage unavailable")
	ErrDisabled    = errors.New("newsletter delivery disabled")
	ErrToken       = errors.New("newsletter link is invalid or expired")
	ErrLimit       = errors.New("newsletter limit reached")
	ErrConflict    = errors.New("newsletter state changed")
)

const ConsentVersion = "weekly-newsletter-pt-v1"
const MaxRecipients = 100
const MaxDailySends = 100

var providerIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func validProviderID(value string) bool { return providerIDPattern.MatchString(value) }

// Message carries one recipient only. It must never be logged or persisted as
// raw transport data because confirmation/cancellation URLs contain credentials.
type Message struct {
	Key     string `json:"-"`
	To      string `json:"to"`
	Subject string `json:"subject"`
	HTML    string `json:"html"`
	Text    string `json:"text"`
}

// NormalizeEmail deliberately supports a conservative ASCII mailbox subset.
// Do not strip dots/tags or infer aliases; email remains private application data.
func NormalizeEmail(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) < 3 || len(raw) > 254 || strings.ContainsAny(raw, "\r\n\x00") {
		return "", ErrInvalid
	}
	for _, r := range raw {
		if r > 127 || r < '!' {
			return "", ErrInvalid
		}
	}
	parsed, err := mail.ParseAddress(raw)
	if err != nil || parsed.Address != raw || parsed.Name != "" {
		return "", ErrInvalid
	}
	parts := strings.Split(raw, "@")
	if len(parts) != 2 || len(parts[0]) > 64 || !strings.Contains(parts[1], ".") {
		return "", ErrInvalid
	}
	// Preserve the supplied local-part spelling for delivery. Identity below is
	// case-folded conservatively to avoid repeated editions from casing variants.
	return parts[0] + "@" + strings.ToLower(parts[1]), nil
}

func newToken() (string, [32]byte, error) {
	var data [32]byte
	if _, err := rand.Read(data[:]); err != nil {
		return "", [32]byte{}, ErrUnavailable
	}
	raw := base64.RawURLEncoding.EncodeToString(data[:])
	return raw, sha256.Sum256([]byte(raw)), nil
}

func tokenHash(raw string) ([32]byte, error) {
	if len(raw) != 43 {
		return [32]byte{}, ErrToken
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(decoded) != 32 || base64.RawURLEncoding.EncodeToString(decoded) != raw {
		return [32]byte{}, ErrToken
	}
	return sha256.Sum256([]byte(raw)), nil
}

func recipientKey(secret []byte, email string) []byte {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte("newsletter-recipient-v1\x00" + strings.ToLower(email)))
	return mac.Sum(nil)
}

func newID() string {
	var b [16]byte
	_, err := rand.Read(b[:])
	if err != nil {
		return ""
	}
	return hex.EncodeToString(b[:])
}

func siteOrigin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" && u.Path != "/" || u.RawQuery != "" || u.Fragment != "" {
		return "", ErrInvalid
	}
	return strings.TrimSuffix(u.String(), "/"), nil
}

// ScheduledCutoff returns the most recent Monday 09:00 in São Paulo, using the
// named zone rather than assuming a permanent UTC offset.
func ScheduledCutoff(now time.Time) (time.Time, error) {
	if now.IsZero() {
		return time.Time{}, ErrInvalid
	}
	zone, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		return time.Time{}, ErrUnavailable
	}
	local := now.In(zone)
	days := (int(local.Weekday()) + 6) % 7
	cutoff := time.Date(local.Year(), local.Month(), local.Day(), 9, 0, 0, 0, zone).AddDate(0, 0, -days)
	if now.Before(cutoff) {
		cutoff = cutoff.AddDate(0, 0, -7)
	}
	return cutoff.UTC(), nil
}

type Story struct {
	ID          int64    `json:"id"`
	Version     int      `json:"version"`
	Hash        [32]byte `json:"hash"`
	Title       string   `json:"title"`
	Summary     string   `json:"summary"`
	SourceName  string   `json:"source_name"`
	OriginalURL string   `json:"original_url"`
	Translated  bool     `json:"translated"`
}

func confirmationMessage(origin, email, key, token string) (Message, error) {
	base, err := siteOrigin(origin)
	if err != nil {
		return Message{}, err
	}
	link := base + "/newsletter/confirm#token=" + token
	text := "Confirme sua inscrição na newsletter do Acelera News.\n\nAté cinco destaques da semana, em português, às segundas às 9h de São Paulo.\n\n" + link + "\n\nO link expira em 24 horas. Se você não pediu a inscrição, ignore esta mensagem."
	var out bytes.Buffer
	t := template.Must(template.New("confirmation").Parse(`<h1>Confirme sua inscrição</h1><p>Até cinco destaques da semana, em português, às segundas às 9h de São Paulo.</p><p><a href="{{.}}">Confirmar inscrição</a></p><p>O link expira em 24 horas. Se você não pediu a inscrição, ignore esta mensagem.</p>`))
	if err := t.Execute(&out, link); err != nil {
		return Message{}, ErrInvalid
	}
	return Message{Key: key, To: email, Subject: "Confirme sua inscrição — Acelera News", HTML: out.String(), Text: text}, nil
}

func editionMessage(origin, email, key, token string, cutoff time.Time, stories []Story) (Message, error) {
	base, err := siteOrigin(origin)
	if err != nil || len(stories) < 1 || len(stories) > 5 {
		return Message{}, ErrInvalid
	}
	type item struct {
		Story
		ReadingURL string
	}
	view := struct {
		Stories     []item
		Unsubscribe string
		Date        string
	}{Unsubscribe: base + "/newsletter/unsubscribe#token=" + token, Date: cutoff.In(mustZone()).Format("02/01/2006")}
	var text strings.Builder
	fmt.Fprintf(&text, "Acelera News — destaques da semana, %s\n\n", view.Date)
	for _, story := range stories {
		if !validStory(story) {
			return Message{}, ErrInvalid
		}
		link := base + fmt.Sprintf("/articles/%d", story.ID)
		view.Stories = append(view.Stories, item{story, link})
		label := ""
		if story.Translated {
			label = " (Tradução por IA)"
		}
		fmt.Fprintf(&text, "%s\n%s%s\nFonte: %s\nLer no site: %s\nFonte original: %s\n\n", story.Title, story.Summary, label, story.SourceName, link, story.OriginalURL)
	}
	fmt.Fprintf(&text, "Você recebe esta edição porque confirmou sua inscrição.\nCancelar inscrição: %s\n", view.Unsubscribe)
	const body = `<h1>Acelera News</h1><p>Destaques da semana · {{.Date}}</p>{{range .Stories}}<article><h2><a href="{{.ReadingURL}}">{{.Title}}</a></h2><p>{{.Summary}}</p>{{if .Translated}}<p>Tradução por IA</p>{{end}}<p>Fonte: {{.SourceName}} · <a href="{{.OriginalURL}}">Fonte original</a></p></article>{{end}}<hr><p>Você recebe esta edição porque confirmou sua inscrição.</p><p><a href="{{.Unsubscribe}}">Cancelar inscrição</a></p>`
	var html bytes.Buffer
	if err := template.Must(template.New("edition").Parse(body)).Execute(&html, view); err != nil {
		return Message{}, ErrInvalid
	}
	return Message{Key: key, To: email, Subject: "Os destaques da semana — Acelera News", HTML: html.String(), Text: text.String()}, nil
}

func mustZone() *time.Location { zone, _ := time.LoadLocation("America/Sao_Paulo"); return zone }

func validStory(s Story) bool {
	if s.ID < 1 || s.Version < 1 || s.Hash == ([32]byte{}) {
		return false
	}
	for _, field := range []struct {
		text  string
		limit int
	}{{s.Title, 500}, {s.Summary, 4000}, {s.SourceName, 256}, {s.OriginalURL, 4096}} {
		if !utf8.ValidString(field.text) || strings.TrimSpace(field.text) == "" || utf8.RuneCountInString(field.text) > field.limit || strings.ContainsRune(field.text, 0) {
			return false
		}
	}
	u, err := url.Parse(s.OriginalURL)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}
