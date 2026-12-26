package panel

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// DBCred is a remembered MariaDB user credential used for phpMyAdmin single
// sign-on. Only users whose passwords were created or reset through the panel
// are stored — anything generated manually via the mysql CLI is invisible.
type DBCred struct {
	User     string `json:"user"`
	Password string `json:"password"`
	Domain   string `json:"domain"`
	Updated  string `json:"updated"`
}

var credsMu sync.Mutex

func (a *App) credsPath() string {
	return filepath.Join(a.cfg.DataDir, "db-creds.json")
}

func (a *App) loadCreds() map[string]DBCred {
	credsMu.Lock()
	defer credsMu.Unlock()
	out, _ := a.readCreds()
	return out
}

func (a *App) readCreds() (map[string]DBCred, error) {
	out := map[string]DBCred{}
	data, err := os.ReadFile(a.credsPath())
	if os.IsNotExist(err) {
		return out, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &out)
	}
	if out == nil {
		out = map[string]DBCred{}
	}
	return out, err
}

// editCreds changes the file under one lock, so that two requests cannot lose
// each other's change. A file that cannot be read is left as it is.
func (a *App) editCreds(edit func(map[string]DBCred)) {
	credsMu.Lock()
	defer credsMu.Unlock()
	creds, err := a.readCreds()
	if err == nil {
		edit(creds)
		data, _ := json.MarshalIndent(creds, "", "  ")
		if err = os.MkdirAll(a.cfg.DataDir, 0700); err == nil {
			err = system.WriteFileAtomic(a.credsPath(), data, 0600)
		}
	}
	if err != nil {
		log.Printf("saved database passwords: %v", err)
	}
}

func (a *App) rememberCred(user, password, domain string) {
	if user == "" || password == "" {
		return
	}
	a.editCreds(func(creds map[string]DBCred) {
		if domain == "" {
			domain = creds[user].Domain
		}
		creds[user] = DBCred{User: user, Password: password, Domain: domain, Updated: time.Now().Format(time.RFC3339)}
	})
}

func (a *App) forgetCred(user string) {
	a.editCreds(func(creds map[string]DBCred) { delete(creds, user) })
}

func (a *App) lookupCred(user string) (DBCred, error) {
	creds := a.loadCreds()
	if c, ok := creds[user]; ok {
		return c, nil
	}
	return DBCred{}, errors.New("no remembered password for user " + user)
}
