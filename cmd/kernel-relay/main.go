package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"

	"github.com/shreeyash-ugale/kernel-relay/internal/config"
	"github.com/shreeyash-ugale/kernel-relay/internal/daemon"
	"github.com/shreeyash-ugale/kernel-relay/internal/preflight"
)

const version = "0.1.0"

func main() {
	command, err := parseCommand(os.Args[1:])
	if err != nil {
		fatal(err)
	}
	switch command {
	case "version":
		fmt.Println(version)
	case "check":
		report := preflight.RunChecks(context.Background(), config.DefaultBenchmarkConfig())
		fmt.Print(report.String())
		if !report.Passed() {
			os.Exit(1)
		}
	case "daemon":
		runDaemon(os.Args[2:])
	case "benchmark":
		runScript("scripts/run-benchmark.sh")
	case "cleanup":
		runScript("scripts/cleanup.sh")
	case "status":
		runScript("scripts/status.sh")
	}
}

func parseCommand(args []string) (string, error) {
	if len(args) == 0 {
		return "", errors.New("usage: kernel-relay {daemon|check|status|benchmark|cleanup|version}")
	}
	command := args[0]
	switch command {
	case "daemon", "check", "status", "benchmark", "cleanup", "version":
		return command, nil
	default:
		return "", fmt.Errorf("unknown command %q", command)
	}
}

func runDaemon(args []string) {
	flags := flag.NewFlagSet("daemon", flag.ExitOnError)
	configPath := flags.String("config", "/etc/kernel-relay/config.yaml", "daemon configuration path")
	_ = flags.Parse(args)
	file, err := os.Open(*configPath)
	if err != nil {
		fatal(err)
	}
	defer file.Close()
	cfg, err := config.Load(file)
	if err != nil {
		fatal(err)
	}
	service, err := daemon.New(cfg)
	if err != nil {
		fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := service.Run(ctx); err != nil {
		fatal(err)
	}
}

func runScript(path string) {
	cmd := exec.Command("bash", path)
	cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
	if err := cmd.Run(); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, strings.TrimSpace(err.Error()))
	os.Exit(1)
}
