package panel

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// Session cookies are signed with this key, so anyone who knows it can forge an
// admin login. Releases before v0.15.0 shipped a fixed value in .env.example,
// and install.sh copied it to every server. Every placeholder this repository
// has ever published is listed here and must never be accepted again.
var publicSessionSecrets = map[string]bool{
	"":                            true,
	"change_this_hostq_secret":    true,
	"change_this_hostq_go_secret": true,
	"change-this-secret":          true,
	"your_super_secret_jwt_key_change_this_in_production": true,
}

const panelEnvFile = "/opt/hostq/.env.local"

func isUnsafeSessionSecret(s string) bool {
	return publicSessionSecrets[strings.TrimSpace(s)]
}

// ensureSessionSecret makes sure the panel signs cookies with a key unique to
// this server. An operator-chosen JWT_SECRET is honoured; otherwise a random
// key is created once in <DataDir>/session.key and reused after that.
func (a *App) ensureSessionSecret() {
	if !isUnsafeSessionSecret(a.cfg.JWTSecret) {
		// Installers before v0.20.0 left this file readable by every website.
		if err := os.Chmod(panelEnvFile, 0600); err != nil && !os.IsNotExist(err) {
			log.Printf("%s holds the key that signs logins, and others may read it: %v", panelEnvFile, err)
		}
		return
	}
	path := filepath.Join(a.cfg.DataDir, "session.key")
	if data, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(data))) >= 64 {
		a.cfg.JWTSecret = strings.TrimSpace(string(data))
		return
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		log.Fatal("cannot generate a session key: ", err)
	}
	a.cfg.JWTSecret = hex.EncodeToString(buf)
	err := os.MkdirAll(a.cfg.DataDir, 0700)
	if err == nil {
		err = system.WriteFileAtomic(path, []byte(a.cfg.JWTSecret+"\n"), 0600)
	}
	if err != nil {
		// Still safe: the key lives in memory, so logins just end on restart.
		log.Printf("session key could not be saved, logins will not survive a restart: %v", err)
	}
}
