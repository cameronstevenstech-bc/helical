package main

import "testing"

func TestStateFileNameKeepsTestBuildsApart(t *testing.T) {
	for v, want := range map[string]string{
		"1.1.0-beta.3-dev.13": "native-state-dev.json",
		"1.1.0-beta.3":        "native-state.json",
		"1.0.0":               "native-state.json",
		"dev":                 "native-state.json",
	} {
		if got := stateFileName(v); got != want {
			t.Errorf("%s: %s, want %s", v, got, want)
		}
	}
}
