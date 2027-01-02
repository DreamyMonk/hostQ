package panel

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// A server without open ports can show its websites through a Cloudflare Tunnel. The
// program cloudflared then brings the visitors, and says in a header who they are. On
// 127.0.0.1, every website of this server could say the same and pretend to be somebody
// else. So Nginx gets a door of its own for the tunnel: a socket in a folder that only root
// and cloudflared can open. What comes through it is believed.
//
// The door speaks TLS, so a website sees a visitor with HTTPS, as the visitor does.

const (
	tunnelDir    = "/run/nginx-tunnel" // SELinux knows this name as one of Nginx
	tunnelSocket = tunnelDir + "/web.sock"
	tunnelConf   = "/etc/nginx/conf.d/hostq-tunnel.conf"
	tunnelUnit   = "/etc/systemd/system/nginx.service.d/hostq-tunnel.conf"
)

func (a *App) tunnelStatePath() string { return filepath.Join(a.cfg.DataDir, "tunnel-on") }

func (a *App) tunnelOn() bool { return system.FileExists(a.tunnelStatePath()) }

// tunnelListen is for the server block that shows a website. One without a certificate gets
// that of the panel: only cloudflared sees it.
func (a *App) tunnelListen(hasCert bool) string {
	if !a.tunnelOn() {
		return ""
	}
	s := "    listen unix:" + tunnelSocket + " ssl;\n"
	if !hasCert {
		s += a.panelCertLines()
	}
	return s
}

func (a *App) panelCertLines() string {
	return "    ssl_certificate " + filepath.ToSlash(filepath.Join(a.cfg.DataDir, panelCertFile)) + ";\n    ssl_certificate_key " +
		filepath.ToSlash(filepath.Join(a.cfg.DataDir, panelKeyFile)) + ";\n" + tlsLines()
}

var unixUserRe = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)

// tunnelUser is the user of cloudflared when it is not root.
func tunnelUser() string {
	out, err := tuneRun("systemctl", "show", "-p", "User", "--value", "cloudflared")
	user := strings.TrimSpace(string(out))
	if err != nil || user == "root" || !unixUserRe.MatchString(user) {
		return ""
	}
	return user
}

// tunnelUnitText: systemd makes the folder before Nginx starts, and removes it with the
// socket when Nginx has ended. After a crash, an old socket would keep it from starting.
func tunnelUnitText(user string) string {
	text := "# hostQ managed: the door for a Cloudflare Tunnel.\n[Service]\nRuntimeDirectory=" + filepath.Base(tunnelDir) + "\nRuntimeDirectoryMode=0750\n"
	if user != "" {
		text += "ExecStartPost=-/bin/chown root:" + user + " " + tunnelDir + "\n"
	}
	return text
}

const tunnelConfText = "# hostQ managed: the visitors of a Cloudflare Tunnel. Only root and cloudflared can open its socket.\nset_real_ip_from unix:;\n"

// makeTunnelDoor is also for the start of the panel: without the folder, Nginx would not
// start again.
func makeTunnelDoor() error {
	user := tunnelUser()
	unit := onServer(tunnelUnit)
	if text := tunnelUnitText(user); readServer(tunnelUnit) != text {
		if err := os.MkdirAll(filepath.Dir(unit), 0755); err != nil {
			return err
		}
		if err := system.WriteFileAtomic(unit, []byte(text), 0644); err != nil {
			return err
		}
		if out, err := tuneRun("systemctl", "daemon-reload"); err != nil {
			return system.CommandError([]byte(out), err)
		}
	}
	dir := onServer(tunnelDir)
	if err := os.MkdirAll(dir, 0750); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0750); err != nil {
		return err
	}
	if user != "" {
		if out, err := tuneRun("chown", "root:"+user, dir); err != nil {
			return system.CommandError([]byte(out), err)
		}
	}
	distro.Relabel(dir)
	return nil
}

func (a *App) ensureTunnel() {
	if !a.tunnelOn() {
		return
	}
	if err := makeTunnelDoor(); err != nil {
		log.Printf("the door for the Cloudflare Tunnel: %v", err)
	}
}

// usesTunnel names a file of Nginx that still needs the door.
func (a *App) usesTunnel() string {
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(a.enabledLinkPath("x")), "*"))
	more, _ := filepath.Glob(filepath.Join(filepath.Dir(a.noWebsitePath()), "*.conf"))
	for _, p := range append(files, more...) {
		if data, err := os.ReadFile(p); err == nil && bytes.Contains(data, []byte("unix:"+tunnelSocket)) {
			return filepath.Base(p)
		}
	}
	return ""
}

