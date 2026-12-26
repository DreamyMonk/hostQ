package panel

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func appendTo(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func hit(status, size int) string {
	return fmt.Sprintf("203.0.113.1 - - [22/Dec/2026:10:00:00 +0000] \"GET / HTTP/2.0\" %d %d \"-\" \"ua\"\n", status, size)
}

func TestReadLogFollowsAndSurvivesRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.log")
	if c, err := readLog(path, -1); err != nil || c.Exists {
		t.Fatalf("missing log: %+v %v", c, err)
	}
	appendTo(t, path, "one\ntwo\nhalf")
	c, _ := readLog(path, -1)
	if strings.Join(c.Lines, "|") != "one|two" {
		t.Fatalf("first read = %q", c.Lines)
	}
	appendTo(t, path, " done\nfour\n")
	c, _ = readLog(path, c.Offset)
	if strings.Join(c.Lines, "|") != "half done|four" {
		t.Fatalf("second read = %q (unfinished line must arrive whole, once)", c.Lines)
	}
	if again, _ := readLog(path, c.Offset); len(again.Lines) != 0 || again.Offset != c.Offset {
		t.Fatalf("nothing new, but got %+v", again)
	}
	if err := os.WriteFile(path, []byte("new\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if c, _ = readLog(path, c.Offset); strings.Join(c.Lines, "|") != "new" {
		t.Fatalf("after rotation = %q", c.Lines)
	}
}

func TestReadLogLimitsHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big.log")
	appendTo(t, path, strings.Repeat("0123456789abcdef\n", 40000))
	c, err := readLog(path, -1)
	if err != nil || !c.Skipped || len(c.Lines) == 0 || len(c.Lines) > logFirstRead/17+1 {
		t.Fatalf("lines=%d skipped=%v err=%v", len(c.Lines), c.Skipped, err)
	}
	if c.Lines[0] != "0123456789abcdef" {
		t.Fatalf("first line is cut: %q", c.Lines[0])
	}
}

func TestSiteLogPathRejectsUnknownKinds(t *testing.T) {
	for _, kind := range []string{"", "../../etc/passwd", "syslog"} {
		if p := siteLogPath("example.com", kind); p != "" {
			t.Errorf("kind %q gave %q", kind, p)
		}
	}
	a := &App{cfg: Config{NginxSitesDir: t.TempDir(), DataDir: t.TempDir()}, cache: newMemCache()}
	w := httptest.NewRecorder()
	a.apiSiteLogs(w, httptest.NewRequest("GET", "/api/site-logs?kind=access&domain=..%2F..%2Fetc", nil))
	if w.Code != 404 {
		t.Errorf("unknown domain returned %d", w.Code)
	}
}

func TestSampleLogCountsOnlyNewRequests(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.access.log")
	appendTo(t, path, hit(200, 1000))
	c := &logCursor{}
	var p metricPoint
	if c.sampleLog(path, &p) || p.V[0] != 0 {
		t.Fatalf("old traffic counted: %v", p.V)
	}
	appendTo(t, path, hit(200, 100)+hit(404, 50)+hit(502, 10)+strings.TrimSuffix(hit(200, 7), "\n"))
	p = metricPoint{}
	if !c.sampleLog(path, &p) || p.V != [4]float64{3, 160, 1, 1} {
		t.Fatalf("got %v", p.V)
	}
	// The line nginx was still writing is finished, one more follows, and then
	// logrotate moves the file away.
	appendTo(t, path, "\n"+hit(500, 5))
	if err := os.Rename(path, path+".1"); err != nil {
		t.Fatal(err)
	}
	appendTo(t, path, hit(200, 3))
	p = metricPoint{}
	if !c.sampleLog(path, &p) || p.V != [4]float64{3, 15, 0, 1} {
		t.Fatalf("across rotation got %v, want 3 requests, 15 bytes, 1 server error", p.V)
	}
}

func TestMetricsRollUp(t *testing.T) {
	m := &metricStore{series: map[string]*metricSeries{}}
	start := int64(1_800_000_000) - 1_800_000_000%3600
	for i := int64(0); i < 26*60; i++ {
		m.add("example.com", metricPoint{T: start + i*60, V: [4]float64{2, 100, 0, 0}, Disk: 5})
		m.add(serverSeries, metricPoint{T: start + i*60, V: [4]float64{40, 50, 1, 60}})
	}
	now := start + 26*3600
	site := m.series["example.com"]
	if len(site.Hour) != 25 {
		t.Fatalf("closed hours = %d, want 25 (the 26th is still running)", len(site.Hour))
	}
	for i, h := range site.Hour {
		if h.T != start+int64(i)*3600 || h.V[0] != 120 || h.Disk != 5 {
			t.Fatalf("site hour %d = %+v, want 120 requests", i, h)
		}
	}
	if len(site.Min) > metricMinutes+60 {
		t.Errorf("minute history grew to %d", len(site.Min))
	}
	if h := m.series[serverSeries].Hour[3]; h.V != [4]float64{40, 50, 1, 60} {
		t.Errorf("server levels must average, got %v", h.V)
	}
	if pts, step := m.query("example.com", "24h", now); step != 300 || len(pts) != 288 || pts[10].V[0] != 10 {
		t.Errorf("24h: step=%d points=%d", step, len(pts))
	}
	if pts, step := m.query("example.com", "1h", now); step != 60 || len(pts) != 60 {
		t.Errorf("1h: step=%d points=%d", step, len(pts))
	}
	if pts, _ := m.query("nobody.example", "7d", now); pts == nil || len(pts) != 0 {
		t.Errorf("unknown series must be an empty list, got %v", pts)
	}
}

func TestMetricsSaveAndLoad(t *testing.T) {
	old := metrics
	defer func() { metrics = old }()
	a := &App{cfg: Config{DataDir: t.TempDir()}}
	metrics = &metricStore{series: map[string]*metricSeries{}}
	metrics.add("example.com", metricPoint{T: time.Now().Unix(), V: [4]float64{7, 0, 0, 0}})
	if err := a.saveMetrics(); err != nil {
		t.Fatal(err)
	}
	metrics = &metricStore{series: map[string]*metricSeries{}}
	a.loadMetrics()
	if s := metrics.series["example.com"]; s == nil || len(s.Min) != 1 || s.Min[0].V[0] != 7 {
		t.Fatalf("history lost: %+v", s)
	}
}

func TestParseCPULine(t *testing.T) {
	busy, total := parseCPULine("cpu  100 20 30 800 50 0 5 5 40 0")
	if busy != 160 || total != 1010 {
		t.Fatalf("busy=%v total=%v, want 160 of 1010", busy, total)
	}
}
