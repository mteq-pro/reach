// Package report prints check results: Text for people, JSON lines
// for other programs.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/mteq-pro/reach/check"
)

// Text prints one aligned line per result.
type Text struct{ Output io.Writer }

func (reporter Text) Report(result check.Result) error {
	state := "UP"
	if !result.Up {
		state = "DOWN"
	}
	_, err := fmt.Fprintf(reporter.Output, "%s  %-4s  %-28s  %s\n",
		result.CheckedAt.Format("15:04:05"), state, result.URL, describe(result))
	return err
}

// describe returns "200  dns 12ms  tcp 18ms  http 95ms" for a service
// that's up, or "tcp: connect: connection refused" for one that isn't.
func describe(result check.Result) string {
	if !result.Up {
		return result.FailedStep + ": " + result.Reason
	}
	parts := []string{strconv.Itoa(result.StatusCode)}
	for _, timing := range result.Timings {
		parts = append(parts, fmt.Sprintf("%s %dms", timing.StepName, timing.Took.Milliseconds()))
	}
	return strings.Join(parts, "  ")
}

// JSON prints one JSON object per line.
type JSON struct{ Output io.Writer }

func (reporter JSON) Report(result check.Result) error {
	millisecondsByStep := map[string]int64{}
	for _, timing := range result.Timings {
		millisecondsByStep[timing.StepName] = timing.Took.Milliseconds()
	}
	return json.NewEncoder(reporter.Output).Encode(map[string]any{
		"url": result.URL, "checked_at": result.CheckedAt, "up": result.Up, "status_code": result.StatusCode,
		"ms": millisecondsByStep, "failed_step": result.FailedStep, "reason": result.Reason,
	})
}
