package panel

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// Logins for programs like FileZilla. A login belongs to one website that has a
// Linux user of its own, and is a second name for that user: its files stay the
// website's, and it reaches no more than the website's own code does. OpenSSH
// answers with SFTP only, never with a command line. FTP is off until the
// administrator turns it on, and then it always needs encryption.

const (
	fileGroup    = "hostq-sftp"
	maxFileUsers = 5
	fileUserExt  = ".fileusers" // not .json, which marks the records of websites
	ftpPorts     = "30000:30049"
)

var (
	sshdConfPath = "/etc/ssh/sshd_config.d/90-hostq-sftp.conf"
	ftpDir       = "/etc/pure-ftpd"
	ftpCertPath  = "/etc/ssl/private/pure-ftpd.pem"
	fileUsersMu  sync.Mutex
	fileUserRe   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,14}_[a-z0-9-]{1,14}$`)
)

// FileUser is one login. Hash is what /etc/shadow holds too; FTP needs its own copy.
type FileUser struct {
	Login   string `json:"login"`
	Hash    string `json:"hash"`
	By      string `json:"by,omitempty"` // the customer who made it
	Created string `json:"created"`
	Locked  bool   `json:"locked,omitempty"`
}

// fileCmd runs one program of the system. Tests replace it.
var fileCmd = func(stdin, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s: %w", name, system.CommandError(out, err))
	}
	return string(out), nil
}

func (a *App) fileUsersPath(domain string) string {
	return filepath.Join(a.cfg.DataDir, "sites", domain+fileUserExt)
}

func (a *App) fileUsers(domain string) []FileUser {
	list := []FileUser{}
	if data, err := os.ReadFile(a.fileUsersPath(domain)); err == nil {
		_ = json.Unmarshal(data, &list)
	}
	return list
}

func (a *App) saveFileUsers(domain string, list []FileUser) error {
	if len(list) == 0 {
		if err := os.Remove(a.fileUsersPath(domain)); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return system.WriteFileAtomic(a.fileUsersPath(domain), data, 0600)
}

func (a *App) fileUserSites() []string {
	files, _ := filepath.Glob(filepath.Join(a.cfg.DataDir, "sites", "*"+fileUserExt))
	out := []string{}
	for _, f := range files {
		out = append(out, strings.TrimSuffix(filepath.Base(f), fileUserExt))
	}
	return out
}

// fileLogin makes a name such as example_anna. The first part keeps the logins of
// websites apart from each other and from the users of the system.
func fileLogin(domain, part string) (string, error) {
	clean := func(s string, n int) string {
		s = strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' {
				return r
			}
			return -1
		}, strings.ToLower(s))
		return strings.Trim(tailless(s, n), "-")
	}
	site := clean(strings.SplitN(domain, ".", 2)[0], 14)
	if site == "" || site[0] < 'a' {
		site = "w" + site
	}
	part = strings.TrimSpace(part)
	login := site + "_" + part
	if clean(part, 14) != part || !fileUserRe.MatchString(login) {
		return "", errors.New("the name can have up to 14 small letters, numbers and dashes")
	}
	return login, nil
}

func tailless(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// ---- SSH -------------------------------------------------------------------

func sftpConf(webRoot string) string {
	return `# hostQ managed. Logins of websites: files only, inside ` + webRoot + `.
# Each website's folder is closed to the others.
Match Group ` + fileGroup + `
    ChrootDirectory ` + webRoot + `
    ForceCommand internal-sftp -u 0022
    AuthenticationMethods password
    PasswordAuthentication yes
    PubkeyAuthentication no
    KbdInteractiveAuthentication no
    PermitEmptyPasswords no
    PermitTTY no
    PermitTunnel no
    PermitUserRC no
    AllowTcpForwarding no
    AllowStreamLocalForwarding no
    AllowAgentForwarding no
    X11Forwarding no
