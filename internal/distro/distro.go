// Package distro knows what differs between Linux systems: the names of services,
// users and folders. The rest of hostQ asks here and does not write them down.
package distro

import (
	"os"
	"os/exec"
	"strings"
)

// System has the names of one family of Linux systems. In them, {v} stands for a PHP
// version such as 8.4, and {n} for the same without the dot.
type System struct {
	Family  string
	WebUser string // Nginx, and every website without a user of its own

	phpUnit, phpDaemon, phpCommand       string
	phpPools, phpSettings, phpMainConfig string

	PMAProgram, PMAConfig, PMAData string // the folders of phpMyAdmin
	DBSettings                     string // the folder with the small files for MariaDB

	ApacheDir, ApacheLogs, ApacheProgram, ApacheModules string
}

// Debian is Debian and Ubuntu.
var Debian = System{
	Family:        "debian",
	WebUser:       "www-data",
	phpUnit:       "php{v}-fpm",
	phpDaemon:     "php-fpm{v}",
	phpCommand:    "php{v}",
	phpPools:      "/etc/php/{v}/fpm/pool.d",
	phpSettings:   "/etc/php/{v}/fpm/conf.d",
	phpMainConfig: "/etc/php/{v}/fpm/php.ini",
	PMAProgram:    "/usr/share/phpmyadmin",
	PMAConfig:     "/etc/phpmyadmin",
	PMAData:       "/var/lib/phpmyadmin",
	DBSettings:    "/etc/mysql/mariadb.conf.d",
	ApacheDir:     "/etc/apache2",
	ApacheLogs:    "/var/log/apache2",
	ApacheProgram: "/usr/sbin/apache2",
	ApacheModules: "/usr/lib/apache2/modules",
}

// RHEL is Rocky Linux and AlmaLinux 10, with the PHP packages of Remi.
var RHEL = System{
	Family:        "rhel",
	WebUser:       "nginx",
	phpUnit:       "php{n}-php-fpm",
	phpDaemon:     "/opt/remi/php{n}/root/usr/sbin/php-fpm",
	phpCommand:    "php{n}",
	phpPools:      "/etc/opt/remi/php{n}/php-fpm.d",
	phpSettings:   "/etc/opt/remi/php{n}/php.d",
	phpMainConfig: "/etc/opt/remi/php{n}/php.ini",
	PMAProgram:    "/usr/share/phpMyAdmin",
	PMAConfig:     "/etc/phpMyAdmin",
	PMAData:       "/var/lib/phpMyAdmin",
	DBSettings:    "/etc/my.cnf.d",
	ApacheDir:     "/etc/httpd",
	ApacheLogs:    "/var/log/httpd",
	ApacheProgram: "/usr/sbin/httpd",
	ApacheModules: "/etc/httpd/modules",
}

// Here is the system that hostQ runs on.
var Here = detect()

func detect() System {
	text, _ := os.ReadFile("/etc/os-release")
	return fromRelease(string(text))
}

// fromRelease reads /etc/os-release. Whatever is unknown counts as Debian, as it did
// before there was a choice.
func fromRelease(text string) System {
	names := " "
	for _, line := range strings.Split(text, "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		if key == "ID" || key == "ID_LIKE" {
			names += strings.Trim(value, `"'`) + " "
		}
	}
	if strings.Contains(names, " rhel ") && !strings.Contains(names, " debian ") {
		return RHEL
	}
	return Debian
}

// hasSudo is false on a small Debian, where people sign in as root.
var hasSudo = func() bool { _, err := exec.LookPath("sudo"); return err == nil }

// AsRoot is the command the way somebody has to type it on this server.
func AsRoot(command string) string {
	if hasSudo() {
		return "sudo " + command
	}
	return command
}

func fill(name, version string) string {
	return strings.NewReplacer("{v}", version, "{n}", strings.ReplaceAll(version, ".", "")).Replace(name)
}

// DBFiles are all files that MariaDB reads its settings from.
func (s System) DBFiles() []string {
	if s.Family == RHEL.Family {
		return []string{"/etc/my.cnf", s.DBSettings + "/*.cnf"}
	}
	return []string{"/etc/mysql/my.cnf", "/etc/mysql/mariadb.cnf", "/etc/mysql/conf.d/*.cnf", s.DBSettings + "/*.cnf"}
}

// ApacheTest is the command that checks the settings of Apache.
func (s System) ApacheTest() []string {
	if s.Family == RHEL.Family {
		return []string{s.ApacheProgram, "-t"}
	}
	return []string{"apache2ctl", "configtest"}
}

// PHPUnit is the service of a PHP version.
func (s System) PHPUnit(version string) string { return fill(s.phpUnit, version) }

// PHPDaemon starts PHP for websites: a name, or a full path where it is not in the
// usual folders.
func (s System) PHPDaemon(version string) string { return fill(s.phpDaemon, version) }

// PHPCommand is PHP for scripts and scheduled tasks.
func (s System) PHPCommand(version string) string { return fill(s.phpCommand, version) }

// PHPPools is the folder with one file for each group of PHP processes.
func (s System) PHPPools(version string) string { return fill(s.phpPools, version) }

// PHPSettings is the folder with the small .ini files.
func (s System) PHPSettings(version string) string { return fill(s.phpSettings, version) }

// PHPMainConfig is php.ini itself.
func (s System) PHPMainConfig(version string) string { return fill(s.phpMainConfig, version) }
