package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/mteq-pro/reach/check"
)

// Reporter prints one result. reach has two: text for people, JSON
// lines for other programs.
type Reporter interface {
	Report(check.Result) error
}

// TextReporter prints one aligned line per result.
type TextReporter struct{ Output io.Writer }

func (reporter TextReporter) Report(result check.Result) error {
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

// JSONReporter prints one JSON object per line.
type JSONReporter struct{ Output io.Writer }

func (reporter JSONReporter) Report(result check.Result) error {
	millisecondsByStep := map[string]int64{}
	for _, timing := range result.Timings {
		millisecondsByStep[timing.StepName] = timing.Took.Milliseconds()
	}
	return json.NewEncoder(reporter.Output).Encode(map[string]any{
		"url": result.URL, "checked_at": result.CheckedAt, "up": result.Up, "status_code": result.StatusCode,
		"ms": millisecondsByStep, "failed_step": result.FailedStep, "reason": result.Reason,
	})
}

// changes returns the results whose state differs from the last
// round (all of them on the first round), so -watch prints only what
// changed. It only reads wasUp: updating it is the caller's job.
func changes(wasUp map[string]bool, results []check.Result) []check.Result {
	var changed []check.Result
	for _, result := range results {
		previouslyUp, checkedBefore := wasUp[result.URL]
		if !checkedBefore || previouslyUp != result.Up {
			changed = append(changed, result)
		}
	}
	return changed
}
