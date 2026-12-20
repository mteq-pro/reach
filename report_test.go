package main

import (
	"slices"
	"testing"
)

func TestChanges(t *testing.T) {
	up := Result{URL: "a", Up: true}
	down := Result{URL: "a", Up: false}
	tests := []struct {
		name   string
		wasUp  map[string]bool
		result Result
		want   []Result
	}{
		{"first round: always shown", map[string]bool{}, up, []Result{up}},
		{"still up: nothing", map[string]bool{"a": true}, up, nil},
		{"went down: shown", map[string]bool{"a": true}, down, []Result{down}},
		{"came back: shown", map[string]bool{"a": false}, up, []Result{up}},
	}
	sameState := func(first, second Result) bool { return first.URL == second.URL && first.Up == second.Up }
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := changes(test.wasUp, []Result{test.result})
			if !slices.EqualFunc(got, test.want, sameState) {
				t.Errorf("got %v, want %v", got, test.want)
			}
		})
	}
}
