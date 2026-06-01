package main

import "testing"

func TestParseCommandAcceptsProductionCommands(t *testing.T) {
	for _, command := range []string{"daemon", "check", "status", "benchmark", "cleanup", "version"} {
		if _, err := parseCommand([]string{command}); err != nil {
			t.Fatalf("%s: %v", command, err)
		}
	}
}

func TestParseCommandRejectsUnknownCommand(t *testing.T) {
	if _, err := parseCommand([]string{"unknown"}); err == nil {
		t.Fatal("expected unknown command error")
	}
}
