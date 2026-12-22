package main

import (
	_ "embed"
	"os"
	"os/exec"
	"strings"
)

//go:embed scripts/hostq-swap.sh
var swapScript string

// runAddSwap creates the swap file that install.sh gives to new servers. It
// only runs when an operator asks for it.
func runAddSwap(args []string) error {
	script := strings.ReplaceAll(swapScript, "\r\n", "\n")
	cmd := exec.Command("bash", append([]string{"-c", script, "hostq-swap"}, args...)...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
