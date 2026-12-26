package panel

import (
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// Nginx compresses a style sheet or script again for every visitor. Here it does
// that once: it asks itself for the file, over a second name that only this
// server can open, and keeps the compressed answer.
//
// The copy belongs to the whole address with its version, so a new version of a
// theme or plugin never gets an old copy. A file that changes under the same
// address is noticed within three seconds; asking whether it did costs next to
// nothing.

var (
	staticZipPath  = "/etc/nginx/conf.d/hostq-static-cache.conf"
	staticCacheDir = "/var/cache/nginx/hostq-static"
)

const staticZipConf = `# hostQ managed. Compressed copies of the style sheets and scripts of all websites.
proxy_cache_path /var/cache/nginx/hostq-static levels=1:2 keys_zone=HOSTQ_STATIC:2m inactive=7d max_size=128m use_temp_path=off;
# A page that differs by more than compression or cookies is not stored: visitors
# with cookies of their own never get stored pages anyway.
map $upstream_http_vary $hostq_varies { default 1; "" ""; "~*^(?:(?:accept-encoding|cookie)[, ]*)+$" ""; }
# Whether PHP compresses a page itself, see zipRules in sites.go.
# Without a first value, Nginx would not start on a server that has no website yet.
map "" $hostq_zip { default Off; }
map $fastcgi_script_name:$hostq_zip $hostq_zipped { default Off; "/index.php:On" On; }
` + advertMaps

// ensureStaticZip declares the store. Websites use it from the next time that
// their settings are written.
func ensureStaticZip() {
	old, err := os.ReadFile(staticZipPath)
	if err == nil && string(old) == staticZipConf || !system.FileExists("/etc/nginx/conf.d") {
		return
	}
	had := err == nil
	err = os.MkdirAll("/var/cache/nginx", 0755)
	if err == nil {
		err = system.WriteFileAtomic(staticZipPath, []byte(staticZipConf), 0644)
	}
	if err == nil {
		if err = testAndReloadNginx(); err != nil {
			if had {
				_ = system.WriteFileAtomic(staticZipPath, old, 0644)
			} else {
				_ = os.Remove(staticZipPath)
			}
		}
	}
	if err != nil {
		log.Printf("compressed copies of style sheets and scripts: %v", err)
	}
}

const staticZipLocation = `    location ~* \.(?:css|js|mjs)$ { expires $hostq_age; try_files $uri /index.php?$query_string; }
`

// staticZipName is the name under which Nginx asks itself for the files.
func staticZipName(domain string) string { return domain + ".hostq-files" }

// staticZipRules is what a website has instead of staticZipLocation. It only asks
// whether the file is there. staticZipServer reads it and checks the links.
func staticZipRules(domain string) string {
	return fmt.Sprintf(`    set $hostq_gz "";
    if ($http_accept_encoding ~* "\bgzip\b(?!\s*;\s*q=0)") { set $hostq_gz gzip; }
    location ~* \.(?:css|js|mjs)$ {
        expires $hostq_age;
        disable_symlinks off;
        try_files $uri /index.php?$query_string;
        proxy_pass http://127.0.0.1:80;
        proxy_pass_request_headers off;
        proxy_set_header Host %s;
        proxy_set_header Accept-Encoding $hostq_gz;
        proxy_cache HOSTQ_STATIC;
        proxy_cache_key "$scheme$request_method$host$uri$is_args$args$hostq_gz";
        proxy_cache_valid 200 2s;
        proxy_cache_revalidate on;
        proxy_cache_lock on;
        proxy_ignore_headers Vary;
        open_file_cache off;
    }
`, staticZipName(domain))
}

// staticZipServer hands out the files, to this server only. guard are the rules
// that keep links inside the website's folder.
func staticZipServer(domain, root, guard string) string {
	return fmt.Sprintf(`server {
    listen 80;
    server_name %s;
    allow 127.0.0.1;
    deny all;
    access_log off;
    root %s;
%s    open_file_cache off;
    gzip on;
    gzip_vary on;
    gzip_proxied any;
    gzip_http_version 1.0;
    gzip_comp_level 6;
    gzip_min_length 1024;
    gzip_types text/css text/javascript application/javascript application/x-javascript;
    location / { return 404; }
    location ~* \.(?:css|js|mjs)$ { }
    location ~ /\.(?!well-known(?:/|$)) { deny all; }
}
`, staticZipName(domain), root, guard)
}

// withStaticZip replaces the plain rule in the rules of a website.
func withStaticZip(rules, domain string) (string, bool) {
	if !system.FileExists(staticZipPath) || !strings.Contains(rules, staticZipLocation) {
		return rules, false
	}
	return strings.Replace(rules, staticZipLocation, staticZipRules(domain), 1), true
}
