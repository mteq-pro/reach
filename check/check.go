// Package check tells whether a web service answers, one step at a
// time. A Checker runs the steps it's given, in order, and times each
// one. It knows none of them, so a new kind of step is a new type,
// and Checker doesn't change.
package check

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"time"
)

// A Step is one stage of a check, such as the DNS lookup or the TLS
// handshake. It reads what the earlier steps left in the attempt and
// adds its own part.
type Step interface {
	Name() string                                    // "dns", as printed in the results
	Needed(attempt *Attempt) bool                    // false when this target skips the step
	Run(ctx context.Context, attempt *Attempt) error // does the step, or says why it failed
}

// Attempt is what the steps of one check share.
type Attempt struct {
	Target     *url.URL
	Addresses  []netip.Addr // the server's addresses, found by DNSLookup
	Connection net.Conn     // opened by TCPConnect, encrypted by TLSHandshake
	StatusCode int          // the status of the answer, read by HTTPRequest
}

// Result is what one check found.
type Result struct {
	URL        string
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

// Checker runs the same steps on every target it checks.
type Checker struct {
	steps []Step // unexported: only NewChecker sets the list
}

// NewChecker returns a Checker that runs steps in the order given. It
// keeps a copy, so the caller can't change the list afterwards.
func NewChecker(steps ...Step) Checker {
	return Checker{steps: slices.Clone(steps)}
}

// Check runs the needed steps on target, in order, until one fails.
// It never returns an error: a service that's down is a result like
// any other, with the step that failed. ctx carries the time limit
// and the cancellation, and every step obeys it.
func (checker Checker) Check(ctx context.Context, target *url.URL) Result {
	result := Result{URL: target.String(), CheckedAt: time.Now()}
	attempt := newAttempt(target)
	defer attempt.close()

	for _, step := range checker.steps {
		if !step.Needed(attempt) {
			continue
		}
		startedAt := time.Now()
		err := step.Run(ctx, attempt)
		result.Timings = append(result.Timings, Timing{StepName: step.Name(), Took: time.Since(startedAt)})
		if err != nil {
			if ctx.Err() != nil {
				err = ctx.Err() // the deadline or Ctrl-C stopped the step: say that, not how it broke
			}
			result.FailedStep, result.Reason = step.Name(), reason(err)
			break
		}
	}
	result.StatusCode = attempt.StatusCode
	result.Up = result.FailedStep == ""
	return result
}

// newAttempt starts an attempt on target. A target given as an IP
// address already has its address, so it needs no DNS lookup.
func newAttempt(target *url.URL) *Attempt {
	attempt := &Attempt{Target: target}
	if address, err := netip.ParseAddr(target.Hostname()); err == nil {
		attempt.Addresses = []netip.Addr{address}
	}
	return attempt
}

// close closes the connection the steps opened, if they opened one.
func (attempt *Attempt) close() {
	if attempt.Connection != nil {
		attempt.Connection.Close()
	}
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
