package panel

import (
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// systemd starts the panel again after a crash. A panel that hangs does not
// crash, so it has to say regularly that it is alive. It says so only after its
// own address has answered, which goes through both of its parts (front.go).
//
// The time limit is set from here while the panel runs, and not in the settings
// of the service: versions before v0.23.0 say nothing, and somebody who goes
// back to one would otherwise have it stopped every few minutes.

const (
	frozenAfter = 5 * time.Minute
	aliveEvery  = 30 * time.Second
)

const watchdogUnit = `# Written by hostQ. Lets the panel tell systemd that it is alive.
[Service]
NotifyAccess=main
`

// allowNotify changes the service of older installations, which did not listen.
// It reports true if the panel is about to be started again for that.
func allowNotify(cgroup string) bool {
	path := onServer("/etc/systemd/system/hostq-panel.service.d/hostq-watchdog.conf")
	if os.Getenv("NOTIFY_SOCKET") != "" || !strings.Contains(cgroup, "/hostq-panel.service") || system.FileExists(path) {
		return false
	}
	err := os.MkdirAll(filepath.Dir(path), 0755)
	if err == nil {
		err = system.WriteFileAtomic(path, []byte(watchdogUnit), 0644)
	}
	if err == nil {
		_, err = tuneRun("systemctl", "daemon-reload")
	}
	if err == nil {
		_, err = tuneRun("systemctl", "--no-block", "restart", "hostq-panel")
	}
	if err != nil {
		log.Printf("a frozen panel will not be restarted: %v", err)
	}
	return err == nil
}

// ownAddress is where the panel reaches itself.
func ownAddress(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

func answersHealthy(client *http.Client, address string) error {
	res, err := client.Get("http://" + address + "/healthz")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if body, err := io.ReadAll(io.LimitReader(res.Body, 16)); err != nil || res.StatusCode != http.StatusOK || string(body) != "ok" {
		return fmt.Errorf("answer %d", res.StatusCode)
	}
	return nil
}

// sayAlive runs as long as the panel.
func sayAlive(socket, address string, every time.Duration) {
	conn, err := net.Dial("unixgram", socket)
	if err != nil {
		log.Printf("a frozen panel will not be restarted: %v", err)
		return
	}
	defer conn.Close()
	client := &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	for started := false; ; time.Sleep(every) {
		if err := answersHealthy(client, address); err != nil {
			if started {
				log.Printf("the panel does not answer itself: %v", err)
			}
			continue
		}
		message := "WATCHDOG=1"
		if !started {
			message = fmt.Sprintf("WATCHDOG_USEC=%d\nWATCHDOG=1", frozenAfter.Microseconds())
		}
		if _, err := conn.Write([]byte(message)); err != nil {
			log.Printf("systemd does not listen: %v", err)
			continue
		}
		started = true
	}
}
