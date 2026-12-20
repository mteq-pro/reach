package main

import (
	"fmt"
	"io"
	"strings"
)

// TextReporter prints one aligned line per result.
type TextReporter struct{ Output io.Writer }

func (reporter TextReporter) Report(result Result) error {
	state := "UP"
	if !result.Up {
		state = "DOWN"
	}
	_, err := fmt.Fprintf(reporter.Output, "%s  %-4s  %-28s  %s\n",
		result.At.Format("15:04:05"), state, result.URL, describe(result))
	return err
}

// describe returns "dns 12ms  tcp 18ms  http 200 in 95ms" for a
// service that's up, or "tcp: connect: connection refused" for one
// that isn't.
func describe(result Result) string {
	if !result.Up {
		return fmt.Sprintf("%s: %s", result.Failed, result.Reason)
	}
	var parts []string
	for _, timing := range result.Timings {
		milliseconds := timing.Took.Milliseconds()
		if timing.Step == HTTP {
			parts = append(parts, fmt.Sprintf("http %d in %dms", result.Status, milliseconds))
		} else {
			parts = append(parts, fmt.Sprintf("%s %dms", timing.Step, milliseconds))
		}
	}
	return strings.Join(parts, "  ")
}
