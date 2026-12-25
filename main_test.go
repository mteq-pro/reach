package main

import (
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestRun runs the whole program, flags to output, against two local
// targets: one up, one refusing connections.
func TestRun(t *testing.T) {
	healthy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer healthy.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	refused := "http://" + listener.Addr().String()
	listener.Close() // nothing listens there any more

	var output bytes.Buffer
	err = run(t.Context(), []string{"-json", "-timeout", "1s", healthy.URL, refused}, &output, io.Discard)
	if !errors.Is(err, errDown) {
		t.Fatalf("run returned %v, want errDown", err)
	}
	for _, arguments := range [][]string{{"-timeout", "0", healthy.URL}, {"-watch", "-1s", healthy.URL}, {"-nope", healthy.URL}, {}} {
		if err := run(t.Context(), arguments, &output, io.Discard); !errors.Is(err, errUsage) {
			t.Errorf("%q returned %v, want a usage error", arguments, err)
		}
	}
	if err := run(t.Context(), []string{"-h"}, &output, io.Discard); err != nil {
		t.Errorf("-h returned %v, want nil", err)
	}
	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"up":true`) || !strings.Contains(lines[1], `"failed_step":"tcp"`) {
		t.Errorf("unexpected output:\n%s", output.String())
	}
}
