package evidenceretrieval

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

func directFixture(t *testing.T, handler http.HandlerFunc) directFetcher {
	t.Helper()
	return directFixtureHosts(t, []string{"go.dev"}, handler)
}

// directFixtureHosts serves handler for every host in hosts, which resolve to
// one public address and share one trusted certificate.
func directFixtureHosts(t *testing.T, hosts []string, handler http.HandlerFunc) directFetcher {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{
		SerialNumber: big.NewInt(1), DNSNames: hosts,
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, public, private)
	if err != nil {
		t.Fatal(err)
	}
	root, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(root)
	server := httptest.NewUnstartedServer(handler)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: private}}}
	server.StartTLS()
	t.Cleanup(server.Close)

	f := newDirectFetcher(time.Second, 1024, func(target sources.EvidenceTarget) bool {
		return target.URL == documentURL
	})
	f.tlsConfig = &tls.Config{RootCAs: roots}
	f.lookup = func(_ context.Context, network, host string) ([]netip.Addr, error) {
		if network != "ip" || !slices.Contains(hosts, strings.TrimSuffix(host, ".")) {
			t.Errorf("unexpected lookup: %s %s", network, host)
			return nil, errDestination
		}
		return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
	}
	f.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		if network != "tcp" || address != "93.184.216.34:443" {
			t.Errorf("unexpected dial: %s %s", network, address)
			return nil, errDestination
		}
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	return f
}

func TestDirectFixtureProducesAnObservedDocument(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	f := directFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Host != "go.dev" || r.URL.Path != "/doc/go1.26" || r.TLS.ServerName != "go.dev" {
			t.Errorf("unexpected fixture request: %s %s %s SNI=%s", r.Method, r.Host, r.URL.Path, r.TLS.ServerName)
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Last-Modified", "Sat, 12 Dec 2026 15:00:00 GMT")
		_, _ = w.Write([]byte(excerpt))
	})
	doc, err := f.fetch(t.Context(), "go", documentURL+"#section")
	if err != nil {
		t.Fatal(err)
	}
	if doc.body != excerpt || doc.mediaType != "text/plain" || doc.observation.ModifiedAt.IsZero() ||
		!doc.observation.PublishedAt.IsZero() {
		t.Fatalf("unexpected observed document: %+v", doc)
	}
	policy, _ := fixture()
	policy.Now = time.Now()
	snapshot, err := Capture(policy, "go", doc.observation, doc.body)
	if err != nil {
		t.Fatal(err)
	}
	if ref := snapshot.Reference(); ref.Requested.URL != documentURL || ref.Final.URL != documentURL {
		t.Fatalf("unexpected provenance: %+v", ref)
	}
}

func TestDirectFixtureRejectsResponsesWithoutAnObservation(t *testing.T) {
	for _, test := range []struct {
		name  string
		reply http.HandlerFunc
		want  error
	}{
		{"redirect", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/doc/go1.26" {
				t.Error("followed a redirect")
			}
			w.Header().Set("Location", "/doc/go1.25")
			w.WriteHeader(http.StatusFound)
		}, ErrRedirect},
		{"denied", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }, errResponse},
		{"unsupported media", func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Content-Type", "application/pdf") }, errResponse},
		{"invalid gzip body", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			w.Header().Set("Content-Encoding", "gzip")
		}, errResponse},
		{"other encoding", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			w.Header().Set("Content-Encoding", "br")
			_, _ = w.Write([]byte("text"))
		}, errResponse},
		{"gzip expanding past the limit", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(gzipped(t, strings.Repeat("a", 1025)))
		}, errBodyLimit},
		{"oversized stream", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.(http.Flusher).Flush()
			_, _ = w.Write([]byte(strings.Repeat("a", 1025)))
		}, errBodyLimit},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := directFixture(t, test.reply)
			doc, err := f.fetch(t.Context(), "go", documentURL)
			if !reflect.DeepEqual(doc, directDocument{}) || !errors.Is(err, test.want) {
				t.Fatalf("got %+v and %v; want empty document and %v", doc, err, test.want)
			}
		})
	}
}

