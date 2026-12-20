package main

import (
	"slices"
	"testing"

	"github.com/mteq-pro/reach/check"
)

func TestChanges(t *testing.T) {
	up := check.Result{URL: "a", Up: true}
	down := check.Result{URL: "a", Up: false}
	tests := []struct {
		name   string
		wasUp  map[string]bool
		result check.Result
		want   []check.Result
	}{
		{"first round: always shown", map[string]bool{}, up, []check.Result{up}},
		{"still up: nothing", map[string]bool{"a": true}, up, nil},
		{"went down: shown", map[string]bool{"a": true}, down, []check.Result{down}},
		{"came back: shown", map[string]bool{"a": false}, up, []check.Result{up}},
	}
	sameState := func(first, second check.Result) bool { return first.URL == second.URL && first.Up == second.Up }
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := changes(test.wasUp, []check.Result{test.result})
			if !slices.EqualFunc(got, test.want, sameState) {
				t.Errorf("got %v, want %v", got, test.want)
			}
		})
	}
}
