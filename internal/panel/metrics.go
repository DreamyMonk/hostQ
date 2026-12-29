package panel

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// The panel samples the server and every site once a minute. A minute-by-minute
// history is kept for a day and hourly figures for 30 days, in memory and in
// one small file, so graphs need no extra service.
//
// Sites share PHP-FPM pools, so CPU and memory can only be measured honestly
// for the whole server. Per site hostQ records what it can attribute exactly:
// requests, traffic, errors and disk use.

const (
	metricMinutes = 24 * 60
	metricHours   = 30 * 24
	serverSeries  = "" // map key of the whole-server series
	maxLogPerTick = 32 << 20
)

// metricPoint holds four values. Server: CPU %, memory %, load, disk %.
// Site: requests, bytes sent, 4xx, 5xx; Disk is the site's size in bytes.
type metricPoint struct {
	T    int64      `json:"t"`
	V    [4]float64 `json:"v"`
	Disk float64    `json:"d,omitempty"`
}

type metricSeries struct {
	Min  []metricPoint `json:"min"`
	Hour []metricPoint `json:"hour"`
}

type logCursor struct {
	seen bool
	file os.FileInfo // which file it is, also under another name
	off  int64
}

type metricStore struct {
	mu      sync.Mutex
	series  map[string]*metricSeries
	cursors map[string]*logCursor // used only by the sampling goroutine
	sizes   map[string]float64    // latest disk use per site, in bytes
	months  map[string]monthUse   // traffic of the calendar month, see limits.go
}

var metrics = &metricStore{series: map[string]*metricSeries{}, cursors: map[string]*logCursor{}, sizes: map[string]float64{}}

// combine merges points into one: site counters add up, server levels average.
func combine(pts []metricPoint, t int64, sum bool) metricPoint {
	out := metricPoint{T: t}
	for _, p := range pts {
		for i, v := range p.V {
			out.V[i] += v
		}
		if p.Disk > 0 {
			out.Disk = p.Disk
		}
	}
	if !sum && len(pts) > 0 {
		for i := range out.V {
			out.V[i] /= float64(len(pts))
		}
	}
	return out
}

// bucket groups points into steps of `step` seconds.
func bucket(pts []metricPoint, step int64, sum bool) []metricPoint {
	out := []metricPoint{}
	for i := 0; i < len(pts); {
		t := pts[i].T - pts[i].T%step
		j := i
		for j < len(pts) && pts[j].T-pts[j].T%step == t {
			j++
		}
		out = append(out, combine(pts[i:j], t, sum))
		i = j
	}
	return out
}

func since(pts []metricPoint, t int64) []metricPoint {
	for i, p := range pts {
		if p.T >= t {
			return pts[i:]
		}
	}
	return nil
}

// add appends a minute sample and closes any hour that has finished.
func (m *metricStore) add(name string, p metricPoint) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.series[name]
	if s == nil {
		s = &metricSeries{}
		m.series[name] = s
	}
	if n := len(s.Min); n > 0 && s.Min[n-1].T >= p.T {
		return // the clock went backwards; keep the series ordered
	}
	s.Min = append(s.Min, p)
	hour := p.T - p.T%3600
	from := int64(0)
	if n := len(s.Hour); n > 0 {
		from = s.Hour[n-1].T + 3600
	}
	for _, h := range bucket(since(s.Min, from), 3600, name != serverSeries) {
		if h.T >= from && h.T < hour {
			s.Hour = append(s.Hour, h)
		}
	}
	// Copy when trimming so the dropped points can be freed.
	if len(s.Min) > metricMinutes+60 {
		s.Min = append([]metricPoint(nil), s.Min[len(s.Min)-metricMinutes:]...)
	}
	if len(s.Hour) > metricHours+24 {
		s.Hour = append([]metricPoint(nil), s.Hour[len(s.Hour)-metricHours:]...)
	}
}

// query returns the points for a graph range and the seconds each one covers.
func (m *metricStore) query(name, rng string, now int64) ([]metricPoint, int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.series[name]
	if s == nil {
		s = &metricSeries{}
	}
	sum := name != serverSeries
	switch rng {
	case "24h":
		return bucket(since(s.Min, now-86400), 300, sum), 300
	case "7d":
		return append([]metricPoint{}, since(s.Hour, now-7*86400)...), 3600
	case "30d":
		return bucket(since(s.Hour, now-30*86400), 4*3600, sum), 4 * 3600
	}
	return append([]metricPoint{}, since(s.Min, now-3600)...), 60
}

