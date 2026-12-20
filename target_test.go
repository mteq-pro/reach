package main

import "testing"

func TestParseTarget(t *testing.T) {
	tests := []struct {
		argument string
		want     string
		wantErr  bool
	}{
		{"example.com", "https://example.com", false},
		{"http://localhost:8080/health", "http://localhost:8080/health", false},
		{"ftp://example.com", "", true},
		{"https://", "", true},
	}
	for _, test := range tests {
		t.Run(test.argument, func(t *testing.T) {
			target, err := ParseTarget(test.argument)
			if (err != nil) != test.wantErr {
				t.Fatalf("error %v, want an error: %v", err, test.wantErr)
			}
			if err == nil && target.String() != test.want {
				t.Errorf("got %s, want %s", target, test.want)
			}
		})
	}
}

// FuzzParseTarget feeds ParseTarget random strings. Whatever it
// accepts must be an http or https URL with a host, and parsing
// that URL again must give the same URL.
func FuzzParseTarget(f *testing.F) {
	for _, seed := range []string{"example.com", "http://localhost:8080/health", "https://[::1]:443/"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, argument string) {
		target, err := ParseTarget(argument)
		if err != nil {
			return
		}
		if (target.Scheme != "http" && target.Scheme != "https") || target.Hostname() == "" {
			t.Fatalf("%q gave %q", argument, target)
		}
		again, err := ParseTarget(target.String())
		if err != nil || again.String() != target.String() {
			t.Fatalf("%q gave %q, which parses again as %v (%v)", argument, target, again, err)
		}
	})
}
