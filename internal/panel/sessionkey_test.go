package panel

import (
	"net/http/httptest"
	"testing"
)

func TestPublicSessionSecretIsNeverUsed(t *testing.T) {
	dir := t.TempDir()
	for configured := range publicSessionSecrets {
		attacker := &App{cfg: Config{JWTSecret: configured}}
		forged := httptest.NewRequest("GET", "/", nil)
		forged.AddCookie(attacker.sessionCookie("admin"))

		a := &App{cfg: Config{DataDir: dir, JWTSecret: configured}}
		a.ensureSessionSecret()
		if isUnsafeSessionSecret(a.cfg.JWTSecret) || len(a.cfg.JWTSecret) != 64 {
			t.Fatalf("configured %q: unsafe key still in use", configured)
		}
		if a.verifySession(forged) {
			t.Fatalf("configured %q: cookie forged with the public secret was accepted", configured)
		}
	}
}

func TestSessionKeyPersistsAndDiffersPerServer(t *testing.T) {
	dir := t.TempDir()
	first := &App{cfg: Config{DataDir: dir}}
	first.ensureSessionSecret()
	req := httptest.NewRequest("GET", "/", nil)
	req.AddCookie(first.sessionCookie("admin"))

	restarted := &App{cfg: Config{DataDir: dir}}
	restarted.ensureSessionSecret()
	if !restarted.verifySession(req) {
		t.Fatal("login did not survive a panel restart")
	}
	other := &App{cfg: Config{DataDir: t.TempDir()}}
	other.ensureSessionSecret()
	if other.verifySession(req) {
		t.Fatal("two servers share the same session key")
	}
}

func TestOperatorSessionSecretIsKept(t *testing.T) {
	a := &App{cfg: Config{DataDir: t.TempDir(), JWTSecret: "my-own-long-secret"}}
	a.ensureSessionSecret()
	if a.cfg.JWTSecret != "my-own-long-secret" {
		t.Fatal("operator-chosen JWT_SECRET was replaced")
	}
}
