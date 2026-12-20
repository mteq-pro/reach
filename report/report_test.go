package report

import (
	"testing"
	"time"

	"github.com/mteq-pro/reach/check"
)

func TestDescribe(t *testing.T) {
	up := check.Result{Up: true, StatusCode: 200, Timings: []check.Timing{
		{StepName: "dns", Took: 12 * time.Millisecond},
		{StepName: "tcp", Took: 18 * time.Millisecond},
		{StepName: "http", Took: 95 * time.Millisecond},
	}}
	down := check.Result{FailedStep: "tcp", Reason: "connect: connection refused"}

	if got, want := describe(up), "200  dns 12ms  tcp 18ms  http 95ms"; got != want {
		t.Errorf("up: got %q, want %q", got, want)
	}
	if got, want := describe(down), "tcp: connect: connection refused"; got != want {
		t.Errorf("down: got %q, want %q", got, want)
	}
}
