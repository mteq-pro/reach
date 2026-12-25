// Package report prints check results: Text for people, JSON lines
// for other programs.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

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

// jsonLine is what JSON prints: its tags are the format other programs
// read.
type jsonLine struct {
	URL                string           `json:"url"`
	CheckedAt          time.Time        `json:"checked_at"`
	Up                 bool             `json:"up"`
	StatusCode         int              `json:"status_code"`
	MillisecondsByStep map[string]int64 `json:"ms"`
	FailedStep         string           `json:"failed_step"`
	Reason             string           `json:"reason"`
}

func (reporter JSON) Report(result check.Result) error {
	line := jsonLine{
		URL: result.URL, CheckedAt: result.CheckedAt, Up: result.Up, StatusCode: result.StatusCode,
		MillisecondsByStep: map[string]int64{}, FailedStep: result.FailedStep, Reason: result.Reason,
	}
	for _, timing := range result.Timings {
		line.MillisecondsByStep[timing.StepName] = timing.Took.Milliseconds()
	}
	return json.NewEncoder(reporter.Output).Encode(line)
}
