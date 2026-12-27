package panel

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestNewerVersion(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"v0.15.10", "v0.15.9", true}, {"v0.9.2", "v0.15.0", false}, {"v1.0.0", "v0.99.9", true},
		{"v0.15.3", "v0.15.3", false}, {"v0.16.0-beta", "v0.15.0", false}, {"latest", "v0.1.0", false}, {"v0.15.4", "", false},
	} {
		if got := newerVersion(c.a, c.b); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v", c.a, c.b, got)
		}
	}
	readme, _ := os.ReadFile("../../README.md")
	if !strings.Contains(string(readme), "**Current release:** `"+panelVersion+"`") {
		t.Errorf("README does not name %s as the current release", panelVersion)
	}
	if !regexp.MustCompile(`(?m)^var panelVersion = "v[0-9.]+"\r?$`).MatchString(readFile(t, "../../version.go")) {
		t.Error("hostq-update reads the installed version from this line in version.go")
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestReleases(t *testing.T) {
	code := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
		fmt.Fprint(w, `[{"tag_name":"v0.9.2"},{"tag_name":"v9.0.0","draft":true},{"tag_name":"v9.0.1","prerelease":true},
			{"tag_name":"v0.15.4"},{"tag_name":"v0.15.10","body":"## New\n- **a** <script>\n`+"```"+`bash\nrun\n`+"```"+`"},{"tag_name":"evil; rm"}]`)
	}))
	defer srv.Close()
	list, err := fetchReleases(srv.URL)
	if err != nil || len(list) != 3 || list[0].Tag != "v0.15.10" || list[2].Tag != "v0.9.2" {
		t.Fatalf("%v %+v", err, list)
	}
	c := releaseCache{list: list}
	if n := c.newer("v0.15.3"); len(n) != 2 {
		t.Errorf("every newer release counts as an update, got %+v", n)
	}
	if got := fmt.Sprint(list[0].Lines()); got != "[{h New} {li a <script>} {code run}]" {
		t.Errorf("notes: %s", got)
	}
	code = 403
	if _, err := fetchReleases(srv.URL); err == nil || !strings.Contains(err.Error(), "limiting") {
		t.Errorf("rate limit: %v", err)
	}
}

func updateTestApp(t *testing.T) *App {
	tpl := template.Must(parsePages())
	return &App{cfg: Config{NginxSitesDir: t.TempDir(), DataDir: t.TempDir(), WebRoot: t.TempDir(), JWTSecret: "x"}, cache: newMemCache(), tpl: tpl}
}

func TestPanelLockedDuringUpdate(t *testing.T) {
	a := updateTestApp(t)
	reached := false
	h := a.requireAuth(func(http.ResponseWriter, *http.Request) { reached = true })
	do := func(method, path string) *httptest.ResponseRecorder {
		reached = false
		r := httptest.NewRequest(method, path, nil)
		r.AddCookie(a.sessionCookie("admin"))
		w := httptest.NewRecorder()
		h(w, r)
		return w
	}
	if do("GET", "/sites"); !reached {
		t.Fatal("the panel must be open when nothing is updating")
	}
	running := UpdateState{State: "running", Step: 3, Target: "v9.9.9", Started: time.Now().Unix(), Message: "Building"}
	if err := a.writeUpdateState(running); err != nil {
		t.Fatal(err)
	}
	if w := do("GET", "/sites"); reached || w.Code != 200 || !strings.Contains(w.Body.String(), "Updating to v9.9.9") {
		t.Errorf("page not locked: %d %.300s", w.Code, w.Body)
	}
	if w := do("POST", "/sites"); reached || w.Code != 503 {
		t.Errorf("action not locked: %d", w.Code)
	}
	if w := do("GET", "/api/metrics"); reached || w.Code != 503 {
		t.Errorf("api not locked: %d", w.Code)
	}
	if do("GET", "/api/update"); !reached {
		t.Error("the update screen cannot follow the update")
	}
	// A dead updater must not lock the panel for good.
	running.Started = time.Now().Add(-time.Hour).Unix()
	_ = a.writeUpdateState(running)
	if do("GET", "/sites"); !reached {
		t.Error("the panel stays locked although no updater is alive")
	}
	if s := a.updateState(); s.State != "failed" || !strings.Contains(s.Message, "stopped before") {
		t.Errorf("%+v", s)
	}
}

