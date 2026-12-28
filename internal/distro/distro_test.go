package distro

import "testing"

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
