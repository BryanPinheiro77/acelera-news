package evidenceretrieval

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/pdftext"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

var (
	errDestination = errors.New("evidence connection destination refused")
	errFetch       = errors.New("evidence request failed")
	errResponse    = errors.New("unsupported evidence response")
	errBodyLimit   = errors.New("evidence response exceeds byte limit")
)

// directFetcher remains private until a caller, a source rights policy and
// production limits are approved. Test instances replace DNS and socket I/O.
type directFetcher struct {
	timeout    time.Duration
	maxBytes   int64
	allowFetch func(sources.EvidenceTarget) bool
	lookup     func(context.Context, string, string) ([]netip.Addr, error)
	dial       func(context.Context, string, string) (net.Conn, error)
	tlsConfig  *tls.Config
	// pdf makes the fetcher read PDF files (ADR 0065) instead of UTF-8 text,
	// up to pdftext.MaxPDFBytes.
	pdf bool
}

type directDocument struct {
	observation Observation
	mediaType   string
	body        string
	// cookies the response set, sent back only to the same host by a caller
	// that needs a session (SBC PDF downloads).
	cookies []*http.Cookie
}

// requestOptions carry what a two-step download sends with its second
// request: the session cookies and the page it came from.
type requestOptions struct {
	cookies []*http.Cookie
	referer string
}

// maxCookies bounds the cookies sent back from one response.
const maxCookies = 8

func newDirectFetcher(timeout time.Duration, maxBytes int64, allowFetch func(sources.EvidenceTarget) bool) directFetcher {
	dialer := &net.Dialer{}
	return directFetcher{
		timeout: timeout, maxBytes: maxBytes, allowFetch: allowFetch,
		lookup: net.DefaultResolver.LookupNetIP, dial: dialer.DialContext,
	}
}

func (f directFetcher) fetch(ctx context.Context, project, rawURL string) (directDocument, error) {
	return f.get(ctx, project, rawURL, requestOptions{})
}

func (f directFetcher) get(ctx context.Context, project, rawURL string, options requestOptions) (directDocument, error) {
	limit := int64(2 << 20)
	if f.pdf {
		limit = pdftext.MaxPDFBytes
	}
	if f.timeout <= 0 || f.timeout > 15*time.Second || f.maxBytes <= 0 || f.maxBytes > limit ||
		f.lookup == nil || f.dial == nil {
		return directDocument{}, ErrPolicy
	}
	target, err := targetFor(project, rawURL)
	if err != nil {
		return directDocument{}, ErrLocation
	}
	if f.allowFetch == nil || !f.allowFetch(target) {
		return directDocument{}, ErrPermission
	}
	// Every direct read of arXiv (papers, evidence, story links) waits its
	// turn, before the request timeout starts (ADR 0064).
	if g := hostGate(target.URL); g != nil {
		if err := g.wait(ctx); err != nil {
			return directDocument{}, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, f.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.URL, nil)
	if err != nil {
		return directDocument{}, ErrLocation
	}
	req.Header.Set("Accept", "text/html, text/plain, text/markdown")
	if f.pdf {
		req.Header.Set("Accept", "application/pdf")
	}
	if options.referer != "" {
		req.Header.Set("Referer", options.referer)
	}
	for _, cookie := range options.cookies[:min(len(options.cookies), maxCookies)] {
		req.AddCookie(&http.Cookie{Name: cookie.Name, Value: cookie.Value})
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "AceleraNews/0.1 (+https://github.com/BryanPinheiro77/acelera-news)")

	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	transport := &http.Transport{
		DialContext: f.dialTarget(ctx, req.URL.Hostname()), TLSClientConfig: f.tlsConfig,
		Protocols: protocols, DisableKeepAlives: true, DisableCompression: true,
		MaxResponseHeaderBytes: 32 << 10,
	}
	defer transport.CloseIdleConnections()
	client := http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := client.Do(req)
	if err != nil {
		return directDocument{}, fetchError(ctx, err)
	}
	defer res.Body.Close()
	// A response can race with cancellation; report the cancellation, not the
	// incomplete response it produced.
	if err := ctx.Err(); err != nil {
		return directDocument{}, err
	}
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		return directDocument{}, redirectError{location: res.Header.Get("Location")}
	}
	if res.StatusCode != http.StatusOK || res.Request == nil || res.Request.URL.String() != target.URL {
		return directDocument{}, errResponse
	}
	mediaType, params, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	charset := strings.ToLower(params["charset"])
	encoding := strings.ToLower(res.Header.Get("Content-Encoding"))
	text := mediaType == "text/html" || mediaType == "text/plain" || mediaType == "text/markdown"
	if err != nil || (f.pdf && mediaType != "application/pdf") || (!f.pdf && (!text || (charset != "" && charset != "utf-8"))) ||
		(encoding != "" && encoding != "identity" && encoding != "gzip") {
		return directDocument{}, errResponse
	}
	if res.ContentLength > f.maxBytes {
		return directDocument{}, errBodyLimit
	}
	// Some servers send gzip despite "Accept-Encoding: identity". The byte
	// limit applies to the decompressed text, so a small compressed body
	// cannot expand past it.
	var reader io.Reader = res.Body
	if encoding == "gzip" {
		unzipped, err := gzip.NewReader(res.Body)
		if err != nil {
			// Waiting for the gzip header can end in cancellation; report
			// that, not a malformed response.
			if ctxErr := ctx.Err(); ctxErr != nil {
				return directDocument{}, ctxErr
			}
			return directDocument{}, errResponse
		}
		defer unzipped.Close()
		reader = unzipped
	}
	body, err := io.ReadAll(io.LimitReader(reader, f.maxBytes+1))
	if err != nil {
		return directDocument{}, fetchError(ctx, err)
	}
	if err := ctx.Err(); err != nil {
		return directDocument{}, err
	}
	if len(body) > int(f.maxBytes) {
		return directDocument{}, errBodyLimit
	}
	if f.pdf && !bytes.HasPrefix(body, []byte("%PDF-")) {
		return directDocument{}, errResponse
	}
	if !f.pdf && (!utf8.Valid(body) || strings.TrimSpace(string(body)) == "") {
		return directDocument{}, errResponse
	}
	modified, _ := http.ParseTime(res.Header.Get("Last-Modified"))
	return directDocument{
		observation: Observation{
			Origin: DirectOrigin, RequestedURL: target.URL, FinalURL: res.Request.URL.String(),
			ObservedAt: time.Now().UTC(), ModifiedAt: modified.UTC(),
		},
		mediaType: mediaType,
		body:      string(body),
		cookies:   res.Cookies(),
	}, nil
}

