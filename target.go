package main

import (
	"fmt"
	"net/url"
	"strings"
)

// parseTarget turns a command-line argument into the URL to check:
// "example.com" becomes "https://example.com". Only http and https
// URLs with a host and no password are accepted.
func parseTarget(argument string) (*url.URL, error) {
	if !strings.Contains(argument, "://") {
		argument = "https://" + argument
	}
	target, err := url.Parse(argument)
	if err != nil {
		return nil, err
	}
	if target.Scheme != "http" && target.Scheme != "https" {
		return nil, fmt.Errorf("%s: only http and https URLs", argument)
	}
	if target.Hostname() == "" {
		return nil, fmt.Errorf("%s: no host", argument)
	}
	if target.User != nil {
		// Other users of the machine can read a command line, and the
		// client would send the password with every check.
		return nil, fmt.Errorf("%s: no user or password in the URL", target.Redacted())
	}
	return target, nil
}
