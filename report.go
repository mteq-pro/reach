package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Reporter prints one result. reach has two: text for people, JSON
// lines for other programs.
type Reporter interface {
	Report(Result) error
}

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

// JSONReporter prints one JSON object per line.
type JSONReporter struct{ Output io.Writer }

func (reporter JSONReporter) Report(result Result) error {
	millisecondsByStep := map[Step]int64{}
	for _, timing := range result.Timings {
		millisecondsByStep[timing.Step] = timing.Took.Milliseconds()
	}
	return json.NewEncoder(reporter.Output).Encode(map[string]any{
		"url": result.URL, "at": result.At, "up": result.Up, "status": result.Status,
		"ms": millisecondsByStep, "failed": result.Failed, "reason": result.Reason,
	})
}
