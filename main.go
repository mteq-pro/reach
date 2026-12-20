// Command reach tells whether web services answer, and times the
// four steps of each request: DNS, TCP, TLS and HTTP.
//
//	reach [-timeout 5s] [-workers 8] [-watch 30s] [-json] url...
//
// It exits with 0 when every service is up, 1 when one is down, and
// 2 on a usage error or when stopped early. With -watch, it runs
// until Ctrl-C and exits with 0.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

// errDown means the checks ran and at least one service is down.
var errDown = errors.New("a service is down")

// main only wires things together: the context, run, the exit code.
func main() {
	// Ctrl-C, or a stop from the system, cancels ctx, and with it
	// every check that was given ctx.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout)
	stop()
	switch {
	case errors.Is(err, errDown):
		os.Exit(1)
	case err != nil:
		fmt.Fprintln(os.Stderr, "reach:", err)
		os.Exit(2)
	}
}

// run is the whole program except exiting, so a test can call it.
func run(ctx context.Context, arguments []string, output io.Writer) error {
	flags := flag.NewFlagSet("reach", flag.ContinueOnError)
	timeout := flags.Duration("timeout", 5*time.Second, "time limit for each check")
	workerCount := flags.Int("workers", 8, "checks running at the same time")
	watchInterval := flags.Duration("watch", 0, "check again at this interval and print only changes")
	asJSON := flags.Bool("json", false, "print JSON lines")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if flags.NArg() == 0 || *workerCount < 1 {
		return errors.New("usage: reach [-timeout 5s] [-workers 8] [-watch 30s] [-json] url...")
	}
	var targets []*url.URL
	for _, argument := range flags.Args() {
		target, err := ParseTarget(argument)
		if err != nil {
			return err
		}
		targets = append(targets, target)
	}

	var reporter Reporter = TextReporter{output}
	if *asJSON {
		reporter = JSONReporter{output}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DisableKeepAlives = true // a new connection each time, so every step is measured
	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse // check this URL, not the page it redirects to
		},
	}

	wasUp := map[string]bool{} // each URL's state in the last round
	for {
		results := checkAll(ctx, client, targets, *workerCount, *timeout)
		if ctx.Err() != nil { // Ctrl-C during the round
			if *watchInterval > 0 {
				return nil // that's how -watch ends
			}
			return ctx.Err()
		}
		toReport := results
		if *watchInterval > 0 {
			toReport = changes(wasUp, results)
		}
		for _, result := range toReport {
			if err := reporter.Report(result); err != nil {
				return err
			}
		}
		for _, result := range results {
			wasUp[result.URL] = result.Up
		}

		if *watchInterval == 0 {
			for _, result := range results {
				if !result.Up {
					return errDown
				}
			}
			return nil
		}
		select {
		case <-ctx.Done(): // Ctrl-C
			return nil
		case <-time.After(*watchInterval): // the next round
		}
	}
}

// checkAll checks every target, at most workerCount at a time, and
// returns the results in the order of the targets.
func checkAll(ctx context.Context, client *http.Client, targets []*url.URL, workerCount int, timeout time.Duration) []Result {
	results := make([]Result, len(targets))
	jobs := make(chan int) // the index of each target, to the next free worker
	var workers sync.WaitGroup
	for range min(workerCount, len(targets)) {
		workers.Go(func() {
			for index := range jobs {
				checkCtx, cancel := context.WithTimeout(ctx, timeout)
				results[index] = Check(checkCtx, client, targets[index]) // no other worker writes this slot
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
