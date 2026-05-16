package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"

	"github.com/shreeyash-ugale/scx-direct/internal/config"
	"github.com/shreeyash-ugale/scx-direct/internal/k8s"
	"github.com/shreeyash-ugale/scx-direct/internal/preflight"
)

func main() {
	cfg, command, err := config.Parse(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	switch command {
	case "help":
		fmt.Println("usage: xdp-sched {check|install-cluster|deploy-fixture|run|status|benchmark|stop|cleanup} [flags]")
	case "check":
		report := preflight.Check(context.Background(), cfg)
		fmt.Print(report.String())
		if !report.Ready() {
			os.Exit(1)
		}
	case "install-cluster":
		runScript("scripts/install-k3s.sh")
	case "deploy-fixture":
		client := k8s.Client{}
		if err := client.Apply(context.Background(), "deploy/namespace.yaml"); err != nil {
			fatal(err)
		}
		if err := client.Apply(context.Background(), "deploy/fixture.yaml"); err != nil {
			fatal(err)
		}
		fmt.Printf("fixture deployed in namespace %s\n", cfg.Namespace)
	case "cleanup":
		runScript("scripts/cleanup.sh")
	case "run", "status", "benchmark", "stop":
		fmt.Fprintf(os.Stderr, "%s is wired for Linux integration and requires the scheduler artifacts\n", command)
		os.Exit(1)
	default:
		fmt.Fprintf(os.Stderr, "command %q is not implemented yet\n", command)
		os.Exit(2)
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
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
