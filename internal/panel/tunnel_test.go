package panel

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheTunnelHasADoorOfItsOwn(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	m, _ := a.loadSiteMeta("one.com")
	if before := a.renderSite(m, false, false) + a.renderSite(m, true, false) + a.panelProxyVhost("panel.one.com", false, false); strings.Contains(before, "unix:/run/nginx-tunnel") {
		t.Fatal("is open without being asked")
	}
	put(t, a.tunnelStatePath(), "on")
	door := "listen unix:" + tunnelSocket + " ssl;"
	plain := a.renderSite(m, false, false)
	if strings.Count(plain, door) != 1 || !strings.Contains(plain, panelCertFile) {
		t.Errorf("without a certificate:\n%s", plain)
	}
	tls := a.renderSite(m, true, false)
	first := tls[:strings.Index(tls, "listen 443")]
	if strings.Count(tls, door) != 1 || strings.Contains(first, door) || strings.Contains(tls, panelCertFile) {
		t.Error("the tunnel must lead to the website and not to the address that sends everybody to HTTPS")
	}
	if !strings.Contains(a.panelProxyVhost("panel.one.com", true, false), door) {
		t.Error("the panel is not in the tunnel")
	}
	put(t, filepath.Join(filepath.Dir(a.noWebsitePath()), "x.conf"), "")
	conf := a.noWebsiteConf()
	if !strings.Contains(conf, "listen unix:"+tunnelSocket+" ssl default_server;") {
		t.Errorf("another name would show the first website:\n%s", conf)
	}
}

func TestTheFolderOfTheTunnel(t *testing.T) {
	if s := tunnelUnitText(""); !strings.Contains(s, "RuntimeDirectory=nginx-tunnel\nRuntimeDirectoryMode=0750\n") || strings.Contains(s, "chown") {
		t.Error(s)
	}
	if s := tunnelUnitText("cloudflared"); !strings.Contains(s, "ExecStartPost=-/bin/chown root:cloudflared /run/nginx-tunnel\n") {
		t.Error(s)
	}
	was := tuneRun
	defer func() { tuneRun = was }()
	for out, want := range map[string]string{"cloudflared\n": "cloudflared", "root\n": "", "\n": "", "a b; rm\n": ""} {
		tuneRun = func(string, ...string) (string, error) { return out, nil }
		if got := tunnelUser(); got != want {
			t.Errorf("%q: %q", out, got)
		}
	}
}

func TestTheDoorStaysWhileItIsNeeded(t *testing.T) {
	a := siteTestApp(t)
	rootWas, runWas := tuneRoot, tuneRun
	tuneRoot, tuneRun = t.TempDir(), func(string, ...string) (string, error) { return "", nil }
	defer func() { tuneRoot, tuneRun = rootWas, runWas }()
	if err := a.setTunnel(true); err == nil || a.tunnelOn() {
		t.Error("nobody would believe cloudflared")
	}
	put(t, a.tunnelStatePath(), "on")
	if err := makeTunnelDoor(); err != nil {
		t.Fatal(err)
	}
	put(t, a.enabledLinkPath("own.conf"), "server { listen unix:"+tunnelSocket+" ssl; }")
	if err := a.closeTunnel(); err == nil || !a.tunnelOn() {
		t.Error("Nginx would not start again")
	}
	if _, err := os.Stat(onServer(tunnelUnit)); err != nil {
		t.Error("the folder would be missing after a restart")
	}
}

func TestTunnelCard(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	show := func() string {
		w := httptest.NewRecorder()
		a.render(w, "firewall", map[string]any{"Title": "Firewall", "UFW": UFWState{}, "State": Fail2banState{}, "Tunnel": a.tunnelView(), "Output": ""})
		return w.Body.String()
	}
	if s := show(); !strings.Contains(s, `value="tunnel-on"`) || strings.Contains(s, "noTLSVerify") {
		t.Error("the card is wrong while it is off")
	}
	put(t, a.tunnelStatePath(), "on")
	s := show()
	for _, want := range []string{`value="tunnel-off"`, "service: unix&#43;tls:/run/nginx-tunnel/web.sock", "hostname: one.com", "<span class=\"mono\">/run/nginx-tunnel/web.sock</span>"} {
		if !strings.Contains(s, want) && !strings.Contains(strings.ReplaceAll(s, "+", "&#43;"), want) {
			t.Errorf("lacks %s", want)
		}
	}
}
