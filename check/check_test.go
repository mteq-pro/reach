package check

import (
	"context"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"
)

// fakeStep does no work: it returns err, or skips when not needed.
type fakeStep struct {
	name   string
	needed bool
	err    error
}

func (step fakeStep) Name() string                        { return step.name }
func (step fakeStep) Needed(*Attempt) bool                { return step.needed }
func (step fakeStep) Run(context.Context, *Attempt) error { return step.err }

// stepNames lists the steps a result has timings for.
func stepNames(result Result) []string {
	var names []string
	for _, timing := range result.Timings {
		names = append(names, timing.StepName)
	}
	return names
}

func TestChecker(t *testing.T) {
	refused := errors.New("refused")
	tests := []struct {
		name       string
		steps      []Step
		wantUp     bool
		wantRan    []string
		wantFailed string
	}{
		{"every step passes",
			[]Step{fakeStep{"a", true, nil}, fakeStep{"b", true, nil}},
			true, []string{"a", "b"}, ""},
		{"stops at the first failure",
			[]Step{fakeStep{"a", true, nil}, fakeStep{"b", true, refused}, fakeStep{"c", true, nil}},
			false, []string{"a", "b"}, "b"},
		{"skips a step that isn't needed",
			[]Step{fakeStep{"a", true, nil}, fakeStep{"b", false, refused}, fakeStep{"c", true, nil}},
			true, []string{"a", "c"}, ""},
		{"no step: not up", nil, false, nil, ""},
	}
	target, _ := url.Parse("https://example.com")
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := NewChecker(test.steps...).Check(t.Context(), target)
			if result.Up != test.wantUp || result.FailedStep != test.wantFailed || !slices.Equal(stepNames(result), test.wantRan) {
				t.Errorf("got up %v, ran %v, failed %q; want up %v, ran %v, failed %q",
					result.Up, stepNames(result), result.FailedStep, test.wantUp, test.wantRan, test.wantFailed)
			}
		})
	}
}

// TestSteps runs the four real steps against servers started by the
// test, on 127.0.0.1, so DNSLookup is never needed.
func TestSteps(t *testing.T) {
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

	// Trust the certificate of the test's TLS server, and only that one.
	trusted := x509.NewCertPool()
	trusted.AddCert(secure.Certificate())
	checker := NewChecker(DNSLookup{}, TCPConnect{}, TLSHandshake{TrustedCertificates: trusted}, HTTPRequest{})

	tests := []struct {
		name       string
		url        string
		wantUp     bool
		wantRan    []string
		wantFailed string
		wantReason string
	}{
		{"up", healthy.URL, true, []string{"tcp", "http"}, "", ""},
		{"up over TLS", secure.URL, true, []string{"tcp", "tls", "http"}, "", ""},
		{"server error", failing.URL, false, []string{"tcp", "http"}, "http", "500 Internal Server Error"},
		{"early hints, then an error", hinting.URL, false, []string{"tcp", "http"}, "http", "500 Internal Server Error"},
		{"silent server", silent.URL, false, []string{"tcp", "http"}, "http", "timed out"},
		{"connection refused", refused, false, []string{"tcp"}, "tcp", "connect: connection refused"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			target, err := url.Parse(test.url)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
			defer cancel()
			result := checker.Check(ctx, target)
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

// TestWrongOrder runs steps without the ones they depend on: each
// must fail with a reason, never crash the program.
func TestWrongOrder(t *testing.T) {
	tests := []struct {
		name       string
		steps      []Step
		wantFailed string
		wantReason string
	}{
		{"no lookup before TCPConnect", []Step{TCPConnect{}, HTTPRequest{}}, "tcp", "no address to connect to"},
		{"no connection before TLSHandshake", []Step{TLSHandshake{}, HTTPRequest{}}, "tls", "no connection to use"},
		{"no connection before HTTPRequest", []Step{HTTPRequest{}}, "http", "no connection to use"},
	}
	target, _ := url.Parse("https://example.invalid")
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := NewChecker(test.steps...).Check(t.Context(), target)
			if result.FailedStep != test.wantFailed || result.Reason != test.wantReason {
				t.Errorf("failed %q (%s), want %q (%s)", result.FailedStep, result.Reason, test.wantFailed, test.wantReason)
			}
		})
	}
}
