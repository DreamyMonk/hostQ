package panel

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// Rocky Linux has one large settings file for Apache, and no folders with switched-on
// websites. hostQ replaces that file, so that Apache works there as on Debian: the same
// folders, the same modules, and the user of Nginx, who may open the sockets of PHP.

// rockyApacheConf does not read conf.d. The PHP packages put files there that would run
// PHP of every website as one user, and others open a port of their own.
const rockyApacheConf = `# hostQ managed. The first version is in httpd.conf.hostq-orig.
# Apache reads conf-enabled/ here, and NOT conf.d/: PHP packages put files there that
# would mix up the websites.
ServerRoot "/etc/httpd"
Include ports.conf
Define APACHE_LOG_DIR /var/log/httpd

LoadModule mpm_event_module modules/mod_mpm_event.so
LoadModule unixd_module modules/mod_unixd.so
LoadModule systemd_module modules/mod_systemd.so
LoadModule log_config_module modules/mod_log_config.so
LoadModule logio_module modules/mod_logio.so
LoadModule version_module modules/mod_version.so
LoadModule access_compat_module modules/mod_access_compat.so
LoadModule alias_module modules/mod_alias.so
LoadModule auth_basic_module modules/mod_auth_basic.so
LoadModule authn_core_module modules/mod_authn_core.so
LoadModule authn_file_module modules/mod_authn_file.so
LoadModule authz_core_module modules/mod_authz_core.so
LoadModule authz_host_module modules/mod_authz_host.so
LoadModule authz_user_module modules/mod_authz_user.so
LoadModule autoindex_module modules/mod_autoindex.so
LoadModule deflate_module modules/mod_deflate.so
LoadModule dir_module modules/mod_dir.so
LoadModule env_module modules/mod_env.so
LoadModule expires_module modules/mod_expires.so
LoadModule filter_module modules/mod_filter.so
LoadModule headers_module modules/mod_headers.so
LoadModule mime_module modules/mod_mime.so
LoadModule negotiation_module modules/mod_negotiation.so
LoadModule proxy_module modules/mod_proxy.so
LoadModule proxy_fcgi_module modules/mod_proxy_fcgi.so
LoadModule remoteip_module modules/mod_remoteip.so
LoadModule reqtimeout_module modules/mod_reqtimeout.so
LoadModule rewrite_module modules/mod_rewrite.so
LoadModule setenvif_module modules/mod_setenvif.so

User nginx
Group nginx
ServerName localhost
ServerTokens Prod
TraceEnable Off

<Directory />
    Options FollowSymLinks
    AllowOverride None
    Require all denied
</Directory>
<Directory /var/www/>
    AllowOverride None
    Require all granted
</Directory>
AccessFileName .htaccess
<FilesMatch "^\.ht">
    Require all denied
</FilesMatch>

TypesConfig /etc/mime.types
LogFormat "%a %l %u %t \"%r\" %>s %O \"%{Referer}i\" \"%{User-Agent}i\"" combined
ErrorLog ${APACHE_LOG_DIR}/error.log
LogLevel warn

IncludeOptional conf-enabled/*.conf
IncludeOptional sites-enabled/*.conf
`

// prepareRockyApache writes that file, and keeps the one of the package once.
func prepareRockyApache(dir string) error {
	for _, d := range []string{"conf-enabled", "sites-available", "sites-enabled"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0755); err != nil {
			return err
		}
	}
	conf := filepath.Join(dir, "conf", "httpd.conf")
	if old, err := os.ReadFile(conf); err == nil && !strings.Contains(string(old), "hostQ managed") {
		if err := system.WriteFileAtomic(conf+".hostq-orig", old, 0644); err != nil {
			return err
		}
	}
	return system.WriteFileAtomic(conf, []byte(rockyApacheConf), 0644)
}

// linkApacheSite does what a2ensite and a2dissite do on Debian.
func linkApacheSite(dir, file string, on bool) error {
	link := filepath.Join(dir, "sites-enabled", file)
	if err := os.Remove(link); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if !on {
		return nil
	}
	return os.Symlink(filepath.Join("..", "sites-available", file), link)
}

// apachePortsFile is the file that says where Apache listens.
func apachePortsFile() string {
	if main := filepath.Join(distro.Here.ApacheDir, "conf", "httpd.conf"); distro.Here.UsesDNF() {
		if data, err := os.ReadFile(main); err == nil && !strings.Contains(string(data), "hostQ managed") {
			return main
		}
	}
	return apachePortsPath
}
