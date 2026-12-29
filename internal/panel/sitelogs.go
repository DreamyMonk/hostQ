package panel

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// nginxLogDir holds the per-site access and error logs. HOSTQ_NGINX_LOGS
// overrides it for local development.
var nginxLogDir = system.Env("HOSTQ_NGINX_LOGS", "/var/log/nginx")

const (
	logFirstRead = 128 << 10 // how much history a freshly opened log shows
	logMaxRead   = 256 << 10 // most that one poll returns
	logMaxLine   = 4000
)

// LogChunk is one answer to a live-log poll.
type LogChunk struct {
	Exists  bool     `json:"exists"`
	Offset  int64    `json:"offset"` // pass back as ?after= to continue
	Lines   []string `json:"lines"`
	Skipped bool     `json:"skipped"` // older lines were left out
}

// siteLogPath maps a log kind to its file. Kinds are a fixed list, and the
// domain is always one of our own sites, so no path comes from the request.
func siteLogPath(domain, kind string) string {
	switch kind {
	case "access":
		return filepath.Join(nginxLogDir, domain+".access.log")
	case "error":
		return filepath.Join(nginxLogDir, domain+".error.log")
	case "apache":
		return filepath.Join(distro.Here.ApacheLogs, domain+".error.log")
	}
	return ""
}

// readLog returns the complete lines added after offset `after`. A negative
// offset means "first view": the most recent part of the file. When the file is
// shorter than the offset it was rotated, so reading starts over.
func readLog(path string, after int64) (LogChunk, error) {
	chunk := LogChunk{Lines: []string{}}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return chunk, nil
	}
	if err != nil {
		return chunk, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return chunk, err
	}
	chunk.Exists = true
	size, start, limit := st.Size(), after, int64(logMaxRead)
	if after < 0 {
		start, limit = 0, logFirstRead
	} else if after > size {
		start = 0
	}
	midLine := false
	if size-start > limit {
		start = size - limit
		midLine, chunk.Skipped = true, true
	}
	buf := make([]byte, size-start)
	n, err := f.ReadAt(buf, start)
	if err != nil && err != io.EOF {
		return chunk, err
	}
	text := string(buf[:n])
	// Only hand out finished lines; the rest arrives with the next poll.
	end := strings.LastIndexByte(text, '\n')
	if end < 0 {
		chunk.Offset = start
		return chunk, nil
	}
	chunk.Offset = start + int64(end) + 1
	text = text[:end]
	if midLine {
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			text = text[i+1:]
		}
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		if len(line) > logMaxLine {
			line = line[:logMaxLine] + " …"
		}
		chunk.Lines = append(chunk.Lines, line)
	}
	return chunk, nil
}

// apiSiteLogs serves GET /api/site-logs?domain=&kind=&after=
func (a *App) apiSiteLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	site, ok := a.findSite(q.Get("domain"))
	path := siteLogPath(site.Domain, q.Get("kind"))
	if !ok || path == "" {
		http.Error(w, "unknown site or log", http.StatusNotFound)
		return
	}
	after, err := strconv.ParseInt(q.Get("after"), 10, 64)
	if err != nil {
		after = -1
	}
	chunk, err := readLog(path, after)
	if err != nil {
		http.Error(w, "cannot read the log", http.StatusInternalServerError)
		return
	}
	writeJSON(w, chunk)
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

// oldLogsOf lists the older files of a log: access.log.1 on Debian and Ubuntu, and
// access.log-20261229 on Rocky and AlmaLinux.
func oldLogsOf(path string) (files []string) {
	entries, _ := os.ReadDir(filepath.Dir(path))
	for _, e := range entries {
		rest := strings.TrimPrefix(e.Name(), filepath.Base(path))
		if len(rest) > 1 && rest != e.Name() && (rest[0] == '.' || rest[0] == '-') && rest[1] >= '0' && rest[1] <= '9' {
			files = append(files, filepath.Join(filepath.Dir(path), e.Name()))
		}
	}
	return files
}
