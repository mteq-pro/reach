// Package check tells whether a web service answers, and times the
// four steps of the request: DNS, TCP, TLS and HTTP. The request is an
// ordinary one from Go's HTTP client, which dials, negotiates and
// reads the way any Go program would. The package only watches it,
// through net/http/httptrace, and names the step where it broke.
package check

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"time"
)

// Result is what one check found.
type Result struct {
	URL        string // with any password in it hidden
	CheckedAt  time.Time
	Up         bool
	StatusCode int      // 0 if no answer came
	Timings    []Timing // the steps that ran, in order, the failed one last
	FailedStep string   // the name of the step that failed, empty when Up
	Reason     string   // why it failed
}

// Timing is how long one step took.
type Timing struct {
	StepName string
	Took     time.Duration
}

// Checker checks web services. Its zero value is ready to use and
// trusts the system's certificates.
type Checker struct {
	TrustedCertificates *x509.CertPool // only for tests and private servers: nil means the system's
}

// Check sends one GET to target and times its steps. It never returns
// an error: a service that's down is a result like any other, with
// the step that failed. ctx carries the time limit and the
// cancellation.
func (checker Checker) Check(ctx context.Context, target *url.URL) Result {
	checkedAt := time.Now()
	clock := newStepClock()
	statusCode, err := checker.send(httptrace.WithClientTrace(ctx, clock.trace()), target)
	result := Result{
		URL:        target.Redacted(),
		CheckedAt:  checkedAt,
		Up:         err == nil,
		StatusCode: statusCode,
		Timings:    clock.timings(),
	}
	if err != nil {
		result.FailedStep, result.Reason = clock.failedStep(), reason(ctx, err)
	}
	return result
}

// client returns a new HTTP client for one check. Keep-alive is off,
// so no check reuses another's connection and every step runs and is
// timed. A shared transport would then have nothing to reuse, and one
// per check costs a few allocations next to a network round trip.
func (checker Checker) client() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			DisableKeepAlives: true,
			ForceAttemptHTTP2: true, // a custom TLS configuration turns HTTP/2 off unless asked for
			TLSClientConfig:   &tls.Config{RootCAs: checker.TrustedCertificates},
			// No Proxy: the check measures the way to the service, not to a proxy.
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse // a redirect is an answer: don't follow it
		},
	}
}

// send makes the request and returns the status of the answer. A 5xx
// status is an error, because the server answered that it's broken. A
// 404 or a redirect isn't: the server answered.
func (checker Checker) send(ctx context.Context, target *url.URL) (int, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return 0, err
	}
	response, err := checker.client().Do(request)
	if err != nil {
		return 0, err
	}
	response.Body.Close() // the status is enough: the body is never read
	if response.StatusCode >= 500 {
		return response.StatusCode, errors.New(response.Status)
	}
	return response.StatusCode, nil
}

// reason shortens an error to what a person needs to read.
func reason(ctx context.Context, err error) string {
	if ctx.Err() != nil {
		err = ctx.Err() // the deadline or Ctrl-C stopped the check: say that, not how it broke
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timed out"
	}
	if urlError, found := errors.AsType[*url.Error](err); found {
		err = urlError.Err // drop the `Get "https://...":` the client puts in front
	}
	if dnsError, found := errors.AsType[*net.DNSError](err); found {
		return dnsError.Err // "no such host"
	}
	if certificateError, found := errors.AsType[*tls.CertificateVerificationError](err); found {
		return certificateError.Err.Error() // "x509: certificate has expired or is not yet valid: ..."
	}
	if networkError, found := errors.AsType[*net.OpError](err); found {
		return networkError.Err.Error() // "connect: connection refused", "read: connection reset by peer"
	}
	return err.Error()
}