func countLines(r io.Reader, p *metricPoint) {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 64*1024), 1024*1024)
	for s.Scan() {
		f := nginxLineRe.FindSubmatch(s.Bytes())
		if f == nil {
			continue
		}
		p.V[0]++
		n := 0.0
		for _, c := range f[4] {
			if c >= '0' && c <= '9' {
				n = n*10 + float64(c-'0')
			}
		}
		p.V[1] += n
		switch f[3][0] {
		case '4':
			p.V[2]++
		case '5':
			p.V[3]++
		}
	}
}

// sampleLog counts the requests logged since the previous call. The first call
// only remembers the position, so old traffic is not counted as new.
func (c *logCursor) finishOld(path string, p *metricPoint) {
	for _, name := range oldLogsOf(path) {
		old, err := os.Open(name)
		if err != nil {
			continue
		}
		st, err := old.Stat()
		mine := err == nil && os.SameFile(c.file, st)
		if mine && st.Size() > c.off {
			countLines(io.NewSectionReader(old, c.off, system.Min(st.Size()-c.off, maxLogPerTick)), p)
		}
		_ = old.Close()
		if mine {
			return
		}
	}
}

func (c *logCursor) sampleLog(path string, p *metricPoint) bool {
	f, err := os.Open(path)
	if err != nil {
		// No log yet: when one appears, all of it is new.
		if c.file != nil && os.IsNotExist(err) {
			c.finishOld(path, p)
		}
		c.seen, c.off, c.file = true, 0, nil
		return os.IsNotExist(err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return false
	}
	size := st.Size()
	if !c.seen {
		c.seen, c.off, c.file = true, size, st
		return false
	}
	if rotated := c.file != nil && !os.SameFile(c.file, st); rotated || size < c.off {
		// Finish the old file, then start on the new one.
		if rotated {
			c.finishOld(path, p)
		}
		c.off = 0
	}
	c.file = st
	if size-c.off > maxLogPerTick {
		c.off = size - maxLogPerTick
	}
	// Stop at the last finished line; nginx may be writing the next one.
	end := size
	tailLen := system.Min(size-c.off, 64*1024)
	if tailLen > 0 {
		buf := make([]byte, tailLen)
		if n, _ := f.ReadAt(buf, size-tailLen); n > 0 {
			i := strings.LastIndexByte(string(buf[:n]), '\n')
			if i < 0 {
				return true
			}
			end = size - tailLen + int64(i) + 1
		}
	}
	countLines(io.NewSectionReader(f, c.off, end-c.off), p)
	c.off = end
	return true
}

// sampleAll takes one sample of the server and of every site.
func (a *App) sampleAll(now time.Time) {
	t := now.Unix() - now.Unix()%60
	if v, ok := a.serverSample(); ok {
		metrics.add(serverSeries, metricPoint{T: t, V: v})
	}
	live := map[string]bool{serverSeries: true}
	for _, site := range a.listSites() {
		live[site.Domain] = true
		c := metrics.cursors[site.Domain]
		if c == nil {
			c = &logCursor{}
			metrics.cursors[site.Domain] = c
		}
		p := metricPoint{T: t, Disk: metrics.size(site.Domain)}
		if c.sampleLog(siteLogPath(site.Domain, "access"), &p) {
			metrics.addMonth(site.Domain, p.V[1], now)
			metrics.add(site.Domain, p)
		}
	}
	// Forget deleted sites, but never on an empty list, which can also mean the
	// Nginx folder could not be read for a moment.
	if len(live) > 1 {
		metrics.mu.Lock()
		for name := range metrics.series {
			if !live[name] {
				delete(metrics.series, name)
				delete(metrics.cursors, name)
				delete(metrics.sizes, name)
				delete(metrics.months, name)
			}
		}
		metrics.mu.Unlock()
	}
}

func (m *metricStore) size(domain string) float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sizes[domain]
}

