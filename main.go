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
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mteq-pro/reach/check"
	"github.com/mteq-pro/reach/report"
)

// reporter prints one result. It's declared here, where it's used, and
// the report package has two: Text for people, JSON for other programs.
type reporter interface {
	Report(check.Result) error
}

// errDown means the checks ran and at least one service is down.
var errDown = errors.New("a service is down")

// errUsage means the command line was wrong. The usage is already
// printed.
var errUsage = errors.New("usage error")

// main only wires things together: the context, run, the exit code.
func main() {
	// Ctrl-C, or a stop from the system, cancels ctx, and with it
	// every check that was given ctx.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	switch {
	case errors.Is(err, errDown):
		os.Exit(1)
	case errors.Is(err, errUsage):
		os.Exit(2)
	case err != nil:
		fmt.Fprintln(os.Stderr, "reach:", err)
		os.Exit(2)
	}
}

// run is the whole program except exiting, so a test can call it.
func run(ctx context.Context, arguments []string, output, errorOutput io.Writer) error {
	flags := flag.NewFlagSet("reach", flag.ContinueOnError)
	flags.SetOutput(errorOutput)
	flags.Usage = func() {
		fmt.Fprintln(errorOutput, "usage: reach [-timeout 5s] [-workers 8] [-watch 30s] [-json] url...")
		flags.PrintDefaults()
	}
	timeout := flags.Duration("timeout", 5*time.Second, "time limit for each check")
	workerCount := flags.Int("workers", 8, "checks running at the same time")
	watchInterval := flags.Duration("watch", 0, "check again this long after each round, and print only changes")
	asJSON := flags.Bool("json", false, "print JSON lines")
	if err := flags.Parse(arguments); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil // -h: the help is printed
		}
		return errUsage // the flag package printed what was wrong
	}
	if flags.NArg() == 0 || *workerCount < 1 || *timeout <= 0 || *watchInterval < 0 {
		flags.Usage()
		return errUsage
	}
	var targets []*url.URL
	for _, argument := range flags.Args() {
		target, err := parseTarget(argument)
		if err != nil {
			return err
		}
		targets = append(targets, target)
	}

	var printer reporter = report.Text{Output: output}
	if *asJSON {
		printer = report.JSON{Output: output}
	}
	var checker check.Checker // the zero value trusts the system's certificates

	wasUp := map[string]bool{} // each URL's state in the last round
	for {
		results := checkAll(ctx, checker, targets, *workerCount, *timeout)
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
			if err := printer.Report(result); err != nil {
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
