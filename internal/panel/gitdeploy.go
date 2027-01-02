package panel

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/DreamyMonk/hostQ/internal/certs"
	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// Websites that get their code from a Git repository. Git runs as the user of the website,
// like everything else that a website brings along. Its own folder is not in the website, so
// no visitor can read the history of the code. Files that are not in the repository, such as
// uploads and .env, are never touched.
//
// A private repository gets a key of its own that can only read. The key belongs to root:
// Git gets it from an agent that lives as long as the command, so there is no file of it
// that the code of the website could read.
//
// New versions are found by asking the repository every few minutes. An address that the
// repository could call would have to be open for the whole internet, and would not work
// behind a tunnel or NAT.

// GitDeploy is what a website knows about its repository.
type GitDeploy struct {
	Repo   string `json:"repo"`
	Branch string `json:"branch,omitempty"` // "" until the repository has said which one is usual
	Base   string `json:"base"`             // the folder that the code goes into
	Web    string `json:"web,omitempty"`    // the folder in it that visitors see
	Steps  string `json:"steps,omitempty"`  // commands after each deployment
	Auto   bool   `json:"auto,omitempty"`
}

func (g GitDeploy) needsKey() bool {
	return !strings.Contains(g.Repo, "://") || strings.HasPrefix(g.Repo, "ssh://")
}

type GitCommit struct {
	ID, Subject, Author string
	When                time.Time
}

func (c GitCommit) Short() string { return c.ID[:system.Min(len(c.ID), 7)] }

// GitState is how the last deployment went.
type GitState struct {
	Live, Prev GitCommit
	Tried      string // the version of the last attempt: one that failed is not tried again and again
	When       time.Time
	Auto       bool // nobody pressed a button for it
	Err        string
	Notes      []string
	Changed    []string // files of the repository that somebody changed on the server
	Built      []string // files of the repository that the deployment itself changes
	CheckErr   string   // why hostQ could not ask for a new version
	Log        string
}

func (a *App) gitPath(domain, ext string) string {
	return filepath.Join(a.cfg.DataDir, "git", domain+ext)
}

func (a *App) loadGit(domain string) (s GitState) {
	if data, err := os.ReadFile(a.gitPath(domain, ".json")); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	return s
}

func (a *App) saveGit(domain string, s GitState) {
	data, _ := json.MarshalIndent(s, "", "  ")
	err := os.MkdirAll(filepath.Dir(a.gitPath(domain, "")), 0700)
	if err == nil {
		err = system.WriteFileAtomic(a.gitPath(domain, ".json"), data, 0600)
	}
	if err != nil {
		log.Printf("%s: the state of its repository was not kept: %v", domain, err)
	}
}

// dropGit forgets everything about the repository of a website, but not its files.
func (a *App) dropGit(m SiteMeta) {
	for _, ext := range []string{".json", ".key", ".key.pub"} {
		_ = os.Remove(a.gitPath(m.Domain, ext))
	}
	if m.User != "" {
		home := webHomeOf(m.User)
		_ = siteuser.AsFolderOwner(home, func() { _ = os.RemoveAll(filepath.Join(home, "git")) })
	}
}

// ---- Addresses --------------------------------------------------------------------

const gitHost = `[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?`

