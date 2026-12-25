package check

import (
	"context"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

// stepNames lists the steps a result has timings for.
func stepNames(result Result) []string {
	var names []string
	for _, timing := range result.Timings {
		names = append(names, timing.StepName)
	}
	return names
}

// TestCheck checks servers started by the test, on this machine, and
// expects each failure in the step where it happens.
func TestCheck(t *testing.T) {
	healthy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer healthy.Close()
	secure := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer secure.Close()
	failing := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusInternalServerError)
	}))
	defer failing.Close()
	hinting := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusEarlyHints) // an interim answer first
		writer.WriteHeader(http.StatusInternalServerError)
	}))
	defer hinting.Close()
	silent := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		<-request.Context().Done() // accepts the request, never answers
	}))
	defer silent.Close()

	// A port nobody listens on: open one, note it, close it.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	refused := "http://" + listener.Addr().String()
	listener.Close()

	// "localhost" needs a DNS step, answered from the hosts file, so
	// the test needs no network.
	byName := strings.Replace(healthy.URL, "127.0.0.1", "localhost", 1)

	// Trust the certificate of the test's TLS server, and only that one.
	trusted := x509.NewCertPool()
	trusted.AddCert(secure.Certificate())
	checker := Checker{TrustedCertificates: trusted}

	tests := []struct {
		name       string
		checker    Checker
		url        string
		wantUp     bool
		wantRan    []string
		wantFailed string
		wantReason string
	}{
		{"up", checker, healthy.URL, true, []string{"tcp", "http"}, "", ""},
		{"up by name", checker, byName, true, []string{"dns", "tcp", "http"}, "", ""},
		{"up over TLS", checker, secure.URL, true, []string{"tcp", "tls", "http"}, "", ""},
		{"untrusted certificate", Checker{TrustedCertificates: x509.NewCertPool()}, secure.URL, false,
			[]string{"tcp", "tls"}, "tls", "x509: certificate signed by unknown authority"},
		{"server error", checker, failing.URL, false, []string{"tcp", "http"}, "http", "500 Internal Server Error"},
		{"early hints, then an error", checker, hinting.URL, false, []string{"tcp", "http"}, "http", "500 Internal Server Error"},
		{"silent server", checker, silent.URL, false, []string{"tcp", "http"}, "http", "timed out"},
		{"connection refused", checker, refused, false, []string{"tcp"}, "tcp", "connect: connection refused"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			target, err := url.Parse(test.url)
			if err != nil {
				t.Fatal(err)
			}
			// Long enough for a TLS handshake on a busy machine, short
			// enough to keep the silent server's case quick.
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			result := test.checker.Check(ctx, target)
			if result.Up != test.wantUp || result.FailedStep != test.wantFailed || !slices.Equal(stepNames(result), test.wantRan) {
				t.Errorf("got up %v, ran %v, failed %q (%s); want up %v, ran %v, failed %q",
					result.Up, stepNames(result), result.FailedStep, result.Reason, test.wantUp, test.wantRan, test.wantFailed)
			}
			if result.Reason != test.wantReason {
				t.Errorf("reason %q, want %q", result.Reason, test.wantReason)
			}
		})
	}
}

// TestRedirectIsAnAnswer checks that a redirect counts as up and isn't
// followed: a check measures one request.
func TestRedirectIsAnAnswer(t *testing.T) {
	moved := httptest.NewServer(http.RedirectHandler("http://example.invalid/", http.StatusMovedPermanently))
	defer moved.Close()
	target, _ := url.Parse(moved.URL)
	result := Checker{}.Check(t.Context(), target)
	if !result.Up || result.StatusCode != http.StatusMovedPermanently {
		t.Errorf("got up %v, status %d (%s), want up with 301", result.Up, result.StatusCode, result.Reason)
	}
}

// TestPasswordHidden checks that a URL's password never reaches the
// result, which gets printed.
func TestPasswordHidden(t *testing.T) {
	healthy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer healthy.Close()
	target, _ := url.Parse(strings.Replace(healthy.URL, "http://", "http://admin:secret@", 1))
	if result := (Checker{}).Check(t.Context(), target); strings.Contains(result.URL, "secret") {
		t.Errorf("the result shows the password: %s", result.URL)
	}
}
