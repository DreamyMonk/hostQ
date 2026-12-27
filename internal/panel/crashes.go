package panel

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/ui"
)

// When a part of hostQ crashes, the panel keeps running and remembers here what
// happened, so that an administrator can report it. The list stays on this
// server: nothing sends it anywhere.

type Crash struct {
	When  time.Time `json:"when"`
	Count int       `json:"count"`
	Where string    `json:"where"` // the page or the kind of work
	What  string    `json:"what"`
	Stack []string  `json:"stack"` // places in hostQ's source code
}

const maxCrashes = 10

var crashes struct {
	sync.Mutex
	file string // "" until the panel has started
}

func readCrashes() []Crash {
	list := []Crash{}
	if data, err := os.ReadFile(crashes.file); crashes.file != "" && err == nil {
		_ = json.Unmarshal(data, &list)
	}
	return list
}

func crashList() []Crash {
	crashes.Lock()
	defer crashes.Unlock()
	return readCrashes()
}

func clearCrashes() error {
	crashes.Lock()
	defer crashes.Unlock()
	if err := os.Remove(crashes.file); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func init() { siteuser.OnCrash = noteCrash }

// noteCrash is called where a panic was caught.
func noteCrash(where string, p any) {
	c := Crash{When: time.Now(), Count: 1, Where: where, What: system.Shorten(fmt.Sprint(p), 400), Stack: crashStack()}
	log.Printf("panic: %s: %s\n  %s", c.Where, c.What, strings.Join(c.Stack, "\n  "))
	// File work runs with a website's rights, which do not reach this list.
	siteuser.AsPanel(func() { keepCrash(c) })
}

func keepCrash(c Crash) {
	crashes.Lock()
	defer crashes.Unlock()
	if crashes.file == "" {
		return
	}
	list := []Crash{c}
	for _, old := range readCrashes() {
		if old.What == c.What && len(old.Stack) > 0 && len(c.Stack) > 0 && old.Stack[0] == c.Stack[0] {
			list[0].Count += old.Count
		} else if len(list) < maxCrashes {
			list = append(list, old)
		}
	}
	if data, err := json.MarshalIndent(list, "", "  "); err == nil {
		_ = os.MkdirAll(filepath.Dir(crashes.file), 0700)
		_ = system.WriteFileAtomic(crashes.file, data, 0600)
	}
}

// crashStack names the places in hostQ's own code that led to the panic.
func crashStack() []string {
	pcs := make([]uintptr, 64)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)])
	out, after := []string{}, false
	for {
		f, more := frames.Next()
		if f.Function == "runtime.gopanic" {
			out, after = out[:0], true // what comes before is the clean-up
		} else if i := strings.LastIndex(f.Function, "/"); after && len(out) < 12 && strings.Contains(f.Function, "/hostQ/") {
			name := strings.NewReplacer("(*", "", ")", "", ".", " ").Replace(strings.SplitN(f.Function[i+1:], ".", 2)[1])
			out = append(out, fmt.Sprintf("%s:%d %s", filepath.Base(f.File), f.Line, name))
		}
		if !more {
			return out
		}
	}
}

// catchCrashes shows a page instead of a broken connection.
func catchCrashes(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			p := recover()
			if p == nil {
				return
			}
			if p == http.ErrAbortHandler { // a visitor left during a download
				panic(p)
			}
			noteCrash(r.Method+" "+r.URL.Path, p)
			w.Header().Del("Content-Length")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprintf(w, crashPage, ui.StyleURL())
		}()
		next.ServeHTTP(w, r)
	})
}

const crashPage = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>hostQ</title><link rel="stylesheet" href="%s"></head>
<body><main style="max-width:560px;margin:12vh auto;padding:0 20px"><div class="card"><h1>This page crashed</h1>
<p>The fault is in hostQ, not in something you did. Your websites stay online.</p>
<p>If you run this server, <a href="/support">send a report</a> so that it can be fixed. hostQ has not sent anything by itself.</p>
<p><a class="btn" href="/">Back to the start page</a></p></div></main></body></html>`
