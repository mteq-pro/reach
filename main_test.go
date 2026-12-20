package main

import (
	"bytes"
	"errors"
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
	err = run(t.Context(), []string{"-json", "-timeout", "1s", healthy.URL, refused}, &output)
	if !errors.Is(err, errDown) {
		t.Fatalf("run returned %v, want errDown", err)
	}
	if err := run(t.Context(), []string{"-timeout", "0", healthy.URL}, &output); err == nil || errors.Is(err, errDown) {
		t.Errorf("-timeout 0 returned %v, want a usage error", err)
	}
	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"up":true`) || !strings.Contains(lines[1], `"failed_step":"tcp"`) {
		t.Errorf("unexpected output:\n%s", output.String())
	}
}
