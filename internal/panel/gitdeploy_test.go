package panel

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
)

func TestAddressesOfRepositories(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/a/b":           "https://github.com/a/b",
		" https://github.com/a/b.git/ ":    "https://github.com/a/b.git",
		"git@github.com:a/b.git":           "git@github.com:a/b.git",
		"ssh://git@code.one.com:2222/a/b":  "ssh://git@code.one.com:2222/a/b",
		"http://github.com/a/b":            "",
		"https://me:secret@github.com/a/b": "",
		"https://github.com/../b":          "",
		"file:///etc":                      "",
		"/etc":                             "",
		"ext::sh -c id":                    "",
		"--upload-pack=id":                 "",
		"git@-oProxyCommand=id:a/b":        "",
		"git@github.com:-a":                "",
		"https://github.com/a/b --x":       "",
	} {
		got, err := cleanRepo(in, false)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for in, want := range map[string]string{
		"https://github.com/a/b":     "git@github.com:a/b.git",
		"https://gitlab.com/a/c/b":   "git@gitlab.com:a/c/b.git",
		"https://git.one.com:8443/a": "",
	} {
		if got, _ := cleanRepo(in, true); got != want {
			t.Errorf("private %q: %q", in, got)
		}
	}
	if !(GitDeploy{Repo: "git@github.com:a/b.git"}).needsKey() || (GitDeploy{Repo: "https://github.com/a/b"}).needsKey() {
		t.Error("the wrong ones need a key")
	}
	for b, ok := range map[string]bool{"": true, "main": true, "feature/x-1": true, "-x": false, "a..b": false, "a b": false, "a.lock": false, "a/": false} {
		if _, err := cleanBranch(b); (err == nil) != ok {
			t.Errorf("branch %q: %v", b, err)
		}
	}
	if p := gitKeyPage("git@github.com:a/b.git"); p != "https://github.com/a/b/settings/keys/new" {
		t.Error(p)
	}
}

func TestWhyARepositoryDoesNotAnswer(t *testing.T) {
	m := SiteMeta{Git: &GitDeploy{Repo: "git@github.com:a/b.git", Branch: "main"}}
	for out, want := range map[string]string{
		"git@github.com: Permission denied (publickey).\nfatal: Could not read from remote repository.": "refused the key",
		"ERROR: Repository not found.\nfatal: Could not read from remote repository.":                   "the key on this page is added",
		"fatal: couldn't find remote ref refs/heads/main":                                               "no branch main",
		"ssh: Could not resolve hostname x: Name or service not known":                                  "leads nowhere",
	} {
		if err := (gitRepo{m: m}).remoteError(out, os.ErrInvalid); !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", out, err)
		}
	}
	m.Git.Repo = "https://github.com/a/b"
	if err := (gitRepo{m: m}).remoteError("fatal: could not read Username for 'https://github.com': terminal prompts disabled", os.ErrInvalid); !strings.Contains(err.Error(), "private") {
		t.Error(err)
	}
}