// redirectError is ErrRedirect with the refused Location, kept so a story
// fetch can recognize the trailing-slash form of its own URL. The location is
// never followed.
type redirectError struct{ location string }

func (redirectError) Error() string        { return ErrRedirect.Error() }
func (redirectError) Is(target error) bool { return target == ErrRedirect }

func fetchError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, errDestination) {
		return errDestination
	}
	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() {
		return context.DeadlineExceeded
	}
	return errFetch
}

func (f directFetcher) dialTarget(ctx context.Context, expectedHost string) func(context.Context, string, string) (net.Conn, error) {
	// The standard Transport may detach dial cancellation for connection reuse.
	// This single-request transport uses the original bounded context instead.
	return func(_ context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil || network != "tcp" || host != expectedHost || port != "443" {
			return nil, errDestination
		}
		addresses, err := f.lookup(ctx, "ip", host+".")
		if err != nil || len(addresses) == 0 || len(addresses) > 32 {
			return nil, errDestination
		}
		for _, ip := range addresses {
			if !publicDestination(ip) {
				return nil, errDestination
			}
		}
		// Dial the validated literal. The HTTP target still supplies the Host
		// header and the hostname verified by TLS.
		conn, err := f.dial(ctx, "tcp", net.JoinHostPort(addresses[0].Unmap().String(), port))
		if err != nil {
			return nil, err
		}
		deadline, _ := ctx.Deadline()
		if err := conn.SetDeadline(deadline); err != nil {
			conn.Close()
			return nil, err
		}
		return conn, nil
	}
}

// Reject special-purpose ranges conservatively. The deployment also needs
// outbound network controls appropriate to its routing and DNS configuration.
var excludedDestinations = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("168.63.129.16/32"), // Azure platform virtual IP.
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.31.196.0/24"),
	netip.MustParsePrefix("192.52.193.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("192.175.48.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("2620:4f:8000::/48"),
	netip.MustParsePrefix("3fff::/20"),
}

var globalIPv6 = netip.MustParsePrefix("2000::/3")

func publicDestination(ip netip.Addr) bool {
	if ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || (ip.Is6() && !globalIPv6.Contains(ip)) {
		return false
	}
	for _, prefix := range excludedDestinations {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}
