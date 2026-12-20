package main

import (
	"fmt"
	"net/url"
	"strings"
)

// ParseTarget turns a command-line argument into the URL to check:
// "example.com" becomes "https://example.com". Only http and https
// URLs with a host are accepted.
func ParseTarget(argument string) (*url.URL, error) {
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
	return target, nil
}