// setTunnel opens or closes the door for every website. The caller holds the configuration
// lock.
func (a *App) setTunnel(on bool) error {
	if on == a.tunnelOn() && on {
		return makeTunnelDoor()
	}
	if on {
		if !system.FileExists(onServer(realIPPath)) {
			return errors.New("Nginx has other settings for the addresses of visitors on this server, so hostQ cannot set up the tunnel")
		}
		if _, err := (&panelCert{dir: a.cfg.DataDir}).get(nil); err != nil {
			return err
		}
		if err := makeTunnelDoor(); err != nil {
			a.removeTunnelDoor()
			return err
		}
		err := system.WriteFileAtomic(onServer(tunnelConf), []byte(tunnelConfText), 0644)
		if err == nil {
			err = system.WriteFileAtomic(a.tunnelStatePath(), []byte("on\n"), 0600)
		}
		if err == nil {
			err = a.rebuildForTunnel()
		}
		if err != nil {
			if e := a.closeTunnel(); e != nil {
				log.Printf("the tunnel could not be taken back: %v", e)
			}
			return err
		}
		return nil
	}
	return a.closeTunnel()
}

func (a *App) closeTunnel() error {
	_ = os.Remove(a.tunnelStatePath())
	if err := a.rebuildForTunnel(); err != nil {
		if a.usesTunnel() != "" { // Nginx would not start without the folder
			_ = system.WriteFileAtomic(a.tunnelStatePath(), []byte("on\n"), 0600)
		}
		return err
	}
	if name := a.usesTunnel(); name != "" {
		_ = system.WriteFileAtomic(a.tunnelStatePath(), []byte("on\n"), 0600)
		return fmt.Errorf("the settings of %s still use the tunnel", name)
	}
	a.removeTunnelDoor()
	return testAndReloadNginx()
}

func (a *App) removeTunnelDoor() {
	_ = os.Remove(onServer(tunnelConf))
	if os.Remove(onServer(tunnelUnit)) == nil {
		_, _ = tuneRun("systemctl", "daemon-reload")
	}
	_ = os.RemoveAll(onServer(tunnelDir))
}

func (a *App) rebuildForTunnel() error {
	a.cache.invalidate("sites")
	metas := []SiteMeta{}
	for _, s := range a.listSites() {
		if m, ok := a.siteMetaOf(s.Domain); ok {
			metas = append(metas, m)
		}
	}
	failed := []string{}
	for _, r := range a.rebuildSites(metas, false) {
		if !r.OK {
			failed = append(failed, r.Domain+": "+r.Err)
		}
	}
	a.cache.invalidate("sites")
	if len(failed) > 0 {
		return errors.New(system.Shorten(strings.Join(failed, "; "), 600))
	}
	a.writeNoWebsite()
	return testAndReloadNginx()
}

// ---- The page and the command --------------------------------------------------------

type TunnelView struct {
	On, Installed, Running bool
	Service                string // what cloudflared has to be told
	Example                string
}

func (a *App) tunnelView() TunnelView {
	v := TunnelView{On: a.tunnelOn(), Service: "unix+tls:" + tunnelSocket, Example: "example.com"}
	if sites := a.listSites(); len(sites) > 0 {
		v.Example = sites[0].Domain
	}
	out, _ := tuneRun("systemctl", "show", "-p", "LoadState,ActiveState", "cloudflared")
	v.Installed = strings.Contains(string(out), "LoadState=loaded")
	v.Running = v.Installed && strings.Contains(string(out), "ActiveState=active")
	return v
}

func (a *App) tunnelAction(action string) string {
	on, err := action == "tunnel-on", error(nil)
	a.withConfigLock(func() { err = a.setTunnel(on) })
	name := map[bool]string{true: "tunnel.on", false: "tunnel.off"}[on]
	if err != nil {
		a.audit(name, "failure", "")
		return "Failed: " + err.Error()
	}
	a.audit(name, "success", "")
	if on {
		return "Your websites can be reached through a Cloudflare Tunnel now. Tell cloudflared where they are, as shown below."
	}
	return "The tunnel is off. Websites are reached through ports 80 and 443 only."
}

func (a *App) runTunnelCLI(args []string) error {
	what := strings.Join(args, " ")
	if what == "on" || what == "off" {
		msg := a.tunnelAction("tunnel-" + what)
		if strings.HasPrefix(msg, "Failed: ") {
			return errors.New(strings.TrimPrefix(msg, "Failed: "))
		}
		fmt.Println(strings.Replace(msg, "as shown below", "with the address below", 1))
	} else if what != "" && what != "status" {
		return errors.New("usage: hostq tunnel [on | off | status]")
	}
	v := a.tunnelView()
	if !v.On {
		if what != "off" {
			fmt.Println("The Cloudflare Tunnel is off. To turn it on: " + distro.AsRoot("hostq tunnel on"))
		}
		return nil
	}
	fmt.Printf("\nService for every website: %s\nTurn on \"No TLS Verify\" for it, or in config.yml:\n\n  - hostname: %s\n    service: %s\n    originRequest:\n      noTLSVerify: true\n\n", v.Service, v.Example, v.Service)
	switch {
	case v.Running:
		fmt.Println("cloudflared is running.")
	case v.Installed:
		fmt.Println("cloudflared is installed, but not running.")
	default:
		fmt.Println("cloudflared is not installed as a service on this server.")
	}
	return nil
}
