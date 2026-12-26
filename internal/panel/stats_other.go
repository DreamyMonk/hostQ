//go:build !linux

package panel

import (
	"os"
	"runtime"
)

func (a *App) systemStats() SystemStats {
	h, _ := os.Hostname()
	if h == "" {
		h = "server"
	}
	return SystemStats{
		LoadAvg: "n/a", Uptime: "n/a",
		MemTotal: "n/a", MemUsed: "n/a", MemPercent: 0,
		DiskTotal: "n/a", DiskUsed: "n/a", DiskPercent: 0,
		Hostname: h, CPUCount: runtime.NumCPU(),
	}
}

// serverSample needs /proc, so there are no server graphs off Linux.
func (a *App) serverSample() ([4]float64, bool) { return [4]float64{}, false }

func diskUsage(string) (uint64, uint64, bool) { return 0, 0, false }