func TestDirectFetcherRejectsBeforeSocketDial(t *testing.T) {
	for _, test := range []struct {
		name      string
		url       string
		permitted bool
		resolved  []netip.Addr
		want      error
	}{
		{"unadmitted location", "https://go.dev/", true, nil, ErrLocation},
		{"missing rights", documentURL, false, nil, ErrPermission},
		{"mixed public and local addresses", documentURL, true,
			[]netip.Addr{netip.MustParseAddr("93.184.216.34"), netip.IPv6Loopback()}, errDestination},
		{"non-public destination", documentURL, true, []netip.Addr{netip.MustParseAddr("169.254.1.1")}, errDestination},
		{"empty DNS answer", documentURL, true, nil, errDestination},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newDirectFetcher(time.Second, 1024, func(sources.EvidenceTarget) bool { return test.permitted })
			f.lookup = func(context.Context, string, string) ([]netip.Addr, error) {
				if test.want == ErrPermission || test.want == ErrLocation {
					t.Error("resolved a target before admission and rights checks")
				}
				return test.resolved, nil
			}
			f.dial = func(context.Context, string, string) (net.Conn, error) {
				t.Error("opened a socket for a denied destination")
				return nil, errDestination
			}
			doc, err := f.fetch(t.Context(), "go", test.url)
			if !reflect.DeepEqual(doc, directDocument{}) || !errors.Is(err, test.want) {
				t.Fatalf("got %+v and %v; want empty document and %v", doc, err, test.want)
			}
		})
	}
}

func TestDirectFetcherHonorsCancellationAndDeadline(t *testing.T) {
	started := make(chan struct{})
	f := directFixture(t, func(_ http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		select {
		case <-started:
		case <-ctx.Done():
		}
		cancel()
	}()
	if doc, err := f.fetch(ctx, "go", documentURL); !reflect.DeepEqual(doc, directDocument{}) || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled retrieval returned %+v, %v", doc, err)
	}

	f.timeout = 100 * time.Millisecond
	resolverDone := make(chan struct{})
	f.lookup = func(ctx context.Context, _, _ string) ([]netip.Addr, error) {
		defer close(resolverDone)
		if _, ok := ctx.Deadline(); !ok {
			t.Error("resolver did not inherit the request deadline")
			return nil, errDestination
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if doc, err := f.fetch(t.Context(), "go", documentURL); !reflect.DeepEqual(doc, directDocument{}) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expired retrieval returned %+v, %v", doc, err)
	}
	select {
	case <-resolverDone:
	case <-time.After(time.Second):
		t.Fatal("resolver did not exit after the request deadline")
	}
}

func TestDirectFetcherRequiresTrustedTLS(t *testing.T) {
	f := directFixture(t, func(http.ResponseWriter, *http.Request) {
		t.Error("sent HTTP to a peer without a trusted certificate")
	})
	f.tlsConfig = nil
	if doc, err := f.fetch(t.Context(), "go", documentURL); !reflect.DeepEqual(doc, directDocument{}) || !errors.Is(err, errFetch) {
		t.Fatalf("untrusted TLS returned %+v, %v", doc, err)
	}
}

func TestPublicDestination(t *testing.T) {
	for _, literal := range []string{"93.184.216.34", "2606:4700::1111"} {
		if !publicDestination(netip.MustParseAddr(literal)) {
			t.Errorf("public address %s was refused", literal)
		}
	}
	for _, literal := range []string{
		"10.0.0.1", "100.64.0.1", "127.0.0.1", "168.63.129.16",
		"169.254.1.1", "192.0.2.1", "198.18.0.1", "240.0.0.1",
		"::ffff:127.0.0.1", "fe80::1", "fd00::1", "2001:db8::1", "2002::1", "2606:4700::1111%en0",
	} {
		if publicDestination(netip.MustParseAddr(literal)) {
			t.Errorf("non-public address %s was accepted", literal)
		}
	}
}

func gzipped(t *testing.T, text string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write([]byte(text)); err != nil || w.Close() != nil {
		t.Fatal("gzip fixture")
	}
	return b.Bytes()
}

// Servers that ignore "Accept-Encoding: identity" still yield their text.
func TestDirectFetcherReadsGzipDespiteIdentity(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	f := directFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept-Encoding") != "identity" {
			t.Error("asked for compression")
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(gzipped(t, excerpt))
	})
	doc, err := f.fetch(t.Context(), "go", documentURL)
	if err != nil || doc.body != excerpt {
		t.Fatalf("got %q, %v", doc.body, err)
	}
}

// Cancellation while waiting for the gzip header is reported as such.
func TestDirectFetcherReportsCancellationDuringGzipHeader(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	ctx, cancel := context.WithCancel(t.Context())
	f := directFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write([]byte{0x1f})
		w.(http.Flusher).Flush()
		// Cancel only once the client holds the headers and waits inside
		// the gzip header read.
		time.AfterFunc(100*time.Millisecond, cancel)
		<-r.Context().Done()
	})
	if _, err := f.fetch(ctx, "go", documentURL); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}
