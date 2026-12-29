package panel

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// Node.js and Python are extras: nothing of them is on the server until somebody turns
// them on, on the page Services.
//
// Rocky and Alma have packages for each version of Node.js, and update them with the
// system. Debian and Ubuntu have one version, which is often too old, so there it comes
// from nodejs.org. hostQ asks that server only when somebody presses the button.

// nodeLines are the versions that get security updates. The first is the usual choice.
var nodeLines = []struct{ Version, Until string }{{"24", "April 2028"}, {"26", "April 2029"}, {"22", "April 2027"}}

const (
	nodeBase = "/usr/local/lib/hostq-node"
	nodeSite = "https://nodejs.org/dist"
)

var (
	nodeLineRe    = regexp.MustCompile(`^[1-9]\d$`)
	nodeVersionRe = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)
)

// nodeBin is the folder with node, npm and npx of one version. It goes into the PATH
// of an app, so the version of the system does not matter.
func nodeBin(line string) string { return nodeBase + "/" + line + "/bin" }

// AppRuntime is something that an app can run on.
type AppRuntime struct{ ID, Kind, Version, Name string }

// appRuntimes are the ones that are turned on, the usual choice of each kind first.
func (a *App) appRuntimes() []AppRuntime {
	out := []AppRuntime{}
	for _, l := range nodeLines {
		if system.FileExists(onServer(nodeBin(l.Version) + "/node")) {
			out = append(out, AppRuntime{"node:" + l.Version, "node", l.Version, "Node.js " + l.Version})
		}
	}
	if system.FileExists(a.pythonFlag()) {
		out = append(out, AppRuntime{"python:3", "python", "3", "Python"})
	}
	return out
}

func (a *App) appRuntime(id string) (AppRuntime, bool) {
	for _, r := range a.appRuntimes() {
		if r.ID == id || r.Kind == id {
			return r, true
		}
	}
	return AppRuntime{}, false
}

// runtimePackages are the entries of the page Services.
func runtimePackages() []PackageDef {
	defs := []PackageDef{}
	for _, l := range nodeLines {
		defs = append(defs, PackageDef{ID: "node" + l.Version, Name: "Node.js " + l.Version, Runtime: "node:" + l.Version, Group: "Apps",
			Description: "Optional. For websites that are a Node.js app. Gets security updates until " + l.Until + "."})
	}
	return append(defs, PackageDef{ID: "python", Name: "Python apps", Runtime: "python:3", Group: "Apps",
		Description: "Optional. For websites that are a Python app, such as Django or Flask."})
}

// runtimeVersion is empty when it is not turned on.
func (a *App) runtimeVersion(id string) string {
	r, ok := a.appRuntime(id)
	if !ok {
		return ""
	}
	name := "python3"
	if r.Kind == "node" {
		name = onServer(nodeBin(r.Version) + "/node")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, name, "--version").Output()
	if v := strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(string(out), "Python ")), "v"); v != "" {
		return v
	}
	return r.Version
}

// installRuntime turns one on. Again, it brings the newest release of the same version.
func (a *App) installRuntime(id string) error {
	kind, line, _ := strings.Cut(id, ":")
	if kind == "python" {
		names := "python3 python3-venv"
		if distro.Here.UsesDNF() {
			names = "python3 python3-pip"
		}
		if out, err := aptInstall(names); err != nil {
			return system.CommandError(out, err)
		}
		return system.WriteFileAtomic(a.pythonFlag(), []byte("Python apps are turned on.\n"), 0644)
	}
	if !nodeLineRe.MatchString(line) {
		return errors.New("this version of Node.js is not known")
	}
	if distro.Here.UsesDNF() {
		return installNodePackage(line)
	}
	return downloadNode(line)
}

func (a *App) pythonFlag() string { return filepath.Join(a.cfg.DataDir, "python-apps") }

// removeRuntime turns one off. Nothing may use it any more.
func (a *App) removeRuntime(id string) error {
	kind, line, _ := strings.Cut(id, ":")
	if kind == "python" { // Python itself stays: the system needs it
		return os.Remove(a.pythonFlag())
	}
	if !nodeLineRe.MatchString(line) {
		return errors.New("this version of Node.js is not known")
	}
	if distro.Here.UsesDNF() {
		if out, err := aptRemove(nodePackages(line)); err != nil {
			return system.CommandError(out, err)
		}
	}
	return os.RemoveAll(onServer(nodeBase + "/" + line))
}

// ---- Rocky and Alma -----------------------------------------------------------

func nodePackages(line string) string {
	name := "nodejs" + line
	if line == "22" { // the version of the system has no number
		name = "nodejs"
	}
	return name + " " + name + "-npm"
}

// installNodePackage makes a folder in which the programs have their usual names.
func installNodePackage(line string) error {
	if out, err := aptInstall(nodePackages(line)); err != nil {
		return system.CommandError(out, err)
	}
	dir := onServer(nodeBin(line))
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	for _, name := range []string{"node", "npm", "npx"} {
		link := filepath.Join(dir, name)
		_ = os.Remove(link)
		if err := os.Symlink("/usr/bin/"+name+"-"+line, link); err != nil {
			return err
		}
	}
	return nil
}

// ---- Debian and Ubuntu --------------------------------------------------------

