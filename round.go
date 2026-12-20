package main

import (
	"context"
	"net/url"
	"sync"
	"time"

	"github.com/mteq-pro/reach/check"
)

// checkAll checks every target, at most workerCount at a time, and
// returns the results in the order of the targets.
func checkAll(ctx context.Context, checker check.Checker, targets []*url.URL, workerCount int, timeout time.Duration) []check.Result {
	results := make([]check.Result, len(targets))
	jobs := make(chan int) // the index of each target, to the next free worker
	var workers sync.WaitGroup
	for range min(workerCount, len(targets)) {
		workers.Go(func() {
			for index := range jobs {
				checkCtx, cancel := context.WithTimeout(ctx, timeout)
				results[index] = checker.Check(checkCtx, targets[index]) // no other worker writes this slot
				cancel()
			}
		})
	}
	for index := range targets {
		jobs <- index // waits until a worker is free to take it
	}
	close(jobs) // no more work: each worker's loop ends
	workers.Wait()
	return results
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