// gitTestSite is a website with a repository on this computer.
func gitTestSite(t *testing.T, kind func(*SiteMeta)) (a *App, commit func(files map[string]string) string) {
	t.Helper()
	for _, p := range []string{"git", "sh"} {
		if _, err := exec.LookPath(p); err != nil {
			t.Skip(p + " is not here")
		}
	}
	a = siteTestApp(t)
	home, repo := t.TempDir(), t.TempDir()
	was := []interface{}{gitProgram, gitHome, gitProtocols}
	t.Cleanup(func() {
		gitProgram, gitHome, gitProtocols = was[0].(func(time.Duration, string, string, ...string) (*exec.Cmd, func(), bool)), was[1].(func(string) string), was[2].(string)
	})
	gitHome, gitProtocols = func(string) string { return home }, "https:ssh:file"
	gitProgram = func(wait time.Duration, dir, name string, args ...string) (*exec.Cmd, func(), bool) {
		ctx, cancel := context.WithTimeout(context.Background(), wait)
		cmd := exec.CommandContext(ctx, strings.TrimPrefix(name, "/bin/"), args...)
		cmd.Dir, cmd.Env = dir, os.Environ()
		return cmd, cancel, true
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=Ann", "-c", "user.email=ann@example.com", "-c", "core.autocrlf=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("symbolic-ref", "HEAD", "refs/heads/trunk")
	commit = func(files map[string]string) string {
		for name, text := range files {
			if text == "" {
				_ = os.Remove(filepath.Join(repo, name))
			} else {
				put(t, filepath.Join(repo, name), text)
			}
		}
		git("add", "-A")
		git("commit", "-q", "-m", "New version")
		return git("rev-parse", "HEAD")
	}
	m := SiteMeta{Domain: "one.com", NoPHP: true, User: siteuser.Name("one.com"), Root: filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")}
	m.Git = &GitDeploy{Repo: "file://" + map[bool]string{true: "/"}[filepath.VolumeName(repo) != ""] + filepath.ToSlash(repo), Base: m.Root}
	if kind != nil {
		kind(&m)
	}
	if err := os.MkdirAll(m.Root, 0755); err != nil {
		t.Fatal(err)
	}
	addTestSite(t, a, m)
	put(t, a.enabledLinkPath("one.com"), text(filepath.Join(a.cfg.NginxSitesDir, "one.com")))
	return a, commit
}

func TestDeployFromARepository(t *testing.T) {
	a, commit := gitTestSite(t, nil)
	root := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	file := func(name string) string { return text(filepath.Join(root, name)) }
	put(t, filepath.Join(root, "upload.jpg"), "picture")
	put(t, filepath.Join(root, ".env"), "secret")
	v1 := commit(map[string]string{"index.html": "one", "old.html": "old"})
	if _, err := a.deploy("one.com", deployHow{}); err != nil {
		t.Fatal(err)
	}
	s := a.loadGit("one.com")
	if file("index.html") != "one" || s.Live.ID != v1 || s.Live.Author != "Ann" || s.Live.Subject != "New version" || len(a.listBackups("one.com")) != 1 {
		t.Errorf("first: %+v", s)
	}
	if m, _ := a.loadSiteMeta("one.com"); m.Git.Branch != "trunk" {
		t.Error("the usual branch is", m.Git.Branch)
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		t.Error("visitors could read the history")
	}

	v2 := commit(map[string]string{"index.html": "two", "old.html": "", "a/new.html": "new"})
	m, _ := a.loadSiteMeta("one.com")
	if !a.checkGit(m) {
		t.Fatal("the repository did not answer")
	}
	s = a.loadGit("one.com")
	if file("index.html") != "two" || file("old.html") != "" || file("a/new.html") != "new" || s.Live.ID != v2 || s.Prev.ID != v1 || !s.Auto {
		t.Errorf("second: %+v", s)
	}
	if file("upload.jpg") != "picture" || file(".env") != "secret" {
		t.Error("files that are not in the repository were touched")
	}

	// Somebody works on the server.
	put(t, filepath.Join(root, "index.html"), "changed here")
	commit(map[string]string{"index.html": "three"})
	for i := 0; i < 2; i++ {
		a.checkGit(m)
	}
	if s = a.loadGit("one.com"); file("index.html") != "changed here" || len(s.Changed) != 1 || s.Changed[0] != "index.html" {
		t.Errorf("work was lost: %+v", s)
	}
	if _, err := a.deploy("one.com", deployHow{Force: true}); err != nil || file("index.html") != "three" {
		t.Error("force:", err)
	}

	// Back, and it stays back until there is something newer.
	if _, err := a.deploy("one.com", deployHow{Back: true}); err != nil || file("index.html") != "two" {
		t.Error("back:", err)
	}
	a.checkGit(m)
	if file("index.html") != "two" {
		t.Error("the version that nobody wanted came back by itself")
	}
	commit(map[string]string{"index.html": "four"})
	if a.checkGit(m); file("index.html") != "four" {
		t.Error("the newer version did not come")
	}

	// The folder of Git is a cache: without it, hostQ starts again.
	if err := os.RemoveAll(filepath.Join(gitHome(""), "git")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.deploy("one.com", deployHow{}); err != nil || file("index.html") != "four" {
		t.Error("without its folder:", err)
	}
}

func TestAVersionThatDoesNotWorkGoesBack(t *testing.T) {
	a, commit := gitTestSite(t, func(m *SiteMeta) {
		m.Git.Steps = "# a check\ntest ! -e broken\necho built > made.txt"
	})
	root := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	put(t, filepath.Join(root, "index.html"), blankSiteHTMLForTest(t))
	v1 := commit(map[string]string{"index.php": "one", "made.txt": "x"})
	if _, err := a.deploy("one.com", deployHow{}); err != nil {
		t.Fatal(err)
	}
	if s := a.loadGit("one.com"); len(s.Built) != 1 || s.Built[0] != "made.txt" || !strings.Contains(s.Log, "$ test ! -e broken") {
		t.Errorf("%+v", s)
	}
	bad := commit(map[string]string{"index.php": "two", "broken": "yes"})
	m, _ := a.loadSiteMeta("one.com")
	a.checkGit(m)
	s := a.loadGit("one.com")
	if text(filepath.Join(root, "index.php")) != "one" || text(filepath.Join(root, "broken")) != "" || s.Live.ID != v1 || s.Tried != bad || !strings.Contains(s.Err, "is back online") {
		t.Errorf("%+v", s)
	}
	if list := a.gitTrouble(); len(list) != 0 {
		t.Error("nobody asked for it by itself", list)
	}
	when := s.When
	a.checkGit(m)
	if !a.loadGit("one.com").When.Equal(when) {
		t.Error("the same version was tried again")
	}
	if err := a.saveRepo("one.com", func(g *GitDeploy) { g.Auto = true }); err != nil {
		t.Fatal(err)
	}
	if list := a.gitTrouble(); len(list) != 1 {
		t.Error("nobody is told")
	}
}

func blankSiteHTMLForTest(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := writeBlankSite(dir, "one.com"); err != nil {
		t.Fatal(err)
	}
	return text(filepath.Join(dir, "index.html"))
}

func TestWhichFolderVisitorsSee(t *testing.T) {
	a := siteTestApp(t)
	base := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	m := SiteMeta{Domain: "one.com", Root: base, PHPVersion: "8.3", Git: &GitDeploy{Base: base}}
	put(t, filepath.Join(base, "public", "index.php"), "x")
	if got, err := a.webFolder(m); err != nil || got != filepath.Join(base, "public") {
		t.Error(got, err)
	}
	put(t, filepath.Join(base, "index.php"), "x")
	if got, _ := a.webFolder(m); got != base {
		t.Error("the front page is in the first folder:", got)
	}
	m.Git.Web = "dist"
	if _, err := a.webFolder(m); err == nil {
		t.Error("dist is not there")
	}
	if os.Symlink(filepath.Join(a.cfg.WebRoot, "two.com"), filepath.Join(base, "dist")) == nil {
		put(t, filepath.Join(a.cfg.WebRoot, "two.com", "secret"), "x")
		if got, err := a.webFolder(m); err == nil {
			t.Error("visitors would see another website:", got)
		}
	}
	if got := a.gitBase(SiteMeta{Domain: "one.com", Root: filepath.Join(base, "public")}); got != base {
		t.Error("the code belongs into htdocs:", got)
	}
}

func TestGitPage(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "one.com", User: siteuser.Name("one.com")})
	show := func(change func(*GitDeploy), s GitState) string {
		m, _ := a.loadSiteMeta("one.com")
		if m.Git = nil; change != nil {
			m.Git = &GitDeploy{Repo: "https://github.com/a/b", Branch: "main", Base: m.Root}
			change(m.Git)
		}
		if err := a.saveSiteMeta(m); err != nil {
			t.Fatal(err)
		}
		a.saveGit("one.com", s)
		site, _ := a.findSite("one.com")
		data := map[string]any{"Title": "x", "Site": site, "Tab": "git"}
		a.gitTab(site, data)
		v := data["Git"].(GitView)
		if v.NoGit = false; v.NeedKey {
			v.Key = "ssh-ed25519 AAAA hostQ"
		}
		data["Git"] = v
		w := httptest.NewRecorder()
		a.render(w, "site", data)
		return w.Body.String()
	}
	put(t, a.gitPath("one.com", ".key"), "x")
	put(t, a.gitPath("one.com", ".key.pub"), "ssh-ed25519 AAAA hostQ")
	live := GitState{Live: GitCommit{ID: strings.Repeat("a", 40), Subject: "<New>", Author: "Ann", When: time.Now()}, Prev: GitCommit{ID: strings.Repeat("b", 40), Subject: "Old"}, When: time.Now()}
	for _, c := range []struct{ name, page, want string }{
		{"new", show(nil, GitState{}), `value="git-connect"`},
		{"public", show(func(*GitDeploy) {}, GitState{}), "Deploy for the first time"},
		{"private", show(func(g *GitDeploy) { g.Repo = "git@github.com:a/b.git" }, GitState{}), "https://github.com/a/b/settings/keys/new"},
		{"live", show(func(*GitDeploy) {}, live), "&lt;New&gt;"},
		{"back", show(func(*GitDeploy) {}, live), "Back to bbbbbbb"},
		{"auto", show(func(g *GitDeploy) { g.Auto = true }, live), `name="auto" value="1" checked`},
		{"changed", show(func(*GitDeploy) {}, GitState{Live: live.Live, Changed: []string{"a.php"}, Err: "x"}), "1 file of the repository was changed"},
		{"failed", show(func(*GitDeploy) {}, GitState{Live: live.Live, Auto: true, Err: "it broke"}), "did not get online by itself"},
	} {
		if !strings.Contains(c.page, c.want) {
			t.Errorf("%s lacks %s", c.name, c.want)
		}
	}
}
