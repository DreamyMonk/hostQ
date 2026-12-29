package distro

import (
	"strings"
	"testing"
)

func TestWhichSystem(t *testing.T) {
	for text, want := range map[string]string{
		"ID=ubuntu\nID_LIKE=debian\n":                                   "debian",
		"ID=debian\n":                                                   "debian",
		"ID=\"rocky\"\nID_LIKE=\"rhel centos fedora\"\n":                "rhel",
		"NAME=\"AlmaLinux\"\nID=\"almalinux\"\nID_LIKE=\"rhel centos\"": "rhel",
		"ID=\"rhel\"\nID_LIKE=\"fedora\"\n":                             "rhel",
		"PRETTY_NAME=\"like rhel\"\nID=other\n":                         "debian",
		"":                                                              "debian",
	} {
		if got := fromRelease(text).Family; got != want {
			t.Errorf("%q: %s", text, got)
		}
	}
}

// Installed servers depend on every one of these.
func TestNamesOnDebianStay(t *testing.T) {
	for got, want := range map[string]string{
		Debian.WebUser:              "www-data",
		Debian.PHPUnit("8.4"):       "php8.4-fpm",
		Debian.PHPDaemon("8.4"):     "php-fpm8.4",
		Debian.PHPCommand("8.4"):    "php8.4",
		Debian.PHPPools("8.4"):      "/etc/php/8.4/fpm/pool.d",
		Debian.PHPSettings("8.4"):   "/etc/php/8.4/fpm/conf.d",
		Debian.PHPMainConfig("8.4"): "/etc/php/8.4/fpm/php.ini",
		RHEL.PHPUnit("8.4"):         "php84-php-fpm",
		RHEL.PHPDaemon("8.4"):       "/opt/remi/php84/root/usr/sbin/php-fpm",
		RHEL.PHPPools("8.4"):        "/etc/opt/remi/php84/php-fpm.d",
	} {
		if got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
}

func same(t *testing.T, got []string, want string) {
	t.Helper()
	if s := strings.Join(got, " "); s != want {
		t.Errorf("%s\nwant %s", s, want)
	}
}

// The names on the right were looked up on Rocky Linux 10.3.
func TestPackages(t *testing.T) {
	names := strings.Fields("apache2 libapache2-mod-fcgid php8.4-fpm php8.4-mysql php8.4-curl php8.4-common php8.4-zip valkey-server pure-ftpd pure-ftpd-common phpmyadmin")
	same(t, Debian.Packages(names...), strings.Join(names, " "))
	same(t, RHEL.Packages(names...), "httpd php84-php-fpm php84-php-mysqlnd php84-php-common php84-php-pecl-zip valkey pure-ftpd phpMyAdmin")
	same(t, Debian.installArgs([]string{"rclone"}), "apt-get -o DPkg::Lock::Timeout=600 install -y -qq rclone")
	same(t, Debian.removeArgs([]string{"nginx", "nginx-core"}), "apt-get -o DPkg::Lock::Timeout=600 purge -y -qq nginx nginx-core")
	same(t, RHEL.installArgs([]string{"valkey-server"}), "dnf -y -q install valkey")
	same(t, RHEL.removeArgs([]string{"apache2"}), "dnf -y -q --noautoremove remove httpd")
	for name, want := range map[string]string{"ssh": "sshd", "ufw": "ufw", "cron": "crond", "apache2": "httpd", "valkey-server": "valkey", "php8.5-fpm": "php85-php-fpm", "nginx": "nginx", "": ""} {
		if Debian.Unit(name) != name || RHEL.Unit(name) != want {
			t.Errorf("%s: %s and %s", name, Debian.Unit(name), RHEL.Unit(name))
		}
	}
}

func TestInstalledVersions(t *testing.T) {
	got := dpkgVersions("nginx\tinstall ok installed\t1.24.0-2ubuntu7.5\nredis-server\tdeinstall ok config-files\t7.0\n\n")
	if len(got) != 1 || got["nginx"] != "1.24.0-2ubuntu7.5" {
		t.Error(got)
	}
	got = RHEL.rpmVersions("nginx\t1.26.3-16.el10_3.3\npackage valkey is not installed\nphp84-php-fpm\t8.4.29-1.el10.remi\n", []string{"nginx", "valkey-server", "php8.4-fpm"})
	if len(got) != 2 || got["nginx"] != "1.26.3-16.el10_3.3" || got["php8.4-fpm"] != "8.4.29-1.el10.remi" {
		t.Error(got)
	}
}

func TestAsRoot(t *testing.T) {
	old := hasSudo
	defer func() { hasSudo = old }()
	for have, want := range map[bool]string{true: "sudo hostq tune", false: "hostq tune"} {
		hasSudo = func() bool { return have }
		if got := AsRoot("hostq tune"); got != want {
			t.Errorf("sudo %v: %s", have, got)
		}
	}
}
