package panel

import (
	"net/http"
	"os"
	"os/exec"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/scripts"
)

var swapScript = scripts.Swap

// runAddSwap creates the swap file that install.sh gives to new servers. It
// only runs when an operator asks for it.
func runAddSwap(args []string) error {
	cmd := swapCommand(args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func swapCommand(args ...string) *exec.Cmd {
	script := strings.ReplaceAll(swapScript, "\r\n", "\n")
	return exec.Command("bash", append([]string{"-c", script, "hostq-swap"}, args...)...)
}

var swapsFile = "/proc/swaps"

// swapMissing is true only when the kernel says that there is no swap.
func swapMissing() bool {
	data, err := os.ReadFile(swapsFile)
	return err == nil && strings.Count(strings.TrimSpace(string(data)), "\n") == 0
}

// addSwap is the button behind the "no swap" notice. The script's own words
// are shown, because they say why a server cannot have swap.
func (a *App) addSwap(w http.ResponseWriter, r *http.Request) {
	out, err := swapCommand().CombinedOutput()
	msg := strings.TrimSpace(system.Tail(string(out), 600))
	if err != nil {
		if msg == "" {
			msg = err.Error()
		}
		msg = "Swap could not be added. " + msg
		a.audit("server.swap", "failure", "panel")
		w.Header().Set(resultHeader, "failed")
	} else {
		a.audit("server.swap", "success", "panel")
	}
	http.Redirect(w, r, "/monitoring?output="+queryEscape(msg), http.StatusSeeOther)
}
