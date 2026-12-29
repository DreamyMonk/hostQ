package panel

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DayStat is one day's nginx access-log aggregate for a site.
type DayStat struct {
	Date   string // "2026-05-22"
	Label  string // "22/05" (short label for charts)
	Hits   int
	Bytes  int64
	Unique int
}

// ChartBar is a precomputed bar in the Analytics SVG so the template doesn't
// have to do any arithmetic.
type ChartBar struct {
	Label  string
	Hits   int
	X      int // bar centre x
	BarX   int // bar left x (X - half width)
	Y      int // bar top y
	H      int // bar height
	LabelY int // y for the hits label above the bar
}

// SiteAnalytics is what the Analytics tab renders.
type SiteAnalytics struct {
	Days       []DayStat
	Bars       []ChartBar
	TotalHits  int
	TotalBytes int64
	UniqueHits int
	MaxHits    int
	MaxBytes   int64
	Window     string // "last 7 days", etc.
	HumanBytes string
	HasLog     bool
}

// nginx combined-format line:
//
//	1.2.3.4 - user [27/May/2026:10:46:21 +0000] "GET /path HTTP/2.0" 200 1234 "ref" "ua"
var nginxLineRe = regexp.MustCompile(`^(\S+) \S+ \S+ \[([^\]]+)\] "[^"]*" (\d{3}) (\d+|-)`)

const nginxTimeLayout = "02/Jan/2006:15:04:05 -0700"

// siteAnalytics parses the last `days` days of /var/log/nginx/<domain>.access.log
// plus any rotated gzipped copies. Returns per-day counts even when no log
// file exists yet (zeroed entries so the chart still draws a frame).
var analyticsBusy sync.Map // a lock for each website

// siteAnalytics reads all logs of a website, which is a lot of work on a busy
// one. The longer it took, the longer the answer is kept, up to a quarter of an hour.
func (a *App) siteAnalytics(domain string, days int) SiteAnalytics {
	key := fmt.Sprintf("analytics:%s:%d", domain, days)
	busy, _ := analyticsBusy.LoadOrStore(domain, &sync.Mutex{})
	busy.(*sync.Mutex).Lock()
	defer busy.(*sync.Mutex).Unlock()
	if v, ok := a.cache.get(key); ok {
		return v.(SiteAnalytics)
	}
	var result SiteAnalytics
	start := time.Now()
	gently(func() { result = readAnalytics(domain, days) })
	keep := time.Minute + 60*time.Since(start)
	if keep > 15*time.Minute {
		keep = 15 * time.Minute
	}
	if keep > 2*time.Minute {
		result.Window += ", counted at " + start.Format("15:04")
	}
	a.cache.set(key, result, keep)
	return result
}

// fingerprint is FNV-1a: two visitors getting the same number is very unlikely,
// and would only make the count one too low.
func fingerprint(b []byte) uint64 {
	h := uint64(14695981039346656037)
	for _, c := range b {
		h = (h ^ uint64(c)) * 1099511628211
	}
	return h
}

func readAnalytics(domain string, days int) SiteAnalytics {
	if days <= 0 {
		days = 7
	}
	now := time.Now().UTC()
	earliest := now.AddDate(0, 0, -(days - 1))

	buckets := map[string]*DayStat{}
	// One small number for each visitor, and which days they came. Keeping the
	// addresses took over 100 MB for a busy website.
	visitors := map[uint64]uint64{}
	dayBit := map[string]uint64{}
	dateKeys := make([]string, 0, days)
	for i := 0; i < days; i++ {
		t := earliest.AddDate(0, 0, i)
		key := t.Format("2006-01-02")
		dateKeys = append(dateKeys, key)
		buckets[key] = &DayStat{Date: key, Label: t.Format("02/01")}
		dayBit[key] = 1 << uint(i%64)
	}

	result := SiteAnalytics{Window: "last " + strconv.Itoa(days) + " days"}

	base := siteLogPath(domain, "access")
	files := append([]string{base}, oldLogsOf(base)...)
	sort.Strings(files)
	first := earliest.Truncate(24 * time.Hour)

	anyRead := false
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		anyRead = true
		if info, err := f.Stat(); err == nil && info.ModTime().Before(first) {
			_ = f.Close()
			continue // everything in it is older
		}
		var r io.Reader = f
		if strings.HasSuffix(path, ".gz") {
			gz, err := gzip.NewReader(f)
			if err != nil {
				_ = f.Close()
				continue
			}
			r = gz
		}
		s := bufio.NewScanner(r)
		s.Buffer(make([]byte, 64*1024), 1024*1024)
		for s.Scan() {
			m := nginxLineRe.FindSubmatch(s.Bytes())
			if m == nil {
				continue
			}
			ip, raw, bytesStr := fingerprint(m[1]), string(m[2]), string(m[4])
			t, err := time.Parse(nginxTimeLayout, raw)
			if err != nil {
				continue
			}
			key := t.UTC().Format("2006-01-02")
			b, ok := buckets[key]
			if !ok {
				continue
			}
			b.Hits++
			result.TotalHits++
			if n, err := strconv.ParseInt(bytesStr, 10, 64); err == nil {
				b.Bytes += n
				result.TotalBytes += n
				if n > result.MaxBytes {
					result.MaxBytes = n
				}
			}
			if bit := dayBit[key]; visitors[ip]&bit == 0 {
				visitors[ip] |= bit
				b.Unique++
			}
		}
		_ = f.Close()
	}

	result.UniqueHits = len(visitors)
	result.HasLog = anyRead

	for _, key := range dateKeys {
		b := *buckets[key]
		if b.Hits > result.MaxHits {
			result.MaxHits = b.Hits
		}
		result.Days = append(result.Days, b)
	}
	result.HumanBytes = humanSize(result.TotalBytes)

	// Precompute the SVG bar geometry so the template doesn't have to do
	// any arithmetic across int/int64 types. viewBox is 0 0 700 260; the
	// drawable area is x: 40..690, y: 40..220 (height 180).
	const (
		chartLeft   = 40
		chartRight  = 690
		chartTop    = 40
		chartBottom = 220
		chartHeight = chartBottom - chartTop
		barWidth    = 32
	)
	usable := chartRight - chartLeft
	max := result.MaxHits
	if max < 1 {
		max = 1
	}
	if n := len(result.Days); n > 0 {
		step := usable / n
		for i, d := range result.Days {
			x := chartLeft + step/2 + i*step
			h := d.Hits * chartHeight / max
			y := chartBottom - h
			result.Bars = append(result.Bars, ChartBar{
				Label:  d.Label,
				Hits:   d.Hits,
				X:      x,
				BarX:   x - barWidth/2,
				Y:      y,
				H:      h,
				LabelY: y - 6,
			})
		}
	}
	return result
}