Match all
`
}

// sshFor shows the settings that sshd would use for one user.
func sshFor(user string) (string, error) {
	return fileCmd("", "/usr/sbin/sshd", "-T", "-C", "user="+user+",host=localhost,addr=127.0.0.1")
}

// prepareSSH adds the rules to sshd. A mistake here could lock the owner out of
// the server, so the settings of root must stay exactly as they were.
func (a *App) prepareSSH() error {
	webRoot := filepath.ToSlash(filepath.Clean(a.cfg.WebRoot))
	if strings.ContainsAny(webRoot, " \t\"'#%") {
		return errors.New("the folder of the websites has a name that SSH cannot use")
	}
	want := sftpConf(webRoot)
	// A login may pass through the folder of all websites, but not list them: the
	// names in it are other customers. Only root needs to list it.
	hide := func() error {
		_, err := fileCmd("", "chmod", "0711", webRoot)
		return err
	}
	if data, err := os.ReadFile(sshdConfPath); err == nil && string(data) == want {
		return hide()
	}
	if !system.FileExists(filepath.Dir(sshdConfPath)) {
		return errors.New("this server's SSH does not read /etc/ssh/sshd_config.d")
	}
	// sshd refuses a folder that others could change.
	for dir := webRoot; ; dir = pathDir(dir) {
		out, err := fileCmd("", "stat", "-c", "%F|%u|%a", dir)
		f := strings.Split(strings.TrimSpace(out), "|")
		if err != nil || len(f) != 3 {
			return fmt.Errorf("%s could not be checked", dir)
		}
		mode, _ := strconv.ParseInt(f[2], 8, 32)
		if f[0] != "directory" || f[1] != "0" || mode&0022 != 0 {
			return fmt.Errorf("%s must be a real folder that only root can change", dir)
		}
		if dir == "/" {
			break
		}
	}
	if _, err := fileCmd("", "getent", "group", fileGroup); err != nil {
		if _, err := fileCmd("", "groupadd", "--system", fileGroup); err != nil {
			return err
		}
	}
	_ = os.MkdirAll("/run/sshd", 0755) // missing while systemd holds the port
	before, err := sshFor("root")
	if err != nil {
		return fmt.Errorf("SSH has a configuration error already: %w", err)
	}
	old, oldErr := os.ReadFile(sshdConfPath)
	if err := system.WriteFileAtomic(sshdConfPath, []byte(want), 0644); err != nil {
		return err
	}
	undo := func() {
		if oldErr == nil {
			_ = system.WriteFileAtomic(sshdConfPath, old, 0644)
		} else {
			_ = os.Remove(sshdConfPath)
		}
	}
	after, err := sshFor("root")
	if err == nil && after != before {
		err = errors.New("the settings of root would change")
	}
	if err == nil {
		_, err = fileCmd("", "systemctl", "try-reload-or-restart", distro.Here.Unit("ssh"))
	}
	if err != nil {
		undo()
		return fmt.Errorf("SSH did not take the new rules, so nothing was changed: %w", err)
	}
	return hide()
}

func pathDir(p string) string {
	if i := strings.LastIndex(p, "/"); i > 0 {
		return p[:i]
	}
	return "/"
}

// checkFileLogin makes sure that the rules really count for a new login. Without
// them it could open a command line, or leave the folder of the websites.
func (a *App) checkFileLogin(login string) error {
	out, err := sshFor(login)
	if err != nil {
		return err
	}
	has := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if f := strings.SplitN(strings.TrimSpace(line), " ", 2); len(f) == 2 {
			has[f[0]] = f[1]
		}
	}
	if has["chrootdirectory"] != filepath.ToSlash(filepath.Clean(a.cfg.WebRoot)) || !strings.HasPrefix(has["forcecommand"], "internal-sftp") || has["passwordauthentication"] != "yes" || has["allowtcpforwarding"] != "no" {
		return errors.New("another rule in this server's SSH settings overrules hostQ")
	}
	for _, k := range []string{"allowusers", "allowgroups"} {
		if v := has[k]; v != "" && !system.Has(strings.Fields(v), fileGroup) {
			return errors.New("this server's SSH settings name who may sign in (" + k + "). Add the group " + fileGroup + " there")
		}
	}
	return nil
}

// ---- Logins ----------------------------------------------------------------

var errFileOwn = errors.New("this website needs its own user first. Turn that on under Web server, Separate this website")

func cryptPassword(password string) (string, error) {
	out, err := fileCmd(password+"\n", "openssl", "passwd", "-6", "-stdin")
	if out = strings.TrimSpace(out); err == nil && !strings.HasPrefix(out, "$6$") {
		err = errors.New("the password could not be prepared")
	}
	return out, err
}

// addFileUser makes a login. The password is made here, so it is always strong:
// this door is open to the whole internet.
func (a *App) addFileUser(domain, part, by string) (login, password string, err error) {
	fileUsersMu.Lock()
	defer fileUsersMu.Unlock()
	m, ok := a.loadSiteMeta(domain)
	if !ok || m.User == "" || m.User != siteuser.Name(domain) {
		return "", "", errFileOwn
	}
	if !a.fileUserAllowed(domain, FileUser{By: by}) {
		return "", "", errors.New("the website is suspended. Turn it on first")
	}
	list := a.fileUsers(domain)
	if len(list) >= maxFileUsers {
		return "", "", fmt.Errorf("a website can have %d logins. Delete one first", maxFileUsers)
	}
	if login, err = fileLogin(domain, part); err != nil {
		return "", "", err
	}
	if _, err := fileCmd("", "getent", "passwd", login); err == nil {
		return "", "", errors.New(login + " is taken. Choose another name")
	}
	ids := [2]string{}
	for i, flag := range []string{"-u", "-g"} {
		out, err := fileCmd("", "id", flag, m.User)
		if n, e := strconv.Atoi(strings.TrimSpace(out)); err != nil || e != nil || n < 100 {
			return "", "", errors.New("the website's own user was not found")
		}
		ids[i] = strings.TrimSpace(out)
	}
	if err := a.prepareSSH(); err != nil {
		return "", "", err
	}
	password = randomToken()[:20]
	hash, err := cryptPassword(password)
	if err != nil {
		return "", "", err
	}
	// The home folder is where SFTP starts, seen from inside the web root.
	if _, err := fileCmd("", "useradd", "--non-unique", "--uid", ids[0], "--gid", ids[1], "--groups", fileGroup, "--no-create-home",
		"--home-dir", "/"+domain, "--shell", "/usr/sbin/nologin", "--comment", "hostQ files of "+domain, login); err != nil {
		return "", "", err
	}
	if err = a.checkFileLogin(login); err == nil {
		if err = a.saveFileUsers(domain, append(list, FileUser{Login: login, Hash: hash, By: by, Created: time.Now().Format("2006-01-02")})); err == nil {
			_, err = fileCmd(login+":"+hash+"\n", "chpasswd", "-e")
		}
	}
	if err != nil {
		_ = removeLogin(login)
		_ = a.saveFileUsers(domain, list)
		return "", "", err
	}
	a.writeFTPUsers()
	return login, password, nil
}

// removeLogin deletes the name only. The website's user and files stay.
func removeLogin(login string) error {
	if !fileUserRe.MatchString(login) {
		return errors.New("unknown login")
	}
	if _, err := fileCmd("", "getent", "passwd", login); err != nil {
		return nil
	}
	// -f, because the website's own programs run under the same number.
	if _, err := fileCmd("", "userdel", "-f", login); err != nil {
		if _, still := fileCmd("", "getent", "passwd", login); still == nil {
			return err
		}
	}
	endSessions(login)
	return nil
}

// endSessions closes what is open. By name: the number is the website's too.
func endSessions(login string) {
	_, _ = fileCmd("", "pkill", "-KILL", "-f", "^sshd(-session)?: "+login+"(@| |$)")
}

func (a *App) changeFileUser(domain, login string, change func(*FileUser) (drop bool, err error)) error {
	fileUsersMu.Lock()
	defer fileUsersMu.Unlock()
	list := a.fileUsers(domain)
	for i := range list {
		if list[i].Login != login {
			continue
		}
		drop, err := change(&list[i])
		if err != nil {
			return err
		}
		if drop {
			list = append(list[:i], list[i+1:]...)
		}
		if err := a.saveFileUsers(domain, list); err != nil {
			return err
		}
		a.writeFTPUsers()
		return nil
	}
	return errors.New("this login no longer exists")
}

// dropFileUsers removes every login of a website that is deleted.
func (a *App) dropFileUsers(domain string) {
	fileUsersMu.Lock()
	defer fileUsersMu.Unlock()
	list := a.fileUsers(domain)
	if len(list) == 0 {
		return
	}
	for _, u := range list {
		if err := removeLogin(u.Login); err != nil {
			log.Printf("login %s: %v", u.Login, err)
		}
	}
	_ = a.saveFileUsers(domain, nil)
	a.writeFTPUsers()
}

// fileUserAllowed: a login stops while its website is suspended, and when the
// customer who made it no longer has the website or its tools.
func (a *App) fileUserAllowed(domain string, u FileUser) bool {
	m, ok := a.loadSiteMeta(domain)
	if !ok || m.User == "" || m.Suspended && !m.Paused {
		return false
	}
	if u.By == "" {
		return true
	}
	c, ok := a.findCustomer(u.By)
	return ok && c.Tools && system.Has(c.Sites, domain)
}

// syncFileUsers locks and unlocks logins after something changed.
func (a *App) syncFileUsers() {
	fileUsersMu.Lock()
	defer fileUsersMu.Unlock()
	changed := false
	for _, domain := range a.fileUserSites() {
		list, now := a.fileUsers(domain), false
		for i := range list {
			u := &list[i]
			lock := !a.fileUserAllowed(domain, *u)
			if lock == u.Locked || !fileUserRe.MatchString(u.Login) {
				continue
			}
			flag := "-U"
			if lock {
				flag = "-L"
			}
			if _, err := fileCmd("", "usermod", flag, u.Login); err != nil {
				log.Printf("login %s: %v", u.Login, err)
				continue
			}
			if u.Locked, now = lock, true; lock {
				endSessions(u.Login)
			}
		}
		if now {
			changed = true
			if err := a.saveFileUsers(domain, list); err != nil {
				log.Printf("logins of %s: %v", domain, err)
			}
		}
	}
	if changed {
		a.writeFTPUsers()
	}
}

// ---- FTP -------------------------------------------------------------------

func ftpPath(name string) string { return filepath.Join(ftpDir, name) }

// ftpOn reports whether FTP runs with the settings of hostQ.
func ftpOn() bool { return system.FileExists(ftpPath("hostq.passwd")) && unitActive("pure-ftpd") }

// ftpUsers lists the logins in the form that Pure-FTPd reads. "/./" ends the
// part of the path that a login cannot leave.
func (a *App) ftpUsers() string {
	b := ""
	for _, domain := range a.fileUserSites() {
		out, err := fileCmd("", "id", "-u", siteuser.Name(domain))
		gid, err2 := fileCmd("", "id", "-g", siteuser.Name(domain))
		if err != nil || err2 != nil {
			continue
		}
		for _, u := range a.fileUsers(domain) {
			if !u.Locked && fileUserRe.MatchString(u.Login) && !strings.ContainsAny(u.Hash, ":\n") && u.Hash != "" {
				b += fmt.Sprintf("%s:%s:%s:%s::%s/%s/./::::::::::::\n", u.Login, u.Hash, strings.TrimSpace(out), strings.TrimSpace(gid), filepath.ToSlash(a.cfg.WebRoot), domain)
			}
		}
	}
	return b
}

// writeFTPUsers brings the logins of FTP up to date, if FTP was ever turned on.
func (a *App) writeFTPUsers() {
	if system.FileExists(ftpPath("hostq.passwd")) {
		if err := a.buildFTPUsers(); err != nil {
			log.Printf("FTP logins: %v", err)
		}
	}
}

func (a *App) buildFTPUsers() error {
	if err := system.WriteFileAtomic(ftpPath("hostq.passwd"), []byte(a.ftpUsers()), 0600); err != nil {
		return err
	}
	_, err := fileCmd("", "pure-pw", "mkdb", ftpPath("hostq.pdb"), "-f", ftpPath("hostq.passwd"))
	return err
}

func (a *App) turnFTPOn() error {
	fileUsersMu.Lock()
	defer fileUsersMu.Unlock()
	if !ftpInstalled() {
		return errors.New("Pure-FTPd is not installed. Install it on the Services page first")
	}
	if info, err := os.Stat(ftpPath("pureftpd.passwd")); err == nil && info.Size() > 0 {
		return errors.New("this server already has FTP logins that were made by hand. hostQ leaves them alone")
	}
	cert, err := os.ReadFile(filepath.Join(a.cfg.DataDir, "panel-cert.crt"))
	key, err2 := os.ReadFile(filepath.Join(a.cfg.DataDir, "panel-cert.key"))
	if err != nil || err2 != nil {
		return errors.New("the certificate of the panel was not found")
	}
	if err := os.MkdirAll(filepath.Dir(ftpCertPath), 0710); err != nil {
		return err
	}
	if err := system.WriteFileAtomic(ftpCertPath, append(append(key, '\n'), cert...), 0600); err != nil {
		return err
	}
	if err := a.buildFTPUsers(); err != nil {
		return err
	}
	if distro.Here.UsesDNF() {
		if err := writeFTPFile(); err != nil {
			return err
		}
		return startFTP()
	}
	for name, value := range map[string]string{
		"PureDB": ftpPath("hostq.pdb"), "TLS": "2", "MinUID": "100", "PassivePortRange": strings.Replace(ftpPorts, ":", " ", 1),
		"ChrootEveryone": "yes", "NoAnonymous": "yes", "Umask": "133 022", "MaxClientsPerIP": "10", "PAMAuthentication": "no", "UnixAuthentication": "no",
	} {
		if err := system.WriteFileAtomic(ftpPath("conf/"+name), []byte(filepath.ToSlash(value)+"\n"), 0644); err != nil {
			return err
		}
	}
	if link := ftpPath("auth/50hostq"); !system.PathTaken(link) {
		if err := os.Symlink("../conf/PureDB", link); err != nil {
			return err
		}
	}
	return startFTP()
}

func startFTP() error {
	if _, err := fileCmd("", "systemctl", "enable", "pure-ftpd"); err != nil {
		return err
	}
	if _, err := fileCmd("", "systemctl", "restart", "pure-ftpd"); err != nil {
		return err
	}
	return ftpFirewall(true)
}

// ftpInstalled: Debian has a folder with one file for each setting, and Rocky Linux
// has one file for all.
func ftpInstalled() bool {
	if distro.Here.UsesDNF() {
		return system.FileExists(ftpPath("pure-ftpd.conf"))
	}
	return system.FileExists(ftpPath("conf")) && system.FileExists(ftpPath("auth"))
}

func ftpFile() string {
	return `# hostQ managed. The first version is in pure-ftpd.conf.hostq-orig.