// measureSizes walks each site's folder every six hours, one at a time and at
// the lowest priority, because large sites hold many files. New websites are
// measured within the hour. Sizes known from before a restart are used first.
func (a *App) measureSizes() {
	first := 0
	metrics.mu.Lock()
	if len(metrics.sizes) > 0 {
		first = 1
	}
	metrics.mu.Unlock()
	for hour := first; ; hour++ {
		for _, site := range a.listSites() {
			if hour%6 != 0 && metrics.size(site.Domain) > 0 {
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			var out []byte
			var err error
			gently(func() {
				out, err = exec.CommandContext(ctx, "du", "-sk", filepath.Join(a.cfg.WebRoot, site.Domain)).Output()
			})
			cancel()
			f := strings.Fields(string(out))
			if err != nil && ctx.Err() != nil || len(f) == 0 {
				continue // it also complains when a file vanished meanwhile, but its sum is fine
			}
			if kb, err := strconv.ParseFloat(f[0], 64); err == nil {
				metrics.mu.Lock()
				metrics.sizes[site.Domain] = kb * 1024
				metrics.mu.Unlock()
			}
		}
		time.Sleep(time.Hour)
	}
}

func (a *App) metricsPath() string { return filepath.Join(a.cfg.DataDir, "metrics.json.gz") }

func (a *App) loadMetrics() {
	f, err := os.Open(a.metricsPath())
	if err != nil {
		return
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return
	}
	loaded := map[string]*metricSeries{}
	if err := json.NewDecoder(gz).Decode(&loaded); err != nil {
		log.Printf("metrics history ignored: %v", err)
		return
	}
	metrics.mu.Lock()
	defer metrics.mu.Unlock()
	for name, s := range loaded {
		if s == nil {
			continue
		}
		metrics.series[name] = s
		if n := len(s.Min); n > 0 && s.Min[n-1].Disk > 0 {
			metrics.sizes[name] = s.Min[n-1].Disk
		}
	}
}

func (a *App) saveMetrics() error {
	var buf strings.Builder
	gz := gzip.NewWriter(&buf)
	metrics.mu.Lock()
	err := json.NewEncoder(gz).Encode(metrics.series)
	metrics.mu.Unlock()
	if err == nil {
		err = gz.Close()
	}
	if err != nil {
		return err
	}
	return system.WriteFileAtomic(a.metricsPath(), []byte(buf.String()), 0600)
}

// runMetrics samples on every full minute and saves every ten.
func (a *App) runMetrics() {
	a.loadMetrics()
	a.loadTraffic()
	go a.measureSizes()
	for i := 1; ; i++ {
		now := time.Now()
		time.Sleep(now.Truncate(time.Minute).Add(time.Minute).Sub(now))
		a.sampleAll(time.Now())
		go a.keepTrafficLimits(time.Now())
		a.keepFoldersShut()
		go a.watchServer(time.Now())
		go a.watchAlerts(time.Now())
		if i%wpCronMinutes == 0 {
			go a.runWPCron(askSite)
			go a.closeAllSecrets()
		}
		if i%webpMinutes == 0 {
			go a.runWebP()
		}
		if i%10 == 0 {
			if err := a.saveTraffic(); err != nil {
				log.Printf("traffic counters not saved: %v", err)
			}
			if err := a.saveMetrics(); err != nil {
				log.Printf("metrics history not saved: %v", err)
			}
		}
	}
}

// apiMetrics serves GET /api/metrics?domain=&range=1h|24h|7d|30d. An empty
// domain means the whole server.
func (a *App) apiMetrics(w http.ResponseWriter, r *http.Request) {
	domain := r.URL.Query().Get("domain")
	if domain != "" {
		if _, ok := a.findSite(domain); !ok {
			http.Error(w, "unknown site", http.StatusNotFound)
			return
		}
	}
	now := time.Now().Unix()
	pts, step := metrics.query(domain, r.URL.Query().Get("range"), now)
	writeJSON(w, map[string]interface{}{"now": now, "step": step, "points": pts})
}

// parseCPULine reads the "cpu ..." totals of /proc/stat. Idle and I/O wait count
// as idle; guest time is already part of user time.
func parseCPULine(line string) (busy, total float64) {
	f := strings.Fields(line)
	if len(f) < 5 || f[0] != "cpu" {
		return 0, 0
	}
	for i, s := range f[1:] {
		if i > 7 {
			break
		}
		n, _ := strconv.ParseFloat(s, 64)
		total += n
		if i != 3 && i != 4 {
			busy += n
		}
	}
	return busy, total
}

func (a *App) monitoring(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		if r.FormValue("action") == "swap" {
			a.addSwap(w, r)
			return
		}
		http.Redirect(w, r, "/monitoring", http.StatusSeeOther)
		return
	}
	machine, software := a.serverFacts()
	a.render(w, "monitoring", map[string]any{"Title": "Monitoring", "Sites": a.listSites(), "Machine": machine, "Software": software, "NoSwap": swapMissing()})
}
