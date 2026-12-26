package panel

import (
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPanelCertificate(t *testing.T) {
	dir := t.TempDir()
	cert, err := (&panelCert{dir: dir}).get(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"localhost", "127.0.0.1", "::1"} {
		if err := cert.Leaf.VerifyHostname(name); err != nil {
			t.Error(err)
		}
	}
	for _, ip := range ownIPs() {
		if err := cert.Leaf.VerifyHostname(ip.String()); err != nil {
			t.Error(err)
		}
	}
	// A restart keeps the certificate, so browsers do not warn again.
	again, err := (&panelCert{dir: dir}).get(nil)
	if err != nil || certFingerprint(again) != certFingerprint(cert) {
		t.Errorf("a restart changed the certificate (%v)", err)
	}
	if n := len(certFingerprint(cert)); n != 95 {
		t.Errorf("fingerprint has %d characters", n)
	}
	// A broken file is replaced, not a reason to stay down.
	if err := os.WriteFile(filepath.Join(dir, panelCertFile), []byte("junk"), 0644); err != nil {
		t.Fatal(err)
	}
	if fresh, err := (&panelCert{dir: dir}).get(nil); err != nil || certFingerprint(fresh) == certFingerprint(cert) {
		t.Errorf("broken certificate: %v", err)
	}
}

func TestPanelCertificateIsRenewedInTime(t *testing.T) {
	now := time.Now()
	certPEM, keyPEM, err := makePanelCert("panel.example.com", []net.IP{net.ParseIP("203.0.113.5")}, now)
	if err != nil {
		t.Fatal(err)
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := c.VerifyHostname("panel.example.com"); err != nil {
		t.Error(err)
	}
	for _, x := range []struct {
		name   string
		public []string
		after  time.Duration
		want   bool
	}{
		{"new", []string{"203.0.113.5"}, 0, true},
		{"another address", []string{"203.0.113.9"}, 0, false},
		{"another IPv6 address", []string{"203.0.113.5", "2001:db8::7"}, 0, true},
		{"nearly over", nil, (panelCertDays - 20) * 24 * time.Hour, false},
	} {
		if got := certFits(c, x.public, now.Add(x.after)); got != x.want {
			t.Errorf("%s: %v", x.name, got)
		}
	}
}

func TestOnePortSpeaksBoth(t *testing.T) {
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cert := &panelCert{dir: t.TempDir()}
	l := listenEither(inner, &tls.Config{GetCertificate: cert.get})
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, map[bool]string{true: "tls", false: "plain"}[r.TLS != nil])
	})}
	go server.Serve(l)
	defer server.Close()
	// This one says nothing, and must not keep the others waiting.
	silent, err := net.Dial("tcp", inner.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	for url, want := range map[string]string{"https://": "tls", "http://": "plain"} {
		res, err := client.Get(url + inner.Addr().String() + "/")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if string(body) != want {
			t.Errorf("%s got %q", url, body)
		}
	}
}

func TestPlainHTTPFromOutsideIsSentToHTTPS(t *testing.T) {
	h := updateTestApp(t).encryptedOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
	for _, c := range []struct {
		from, path string
		tls        bool
		code       int
	}{
		{"198.51.100.7:4000", "/login?x=1", false, http.StatusFound},
		{"198.51.100.7:4000", "/login", true, http.StatusTeapot},
		{"127.0.0.1:4000", "/login", false, http.StatusTeapot},      // Nginx, SSH tunnel
		{"198.51.100.7:4000", "/healthz", false, http.StatusTeapot}, // the updater, on a server with a fixed address
	} {
		r := httptest.NewRequest("POST", "http://203.0.113.5:8090"+c.path, nil)
		r.RemoteAddr = c.from
		if c.tls {
			r.TLS = &tls.ConnectionState{}
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.code {
			t.Errorf("%+v: %d", c, w.Code)
		}
		if c.code == http.StatusFound && w.Header().Get("Location") != "https://203.0.113.5:8090/login?x=1" {
			t.Errorf("sent to %s", w.Header().Get("Location"))
		}
	}
}

func TestInstallerServesThePanelEncrypted(t *testing.T) {
	setup := readRepoFile(t, "install.sh")
	for _, bad := range []string{"at: http://", "proxy_pass", "ifconfig.me", "This address is not encrypted"} {
		if strings.Contains(setup, bad) {
			t.Errorf("install.sh contains %q", bad)
		}
	}
	for _, name := range []string{"install.sh", "README.md"} {
		if text := readRepoFile(t, name); !strings.Contains(text, "https://") || strings.Contains(text, "http://your-server-ip:8090") {
			t.Errorf("%s still shows a plain address", name)
		}
	}
}

func TestPhpMyAdminNeverSeesThePanelSession(t *testing.T) {
	r := httptest.NewRequest("GET", "/phpmyadmin/", nil)
	r.Header.Set("Cookie", "hostq_session=secret; phpMyAdmin_https=abc; pma_lang=en")
	dropCookie(r, "hostq_session")
	if got := r.Header.Get("Cookie"); got != "phpMyAdmin_https=abc; pma_lang=en" {
		t.Errorf("cookies: %q", got)
	}
}

// The update screen of v0.16.0, opened with http://, has to notice that the new
// version is running. It cannot follow a redirect to HTTPS.
func TestOldUpdateScreenGetsAnAnswer(t *testing.T) {
	a := updateTestApp(t)
	h := a.encryptedOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
	ask := func() (int, string) {
		r := httptest.NewRequest("GET", "http://203.0.113.9:8090/api/update", nil)
		r.RemoteAddr = "198.51.100.7:4000"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	if code, body := ask(); code != 200 || !strings.Contains(body, `"state":"done"`) {
		t.Errorf("after the update: %d %s", code, body)
	}
	s := UpdateState{State: "running", Step: 4, Target: "v9.9.9", Started: time.Now().Unix(), Message: "private detail", Backup: "/var/backups/x"}
	if err := a.writeUpdateState(s); err != nil {
		t.Fatal(err)
	}
	if code, body := ask(); code != 200 || !strings.Contains(body, `"state":"running"`) || !strings.Contains(body, `"step":4`) || strings.Contains(body, "private") || strings.Contains(body, "backups") {
		t.Errorf("during the update: %d %s", code, body)
	}
}
