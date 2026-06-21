package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScriptPathPrefersInstalledLibraryDirectory(t *testing.T) {
	prefix := t.TempDir()
	scripts := filepath.Join(prefix, "lib", "kernel-relay", "scripts")
	if err := os.MkdirAll(scripts, 0755); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(scripts, "cleanup.sh")
	if err := os.WriteFile(want, []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if got := scriptPath("cleanup.sh", filepath.Join(prefix, "bin", "kernel-relay")); got != want {
		t.Fatalf("scriptPath=%s, want %s", got, want)
	}
}

func TestParseCommandAcceptsProductionCommands(t *testing.T) {
	for _, command := range []string{"daemon", "plan", "check", "status", "cleanup", "version"} {
		if _, err := parseCommand([]string{command}); err != nil {
			t.Fatalf("%s: %v", command, err)
		}
	}
}

func TestParseCommandRejectsUnknownCommand(t *testing.T) {
	for _, command := range []string{"unknown", "benchmark"} {
		if _, err := parseCommand([]string{command}); err == nil {
			t.Fatalf("expected unknown command error for %q", command)
		}
	}
}
