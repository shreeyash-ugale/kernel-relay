package irq

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// CheckIrqbalance returns an error if irqbalance is running and does not ban
// every IRQ in irqs (--banirq=N, --banirq N, -i N or -iN). irqbalance would
// otherwise move them back. IRQBALANCE_BANNED_CPUS is not enough: it only keeps
// irqbalance off some CPUs, and it still moves our IRQs between the rest.
func CheckIrqbalance(root string, irqs []int) error {
	procs, err := os.ReadDir(filepath.Join(root, "proc"))
	if err != nil {
		return fmt.Errorf("list processes: %w", err)
	}
	for _, entry := range procs {
		if _, err := strconv.Atoi(entry.Name()); err != nil {
			continue
		}
		dir := filepath.Join(root, "proc", entry.Name())
		comm, err := os.ReadFile(filepath.Join(dir, "comm"))
		if err != nil || strings.TrimSpace(string(comm)) != "irqbalance" {
			continue
		}
		cmdline, err := os.ReadFile(filepath.Join(dir, "cmdline"))
		if err != nil {
			return fmt.Errorf("read irqbalance (pid %s) command line: %w", entry.Name(), err)
		}
		banned := bannedIRQs(cmdline)
		for _, irq := range irqs {
			if !banned[irq] {
				return fmt.Errorf("irqbalance (pid %s) is running and does not ban IRQ %d; stop it or add --banirq=%d", entry.Name(), irq, irq)
			}
		}
	}
	return nil
}

func bannedIRQs(cmdline []byte) map[int]bool {
	args := strings.Split(string(bytes.TrimRight(cmdline, "\x00")), "\x00")
	banned := map[int]bool{}
	for i, arg := range args {
		var value string
		switch {
		case arg == "--banirq" || arg == "-i":
			if i+1 < len(args) {
				value = args[i+1]
			}
		case strings.HasPrefix(arg, "--banirq="):
			value = strings.TrimPrefix(arg, "--banirq=")
		case strings.HasPrefix(arg, "-i"):
			value = strings.TrimPrefix(arg, "-i")
		}
		if n, err := strconv.Atoi(value); err == nil {
			banned[n] = true
		}
	}
	return banned
}
