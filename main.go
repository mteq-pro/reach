// Command reach tells whether web services answer, and times the
// four steps of each request: DNS, TCP, TLS and HTTP.
//
//	reach [-timeout 5s] [-json] url...
//
// It exits with 0 when every service is up, 1 when one is down, and
// 2 on a usage error or when stopped early.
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
	asJSON := flags.Bool("json", false, "print JSON lines")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if flags.NArg() == 0 {
		return errors.New("usage: reach [-timeout 5s] [-json] url...")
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

	anyDown := false
	for _, target := range targets {
		checkCtx, cancel := context.WithTimeout(ctx, *timeout)
		result := Check(checkCtx, client, target)
		cancel()
		if ctx.Err() != nil { // Ctrl-C during the check
			return ctx.Err()
		}
		if err := reporter.Report(result); err != nil {
			return err
		}
		if !result.Up {
			anyDown = true
		}
	}
	if anyDown {
		return errDown
	}
	return nil
}