Daemonize yes
SyslogFacility ftp
DontResolve yes
ChrootEveryone yes
NoAnonymous yes
PAMAuthentication no
UnixAuthentication no
PureDB ` + filepath.ToSlash(ftpPath("hostq.pdb")) + `
TLS 2
CertFile ` + filepath.ToSlash(ftpCertPath) + `
MinUID 100
Umask 133:022
PassivePortRange ` + strings.Replace(ftpPorts, ":", " ", 1) + `
MaxClientsNumber 50
MaxClientsPerIP 10
MaxIdleTime 15
LimitRecursion 10000 8
MaxDiskUsage 99
DisplayDotFiles yes
CustomerProof yes
`
}

func writeFTPFile() error {
	path := ftpPath("pure-ftpd.conf")
	old, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !strings.Contains(string(old), "hostQ managed") {
		if err := system.WriteFileAtomic(path+".hostq-orig", old, 0644); err != nil {
			return err
		}
	}
	return system.WriteFileAtomic(path, []byte(ftpFile()), 0644)
}

func ftpFirewall(open bool) error {
	if !ufwInstalled() {
		return nil
	}
	for _, port := range []string{"21/tcp", ftpPorts + "/tcp"} {
		args := []string{"allow", port, "comment", "FTP"}
		if !open {
			args = []string{"delete", "allow", port}
		}
		err := error(nil)
		if usesFirewalld() {
			err = runFirewalld(args...)
		} else {
			_, err = fileCmd("", "ufw", args...)
		}
		if err != nil && open {
			return err
		}
	}
	return nil
}

// stopFTP in two steps: "disable --now" does not stop this one on Debian.
func stopFTP() error {
	_, _ = fileCmd("", "systemctl", "disable", "pure-ftpd")
	_, err := fileCmd("", "systemctl", "stop", "pure-ftpd")
	return err
}

func turnFTPOff() error {
	fileUsersMu.Lock()
	defer fileUsersMu.Unlock()
	if err := stopFTP(); err != nil {
		return err
	}
	for _, name := range []string{"hostq.passwd", "hostq.pdb"} {
		_ = os.Remove(ftpPath(name))
	}
	return ftpFirewall(false)
}

// ---- The page --------------------------------------------------------------

func (a *App) filesTool(r *http.Request, site Site, customer bool, action string) (res toolResult, err error) {
	by := ""
	if customer {
		c, ok := customerOf(r)
		if !ok || c.Username == "" {
			return res, errors.New("sign in again")
		}
		by = c.Username
	}
	login := r.FormValue("login")
	switch action {
	case "sftp-add":
		part := r.FormValue("name")
		if strings.TrimSpace(part) == "" {
			part = "files"
		}
		user, pass, err := a.addFileUser(site.Domain, strings.ToLower(part), by)
		if err != nil {
			return res, a.fileError(err, customer)
		}
		return toolResult{msg: "Login made.", note: map[string]string{"FileUser": user, "FilePass": pass}}, nil
	case "sftp-password":
		pass := randomToken()[:20]
		err = a.changeFileUser(site.Domain, login, func(u *FileUser) (bool, error) {
			if u.Locked {
				return false, errors.New("this login is locked")
			}
			hash, err := cryptPassword(pass)
			if err == nil {
				_, err = fileCmd(u.Login+":"+hash+"\n", "chpasswd", "-e")
			}
			if err == nil {
				u.Hash = hash
				endSessions(u.Login)
			}
			return false, err
		})
		return toolResult{msg: "New password set.", note: map[string]string{"FileUser": login, "FilePass": pass}}, a.fileError(err, customer)
	case "sftp-delete":
		err = a.changeFileUser(site.Domain, login, func(u *FileUser) (bool, error) { return true, removeLogin(u.Login) })
		return toolResult{msg: login + " deleted. The files stay."}, a.fileError(err, customer)
	case "sftp-ftp-on", "sftp-ftp-off":
		if customer {
			return res, errors.New("ask your administrator")
		}
		if action == "sftp-ftp-off" {
			return toolResult{msg: "FTP is off. SFTP still works."}, turnFTPOff()
		}
		return toolResult{msg: "FTP is on for the logins of all websites. It needs encryption."}, a.turnFTPOn()
	}
	return res, errUnknownAction
}

// fileError keeps details about the server away from customers.
func (a *App) fileError(err error, customer bool) error {
	if err == nil || !customer {
		return err
	}
	text := err.Error()
	if strings.Contains(text, "SSH") || strings.Contains(text, "/") || strings.Contains(text, "group") {
		log.Printf("login of a customer: %v", err)
		return errors.New("this did not work. Ask your administrator for help")
	}
	return a.customerError(err)
}

type fileView struct {
	Users     []FileUser
	Own, Max  bool
	Host      string
	Port      int
	FTP, IsIP bool
	FTPReady  bool // Pure-FTPd is installed
}

func (a *App) filesTab(r *http.Request, site Site, data map[string]any) {
	m, _ := a.loadSiteMeta(site.Domain)
	v := fileView{Users: a.fileUsers(site.Domain), Own: m.User != "", Port: 22, FTP: ftpOn(), FTPReady: ftpInstalled()}
	v.Max = len(v.Users) >= maxFileUsers
	if ports, _ := sshPorts(); len(ports) > 0 {
		v.Port = ports[0]
	}
	// Not the website's name: behind Cloudflare that leads somewhere else.
	if v.Host, _ = serverIPs(); v.Host == "" {
		if v.Host = r.Host; strings.Contains(v.Host, ":") {
			if h, _, err := net.SplitHostPort(v.Host); err == nil {
				v.Host = h
			}
		}
	}
	data["FileAccess"] = v
}