// nodeFile finds the newest release for this processor in the list of checksums.
func nodeFile(sums, line, arch string) (name, version, sum string) {
	for _, l := range strings.Split(sums, "\n") {
		f := strings.Fields(l)
		if len(f) != 2 || len(f[0]) != sha256.Size*2 {
			continue
		}
		v := strings.TrimSuffix(strings.TrimPrefix(f[1], "node-"), "-linux-"+arch+".tar.gz")
		if nodeVersionRe.MatchString(v) && strings.HasPrefix(v, "v"+line+".") && f[1] == "node-"+v+"-linux-"+arch+".tar.gz" {
			return f[1], v, f[0]
		}
	}
	return "", "", ""
}

func fetchNode(ctx context.Context, path string, max int64, to io.Writer) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, nodeSite+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "hostQ")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("nodejs.org was not reached: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("nodejs.org answered with %s", res.Status)
	}
	n, err := io.Copy(to, io.LimitReader(res.Body, max+1))
	if err == nil && n > max {
		err = errors.New("the file from nodejs.org is larger than expected")
	}
	return err
}

// downloadNode puts the newest release of a version in place of the one before. It is
// tried first, so a server that is too old for it keeps what it has.
func downloadNode(line string) error {
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[runtime.GOARCH]
	if arch == "" {
		return errors.New("there is no Node.js for this processor")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	var sums bytes.Buffer
	if err := fetchNode(ctx, "/latest-v"+line+".x/SHASUMS256.txt", 1<<20, &sums); err != nil {
		return err
	}
	name, version, sum := nodeFile(sums.String(), line, arch)
	if name == "" {
		return errors.New("nodejs.org has no release of this version for the server")
	}
	live, fresh, old := onServer(nodeBase+"/"+line), onServer(nodeBase+"/."+line+"-new"), onServer(nodeBase+"/."+line+"-old")
	if data, _ := os.ReadFile(filepath.Join(live, "hostq-version")); string(data) == version {
		return nil // there is nothing newer
	}
	for _, dir := range []string{fresh, old} {
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(fresh, 0755); err != nil {
		return err
	}
	defer os.RemoveAll(fresh)
	file, err := os.CreateTemp(fresh, "download-*")
	if err != nil {
		return err
	}
	hash := sha256.New()
	err = fetchNode(ctx, "/"+version+"/"+name, 200<<20, io.MultiWriter(file, hash))
	if e := file.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != sum {
		return errors.New("the download is not the file that nodejs.org names, so it was not used")
	}
	if out, err := exec.CommandContext(ctx, "tar", "-xzf", file.Name(), "-C", fresh, "--strip-components=1", "--no-same-owner").CombinedOutput(); err != nil {
		return system.CommandError(out, err)
	}
	_ = os.Remove(file.Name())
	if out, err := exec.CommandContext(ctx, filepath.Join(fresh, "bin", "node"), "--version").CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != version {
		return fmt.Errorf("Node.js %s does not run on this system: %s", version, system.Shorten(strings.TrimSpace(string(out)), 200))
	}
	if err := os.WriteFile(filepath.Join(fresh, "hostq-version"), []byte(version), 0644); err != nil {
		return err
	}
	if err := os.Chmod(fresh, 0755); err != nil {
		return err
	}
	had := system.FileExists(live)
	if had {
		if err := os.Rename(live, old); err != nil {
			return err
		}
	}
	if err := os.Rename(fresh, live); err != nil {
		if had {
			_ = os.Rename(old, live)
		}
		return err
	}
	return os.RemoveAll(old)
}

// appKinds has one of each kind, for the cards of an empty website.
func (a *App) appKinds() []AppRuntime {
	out, seen := []AppRuntime{}, map[string]bool{}
	for _, r := range a.appRuntimes() {
		if !seen[r.Kind] {
			seen[r.Kind] = true
			out = append(out, r)
		}
	}
	return out
}

// runtimeAction answers the buttons of the page Services.
func (a *App) runtimeAction(def PackageDef, install bool) string {
	unlock, free := a.tryLock("runtimes.lock")
	if !free {
		return "Another one is being installed. Wait until that is done."
	}
	defer unlock()
	what, done, work := "packages.install", " installed. Choose it under Add website, or with Change type on a website.", a.installRuntime
	if !install {
		what, done, work = "packages.uninstall", " uninstalled.", a.removeRuntime
	}
	before := a.runtimeVersion(def.Runtime)
	if err := work(def.Runtime); err != nil {
		a.audit(what, "failure", def.ID)
		return "Failed: " + def.Name + ": " + system.Tail(err.Error(), 400)
	}
	a.audit(what, "success", def.ID)
	if install && before != "" {
		if now := a.runtimeVersion(def.Runtime); now == before {
			return def.Name + " is up to date (" + now + ")."
		}
		if failed := a.restartApps(def.ID); len(failed) > 0 {
			return "Failed: " + def.Name + " was updated, but these apps did not start again: " + strings.Join(failed, ", ") + "."
		}
		return def.Name + " was updated, and its apps were restarted."
	}
	return def.Name + done
}

// restartApps lets the apps of one runtime use its new release.
func (a *App) restartApps(id string) (failed []string) {
	a.withConfigLock(func() {
		for _, m := range a.listSiteMeta() {
			if m.App == nil || m.App.packageID() != id || m.appMB() == 0 {
				continue
			}
			if err := a.runSiteApp(m, true); err != nil {
				failed = append(failed, m.Domain)
			}
		}
	})
	return failed
}
