package main

import (
	"context"
	"fmt"
	"os"

	"github.com/shreeyash-ugale/scx-direct/internal/config"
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
	default:
		fmt.Fprintf(os.Stderr, "command %q is not implemented yet\n", command)
		os.Exit(2)
	}
}
