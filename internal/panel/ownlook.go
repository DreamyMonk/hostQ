package panel

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// hostQ opens websites that are closed for everybody else: a test copy behind its
// password, and a website that is being changed. It shows a key for that. The address
// 127.0.0.1 would not do, because every other website of the server can use it too. Each
// website has another key, since its own PHP sees what hostQ sends.

const lookHeader = "X-Hostq-Look"

var lookSecret = newLookSecret() // until the panel has read the one of this server

func newLookSecret() []byte {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		log.Fatal("cannot generate a key: ", err)
	}
	return b
}

func (a *App) loadLookSecret() {
	p := filepath.Join(a.cfg.DataDir, "look.key")
	if data, err := os.ReadFile(p); err == nil {
		if b, err := hex.DecodeString(strings.TrimSpace(string(data))); err == nil && len(b) == 32 {
			lookSecret = b
			return
		}
	}
	err := os.MkdirAll(a.cfg.DataDir, 0700)
	if err == nil {
		err = system.WriteFileAtomic(p, []byte(hex.EncodeToString(lookSecret)+"\n"), 0600)
	}
	if err != nil {
		log.Printf("the key for test copies could not be saved: %v", err)
	}
}

func lookKey(host string) string {
	m := hmac.New(sha256.New, lookSecret)
	m.Write([]byte(strings.TrimPrefix(strings.ToLower(host), "www.")))
	return hex.EncodeToString(m.Sum(nil))[:40]
}

// asHostQ signs a request to a website on this server.
func asHostQ(r *http.Request) {
	r.Header.Set("User-Agent", "hostQ")
	r.Header.Set(lookHeader, lookKey(r.URL.Hostname()))
}

// testKeyPath is a part of the Nginx settings of a test copy. Only root can read it, unlike
// the rest of them.
func (a *App) testKeyPath(domain string) string {
	return filepath.Join(a.cfg.DataDir, "sites", domain+".look.conf")
}

func (a *App) saveTestKey(domain string) error {
	p := a.testKeyPath(domain)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		return err
	}
	return system.WriteFileAtomic(p, []byte(`if ($http_x_hostq_look = "`+lookKey(domain)+`") { set $hostq_test off; }`+"\n"), 0600)
}
