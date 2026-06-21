package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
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
		report := preflight.RunChecks(context.Background(), loadConfig("check", os.Args[2:]))
		fmt.Print(report.String())
		if !report.Passed() {
			os.Exit(1)
		}
	case "plan":
		runPlan(os.Args[2:])
	case "daemon":
		runDaemon(loadConfig("daemon", os.Args[2:]))
	case "cleanup":
		runScript("cleanup.sh")
	case "status":
		runScript("status.sh")
	}
}

func parseCommand(args []string) (string, error) {
	if len(args) == 0 {
		return "", errors.New("usage: kernel-relay {daemon|plan|check|status|cleanup|version}")
	}
	command := args[0]
	switch command {
	case "daemon", "plan", "check", "status", "cleanup", "version":
		return command, nil
	default:
		return "", fmt.Errorf("unknown command %q", command)
	}
}

// loadConfig parses the --config flag of a subcommand and loads that file.
func loadConfig(command string, args []string) config.DaemonConfig {
	flags := flag.NewFlagSet(command, flag.ExitOnError)
	configPath := flags.String("config", "/etc/kernel-relay/config.yaml", "daemon configuration path")
	_ = flags.Parse(args)
	return loadConfigFile(*configPath)
}

// loadConfigFile loads and validates a configuration file, or exits.
func loadConfigFile(path string) config.DaemonConfig {
	file, err := os.Open(path)
	if err != nil {
		fatal(err)
	}
	defer file.Close()
	cfg, err := config.Load(file)
	if err != nil {
		fatal(err)
	}
	return cfg
}

func runDaemon(cfg config.DaemonConfig) {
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

// scriptPath finds a helper script. Installed releases keep scripts in
// <prefix>/lib/kernel-relay/scripts next to /usr/local/bin/kernel-relay; a
// source checkout keeps them in ../scripts relative to bin/kernel-relay.
// Resolving against the executable keeps systemd's ExecStop working, whose
// working directory is /.
func scriptPath(name, executable string) string {
	candidates := []string{}
	if dir := os.Getenv("KERNEL_RELAY_SCRIPTS"); dir != "" {
		candidates = append(candidates, filepath.Join(dir, name))
	}
	if executable != "" {
		bin := filepath.Dir(executable)
		candidates = append(candidates,
			filepath.Join(bin, "..", "lib", "kernel-relay", "scripts", name),
			filepath.Join(bin, "..", "scripts", name))
	}
	candidates = append(candidates, filepath.Join("scripts", name))
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return filepath.Join("scripts", name)
}

func runScript(name string) {
	executable, _ := os.Executable()
	if resolved, err := filepath.EvalSymlinks(executable); err == nil {
		executable = resolved
	}
	cmd := exec.Command("bash", scriptPath(name, executable))
	cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
	if err := cmd.Run(); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, strings.TrimSpace(err.Error()))
	os.Exit(1)
}
