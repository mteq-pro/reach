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
