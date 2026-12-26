package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// Long actions (issuing a certificate, installing packages, restoring a
// backup) can outlast the timeout of whatever proxy sits in front of the
// panel. The page script therefore submits forms with the X-HostQ-Job header:
// the unchanged handler runs detached from the request, and the page polls
// /api/job for its outcome. Without JavaScript forms still post normally.

const (
	jobHeader = "X-HostQ-Job"
	// resultHeader lets a handler say how it went; "failed" marks the job red.
	resultHeader = "X-HostQ-Result"
	// Quick actions finish within this and need no polling at all.
	jobGrace = 1200 * time.Millisecond
	jobKeep  = 30 * time.Minute
)

type job struct {
	done     chan struct{}
	rec      *jobRecorder
	finished time.Time
}

type jobStore struct {
	mu   sync.Mutex
	jobs map[string]*job
}

var jobs = &jobStore{jobs: map[string]*job{}}

// jobRecorder keeps a handler's response so that it can be collected later.
type jobRecorder struct {
	header http.Header
	code   int
	body   bytes.Buffer
}

func (r *jobRecorder) Header() http.Header { return r.header }
func (r *jobRecorder) WriteHeader(code int) {
	if r.code == 0 {
		r.code = code
	}
}
func (r *jobRecorder) Write(b []byte) (int, error) {
	r.WriteHeader(http.StatusOK)
	return r.body.Write(b)
}

// jobReply is what the page script receives.
type jobReply struct {
	ID       string `json:"id"`
	Done     bool   `json:"done"`
	Failed   bool   `json:"failed,omitempty"`
	Location string `json:"location,omitempty"`
	HTML     string `json:"html,omitempty"`
	Error    string `json:"error,omitempty"`
}

func runAsJob(w http.ResponseWriter, r *http.Request, next http.HandlerFunc) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "The form could not be read.", http.StatusBadRequest)
		return
	}
	// The request's own context ends with this response; the work must not.
	req := r.Clone(context.Background())
	req.Body = http.NoBody
	j := &job{done: make(chan struct{}), rec: &jobRecorder{header: http.Header{}}}
	id := randomToken()
	jobs.mu.Lock()
	for old, o := range jobs.jobs {
		if !o.finished.IsZero() && time.Since(o.finished) > jobKeep {
			delete(jobs.jobs, old)
		}
	}
	jobs.jobs[id] = j
	jobs.mu.Unlock()

	go func() {
		defer func() {
			// net/http only recovers panics on its own goroutines.
			if p := recover(); p != nil {
				noteCrash(req.Method+" "+req.URL.Path+" "+system.Shorten(req.PostFormValue("action"), 40), p)
				j.rec = &jobRecorder{header: http.Header{}, code: http.StatusInternalServerError}
				j.rec.body.WriteString("hostQ crashed while doing this. Your websites stay online. The administrator can report it under Send a report.")
			}
			jobs.mu.Lock()
			j.finished = time.Now()
			jobs.mu.Unlock()
			close(j.done)
		}()
		next(j.rec, req)
	}()

	grace := jobGrace
	if req.PostFormValue("current") != "" {
		// A new password ends the session that would ask for the result.
		grace = time.Minute
	}
	select {
	case <-j.done:
	case <-time.After(grace):
	}
	select {
	case <-j.done:
		// Only the browser that sent the form gets the new session.
		for _, c := range j.rec.header.Values("Set-Cookie") {
			w.Header().Add("Set-Cookie", c)
		}
	default:
	}
	writeJobReply(w, id, j)
}

func writeJobReply(w http.ResponseWriter, id string, j *job) {
	reply := jobReply{ID: id}
	select {
	case <-j.done:
		reply.Done = true
		reply.Failed = j.rec.code >= 400 || j.rec.header.Get(resultHeader) == "failed"
		reply.Location = j.rec.header.Get("Location")
		switch {
		case reply.Location != "":
		case j.rec.code >= 400:
			reply.Error = system.Tail(j.rec.body.String(), 600)
		default:
			reply.HTML = j.rec.body.String()
		}
	default:
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(reply)
}

// apiJob answers GET /api/job?id=.
func (a *App) apiJob(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	jobs.mu.Lock()
	j := jobs.jobs[id]
	jobs.mu.Unlock()
	if j == nil {
		http.Error(w, "unknown job", http.StatusNotFound)
		return
	}
	writeJobReply(w, id, j)
}
