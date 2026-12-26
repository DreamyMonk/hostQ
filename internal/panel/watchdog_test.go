package panel

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestOwnAddress(t *testing.T) {
	for in, want := range map[string]string{"0.0.0.0:8090": "127.0.0.1:8090", ":8090": "127.0.0.1:8090", "[::]:8090": "127.0.0.1:8090", "127.0.0.1:1": "127.0.0.1:1", "10.0.0.5:8090": "10.0.0.5:8090"} {
		if got := ownAddress(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

func TestAliveOnlyWhileItAnswers(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "s")
	systemd, err := net.ListenPacket("unixgram", socket)
	if err != nil {
		t.Skip("no such sockets here")
	}
	defer systemd.Close()
	var frozen int32
	panel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if atomic.LoadInt32(&frozen) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer panel.Close()
	hear := func(wait time.Duration) string {
		buf := make([]byte, 200)
		_ = systemd.SetReadDeadline(time.Now().Add(wait))
		n, _, _ := systemd.ReadFrom(buf)
		return string(buf[:n])
	}
	atomic.StoreInt32(&frozen, 1)
	go sayAlive(socket, strings.TrimPrefix(panel.URL, "http://"), 20*time.Millisecond)
	if got := hear(200 * time.Millisecond); got != "" {
		t.Errorf("alive before it answered: %q", got)
	}
	atomic.StoreInt32(&frozen, 0)
	if got := hear(3 * time.Second); got != "WATCHDOG_USEC=300000000\nWATCHDOG=1" {
		t.Errorf("first message: %q", got)
	}
	if got := hear(3 * time.Second); got != "WATCHDOG=1" {
		t.Errorf("next message: %q", got)
	}
	atomic.StoreInt32(&frozen, 1)
	for hear(150*time.Millisecond) != "" { // what was on its way
	}
	if got := hear(300 * time.Millisecond); got != "" {
		t.Errorf("frozen, but it says %q", got)
	}
}

func TestWatchdogChangesTheServiceOnce(t *testing.T) {
	const unit = "0::/system.slice/hostq-panel.service\n"
	_ = os.Unsetenv("NOTIFY_SOCKET")
	_, _, calls, _ := sickServer(t)
	if allowNotify("0::/user.slice/session-1.scope\n") || len(*calls) != 0 {
		t.Error("it changes a server where the panel is not a service")
	}
	if !allowNotify(unit) || !strings.Contains(strings.Join(*calls, ";"), "daemon-reload;systemctl --no-block restart hostq-panel") {
		t.Errorf("not started again: %v", *calls)
	}
	if strings.Contains(watchdogUnit, "WatchdogSec") {
		t.Error("older versions would be stopped every few minutes")
	}
	*calls = nil
	if allowNotify(unit) || len(*calls) != 0 {
		t.Errorf("it starts itself again and again: %v", *calls)
	}
}