var (
	gitPathRe   = `[A-Za-z0-9_~][A-Za-z0-9._~/-]*`
	gitHTTPSRe  = regexp.MustCompile(`^https://(` + gitHost + `)(:\d{1,5})?/(` + gitPathRe + `)$`)
	gitSSHRe    = regexp.MustCompile(`^ssh://[a-z_][a-z0-9_-]*@(` + gitHost + `)(:\d{1,5})?/(` + gitPathRe + `)$`)
	gitShortRe  = regexp.MustCompile(`^[a-z_][a-z0-9_-]*@(` + gitHost + `):(` + gitPathRe + `)$`)
	gitBranchRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._/-]{0,199}$`)
	gitIDRe     = regexp.MustCompile(`^[0-9a-f]{40,64}$`)
)

// cleanRepo takes the address from a browser too. A private repository is read over SSH,
// because a key for one repository is less than a password or token for all of them.
func cleanRepo(text string, private bool) (string, error) {
	repo := strings.TrimRight(strings.TrimSpace(text), "/")
	if u, err := url.Parse(repo); err == nil && u.User != nil && strings.HasPrefix(repo, "http") {
		return "", errors.New("leave the name and the password or token out of the address. For a private repository, hostQ makes a key instead")
	}
	if len(repo) > 300 || strings.Contains(repo, "..") {
		return "", errors.New("this is not the address of a repository")
	}
	if m := gitHTTPSRe.FindStringSubmatch(repo); m != nil {
		if !private {
			return repo, nil
		}
		if m[2] != "" {
			return "", errors.New("for a private repository on a port of its own, enter the address for SSH")
		}
		return "git@" + m[1] + ":" + strings.TrimSuffix(m[3], ".git") + ".git", nil
	}
	if gitSSHRe.MatchString(repo) || gitShortRe.MatchString(repo) {
		return repo, nil
	}
	return "", errors.New("enter an address such as https://github.com/name/project or git@github.com:name/project.git")
}

func cleanBranch(text string) (string, error) {
	b := strings.TrimSpace(text)
	if b != "" && (!gitBranchRe.MatchString(b) || strings.Contains(b, "..") || strings.Contains(b, "//") || strings.HasSuffix(b, "/") || strings.HasSuffix(b, ".lock") || strings.HasSuffix(b, ".")) {
		return "", errors.New("this is not the name of a branch")
	}
	return b, nil
}

// gitKeyPage is where a key for one repository is added.
func gitKeyPage(repo string) string {
	m := gitShortRe.FindStringSubmatch(repo)
	if m == nil {
		return ""
	}
	page := "https://" + m[1] + "/" + strings.TrimSuffix(m[2], ".git")
	switch m[1] {
	case "github.com":
		return page + "/settings/keys/new"
	case "gitlab.com":
		return page + "/-/settings/repository"
	case "codeberg.org":
		return page + "/settings/keys"
	}
	return ""
}

// ---- Git itself --------------------------------------------------------------------

var (
	gitProtocols = "https:ssh"
	gitEvery     = 2 * time.Minute
	gitRetry     = 30 * time.Minute // after the repository did not answer
	// gitProgram prepares a program of a website. Tests need no user of their own for it.
	gitProgram = webCommand
	gitHome    = webHome
)

// gitKey makes the key of a website when it is needed first.
func (a *App) gitKey(domain string) (public string, err error) {
	file := a.gitPath(domain, ".key")
	if !system.FileExists(file) || !system.FileExists(file+".pub") {
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			return "", err
		}
		_ = os.Remove(file)
		if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "hostQ "+domain, "-f", file).CombinedOutput(); err != nil {
			return "", system.CommandError(out, err)
		}
	}
	data, err := os.ReadFile(file + ".pub")
	return strings.TrimSpace(string(data)), err
}

type gitRepo struct {
	a         *App
	m         SiteMeta
	dir, home string
}

func (a *App) gitOf(m SiteMeta) gitRepo {
	home := gitHome(m.User)
	return gitRepo{a: a, m: m, home: home, dir: filepath.ToSlash(filepath.Join(home, "git", "repo"))}
}

// run starts Git. remote is for commands that ask the repository.
func (g gitRepo) run(remote bool, args ...string) (string, error) {
	// The website could have changed the settings in its folder, and so could its code.
	all := append([]string{"--git-dir=" + g.dir, "--work-tree=" + g.m.Git.Base,
		"-c", "core.hooksPath=/dev/null", "-c", "core.fileMode=false", "-c", "core.autocrlf=false", "-c", "core.quotePath=false",
		"-c", "core.fsmonitor=false", "-c", "http.lowSpeedLimit=1000", "-c", "http.lowSpeedTime=60", "-c", "advice.detachedHead=false"}, args...)
	if args[0] == "init" { // it takes no folder for the files
		all = args
	}
	name, wait, key := "git", 2*time.Minute, []byte(nil)
	if remote {
		wait = 10 * time.Minute
		if g.m.Git.needsKey() {
			if _, err := g.a.gitKey(g.m.Domain); err != nil {
				return "", err
			}
			data, err := os.ReadFile(g.a.gitPath(g.m.Domain, ".key"))
			if err != nil {
				return "", err
			}
			key = data
			name, all = "ssh-agent", append([]string{"/bin/sh", "-c", `ssh-add -q - && "$@" </dev/null; r=$?; ssh-agent -k >/dev/null; exit $r`, "sh", "git"}, all...)
		}
	}
	cmd, cancel, ok := gitProgram(wait, g.m.Git.Base, name, all...)
	defer cancel()
	if !ok {
		return "", siteuser.ErrNoWebUser
	}
	cmd.Env = append(cmd.Env, "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=/bin/false", "SSH_ASKPASS=/bin/false", "SSH_ASKPASS_REQUIRE=never",
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_ALLOW_PROTOCOL="+gitProtocols,
		"GIT_SSH_COMMAND=ssh -F /dev/null -o BatchMode=yes -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile="+g.home+"/git/hosts -o ConnectTimeout=20 -o ServerAliveInterval=20 -o PreferredAuthentications=publickey -o ForwardAgent=no")
	if key != nil {
		cmd.Stdin = strings.NewReader(string(key))
	}
	out, err := siteOutput(cmd, true)
	return strings.TrimSpace(string(out)), err
}

// prepare makes the folder of Git. It can be lost, because it is in no backup.
func (g gitRepo) prepare() error {
	if system.FileExists(g.dir + "/HEAD") {
		return nil
	}
	cmd, cancel, ok := gitProgram(time.Minute, g.m.Git.Base, "/bin/sh", "-c", `umask 077; mkdir -p "$1" && chmod 700 "$1"`, "sh", filepath.ToSlash(filepath.Join(g.home, "git")))
	defer cancel()
	if !ok {
		return siteuser.ErrNoWebUser
	}
	if out, err := siteOutput(cmd, true); err != nil {
		return system.CommandError(out, err)
	}
	out, err := g.run(false, "init", "-q", "--bare", g.dir)
	if err != nil {
		return system.CommandError([]byte(out), err)
	}
	return nil
}

func (g gitRepo) remoteError(out string, err error) error {
	has := func(list ...string) bool {
		for _, s := range list {
			if strings.Contains(out, s) {
				return true
			}
		}
		return false
	}
	switch {
	case has("HOST IDENTIFICATION HAS CHANGED", "Host key verification failed"):
		return errors.New("the server of the repository shows another identity than before. If you expect that, disconnect the repository and connect it again")
	case has("Permission denied (", "Load key", "access denied", "insufficient permission"):
		return errors.New("the repository refused the key of this website. Add the key on this page to the repository, then try again")
	case has("could not read Username", "could not read Password", "Authentication failed", "terminal prompts disabled"),
		has("epository not found", "does not appear to be a git repository", "not found", "could not be found"):
		if g.m.Git.needsKey() {
			return errors.New("the repository was not found. Check its address, and that the key on this page is added to it")
		}
		return errors.New("the repository was not found, or it is private. For a private one, disconnect it and connect it again with the option for private repositories")
	case has("find remote ref", "emote branch"):
		return fmt.Errorf("the repository has no branch %s", g.m.Git.Branch)
	case has("Could not resolve host", "Name or service not known", "Temporary failure in name resolution"):
		return errors.New("the address of the repository leads nowhere")
	case has("timed out", "Connection refused", "Operation too slow", "Connection reset"), err != nil && strings.Contains(err.Error(), "killed"):
		return errors.New("the repository did not answer in time. Try again later")
	case has("No space left", "Disk quota"):
		return errors.New("the disk is full")
	}
	return system.CommandError([]byte(out), err)
}

// usualBranch asks the repository which branch it shows first.
func (g gitRepo) usualBranch() (string, error) {
	out, err := g.run(true, "ls-remote", "--symref", "--", g.m.Git.Repo, "HEAD")
	if err != nil {
		return "", g.remoteError(out, err)
	}
	if m := regexp.MustCompile(`(?m)^ref: refs/heads/(\S+)\s+HEAD$`).FindStringSubmatch(out); m != nil {
		return cleanBranch(m[1])
	}
	return "", errors.New("the repository is empty, or it does not say which branch is the usual one. Enter the branch")
}

// newest is the version that the branch has now.
func (g gitRepo) newest() (string, error) {
	ref := "refs/heads/" + g.m.Git.Branch
	out, err := g.run(true, "ls-remote", "--", g.m.Git.Repo, ref)
	if err != nil {
		return "", g.remoteError(out, err)
	}
	for _, line := range strings.Split(out, "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[1] == ref && gitIDRe.MatchString(f[0]) {
			return f[0], nil
		}
	}
	return "", fmt.Errorf("the repository has no branch %s", g.m.Git.Branch)
}

func (g gitRepo) has(id string) bool {
	if !gitIDRe.MatchString(id) {
		return false
	}
	_, err := g.run(false, "cat-file", "-e", id+"^{tree}")
	return err == nil
}

func (g gitRepo) commit(ref string) (c GitCommit, err error) {
	out, err := g.run(false, "log", "-1", "--no-show-signature", "--format=%H%n%ct%n%an%n%s", ref, "--")
	f := strings.SplitN(out, "\n", 4)
	if err != nil || len(f) != 4 || !gitIDRe.MatchString(f[0]) {
		return c, errors.New("Git did not say what it fetched")
	}
	sec, _ := strconv.ParseInt(f[1], 10, 64)
	return GitCommit{ID: f[0], When: time.Unix(sec, 0), Author: system.Shorten(f[2], 80), Subject: system.Shorten(f[3], 160)}, nil
}

// changed are files of this version that are another on the disk.
func (g gitRepo) changed(id string) []string {
	out, err := g.run(false, "diff", "--no-ext-diff", "--no-textconv", "--name-only", "-z", id, "--")
	if err != nil {
		return nil
	}
	list := []string{}
	for _, name := range strings.Split(out, "\x00") {
		if name = strings.TrimSpace(name); name != "" {
			list = append(list, name)
		}
	}
	return list
}

// put lays the files of a version into the website. Git removes those that only the version
// from before had.
func (g gitRepo) put(id string) error {
	out, err := g.run(false, "checkout", "-q", "-f", "--detach", id, "--")
	if err != nil {
		return system.CommandError([]byte(out), err)
	}
	return nil
}

func (g gitRepo) remember(name, id string) {
	if gitIDRe.MatchString(id) {
		_, _ = g.run(false, "update-ref", "refs/hostq/"+name, id)
	}
}

// ---- What a version needs --------------------------------------------------------------

// phpProgram is the PHP of a website for commands.
func phpProgram(version string) string {
	if !phpVersionRe.MatchString(version) {
		return "/usr/bin/php"
	}
	if distro.Here.UsesDNF() {
		version = strings.ReplaceAll(version, ".", "")
	}
	if p := "/usr/bin/php" + version; system.FileExists(p) {
		return p
	}
	return "/usr/bin/php"
}

// gitSteps are the commands that hostQ runs by itself after it has put the files in place.
func (a *App) gitSteps(m SiteMeta) [][]string {
	has := func(name string) bool {
		return system.PathTaken(filepath.Join(m.Git.Base, filepath.FromSlash(name)))
	}
	switch {
	case m.App != nil && m.App.Kind == "node" && has("package.json"):
		return appInstallSteps("node", has, a.appPackage(m.Git.Base).Scripts["build"] != "")
	case m.App != nil && m.App.Kind == "python" && has("requirements.txt"):
		return appInstallSteps("python", has, false)
	case m.usesPHP() && has("composer.json"):
		return [][]string{{"php", "/usr/bin/composer", "install", "--no-dev", "--prefer-dist", "--optimize-autoloader", "--no-progress"}}
	}
	return nil
}

func stepName(step []string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.Join(step, " "), "php /usr/bin/", ""), "/usr/bin/", "")
}

// gitWork runs the commands of a version in the folder of the code. say keeps what they wrote.
func (a *App) gitWork(m SiteMeta, say func(string)) error {
	type step struct {
		name string
		args []string
	}
	list := []step{}
	for _, s := range a.gitSteps(m) {
		if len(s) > 1 && s[1] == "/usr/bin/composer" && missingProgram("composer") != "" {
			if system.PathTaken(filepath.Join(m.Git.Base, "vendor", "autoload.php")) {
				continue // the repository brings its packages along
			}
			return errors.New("the code has a file composer.json, but Composer is not installed. An administrator can install it on the page Services")
		}
		list = append(list, step{stepName(s), s})
	}
	for _, line := range strings.Split(m.Git.Steps, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			list = append(list, step{line, []string{"/bin/sh", "-c", line}})
		}
	}
	env := []string{"CI=1"}
	if m.App != nil {
		env = append(append(env, "PATH="+appPath(m.Git.Base, *m.App)), m.App.Env...)
	} else if len(list) > 0 {
		path := filepath.ToSlash(m.Git.Base) + "/node_modules/.bin:"
		if m.usesPHP() { // the command php is the version of the website, also for programs that start it
			bin := filepath.ToSlash(filepath.Join(gitHome(m.User), "git", "bin"))
			cmd, cancel, ok := gitProgram(time.Minute, m.Git.Base, "/bin/sh", "-c", `mkdir -p "$1" && ln -sfn "$2" "$1/php"`, "sh", bin, phpProgram(m.PHPVersion))
			if !ok {
				cancel()
				return siteuser.ErrNoWebUser
			}
			out, err := siteOutput(cmd, true)
			if cancel(); err != nil {
				return system.CommandError(out, err)
			}
			path = bin + ":" + path
		}
		if run, ok := a.appRuntime("node"); ok {
			path += nodeBin(run.Version) + ":"
		}
		env = append(env, "PATH="+path+"/usr/local/bin:/usr/bin:/bin")
	}
	for _, s := range list {
		cmd, cancel, ok := gitProgram(15*time.Minute, m.Git.Base, "/bin/sh", append([]string{"-c", lastVictim, "sh"}, s.args...)...)
		if !ok {
			cancel()
			return siteuser.ErrNoWebUser
		}
		cmd.Env = append(cmd.Env, env...)
		out, err := siteOutput(cmd, true)
		cancel()
		say("$ " + s.name + "\n" + strings.TrimSpace(string(out)))
		if err != nil {
			return fmt.Errorf("the command %q did not work. What it wrote is below", system.Shorten(s.name, 80))
		}
	}
	return nil
}

// webFolder is the folder that visitors see. Laravel and others keep everything else, such
// as their passwords, outside of it.
func (a *App) webFolder(m SiteMeta) (string, error) {
	g := m.Git
	if m.App != nil {
		return m.Root, nil
	}
	web := g.Web
	if web == "" && m.usesPHP() && system.FileExists(filepath.Join(g.Base, "public", "index.php")) && !system.PathTaken(filepath.Join(g.Base, "index.php")) {
		web = "public"
	}
	root := filepath.Join(g.Base, filepath.FromSlash(web))
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return "", fmt.Errorf("the code has no folder %s", web)
	}
	// Not through a link of the repository: it could lead into another website.
	real, err := filepath.EvalSymlinks(root)
	base, err2 := filepath.EvalSymlinks(g.Base)
	if err != nil || err2 != nil || real != filepath.Join(base, filepath.FromSlash(web)) || !a.canMutateWebPath(root) {
		return "", fmt.Errorf("the folder %s is a link. Visitors can only see a folder of the code itself", web)
	}
	return root, nil
}

// dropStarters removes the pages that hostQ itself put into an empty website: they would
// hide those of the repository.
func (a *App) dropStarters(m SiteMeta, blank bool) {
	_ = siteuser.AsFileOwner(m.Git.Base, func() {
		if blank {
			_ = os.Remove(filepath.Join(m.Git.Base, "index.html"))
		}
		if m.App == nil {
			return
		}
		for name, text := range appStarters[m.App.Kind] {
			p := filepath.Join(m.Git.Base, name)
			if data, err := a.readSmall(p); err == nil && string(data) == text {
				_ = os.Remove(p)
			}
		}
	})
}

// ---- A deployment ------------------------------------------------------------------------

var errGitChanged = errors.New("files of the repository were changed on the server. A deployment would replace them, so nothing was done")

type deployHow struct {
	Auto     bool
	Back     bool // the version from before
	Force    bool // replace files that somebody changed here
	Customer bool
}

// deploy puts a version online. When a step fails, or the website shows an error that was not
// there before, the version from before comes back.
func (a *App) deploy(domain string, how deployHow) (msg string, err error) {
	done, err := workOnFiles(domain)
	if err != nil {
		return "", err
	}
	defer done()
	a.cache.invalidate("sites")
	site, ok := a.findSite(domain)
	m, known := a.siteMetaOf(domain)
	switch {
	case !ok || !known || m.Git == nil:
		return "", errors.New("this website has no repository")
	case m.User == "" || m.User != siteuser.Name(domain):
		return "", errors.New("the website needs its own user first")
	case m.Suspended || !site.Enabled:
		return "", errors.New("this website is suspended")
	case m.App != nil && m.Root != m.Git.Base:
		return "", errors.New("this app runs in another folder than that of the repository. Disconnect the repository and connect it again")
	case !a.canMutateWebPath(m.Git.Base):
		return "", errors.New("the folder of the code leads out of the website")
	}
	s, lines := a.loadGit(domain), []string{}
	say := func(text string) { lines = append(lines, plainLog(system.Tail(text, 8000))) }
	s.Changed, s.Notes = nil, nil
	defer func() {
		s.When, s.Auto, s.Err = time.Now(), how.Auto, ""
		if err != nil {
			s.Err = err.Error()
		}
		s.Log = secretRe.ReplaceAllString(system.Tail(strings.Join(lines, "\n\n"), 24000), "${1}[hidden]")
		a.saveGit(domain, s)
	}()
	if err := a.roomFor(domain, 0); err != nil {
		return "", err
	}
	g := a.gitOf(m)
	if err := g.prepare(); err != nil {
		return "", err
	}
	first := !g.has(s.Live.ID) // also when the folder of Git was lost

	var next GitCommit
	if how.Back {
		if next = s.Prev; !g.has(next.ID) {
			return "", errors.New("the version from before is no longer on this server")
		}
	} else {
		if m.Git.Branch == "" {
			if m.Git.Branch, err = g.usualBranch(); err != nil {
				return "", err
			}
			if err := a.saveRepo(domain, func(to *GitDeploy) { to.Branch = m.Git.Branch }); err != nil {
				return "", err
			}
		}
		out, e := g.run(true, "fetch", "-q", "--force", "--no-tags", "--no-recurse-submodules", "--depth=1", "--", m.Git.Repo, "+refs/heads/"+m.Git.Branch+":refs/hostq/new")
		if e != nil {
			return "", g.remoteError(out, e)
		}
		if next, err = g.commit("refs/hostq/new"); err != nil {
			return "", err
		}
		s.CheckErr = ""
	}
	if !how.Back { // or the version that somebody did not want would come back by itself
		s.Tried = next.ID
	}
	say("Version " + next.Short() + " of " + next.When.UTC().Format("2006-01-02 15:04") + " UTC: " + next.Subject)

	if !first && !how.Force {
		for _, name := range g.changed(s.Live.ID) {
			if !system.Has(s.Built, name) {
				s.Changed = append(s.Changed, name)
			}
		}
		if len(s.Changed) > 0 {
			s.Tried = ""
			if n := len(s.Changed); n > 50 {
				s.Changed = s.Changed[:50]
			}
			return "", errGitChanged
		}
	}
	blank := siteIsBlank(m.Git.Base)
	if (first || how.Force) && !blank {
		if !how.Customer || a.backupAllowed(domain) {
			file, err := a.createSiteBackup(site)
			if err != nil {
				return "", fmt.Errorf("nothing was deployed, because the backup failed: %w", err)
			}
			s.Notes = append(s.Notes, "The backup "+filepath.Base(file)+" has the files from before.")
		} else {
			s.Notes = append(s.Notes, "The newest backup has the files from before.")
		}
	}
	before := []pageLook{}
	if !first {
		before = a.lookAtSite(site, site.home())
	}
	if first {
		a.dropStarters(m, blank)
	}
	why := a.bringUp(g, &m, next, first, before, say)
	a.cache.invalidate("sites", "answer:"+domain)
	if why == nil {
		if s.Live.ID != next.ID {
			s.Prev, s.Live = s.Live, next
		}
		s.Built = g.changed(next.ID)
		s.Notes = append(s.Notes, a.gitNotes(m)...)
		g.remember("live", s.Live.ID)
		g.remember("prev", s.Prev.ID)
		_, _ = g.run(false, "gc", "-q", "--auto")
		msg = "Version " + next.Short() + " is online."
		if len(before) > 0 && before[0].works() {
			msg = "Version " + next.Short() + " is online, and the website still works."
		}
		return msg, nil
	}
	if first {
		return "", fmt.Errorf("the files are there, but %w", why)
	}
	say("Putting version " + s.Live.Short() + " back")
	if e := a.bringUp(g, &m, s.Live, false, before, say); e != nil {
		return "", fmt.Errorf("%w. Version %s was put back, but that failed too: %v", why, s.Live.Short(), e)
	}
	s.Built = g.changed(s.Live.ID)
	return "", fmt.Errorf("%w. Version %s is back online", why, s.Live.Short())
}

// bringUp does all that a version needs to be online, and looks at the website afterwards.
func (a *App) bringUp(g gitRepo, m *SiteMeta, c GitCommit, first bool, before []pageLook, say func(string)) error {
	site := func() Site { s, _ := a.findSite(m.Domain); return s }
	defer func() {
		siteuser.Relock(m.Root)
		a.closeSecrets(m.Domain)
		_ = a.clearPages(site(), nil)
		a.dropPicture(m.Domain)
	}()
	if err := g.put(c.ID); err != nil {
		return err
	}
	// At once, where the folder is there already: the commands can take minutes, and until
	// then visitors could open the files around it.
	if root, err := a.webFolder(*m); err == nil {
		if err := a.showFolder(m, root); err != nil {
			return err
		}
	}
	if err := a.gitWork(*m, say); err != nil {
		return err
	}
	root, err := a.webFolder(*m)
	if err == nil {
		err = a.showFolder(m, root)
	}
	if err != nil {
		return err
	}
	if m.App != nil {
		a.withConfigLock(func() { err = a.restartFor(m, first, say) })
	}
	a.cache.invalidate("sites")
	if err != nil {
		return err
	}
	if m.App != nil && !m.App.Stopped {
		if err := a.appIsUp(m.Domain); err != nil {
			return errors.New("the app does not listen on the port in PORT after its start")
		}
	}
	if len(before) > 0 && before[0].works() {
		if bad := nowWrong(site(), before); bad != "" {
			return errors.New(bad)
		}
	}
	return nil
}

// showFolder makes a folder of the code the one that visitors see.
func (a *App) showFolder(m *SiteMeta, root string) (err error) {
	a.withConfigLock(func() {
		a.cache.invalidate("sites")
		now, ok := a.siteMetaOf(m.Domain)
		switch {
		case !ok || now.Git == nil || now.Suspended || (now.App == nil) != (m.App == nil):
			err = errors.New("the website was changed meanwhile")
		case now.App == nil && now.Root != root:
			version := now.PHPVersion
			if now.NoPHP {
				version = noPHP
			}
			if err = a.writeNginxSite(m.Domain, root, now.Cache, version); err == nil {
				m.Root = root
			}
		}
	})
	a.cache.invalidate("sites")
	return err
}

// restartFor starts an app with the new code. The first code of a new app says itself how it
// starts. The caller holds the configuration lock.
func (a *App) restartFor(m *SiteMeta, first bool, say func(string)) error {
	now, ok := a.siteMetaOf(m.Domain)
	if !ok || now.App == nil {
		return errors.New("the website was changed meanwhile")
	}
	app := *now.App
	if file := map[string]string{"node": "server.js", "python": "app.py"}[app.Kind]; first && strings.HasSuffix(app.Start, " "+file) && !system.PathTaken(filepath.Join(m.Git.Base, file)) {
		if start := a.appDefaults(Site{Root: m.Git.Base}, AppRuntime{Kind: app.Kind, Version: app.Version}).Start; start != app.Start {
			say("The app now starts with: " + start)
			app.Start, now.App = start, &app
			if err := a.saveSiteMeta(now); err != nil {
				return err
			}
		}
	}
	if app.Stopped {
		return nil
	}
	return a.runSiteApp(now, true)
}

// gitNotes names what Git alone does not bring along.
func (a *App) gitNotes(m SiteMeta) (notes []string) {
	if system.PathTaken(filepath.Join(m.Git.Base, ".gitmodules")) {
		notes = append(notes, "The repository has submodules. hostQ does not fetch them, so their folders are empty.")
	}
	if data, err := a.readSmall(filepath.Join(m.Git.Base, ".gitattributes")); err == nil && strings.Contains(string(data), "filter=lfs") {
		notes = append(notes, "The repository keeps large files with Git LFS. hostQ does not fetch those.")
	}
	return notes
}

// saveRepo changes what a website knows about its repository.
func (a *App) saveRepo(domain string, change func(*GitDeploy)) (err error) {
	a.withConfigLock(func() {
		a.cache.invalidate("sites")
		m, ok := a.siteMetaOf(domain)
		if !ok || m.Git == nil {
			err = errors.New("this website has no repository")
			return
		}
		g := *m.Git
		change(&g)
		m.Git = &g
		err = a.saveSiteMeta(m)
	})
	return err
}

// ---- New versions by themselves -------------------------------------------------------------

// watchGit asks the repositories of websites that want it. One website after the other, so
// that no two of them build at once.
func (a *App) watchGit() {
	wait := map[string]time.Time{}
	for {
		time.Sleep(gitEvery)
		for _, m := range a.listSiteMeta() {
			if m.Git != nil && m.Git.Auto && !m.Suspended && time.Now().After(wait[m.Domain]) {
				delete(wait, m.Domain)
				if !a.checkGit(m) {
					wait[m.Domain] = time.Now().Add(gitRetry)
				}
			}
		}
	}
}

// checkGit deploys a new version when there is one. It returns false when the repository did
// not answer.
func (a *App) checkGit(m SiteMeta) bool {
	defer func() {
		if p := recover(); p != nil {
			noteCrash("Git deploy", p)
		}
	}()
	s := a.loadGit(m.Domain)
	if s.Live.ID == "" || m.Git.Branch == "" { // the first time is for somebody who looks
		return true
	}
	id, err := a.gitOf(m).newest()
	text := ""
	if err != nil {
		text = err.Error()
	}
	if s = a.loadGit(m.Domain); s.CheckErr != text {
		s.CheckErr = text
		a.saveGit(m.Domain, s)
	}
	if err != nil {
		return false
	}
	if id == s.Live.ID && s.Err == "" || id == s.Tried {
		return true
	}
	if len(s.Changed) > 0 && s.Err != "" { // somebody has to decide
		g := a.gitOf(m)
		left := 0
		for _, name := range g.changed(s.Live.ID) {
			if !system.Has(s.Built, name) {
				left++
			}
		}
		if left > 0 {
			return true
		}
	}
	atomic.AddInt32(&activeWork, 1)
	defer atomic.AddInt32(&activeWork, -1)
	_, err = a.deploy(m.Domain, deployHow{Auto: true})
	if errors.Is(err, errFilesBusy) {
		return true
	}
	status := "success"
	if err != nil {
		status = "failure"
	}
	a.audit("site.git-auto", status, m.Domain)
	return err == nil || a.loadGit(m.Domain).Tried == id // or it failed before it began
}

// gitTrouble are websites whose new version did not get online by itself.
func (a *App) gitTrouble() (list []DoctorCheck) {
	for _, m := range a.listSiteMeta() {
		if m.Git == nil || !m.Git.Auto || m.Suspended {
			continue
		}
		if s := a.loadGit(m.Domain); s.Auto && s.Err != "" {
			list = append(list, DoctorCheck{Level: "bad", Title: m.Domain + " did not get its new version", Text: sentence(s.Err) + " See the page Git of the website."})
		}
	}
	return list
}

func sentence(s string) string {
	if s = strings.TrimRight(strings.TrimSpace(s), "."); s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

// ---- The page ---------------------------------------------------------------------------------

type GitView struct {
	On, NeedKey, NoGit, Blank, CanWeb bool
	GitDeploy
	GitState
	Key, KeyPage string
	Folder       string
	Behind       string   // what is in the way
	Runs         []string // what hostQ does by itself
	Files        string   // how many were changed
	Page         string   // the repository in a browser
}

// gitBehind says why a website cannot have a repository.
func (a *App) gitBehind(site Site, m SiteMeta) string {
	switch {
	case site.WP && site.App == "":
		return "WordPress updates its files itself, so this is not for WordPress."
	case m.User == "":
		return "The website needs its own user first."
	}
	return ""
}

func (a *App) gitTab(site Site, data map[string]any) {
	m, _ := a.siteMetaOf(site.Domain)
	customer := data["Customer"] != nil
	v := GitView{On: m.Git != nil, Blank: siteIsBlank(site.Root), CanWeb: m.App == nil}
	if v.Behind = a.gitBehind(site, m); v.Behind == "" {
		_, err := exec.LookPath("git")
		v.NoGit = err != nil
	}
	if v.On {
		v.GitDeploy, v.GitState = *m.Git, a.loadGit(site.Domain)
		v.NeedKey = v.needsKey()
		if v.NeedKey {
			key, err := a.gitKey(site.Domain)
			if err != nil {
				log.Printf("%s: key for its repository: %v", site.Domain, err)
			}
			v.Key, v.KeyPage = key, gitKeyPage(v.Repo)
		} else {
			v.Page = v.Repo
		}
		v.Folder = strings.TrimPrefix(strings.TrimPrefix(filepath.ToSlash(v.Base), filepath.ToSlash(siteFolder(a.cfg.WebRoot, site.Domain))), "/")
		for _, s := range a.gitSteps(m) {
			v.Runs = append(v.Runs, stepName(s))
		}
		if n := len(v.Changed); n > 0 {
			v.Files = certs.Plural(n, "file")
		}
		if customer {
			v.Err, v.Log, v.CheckErr = a.hidePaths(v.Err), a.hidePaths(v.Log), a.hidePaths(v.CheckErr)
		}
	}
	data["Git"] = v
}

// gitBase is the folder for the code: htdocs, also when visitors see only a part of it.
func (a *App) gitBase(m SiteMeta) string {
	usual := filepath.Join(siteFolder(a.cfg.WebRoot, m.Domain), "htdocs")
	if m.App == nil && strings.HasPrefix(m.Root, usual+string(filepath.Separator)) {
		return usual
	}
	return m.Root
}

// gitTool answers the forms of the page Git.
func (a *App) gitTool(r *http.Request, site Site, customer bool, action string) (res toolResult, err error) {
	if customer {
		defer func() { err = a.customerError(err) }()
	}
	how := deployHow{Customer: customer, Force: r.FormValue("force") == "1"}
	switch action {
	case "git-install":
		if customer {
			return res, errors.New("ask your administrator to install Git")
		}
		if out, err := installPackages("git"); err != nil {
			return res, system.CommandError(out, err)
		}
		res.msg = "Git is installed."
	case "git-connect":
		repo, err := cleanRepo(r.FormValue("repo"), r.FormValue("private") == "1")
		if err != nil {
			return res, err
		}
		branch, err := cleanBranch(r.FormValue("branch"))
		if err != nil {
			return res, err
		}
		a.withConfigLock(func() {
			a.cache.invalidate("sites")
			now, ok := a.findSite(site.Domain)
			m, known := a.siteMetaOf(site.Domain)
			if !ok || !known {
				err = errors.New("the website is not available")
			} else if why := a.gitBehind(now, m); why != "" {
				err = errors.New(strings.TrimSuffix(why, "."))
			} else if m.Git != nil {
				err = errors.New("this website has a repository already. Disconnect it first")
			} else {
				a.dropGit(m)
				m.Git = &GitDeploy{Repo: repo, Branch: branch, Base: a.gitBase(m)}
				err = a.saveSiteMeta(m)
			}
		})
		if err != nil {
			return res, err
		}
		res.msg = "The repository is connected. Now deploy it for the first time."
		if (GitDeploy{Repo: repo}).needsKey() {
			res.msg = "Now add the key below to the repository, then deploy it for the first time."
		}
	case "git-save":
		branch, err := cleanBranch(r.FormValue("branch"))
		if err != nil {
			return res, err
		}
		web, steps := strings.Trim(strings.TrimSpace(r.FormValue("web")), "/"), strings.TrimSpace(strings.ReplaceAll(r.FormValue("steps"), "\r", ""))
		if web != "" {
			if clean, ok := cleanDocroot(web); !ok || clean != web {
				return res, errors.New("this is not the name of a folder")
			}
		}
		if len(steps) > 4000 || strings.Contains(steps, "\x00") {
			return res, errors.New("these are too many commands")
		}
		if err := a.saveRepo(site.Domain, func(g *GitDeploy) {
			g.Web, g.Steps, g.Auto = web, steps, r.FormValue("auto") == "1"
			if branch != "" {
				g.Branch = branch
			}
		}); err != nil {
			return res, err
		}
		res.msg = "Saved. It counts from the next deployment on."
	case "git-deploy":
		res.msg, err = a.deploy(site.Domain, how)
	case "git-back":
		how.Back = true
		if res.msg, err = a.deploy(site.Domain, how); err == nil {
			res.msg += " hostQ leaves it there until the repository has something newer."
		}
	case "git-off":
		done, err := workOnFiles(site.Domain)
		if err != nil {
			return res, err
		}
		defer done()
		a.withConfigLock(func() {
			a.cache.invalidate("sites")
			if m, ok := a.siteMetaOf(site.Domain); ok && m.Git != nil {
				m.Git = nil
				if err = a.saveSiteMeta(m); err == nil {
					a.dropGit(m)
				}
			}
		})
		if err != nil {
			return res, err
		}
		res.msg = "The repository is disconnected. The files of the website stay as they are."
	default:
		return res, errUnknownAction
	}
	return res, err
}

// ago is for pages.
func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case t.IsZero():
		return "never"
	case d < 90*time.Second:
		return "a moment ago"
	case d < 2*time.Hour:
		return certs.Plural(int(d.Minutes()), "minute") + " ago"
	case d < 48*time.Hour:
		return certs.Plural(int(d.Hours()), "hour") + " ago"
	case d < 60*24*time.Hour:
		return certs.Plural(int(d.Hours()/24), "day") + " ago"
	}
	return "on " + t.Format("2 January 2006")
}
