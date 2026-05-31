package main

import "testing"

func TestScriptForCommandSupportsLifecycleCommands(t *testing.T) {
	cases := map[string]string{
		"run":       "scripts/run-experiment.sh",
		"benchmark": "scripts/run-benchmark.sh",
		"status":    "scripts/status.sh",
		"stop":      "scripts/cleanup.sh",
	}
	for command, want := range cases {
		got, err := scriptForCommand(command)
		if err != nil || got != want {
			t.Errorf("scriptForCommand(%q) = %q, %v; want %q, nil", command, got, err, want)
		}
	}
}
