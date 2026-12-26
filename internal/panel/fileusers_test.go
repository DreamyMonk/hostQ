package panel

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/system"
)

func TestFileLogin(t *testing.T) {
	for in, want := range map[[2]string]string{
		{"example.com", "anna"}: "example_anna", {"123shop.de", "x"}: "w123shop_x",
		{"a-very-long-name-of-a-shop.com", "b1"}: "a-very-long-na_b1", {"xn--mller-kva.de", "files"}: "xn--mller-kva_files",
	} {
		if got, err := fileLogin(in[0], in[1]); err != nil || got != want || len(got) > 32 {
			t.Errorf("%v: %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "a b", "a:b", "../x", "a\nroot", "-a", "a_b", "much-too-long-name", "é"} {
		if got, err := fileLogin("example.com", bad); err == nil {
			t.Errorf("%q becomes %q", bad, got)
		}
	}
}

// fakeSystem stands in for the user accounts and the SSH server.
type fakeSystem struct {
	users   map[string]bool
	ran     []string
	rootSSH func() string // what sshd would do with root
	overrul bool          // another rule wins over the one of hostQ
}

func fileUserApp(t *testing.T) (*App, Customer, *fakeSystem) {
	a, c := toolsApp(t)
	s := &fakeSystem{users: map[string]bool{}, rootSSH: func() string { return "permitrootlogin no" }}
	cmdWas, sshWas, ftpWas := fileCmd, sshdConfPath, ftpDir
	t.Cleanup(func() { fileCmd, sshdConfPath, ftpDir = cmdWas, sshWas, ftpWas })
	sshdConfPath, ftpDir = filepath.Join(t.TempDir(), "90-hostq-sftp.conf"), t.TempDir()
	fileCmd = func(stdin, name string, args ...string) (string, error) {
		line := name + " " + strings.Join(args, " ")
		s.ran = append(s.ran, line)
		last := args[len(args)-1]
		switch name {
		case "stat":
			return "directory|0|755\n", nil
		case "id":
			return "990\n", nil
		case "openssl":
			return "$6$salt$hash" + itoa(len(s.ran)) + "\n", nil
		case "getent":
			if args[0] == "passwd" && !s.users[last] {
				return "", errors.New("not found")
			}
		case "useradd":
			s.users[last] = true
		case "userdel":
			delete(s.users, last)
		case "/usr/sbin/sshd":
			if strings.Contains(last, "user=root,") {
				return s.rootSSH(), nil
			}
			if s.overrul {
				return "chrootdirectory none\nforcecommand none\npasswordauthentication yes\nallowtcpforwarding yes\n", nil
			}
			return "chrootdirectory " + filepath.ToSlash(a.cfg.WebRoot) + "\nforcecommand internal-sftp -u 0022\npasswordauthentication yes\nallowtcpforwarding no\n", nil
		}
		return "", nil
	}
	return a, c, s
}

func (s *fakeSystem) did(part string) bool {
	return strings.Contains(strings.Join(s.ran, "\n"), part)
}

func TestFileUsers(t *testing.T) {
	a, c, s := fileUserApp(t)
	do := func(domain, action, field, value string) (int, string) {
		return customerDo(a, c, "/site-tool", url.Values{"domain": {domain}, "action": {action}, field: {value}})
	}
	if code, _ := do("other.com", "sftp-add", "name", "x"); code != 403 || len(s.users) != 0 {
		t.Fatal("a customer makes a login for the website of others")
	}
	if _, msg := do("mine.com", "sftp-add", "name", "anna"); !s.users["mine_anna"] {
		t.Fatal(msg)
	}
	if !s.did("--no-create-home --home-dir /mine.com --shell /usr/sbin/nologin") || !s.did("chmod 0711") {
		t.Error(s.ran)
	}
	list := a.fileUsers("mine.com")
	if len(list) != 1 || list[0].By != c.Username || !strings.HasPrefix(list[0].Hash, "$6$") {
		t.Fatalf("%+v", list)
	}
	if !strings.HasPrefix(a.ftpUsers(), "mine_anna:$6$") || !strings.Contains(a.ftpUsers(), "/mine.com/./:") {
		t.Error(a.ftpUsers())
	}
	// The administrator's login of another website is not theirs to change.
	if _, _, err := a.addFileUser("other.com", "boss", ""); err != nil {
		t.Fatal(err)
	}
	if do("mine.com", "sftp-delete", "login", "other_boss"); !s.users["other_boss"] {
		t.Error("a customer deleted the login of another website")
	}
	if _, msg := do("mine.com", "sftp-ftp-on", "x", ""); !strings.HasPrefix(msg, "Failed") {
		t.Error("a customer can turn FTP on")
	}

	// Without the website tools, the customer's login stops. The other one stays.
	_ = a.editCustomer(c.Username, func(c *Customer) error { c.Tools = false; return nil })
	a.syncFileUsers()
	if !s.did("usermod -L mine_anna") || !a.fileUsers("mine.com")[0].Locked || a.fileUsers("other.com")[0].Locked || strings.Contains(a.ftpUsers(), "mine_anna") {
		t.Error("the login still works after the tools were taken away")
	}
	_ = a.editCustomer(c.Username, func(c *Customer) error { c.Tools = true; return nil })
	if a.syncFileUsers(); a.fileUsers("mine.com")[0].Locked {
		t.Error("the login does not come back")
	}
	a.dropFileUsers("mine.com")
	if s.users["mine_anna"] || system.PathTaken(a.fileUsersPath("mine.com")) || !s.users["other_boss"] {
		t.Error("the logins of a deleted website are left")
	}
	for i := 0; i <= maxFileUsers; i++ {
		_, _, err := a.addFileUser("mine.com", "u"+itoa(i), "")
		if (err != nil) != (i == maxFileUsers) {
			t.Errorf("login %d: %v", i, err)
		}
	}
	m, _ := a.loadSiteMeta("other.com")
	m.User = ""
	_ = a.saveSiteMeta(m)
	if _, _, err := a.addFileUser("other.com", "new", ""); err != errFileOwn {
		t.Errorf("a login without a user of its own: %v", err)
	}
}

// A rule that goes wrong must not lock anybody out, or open a command line.
func TestSSHStaysAsItWas(t *testing.T) {
	a, _, s := fileUserApp(t)
	calls := 0
	s.rootSSH = func() string { calls++; return "permitrootlogin " + itoa(calls) }
	if _, _, err := a.addFileUser("mine.com", "anna", ""); err == nil || system.PathTaken(sshdConfPath) || len(s.users) != 0 || s.did("systemctl") {
		t.Errorf("the settings of root changed, but: %v %v", err, s.ran)
	}
	s.rootSSH, s.overrul = func() string { return "same" }, true
	if _, _, err := a.addFileUser("mine.com", "anna", ""); err == nil || len(s.users) != 0 || len(a.fileUsers("mine.com")) != 0 {
		t.Errorf("a login without limits was made: %v", err)
	}
	put(t, sshdConfPath, sftpConf("/old"))
	calls, s.overrul = 0, false
	s.rootSSH = func() string { calls++; return itoa(calls) }
	if _, _, err := a.addFileUser("mine.com", "anna", ""); err == nil || text(sshdConfPath) != sftpConf("/old") {
		t.Errorf("the earlier rules did not come back: %v", err)
	}
	if _, err := os.Stat(a.fileUsersPath("mine.com")); err == nil {
		t.Error("a login was kept")
	}
}
