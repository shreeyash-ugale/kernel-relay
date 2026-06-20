//go:build linux

// kernel-relay-schedctl opts explicitly named processes into or out of
// SCHED_EXT. It exists because older util-linux chrt releases do not expose
// the SCHED_EXT policy.
package main

import (
	"fmt"
	"os"
	"strconv"

	"github.com/shreeyash-ugale/kernel-relay/internal/sched"
)

func main() {
	if len(os.Args) < 3 || (os.Args[1] != "ext" && os.Args[1] != "other") {
		fmt.Fprintln(os.Stderr, "usage: kernel-relay-schedctl {ext|other} PID...")
		os.Exit(2)
	}
	policy := sched.PolicyExt
	if os.Args[1] == "other" {
		policy = sched.PolicyOther
	}
	for _, argument := range os.Args[2:] {
		pid, err := strconv.Atoi(argument)
		if err != nil || pid <= 0 {
			fmt.Fprintf(os.Stderr, "invalid PID %q\n", argument)
			os.Exit(2)
		}
		if err := sched.SetPolicy(pid, policy); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}
