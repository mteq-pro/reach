package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"
)

func TestMeasure(t *testing.T) {
	millisecond := time.Millisecond
	tests := []struct {
		name       string
		expected   []Step
		finishedAt map[Step]time.Duration
		wantTook   []time.Duration
		wantFailed Step
	}{
		{"all four steps", []Step{DNS, TCP, TLS, HTTP},
			map[Step]time.Duration{DNS: 10 * millisecond, TCP: 30 * millisecond, TLS: 70 * millisecond, HTTP: 100 * millisecond},
			[]time.Duration{10 * millisecond, 20 * millisecond, 40 * millisecond, 30 * millisecond}, ""},
		{"connection refused", []Step{DNS, TCP, HTTP},
			map[Step]time.Duration{DNS: 10 * millisecond},
			[]time.Duration{10 * millisecond}, TCP},
		{"DNS failed", []Step{DNS, TCP, HTTP},
			map[Step]time.Duration{},
			nil, DNS},
		{"silent server", []Step{TCP, HTTP},
			map[Step]time.Duration{TCP: 5 * millisecond},
			[]time.Duration{5 * millisecond}, HTTP},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			timings, failed := measure(test.expected, test.finishedAt)
			var took []time.Duration
			for _, timing := range timings {
				took = append(took, timing.Took)
			}
			if !slices.Equal(took, test.wantTook) || failed != test.wantFailed {
				t.Errorf("got %v, failed %q; want %v, failed %q", took, failed, test.wantTook, test.wantFailed)
			}
		})
	}
}

// check runs Check against a URL with the same client settings as run.
func check(t *testing.T, client *http.Client, rawURL string, timeout time.Duration) Result {
	t.Helper()
	target, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	client.Transport.(*http.Transport).DisableKeepAlives = true
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()
	return Check(ctx, client, target)
}

// stepsOf lists the steps a result has timings for.
func stepsOf(result Result) []Step {
	var steps []Step
	for _, timing := range result.Timings {
		steps = append(steps, timing.Step)
	}
	return steps
}

func TestCheck(t *testing.T) {
	healthy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer healthy.Close()
	secure := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer secure.Close()
	failing := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusInternalServerError)
	}))
	defer failing.Close()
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

	tests := []struct {
		name       string
		client     *http.Client
		url        string
		wantUp     bool
		wantSteps  []Step
		wantFailed Step
		wantReason string
	}{
		{"up", healthy.Client(), healthy.URL, true, []Step{TCP, HTTP}, "", ""},
		{"up over TLS", secure.Client(), secure.URL, true, []Step{TCP, TLS, HTTP}, "", ""},
		{"server error", failing.Client(), failing.URL, false, []Step{TCP, HTTP}, HTTP, "500 Internal Server Error"},
		{"silent server", silent.Client(), silent.URL, false, []Step{TCP}, HTTP, "timed out"},
		{"connection refused", healthy.Client(), refused, false, nil, TCP, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := check(t, test.client, test.url, 200*time.Millisecond)
			if result.Up != test.wantUp || result.Failed != test.wantFailed || !slices.Equal(stepsOf(result), test.wantSteps) {
				t.Errorf("got up %v, steps %v, failed %q (%s); want up %v, steps %v, failed %q",
					result.Up, stepsOf(result), result.Failed, result.Reason, test.wantUp, test.wantSteps, test.wantFailed)
			}
			if test.wantReason != "" && result.Reason != test.wantReason {
				t.Errorf("reason %q, want %q", result.Reason, test.wantReason)
			}
		})
	}
}
