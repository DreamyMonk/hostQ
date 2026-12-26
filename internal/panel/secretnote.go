package panel

import (
	"net/http"
	"sync"
	"time"
)

// Passwords that are shown once travel to the next page by a random id, not in
// the address: addresses end up in access logs and in the browser's history.
type secretNote struct {
	values map[string]string
	made   time.Time
}

var secretNotes = struct {
	sync.Mutex
	m map[string]secretNote
}{m: map[string]secretNote{}}

func keepSecretNote(values map[string]string) (id string) {
	id = randomToken()
	secretNotes.Lock()
	defer secretNotes.Unlock()
	for k, n := range secretNotes.m {
		if time.Since(n.made) > 10*time.Minute {
			delete(secretNotes.m, k)
		}
	}
	secretNotes.m[id] = secretNote{values, time.Now()}
	return id
}

// addSecretNote gives a page the note named in its address, once.
func addSecretNote(r *http.Request, data map[string]any) {
	id := r.URL.Query().Get("note")
	if id == "" {
		return
	}
	secretNotes.Lock()
	n, ok := secretNotes.m[id]
	delete(secretNotes.m, id)
	secretNotes.Unlock()
	if ok && time.Since(n.made) <= 10*time.Minute {
		for k, v := range n.values {
			data[k] = v
		}
	}
}
