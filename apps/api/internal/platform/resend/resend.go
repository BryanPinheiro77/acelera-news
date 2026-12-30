// Package resend implements a single-attempt mail transport. New stays
// disabled; NewProduction enables it for a configured newsletter (ADR 0053).
package resend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/accounts"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/newsletterdelivery"
)

var ErrTransport = errors.New("newsletter mail outcome unknown")
var uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
var keyPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

type Client struct {
	key, from, endpoint string
	http                *http.Client
	enabled             bool
}

func New(key, from string) *Client {
	return &Client{key: key, from: from, endpoint: "https://api.resend.com/emails", http: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// NewProduction returns an enabled client. Only the API and the worker call it,
// after newsletterdelivery.LoadConfig accepted the configuration.
func NewProduction(key, from string) *Client {
	c := New(key, from)
	c.enabled = true
	return c
}

func (c *Client) Send(ctx context.Context, m newsletterdelivery.Message) (newsletterdelivery.Receipt, error) {
	if c == nil || !c.enabled {
		return newsletterdelivery.Receipt{}, newsletterdelivery.ErrDisabled
	}
	if !keyPattern.MatchString(m.Key) || strings.ContainsAny(c.key, "\r\n") || c.key == "" || len(c.key) > 1024 {
		return newsletterdelivery.Receipt{}, newsletterdelivery.ErrInvalid
	}
	if _, err := mail.ParseAddress(c.from); err != nil {
		return newsletterdelivery.Receipt{}, newsletterdelivery.ErrInvalid
	}
	if email, err := newsletterdelivery.NormalizeEmail(m.To); err != nil || email != m.To || len(m.HTML) > 128<<10 || len(m.Text) > 128<<10 || len(m.Subject) > 256 || strings.ContainsAny(m.Subject, "\r\n") {
		return newsletterdelivery.Receipt{}, newsletterdelivery.ErrInvalid
	}
	body, err := json.Marshal(struct {
		From    string   `json:"from"`
		To      []string `json:"to"`
		Subject string   `json:"subject"`
		HTML    string   `json:"html"`
		Text    string   `json:"text"`
	}{c.from, []string{m.To}, m.Subject, m.HTML, m.Text})
	if err != nil {
		return newsletterdelivery.Receipt{}, newsletterdelivery.ErrInvalid
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return newsletterdelivery.Receipt{}, ErrTransport
	}
	request.Header.Set("Authorization", "Bearer "+c.key)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", m.Key)
	response, err := c.http.Do(request)
	if err != nil {
		return newsletterdelivery.Receipt{}, errors.Join(ErrTransport, ctx.Err())
	}
	defer response.Body.Close()
	// The response/error body may echo an address or credential. Never expose it.
	if response.StatusCode == 400 || response.StatusCode == 401 || response.StatusCode == 403 || response.StatusCode == 422 {
		return newsletterdelivery.Receipt{Rejected: true}, nil
	}
	if response.StatusCode != 200 && response.StatusCode != 201 {
		return newsletterdelivery.Receipt{}, ErrTransport
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, 4097))
	if err != nil || len(raw) > 4096 {
		return newsletterdelivery.Receipt{}, ErrTransport
	}
	var receipt struct {
		ID string `json:"id"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&receipt) != nil || !uuid.MatchString(receipt.ID) || decoder.Decode(new(any)) != io.EOF {
		return newsletterdelivery.Receipt{}, ErrTransport
	}
	return newsletterdelivery.Receipt{ID: receipt.ID}, nil
}

// SendAccountMail makes the client an accounts.Transport (#234). A message the
// client itself refuses as invalid is final, like a provider rejection.
func (c *Client) SendAccountMail(ctx context.Context, m accounts.Mail) (bool, error) {
	receipt, err := c.Send(ctx, newsletterdelivery.Message{Key: m.Key, To: m.To, Subject: m.Subject, HTML: m.HTML, Text: m.Text})
	if errors.Is(err, newsletterdelivery.ErrInvalid) {
		return true, nil
	}
	return receipt.Rejected, err
}