func TestUpdatesPage(t *testing.T) {
	a := updateTestApp(t)
	releases.mu.Lock()
	releases.list = []Release{{Tag: "v99.0.1", Notes: "<b>x</b>"}, {Tag: "v99.0.0"}, {Tag: panelVersion}}
	releases.checked = time.Now()
	releases.mu.Unlock()
	defer func() { releases.mu.Lock(); releases.list, releases.checked = nil, time.Time{}; releases.mu.Unlock() }()
	w := httptest.NewRecorder()
	a.panelUpdates(w, httptest.NewRequest("GET", "/updates", nil))
	for _, want := range []string{"2 updates available", "Update to v99.0.1", "&lt;b&gt;x", ">Installed</span>", `<span class="cnt up">2<`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("page lacks %q", want)
		}
	}
	r := httptest.NewRequest("POST", "/updates", strings.NewReader("action=update&target=v0.1.0"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	a.panelUpdates(w, r)
	if w.Header().Get(resultHeader) != "failed" || a.updateState().State != "" {
		t.Error("a release that is not an update was accepted")
	}
}

// TestUpdateScript runs the real script with its system commands replaced.
func TestUpdateScript(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil || exec.Command(bash, "-c", "tar --version && mktemp --version").Run() != nil {
		t.Skip("needs bash")
	}
	for _, c := range []struct{ name, build, state, bin, finished string }{
		{"ok", "good new", "done", "good new", ""},
		{"build fails", "", "failed", "good old", ""},
		{"does not start", "bad new", "failed", "good old", ""},
		{"finished program", "", "done", "good finished", "good finished"},
		{"changed program", "good new", "failed", "good old", "good but changed"},
		{"program is missing", "good new", "done", "good new", "404"},
		{"unsigned", "good new", "done", "good new", "good finished"},
	} {
		c := c
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			posix := filepath.ToSlash(dir)
			if len(posix) > 1 && posix[1] == ':' {
				posix = "/" + strings.ToLower(posix[:1]) + posix[2:]
			}
			script := strings.NewReplacer("$EUID -ne 0", "0 -ne 0", "/usr/local/bin", posix+"/bin", "/var/backups", posix+"/backups", "/var/tmp", posix+"/tmp").Replace(regexp.MustCompile(`(?m)^SIGNER=.*$`).ReplaceAllString(updateScript, `SIGNER=""`)) // signatures: releasesign_test.go
			if c.finished != "" && c.name != "unsigned" {                                                                                                                                                                                                  // as if the signature was right
				script = strings.NewReplacer(`SIGNER=""`, `SIGNER="x"`, `signed_by_us "$WORK/src.tar.gz" "$WORK/src"`+"\n", `tar -xzf "$WORK/src.tar.gz" -C "$WORK/src" --strip-components=1`+"\n").Replace(script)
			}
			put := func(name, text string) {
				p := filepath.Join(dir, name)
				_ = os.MkdirAll(filepath.Dir(p), 0755)
				if err := os.WriteFile(p, []byte(text), 0755); err != nil {
					t.Fatal(err)
				}
			}
			put("run.sh", script)
			put("bin/hostq-panel", "good old")
			put("opt/version.go", "var panelVersion = \"v1.0.0\"\n")
			put("opt/.env.local", "HOSTQ_ADDR=0.0.0.0:9\n")
			put("tmp/x", "")
			put("release/r/go.mod", "")
			put("release/r/version.go", "")
			put("release/r/scripts/hostq-update.sh", "new updater")
			if c.finished != "" {
				sum := fmt.Sprintf("%x", sha256.Sum256([]byte("good finished")))
				put("release/r/BINARIES", sum+"  hostq-panel-linux-amd64\n"+sum+"  hostq-panel-linux-arm64\n")
				put("release/r/scripts/hostq-binary.sh", strings.ReplaceAll(readRepoFile(t, "scripts", "hostq-binary.sh"), "\r\n", "\n"))
			}
			put("stub/flock", "#!/bin/sh\nexit 0\n")
			put("stub/sleep", "#!/bin/sh\nexit 0\n")
			put("stub/seq", "#!/bin/sh\nexit 0\n")
			put("stub/systemctl", "#!/bin/sh\necho \"$*\" >> '"+posix+"/calls'\n")
			put("stub/rsync", "#!/bin/sh\necho rsync >> '"+posix+"/calls'\ncp -r '"+posix+"/release/r/.' '"+posix+"/opt/'\n")
			put("stub/go", "#!/bin/bash\n[ \"$1\" = build ] || exit 0\n[ -n \""+c.build+"\" ] || { echo 'out of memory'; exit 1; }\necho \"$*\" > '"+posix+"/goargs'\nwhile [ \"$1\" != -o ]; do shift; done\nprintf '"+c.build+"' > \"$2\"\n")
			put("stub/curl", "#!/bin/bash\ncase \"$*\" in\n*127.0.0.1:9/healthz) grep -q good '"+posix+"/bin/hostq-panel' ;;\n*codeload*v1.1.0) while [ \"$1\" != -o ]; do shift; done; tar -czf \"$2\" -C '"+posix+"/release' r ;;\n*/releases/download/v1.1.0/hostq-panel-linux-*) [ '"+c.finished+"' != 404 ] || exit 22; while [ \"$1\" != -o ]; do shift; done; printf '"+c.finished+"' > \"$2\" ;;\n*) exit 9 ;;\nesac\n")
			// Fewer health checks than on a server, where each takes a second.
			put("run.sh", strings.Replace(script, "i < 90", "i < 3", 1))
			cmd := exec.Command(bash, "-c", `export PATH="$1/stub:$PATH" PANEL_DIR="$1/opt" HOSTQ_DATA_DIR="$1/data"; exec bash "$1/run.sh" --yes v1.1.0`, "x", posix)
			out, err := cmd.CombinedOutput()
			var s UpdateState
			if jerr := json.Unmarshal([]byte(readFile(t, filepath.Join(dir, "data/update/state.json"))), &s); jerr != nil {
				t.Fatalf("%v\n%s", jerr, out)
			}
			if s.State != c.state || (err == nil) != (c.state == "done") || s.From != "v1.0.0" || s.Target != "v1.1.0" || s.Finished == 0 {
				t.Errorf("%v %+v\n%s", err, s, out)
			}
			if got := readFile(t, filepath.Join(dir, "bin/hostq-panel")); got != c.bin {
				t.Errorf("binary is %q\n%s", got, out)
			}
			calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
			restarts := strings.Count(string(calls), "restart hostq-panel")
			want := 1
			if c.state == "failed" {
				want = map[string]int{"build fails": 0, "changed program": 0, "does not start": 2}[c.name]
			}
			if restarts != want {
				t.Errorf("%d restarts, want %d", restarts, want)
			}
			if c.state == "done" {
				args, _ := os.ReadFile(filepath.Join(dir, "goargs"))
				if built := c.bin != "good finished"; strings.Contains(string(args), "main.panelVersion=v1.1.0") != built || readFile(t, filepath.Join(dir, "bin/hostq-update")) != "new updater" {
					t.Error("version or updater not installed")
				}
			} else if strings.Contains(string(calls), "rsync") {
				t.Error("the source was replaced although the update failed")
			}
			if left, _ := filepath.Glob(filepath.Join(dir, "tmp/hostq-update.*")); len(left) > 0 {
				t.Errorf("left behind: %v", left)
			}
		})
	}
}
