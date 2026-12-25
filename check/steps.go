package check

import (
	"crypto/tls"
	"net/http/httptrace"
	"sync"
	"time"
)

// stepOrder lists the steps of a request, in the order they happen.
var stepOrder = []string{"dns", "tcp", "tls", "http"}

// stepClock records when each step of one request starts and ends,
// from the hooks Go's HTTP client calls. Some hooks run on other
// goroutines, and at the same time when the client dials two of a
// server's addresses at once, so a lock guards the times.
type stepClock struct {
	lock      sync.Mutex
	startedAt map[string]time.Time
	endedAt   map[string]time.Time // only steps that succeeded
}

func newStepClock() *stepClock {
	return &stepClock{startedAt: map[string]time.Time{}, endedAt: map[string]time.Time{}}
}

// trace returns the hooks that feed the clock. A step the request
// doesn't need never starts: no DNS for an IP address, no TLS for
// http.
func (clock *stepClock) trace() *httptrace.ClientTrace {
	return &httptrace.ClientTrace{
		DNSStart:     func(httptrace.DNSStartInfo) { clock.start("dns") },
		DNSDone:      func(info httptrace.DNSDoneInfo) { clock.endIf("dns", info.Err == nil) },
		ConnectStart: func(string, string) { clock.start("tcp") },
		ConnectDone:  func(_, _ string, err error) { clock.endIf("tcp", err == nil) },

		TLSHandshakeStart: func() { clock.start("tls") },
		TLSHandshakeDone:  func(_ tls.ConnectionState, err error) { clock.endIf("tls", err == nil) },

		GotConn:              func(httptrace.GotConnInfo) { clock.start("http") },
		GotFirstResponseByte: func() { clock.endIf("http", true) },
	}
}

// start records when a step began. When the client dials two
// addresses, the step began with the first.
func (clock *stepClock) start(stepName string) {
	clock.lock.Lock()
	defer clock.lock.Unlock()
	if _, started := clock.startedAt[stepName]; !started {
		clock.startedAt[stepName] = time.Now()
	}
}

// endIf records when a step succeeded, the first time it does. A
// failed attempt, such as one address of two refusing the connection,
// ends nothing.
func (clock *stepClock) endIf(stepName string, succeeded bool) {
	clock.lock.Lock()
	defer clock.lock.Unlock()
	if _, ended := clock.endedAt[stepName]; succeeded && !ended {
		clock.endedAt[stepName] = time.Now()
	}
}

// timings returns how long each step that started took, in order. A
// step that never ended is timed until now: it's the one that failed.
func (clock *stepClock) timings() []Timing {
	clock.lock.Lock()
	defer clock.lock.Unlock()
	var timings []Timing
	for _, stepName := range stepOrder {
		startedAt, started := clock.startedAt[stepName]
		if !started {
			continue
		}
		endedAt, ended := clock.endedAt[stepName]
		if !ended {
			endedAt = time.Now()
		}
		timings = append(timings, Timing{StepName: stepName, Took: endedAt.Sub(startedAt)})
	}
	return timings
}

// failedStep returns the first step that started and never ended. If
// every step that started ended, the answer itself was the problem,
// such as a 5xx status or a broken response: that's the http step.
func (clock *stepClock) failedStep() string {
	clock.lock.Lock()
	defer clock.lock.Unlock()
	for _, stepName := range stepOrder {
		_, started := clock.startedAt[stepName]
		_, ended := clock.endedAt[stepName]
		if started && !ended {
			return stepName
		}
	}
	return "http"
}
