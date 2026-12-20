package main

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"sync"
	"time"
)

// Step is one stage of a request.
type Step string

// The four steps, in the order they happen.
const (
	DNS  Step = "dns"  // find the server's address from its name
	TCP  Step = "tcp"  // open a connection to that address
	TLS  Step = "tls"  // agree on encryption (https only)
	HTTP Step = "http" // send the request, wait for the first byte of the answer
)

// Timing is how long one step took.
type Timing struct {
	Step Step
	Took time.Duration
}

// Result is what one check found.
type Result struct {
	URL     string
	At      time.Time // when the check started
	Up      bool
	Status  int      // the HTTP status code, 0 if no answer came
	Timings []Timing // the steps that finished, in order
	Failed  Step     // the step that failed, empty when Up
	Reason  string   // why it failed
}

// Check sends one GET request to target and times each step. It
// never returns an error: a service that's down is a result like any
// other, with the step that failed. ctx carries the time limit and
// the cancellation: when either fires, the request stops.
func Check(ctx context.Context, client *http.Client, target *url.URL) Result {
	result := Result{URL: target.String(), At: time.Now()}
	trace := &tracer{startedAt: result.At, finishedAt: map[Step]time.Duration{}}
	ctx = httptrace.WithClientTrace(ctx, trace.hooks())

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		result.Failed, result.Reason = HTTP, err.Error()
		return result
	}
	response, err := client.Do(request)
	if err == nil {
		result.Status = response.StatusCode
		response.Body.Close() // only the status matters, and an open body holds the connection
	}

	trace.lock.Lock() // a late hook may still be writing
	result.Timings, result.Failed = measure(stepsFor(target), trace.finishedAt)
	trace.lock.Unlock()
	switch {
	case err != nil:
		if result.Failed == "" {
			result.Failed = HTTP
		}
		result.Reason = reason(err)
	case response.StatusCode >= 500:
		result.Failed, result.Reason = HTTP, response.Status
	default: // a 404 or a redirect still means the server answered
		result.Up = true
	}
	return result
}

// stepsFor lists the steps a request to target goes through: no DNS
// for an IP address, no TLS for plain http.
func stepsFor(target *url.URL) []Step {
	var steps []Step
	if net.ParseIP(target.Hostname()) == nil {
		steps = append(steps, DNS)
	}
	steps = append(steps, TCP)
	if target.Scheme == "https" {
		steps = append(steps, TLS)
	}
	return append(steps, HTTP)
}

// measure turns the moments each step finished (counted from the
// start) into how long each one took, and names the first expected
// step that never finished. It touches no network, so a test can
// feed it any case.
func measure(expected []Step, finishedAt map[Step]time.Duration) ([]Timing, Step) {
	var timings []Timing
	var previousStepEnd time.Duration
	for _, step := range expected {
		stepEnd, finished := finishedAt[step]
		if !finished {
			return timings, step
		}
		timings = append(timings, Timing{Step: step, Took: stepEnd - previousStepEnd})
		previousStepEnd = stepEnd
	}
	return timings, ""
}

// reason shortens an error to what a person needs to read.
func reason(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "timed out"
	}
	if dnsError, found := errors.AsType[*net.DNSError](err); found {
		return dnsError.Err // "no such host"
	}
	if networkError, found := errors.AsType[*net.OpError](err); found {
		return networkError.Err.Error() // "connect: connection refused"
	}
	if certificateError, found := errors.AsType[*tls.CertificateVerificationError](err); found {
		return certificateError.Err.Error() // "x509: certificate has expired..."
	}
	return err.Error()
}

// tracer records when each step finishes. Go's HTTP client may call
// its hooks from several goroutines at once, so lock guards
// finishedAt.
type tracer struct {
	lock       sync.Mutex
	startedAt  time.Time
	finishedAt map[Step]time.Duration
}

// mark records the first time a step finishes without an error.
func (trace *tracer) mark(step Step, err error) {
	trace.lock.Lock()
	defer trace.lock.Unlock()
	_, alreadyFinished := trace.finishedAt[step]
	if err == nil && !alreadyFinished {
		trace.finishedAt[step] = time.Since(trace.startedAt)
	}
}

// hooks connects the tracer to the events of Go's HTTP client.
func (trace *tracer) hooks() *httptrace.ClientTrace {
	return &httptrace.ClientTrace{
		DNSDone:              func(lookup httptrace.DNSDoneInfo) { trace.mark(DNS, lookup.Err) },
		ConnectDone:          func(_, _ string, err error) { trace.mark(TCP, err) },
		TLSHandshakeDone:     func(_ tls.ConnectionState, err error) { trace.mark(TLS, err) },
		GotFirstResponseByte: func() { trace.mark(HTTP, nil) },
	}
}
