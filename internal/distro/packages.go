package distro

import (
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// hostQ uses the names that packages and services have on Debian. Only this file
// turns them into the ones of another system.

// rhelNames has only what differs. Nothing means that no package is needed.
var rhelNames = map[string]string{
	"apache2":                       "httpd",
	"cron":                          "cronie",
	"libapache2-mod-fcgid":          "",
	"openssl":                       "openssl-libs", // what Nginx and PHP use of it
	"libnginx-mod-http-modsecurity": "mod_security", // for Apache, there is none for Nginx
	"modsecurity-crs":               "mod_security_crs",
	"phpmyadmin":                    "phpMyAdmin",
	"pure-ftpd-common":              "",
	"ufw":                           "firewalld",
	"valkey-server":                 "valkey",
}

// rhelPHP has the parts of PHP that are named otherwise by Remi.
var rhelPHP = map[string]string{
	"apcu":    "pecl-apcu",
	"curl":    "common",
	"imagick": "pecl-imagick-im7",
	"mysql":   "mysqlnd",
	"redis":   "pecl-redis6",
	"zip":     "pecl-zip",
}

var phpPackage = regexp.MustCompile(`^php(\d\.\d)-(.+)$`)

// Packages gives the names of packages on this system, each once.
func (s System) Packages(names ...string) []string {
	out, seen := []string{}, map[string]bool{"": true}
	for _, name := range names {
		if s.Family == RHEL.Family {
			if m := phpPackage.FindStringSubmatch(name); m != nil {
				part := m[2]
				if other, ok := rhelPHP[part]; ok {
					part = other
				}
				name = fill("php{n}-php-", m[1]) + part
			} else if other, ok := rhelNames[name]; ok {
				name = other
			}
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// Unit gives the name of a service on this system.
func (s System) Unit(name string) string {
	if m := phpPackage.FindStringSubmatch(name); m != nil && m[2] == "fpm" {
		return s.PHPUnit(m[1])
	}
	if s.Family == RHEL.Family && name == "cron" {
		return "crond"
	}
	if s.Family == RHEL.Family && name == "certbot.timer" {
		return "certbot-renew.timer"
	}
	if s.Family == RHEL.Family && name == "ssh" {
		return "sshd"
	}
	if s.Family == RHEL.Family && (name == "apache2" || name == "valkey-server") {
		return rhelNames[name]
	}
	return name
}

// UsesDNF is true where packages come as .rpm.
func (s System) UsesDNF() bool { return s.Family == RHEL.Family }

func (s System) installArgs(names []string) []string {
	if s.UsesDNF() { // it waits by itself while another program installs something
		return append([]string{"dnf", "-y", "-q", "install"}, s.Packages(names...)...)
	}
	return append([]string{"apt-get", "-o", system.AptWait, "install", "-y", "-qq"}, names...)
}

func (s System) removeArgs(names []string) []string {
	if s.UsesDNF() { // without what other packages brought and something else may use
		return append([]string{"dnf", "-y", "-q", "--noautoremove", "remove"}, s.Packages(names...)...)
	}
	return append([]string{"apt-get", "-o", system.AptWait, "purge", "-y", "-qq"}, names...)
}

func quiet(args []string) *exec.Cmd {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
	return cmd
}

// Install and Remove give the command that does it without questions.
func (s System) Install(names ...string) *exec.Cmd { return quiet(s.installArgs(names)) }
func (s System) Remove(names ...string) *exec.Cmd  { return quiet(s.removeArgs(names)) }

// Installed gives the versions of those packages that are installed, under the names
// that were asked for.
func (s System) Installed(names ...string) map[string]string {
	if len(names) == 0 {
		return map[string]string{}
	}
	// Both report an error when one package is unknown, and still list the rest.
	if !s.UsesDNF() {
		out, _ := exec.Command("dpkg-query", append([]string{"-W", "-f=${Package}\t${Status}\t${Version}\n"}, names...)...).Output()
		return dpkgVersions(string(out))
	}
	out, _ := exec.Command("rpm", append([]string{"-q", "--qf", "%{NAME}\t%{VERSION}-%{RELEASE}\n"}, s.Packages(names...)...)...).Output()
	return s.rpmVersions(string(out), names)
}

func dpkgVersions(out string) map[string]string {
	found := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if f := strings.Split(line, "\t"); len(f) == 3 && f[1] == "install ok installed" {
			found[f[0]] = strings.TrimSpace(f[2])
		}
	}
	return found
}

func (s System) rpmVersions(out string, names []string) map[string]string {
	have := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if name, version, ok := strings.Cut(line, "\t"); ok {
			have[name] = strings.TrimSpace(version)
		}
	}
	found := map[string]string{}
	for _, name := range names {
		if here := s.Packages(name); len(here) == 1 && have[here[0]] != "" {
			found[name] = have[here[0]]
		}
	}
	return found
}
