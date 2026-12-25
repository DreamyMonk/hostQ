package main

import (
	"fmt"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// phpMyAdmin configuration storage / control user self-heal.
//
// Symptom this fixes:
//   "The phpMyAdmin configuration storage is not completely configured …"
//   mysqli::real_connect(): (HY000/1045): Access denied for user
//   'phpmyadmin'@'localhost' … Connection for controluser … failed.
//
// Why it happens: install.sh provisions phpMyAdmin through Debian's
// dbconfig-common, seeding the MySQL admin as root+password. On MariaDB the
// root account authenticates via the unix_socket plugin and has no password,
// so dbconfig's root-with-password connection can fail — it still writes
// /etc/phpmyadmin/config-db.php (with a controlpass) but never creates or
// grants the `phpmyadmin`@`localhost` user in MariaDB. phpMyAdmin then loads
// fine for normal logins, but the control-user connection is denied and the
// pma__* configuration-storage tables are missing.
//
// hostQ already talks to MariaDB as root over the local socket, so it can just
// reconcile the two: make the MySQL control user match phpMyAdmin's configured
// password (or generate one and persist it), then ensure the pmadb + tables +
// grants exist.
// ---------------------------------------------------------------------------

const (
	pmaConfigDBPath = "/etc/phpmyadmin/config-db.php"
	pmaConfDDir     = "/etc/phpmyadmin/conf.d"
	pmaConfDPath    = "/etc/phpmyadmin/conf.d/01-hostq-pmadb.php"
	pmaIndexPath    = "/usr/share/phpmyadmin/index.php"
	pmaDefaultLink  = "/etc/nginx/sites-enabled/00-hostq-default"
)

// pmaTables maps each phpMyAdmin configuration-storage config key to its table.
var pmaTables = []struct{ Key, Table string }{
	{"bookmarktable", "pma__bookmark"},
	{"relation", "pma__relation"},
	{"table_info", "pma__table_info"},
	{"table_coords", "pma__table_coords"},
	{"pdf_pages", "pma__pdf_pages"},
	{"column_info", "pma__column_info"},
	{"history", "pma__history"},
	{"table_uiprefs", "pma__table_uiprefs"},
	{"tracking", "pma__tracking"},
	{"userconfig", "pma__userconfig"},
	{"recent", "pma__recent"},
	{"favorite", "pma__favorite"},
	{"users", "pma__users"},
	{"usergroups", "pma__usergroups"},
	{"navigationhiding", "pma__navigationhiding"},
	{"savedsearches", "pma__savedsearches"},
	{"central_columns", "pma__central_columns"},
	{"designer_settings", "pma__designer_settings"},
	{"export_templates", "pma__export_templates"},
}

var pmaIdentRe = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

func safeIdent(s string) bool { return pmaIdentRe.MatchString(s) }

func pmaInstalled() bool {
	_, err := os.Stat(pmaIndexPath)
	return err == nil
}

// phpStringVar extracts a top-level `$name = 'value';` PHP string assignment.
// Go's RE2 has no backreferences, so single- and double-quoted forms are tried
// separately.
func phpStringVar(content, name string) string {
	for _, q := range []string{`'`, `"`} {
		re := regexp.MustCompile(`\$` + regexp.QuoteMeta(name) + `\s*=\s*` + q + `([^` + q + `]*)` + q)
		if m := re.FindStringSubmatch(content); m != nil {
			return m[1]
		}
	}
	return ""
}

// phpArrayVar extracts a `$cfg['Servers'][$i]['key'] = 'value';` assignment.
func phpArrayVar(content, key string) string {
	for _, q := range []string{`'`, `"`} {
		re := regexp.MustCompile(`\['` + regexp.QuoteMeta(key) + `'\]\s*=\s*` + q + `([^` + q + `]*)` + q)
		if m := re.FindStringSubmatch(content); m != nil {
			return m[1]
		}
	}
	return ""
}

// phpQuote escapes a value for a PHP single-quoted string literal.
func phpQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `'`, `\'`)
}

// choosePMAControl decides the control user/db/password to converge on, given
// the current contents of config-db.php and hostQ's own conf.d file (either may
// be empty when absent). Precedence:
//  1. phpMyAdmin's dbconfig-common config-db.php is authoritative if it carries
//     a password — we reconcile MariaDB to it and don't write our own config.
//  2. Otherwise reuse the password hostQ persisted in conf.d (so reboots are
//     idempotent and don't churn the password).
//  3. Otherwise generate a fresh password and signal it must be persisted.
func choosePMAControl(configDB, confD string) (user, db, pass string, writeConfD bool) {
	user, db = "phpmyadmin", "phpmyadmin"
	if configDB != "" {
		if u := phpStringVar(configDB, "dbuser"); safeIdent(u) {
			user = u
		}
		if b := phpStringVar(configDB, "basedb"); safeIdent(b) {
			db = b
		}
		if p := phpStringVar(configDB, "dbpass"); p != "" {
			return user, db, p, false
		}
	}
	if confD != "" {
		if p := phpArrayVar(confD, "controlpass"); p != "" {
			if u := phpArrayVar(confD, "controluser"); safeIdent(u) {
				user = u
			}
			if d := phpArrayVar(confD, "pmadb"); safeIdent(d) {
				db = d
			}
			return user, db, p, true
		}
	}
	return user, db, randomToken()[:24], true
}

// pmaControlConfD renders the hostQ-managed conf.d include that binds the
// control user, its password, and the pma__* table names for server 1.
func pmaControlConfD(user, db, pass string) string {
	var b strings.Builder
	b.WriteString("<?php\n")
	b.WriteString("// hostQ-managed phpMyAdmin configuration storage settings.\n")
	b.WriteString("// Keeps the control user + pmadb table mappings in sync with what\n")
	b.WriteString("// hostQ provisioned in MariaDB. Regenerate with: sudo hostq pma-repair\n")
	b.WriteString("$i = 1;\n")
	fmt.Fprintf(&b, "$cfg['Servers'][$i]['controluser'] = '%s';\n", phpQuote(user))
	fmt.Fprintf(&b, "$cfg['Servers'][$i]['controlpass'] = '%s';\n", phpQuote(pass))
	fmt.Fprintf(&b, "$cfg['Servers'][$i]['pmadb'] = '%s';\n", phpQuote(db))
	for _, t := range pmaTables {
		fmt.Fprintf(&b, "$cfg['Servers'][$i]['%s'] = '%s';\n", t.Key, t.Table)
	}
	return b.String()
}

// resolvePMAControl reads the on-disk phpMyAdmin config and picks the control
// credentials to converge on.
func (a *App) resolvePMAControl() (user, db, pass string, writeConfD bool) {
	configDB, _ := os.ReadFile(pmaConfigDBPath)
	confD, _ := os.ReadFile(pmaConfDPath)
	return choosePMAControl(string(configDB), string(confD))
}

// pmaTablesPresent reports whether the pma__bookmark table already exists in
// the configuration-storage database (a proxy for "tables imported").
func pmaTablesPresent(db string) bool {
	out, err := exec.Command(mysqlBin(), "-N", "-B", "-e",
		fmt.Sprintf("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=%s AND table_name='pma__bookmark'", sqlString(db))).Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == "1"
}

// importPMATables loads phpMyAdmin's own create_tables.sql (matching the
// installed version) into MariaDB. It prefers the plaintext schema, then the
// gzipped example shipped in the docs.
func importPMATables(db string) error {
	if f := "/usr/share/phpmyadmin/sql/create_tables.sql"; fileExists(f) {
		fh, err := os.Open(f)
		if err != nil {
			return err
		}
		defer fh.Close()
		cmd := exec.Command(mysqlBin(), db)
		cmd.Stdin = fh
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("create_tables.sql: %s", strings.TrimSpace(string(out)))
		}
		return nil
	}
	if f := "/usr/share/doc/phpmyadmin/examples/create_tables.sql.gz"; fileExists(f) {
		cmd := exec.Command("bash", "-c", "zcat "+f+" | "+mysqlBin()+" "+db)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("create_tables.sql.gz: %s", strings.TrimSpace(string(out)))
		}
		return nil
	}
	return fmt.Errorf("no create_tables.sql found under /usr/share/phpmyadmin")
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// ensurePMAControlStorage reconciles the phpMyAdmin control user + config
// storage so the pma__* extended features work. Safe to run repeatedly.
func (a *App) ensurePMAControlStorage() error {
	if !pmaInstalled() {
		return fmt.Errorf("phpmyadmin not installed")
	}
	if _, err := exec.LookPath(mysqlBin()); err != nil {
		return fmt.Errorf("mysql client not found")
	}

	// By itself phpMyAdmin asks its makers for new versions and offers to send
	// them error reports.
	if err := os.MkdirAll(pmaConfDDir, 0755); err == nil {
		_ = os.WriteFile(filepath.Join(pmaConfDDir, "hostq-privacy.php"), []byte("<?php\n$cfg['VersionCheck'] = false;\n$cfg['SendErrorReports'] = 'never';\n"), 0644)
	}

	user, db, pass, writeConfD := a.resolvePMAControl()
	if !safeIdent(user) {
		user = "phpmyadmin"
	}
	if !safeIdent(db) {
		db = "phpmyadmin"
	}

	// 1. Reconcile the control user + config-storage database in MariaDB. Both
	//    CREATE USER IF NOT EXISTS and ALTER USER are issued so the password
	//    matches whether or not the user already existed.
	setup := fmt.Sprintf(
		"CREATE DATABASE IF NOT EXISTS %s; "+
			"CREATE USER IF NOT EXISTS '%s'@'localhost' IDENTIFIED BY %s; "+
			"ALTER USER '%s'@'localhost' IDENTIFIED BY %s; "+
			"GRANT SELECT, INSERT, UPDATE, DELETE ON %s.* TO '%s'@'localhost'; "+
			"FLUSH PRIVILEGES;",
		sqlIdent(db), user, sqlString(pass), user, sqlString(pass), sqlIdent(db), user)
	if _, err := runSQL(setup); err != nil {
		a.audit("pma.storage", "failure", err.Error())
		return fmt.Errorf("control-user setup failed: %s", tail(err.Error(), 240))
	}

	// 2. Import the pma__* tables if they aren't there yet. Non-fatal — the
	//    control user already works; the operator can finish from Operations.
	if !pmaTablesPresent(db) {
		if err := importPMATables(db); err != nil {
			a.audit("pma.storage", "partial", "control user set; table import failed: "+err.Error())
		}
	}

	// 3. Persist a matching config include unless phpMyAdmin's own config-db.php
	//    is already the source of truth we reconciled to.
	if writeConfD {
		if err := os.MkdirAll(pmaConfDDir, 0755); err != nil {
			return err
		}
		if err := os.WriteFile(pmaConfDPath, []byte(pmaControlConfD(user, db, pass)), 0640); err != nil {
			return err
		}
		if run, ok := lookupRunner("www-data"); ok { // phpMyAdmin has to read it
			_ = os.Chown(pmaConfDPath, 0, run.GID)
		}
	}
	a.audit("pma.storage", "success", "control user '"+user+"' + pmadb '"+db+"' verified")
	return nil
}

// pmaVersions lists the PHP versions for phpMyAdmin, the best one first: the one
// that most websites use. It runs anyway, and each further version takes about
// 20 MB of memory.
func (a *App) pmaVersions() []string {
	uses := map[string]int{a.newSitePHP(): 1}
	for _, s := range a.listSites() {
		uses[s.PHPVersion] += 2
	}
	out := []string{"8.3", "8.2", "8.4", "8.5"}
	sort.SliceStable(out, func(i, j int) bool { return uses[out[i]] > uses[out[j]] })
	return out
}

// ensurePMASnippet writes /etc/nginx/snippets/hostq-pma.conf when missing.
// install.sh wrote this on first boot, but operators who install phpMyAdmin
// later (via the Services page or apt directly) won't get the
// snippet automatically — and without the snippet every /phpmyadmin/ request
// 404s.
//
// We pick the first available PHP-FPM socket (prefer 8.3 — phpMyAdmin's
// upstream test target), falling back through 8.2/8.4/8.5. If no FPM is
// installed yet, return an error so the caller can skip the rest of the
// setup.
func (a *App) ensurePMASnippet() error {
	if _, err := os.Stat("/usr/share/phpmyadmin/index.php"); err != nil {
		return fmt.Errorf("phpmyadmin package not installed")
	}
	const path = "/etc/nginx/snippets/hostq-pma.conf"
	sock := ""
	for _, v := range a.pmaVersions() {
		s := "/run/php/php" + v + "-fpm.sock"
		if _, err := os.Stat(s); err == nil {
			sock = s
			break
		}
	}
	if sock == "" {
		return fmt.Errorf("no PHP-FPM socket under /run/php — install PHP first")
	}
	// If the file is already correct (points at the socket we'd pick AND
	// uses the root-based form), skip. Otherwise rewrite. The root marker
	// matters because earlier installs wrote an alias+try_files snippet
	// that 404s on /phpmyadmin/ (well-known nginx gotcha) — we need to
	// upgrade those automatically.
	if data, err := os.ReadFile(path); err == nil &&
		strings.Contains(string(data), "fastcgi_pass unix:"+sock+";") &&
		strings.Contains(string(data), "root /usr/share/;") {
		return nil
	}
	// Uses root + try_files instead of alias + try_files because the latter
	// is a well-known nginx issue (try_files doesn't follow alias mapping
	// so the index.php lookup always misses and the location 404s). With
	// root, nginx concatenates "/usr/share/" + "/phpmyadmin/..." cleanly.
	content := `# hostQ phpMyAdmin snippet. Sites include this from their server block
# so https://<domain>/phpmyadmin works without a separate vhost.
location ^~ /phpmyadmin {
    root /usr/share/;
    index index.php index.html;
    try_files $uri $uri/ =404;

    location ~ ^/phpmyadmin/(.+\.php)$ {
        include snippets/fastcgi-php.conf;
        fastcgi_pass unix:` + sock + `;
        fastcgi_param SCRIPT_FILENAME $document_root$fastcgi_script_name;
        include fastcgi_params;
    }
    location ~* ^/phpmyadmin/.+\.(jpg|jpeg|gif|css|png|js|ico|html|xml|txt|woff|woff2|svg|map)$ {
        root /usr/share/;
        access_log off;
        expires 1d;
    }
}
location = /phpmyadmin { return 301 /phpmyadmin/; }
`
	_ = os.MkdirAll("/etc/nginx/snippets", 0755)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return err
	}
	a.audit("pma.snippet", "success", "auto-created using "+sock)
	return nil
}

// defaultAnswerRe finds the line that answers visitors who use no website's name.
var defaultAnswerRe = regexp.MustCompile(`(?m)^[ \t]*(?:if \(\$host ~ "[^"\n]*"\) \{ return 302 https://\$host:\d+\$request_uri; \}\n[ \t]*)?return 404 "hostQ default vhost\.[^"\n]*";`)

// defaultAnswer sends whoever types only the server's IP address to the panel, as
// long as the panel is open to the outside.
func defaultAnswer(addr string) string {
	answer := `        return 404 "hostQ default vhost. Add a site or use a real domain.\n";`
	host, port, err := net.SplitHostPort(addr)
	if ip := net.ParseIP(host); err != nil || host == "localhost" || ip != nil && ip.IsLoopback() {
		return answer
	}
	return `        if ($host ~ "^([0-9.]+|\[.*\])$") { return 302 https://$host:` + port + `$request_uri; }` + "\n" + answer
}

// refreshDefaultAnswer follows a change of the panel's address.
func (a *App) refreshDefaultAnswer() {
	const path = "/etc/nginx/sites-available/hostq-default"
	old, err := os.ReadFile(path)
	if err != nil {
		return
	}
	conf := defaultAnswerRe.ReplaceAllLiteralString(string(old), defaultAnswer(a.cfg.Addr))
	if conf == string(old) {
		return
	}
	if err = writeFileAtomic(path, []byte(conf), 0644); err == nil {
		if err = testAndReloadNginx(); err != nil {
			_ = writeFileAtomic(path, old, 0644)
		}
	}
	if err != nil {
		log.Printf("the answer to the bare IP address was not changed: %v", err)
	}
}

// ensurePMADefaultVhost writes /etc/nginx/sites-available/hostq-default the
// first time it's needed. Without an explicit default_server on :80, nginx
// picks an arbitrary hostQ-managed vhost — one that very likely has SSL and
// returns 301 to https — for any unmatched Host header (e.g. requests to the
// bare IP). That ricochets into a too-many-redirects loop the first time the
// user opens /phpmyadmin/ on the IP.
//
// The default vhost only exposes /phpmyadmin/ (via the panel-managed snippet),
// and only to this server: pmaProxy passes it on, encrypted and to signed-in
// administrators. Everything else gets 404, so it can't accidentally serve a
// real site. Idempotent.
func (a *App) ensurePMADefaultVhost() error {
	if err := a.ensurePMASnippet(); err != nil {
		return err
	}
	// Debian/Ubuntu's nginx ships an /etc/nginx/sites-enabled/default vhost
	// that also claims `listen 80 default_server` + `server_name _;`. When
	// both exist, nginx warns "conflicting server name '_'" and ignores
	// whichever loaded second. sites-enabled is read alphabetically, so the
	// stock "default" wins over "hostq-default" — and our snippet never gets
	// reached. Two-pronged fix below: disable the stock default if it's
	// still enabled, and symlink ours under a "00-" prefix so future
	// re-enables of the stock one still lose.
	if _, err := os.Lstat("/etc/nginx/sites-enabled/default"); err == nil {
		_ = os.Remove("/etc/nginx/sites-enabled/default")
		a.audit("pma.default-vhost", "success", "disabled stock /etc/nginx/sites-enabled/default")
	}
	const path = "/etc/nginx/sites-available/hostq-default"
	// "00-" prefix so sites-enabled loads us before any other vhost — that
	// guarantees we own the default_server flag on :80 even if a future
	// package install re-creates Debian's default link.
	const oldLink = "/etc/nginx/sites-enabled/hostq-default"
	const content = `# hostQ default vhost — auto-created by the panel.
# Catches requests where the Host header doesn't match any per-site
# server_name (typically: bare IP access). phpMyAdmin answers only to the
# panel itself, which passes it on over HTTPS after sign-in.
server {
    listen 80 default_server;
    listen [::]:80 default_server;
    server_name _;
    access_log /var/log/nginx/hostq-default.access.log combined;

    allow 127.0.0.1;
    allow ::1;
    deny all;
    include snippets/hostq-pma.conf;

    location / {
        return 404 "hostQ default vhost. Add a site or use a real domain.\n";
    }
}
`
	// Releases before v0.17.0 left it open to everybody over plain HTTP.
	if old, err := os.ReadFile(path); err != nil || strings.Contains(string(old), "hostQ default vhost") && !strings.Contains(string(old), "deny all;") {
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			return err
		}
		a.audit("pma.default-vhost", "success", "auto-created")
	}
	// Migrate from the old un-prefixed symlink to the new "00-" prefix.
	if _, err := os.Lstat(oldLink); err == nil {
		_ = os.Remove(oldLink)
	}
	if _, err := os.Lstat(pmaDefaultLink); err != nil {
		if err := os.Symlink(path, pmaDefaultLink); err != nil {
			return err
		}
	}
	if out, err := exec.Command("nginx", "-t").CombinedOutput(); err != nil {
		return fmt.Errorf("nginx -t failed: %s", strings.TrimSpace(string(out)))
	}
	_ = exec.Command("systemctl", "reload", "nginx").Run()
	return nil
}

// pmaLogin signs the panel user into phpMyAdmin without an interactive login.
//
// Strategy:
//  1. Fetch /phpmyadmin/index.php server-side via local nginx, whose default
//     site serves it.
//  2. Extract the CSRF token field and the session cookie pma sets in its
//     login response.
//  3. Forward that session cookie to the user's browser via Set-Cookie on the
//     same host the panel is being accessed on — so the upcoming POST from
//     the browser to phpMyAdmin carries it (same-origin) and the token
//     matches the session it was issued for.
//  4. Render an auto-submitting form POSTing username + password + token to
//     /phpmyadmin/ on the address the panel is open at. pmaProxy answers
//     there, so the two always share an origin and the password never leaves
//     the connection.
func (a *App) pmaLogin(w http.ResponseWriter, r *http.Request) {
	user := safeDBUser(r.URL.Query().Get("user"))
	db, _ := existingDB(r.URL.Query().Get("db"))
	domain := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("domain")))
	if user == "" {
		http.Error(w, "missing user", http.StatusBadRequest)
		return
	}
	cred, err := a.lookupCred(user)
	if err != nil && db != "" {
		// The link names the database; its user may have another name.
		for _, u := range a.listDBUsers(db) {
			if c, e := a.lookupCred(u.Login); e == nil {
				cred, err, user = c, nil, u.Login
				break
			}
		}
	}
	if err != nil {
		renderPMAFallback(w, user, db, domain)
		a.audit("pma.signon", "failure", user)
		return
	}

	// Server-side fetch of the pma login page through local nginx to grab the
	// CSRF token + session cookie.
	token, cookies := fetchPMASession(isHTTPS(r))
	for _, c := range cookies {
		c.Path = "/phpmyadmin/" // as phpMyAdmin does, or its older cookie would win
		http.SetCookie(w, c)
	}

	a.audit("pma.signon", "success", user)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "same-origin")

	nonce := randomToken()
	setScriptRule(w, "'nonce-"+nonce+"'")
	tokenInput := ""
	if token != "" {
		tokenInput = `<input type="hidden" name="token" value="` + html.EscapeString(token) + `">`
	}
	dbInput := ""
	if db != "" {
		dbInput = `<input type="hidden" name="db" value="` + html.EscapeString(db) + `">`
	}
	fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><title>Signing in to phpMyAdmin…</title>
<style>body{margin:0;display:grid;place-items:center;height:100vh;font-family:Inter,system-ui,sans-serif;background:#0b1220;color:#e2e8f0;padding:24px;text-align:center}
.box{max-width:520px}.spinner{width:32px;height:32px;border:3px solid #1e293b;border-top-color:#3b82f6;border-radius:50%%;margin:0 auto 14px;animation:s 1s linear infinite}
@keyframes s{to{transform:rotate(360deg)}}
.muted{color:#94a3b8;font-size:13px;margin-top:6px}
button.link{background:none;border:none;color:#60a5fa;text-decoration:underline;cursor:pointer;font:inherit}</style></head>
<body><div class="box"><div class="spinner"></div><div>Signing you in to phpMyAdmin…</div><div class="muted">If nothing happens, <button class="link" form="f">click here</button>.</div>
<form id="f" name="f" method="post" action="/phpmyadmin/index.php" autocomplete="off">
  <input type="hidden" name="pma_username" value="%s">
  <input type="hidden" name="pma_password" value="%s">
  <input type="hidden" name="server" value="1">
  %s
  %s
</form>
</div>
<script nonce="%s">setTimeout(function(){document.forms.f.submit();}, 80);</script>
</body></html>`,
		html.EscapeString(cred.User),
		html.EscapeString(cred.Password),
		tokenInput,
		dbInput,
		nonce,
	)
}

func renderPMAFallback(w http.ResponseWriter, user, db, domain string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	backLabel := "Back to site"
	backHref := "/site?domain=" + html.EscapeString(domain) + "&tab=database"
	if strings.TrimSpace(domain) == "" {
		backLabel = "Back to databases"
		backHref = "/databases"
	}
	fmt.Fprintf(w, `<!doctype html><html><body style="font-family:sans-serif;padding:40px;max-width:520px;margin:auto;line-height:1.55">
<h2>No saved password for <code>%s</code></h2>
<p>This database user wasn't created or reset through hostQ, so no password is remembered for auto-login.</p>
<p>Reset the user's password from the Databases page and then click phpMyAdmin again, or open phpMyAdmin manually below.</p>
<p><a href="/phpmyadmin/?db=%s" style="display:inline-block;background:#2563eb;color:#fff;padding:10px 18px;border-radius:8px;text-decoration:none">Open phpMyAdmin</a> &nbsp; <a href="%s">%s</a></p>
</body></html>`,
		html.EscapeString(user), html.EscapeString(db), backHref, html.EscapeString(backLabel))
}

var pmaTokenRe = regexp.MustCompile(`name=["']token["'][^>]*value=["']([^"']+)["']|value=["']([^"']+)["'][^>]*name=["']token["']`)

func extractPMAToken(body string) string {
	if m := pmaTokenRe.FindStringSubmatch(body); m != nil {
		if m[1] != "" {
			return m[1]
		}
		return m[2]
	}
	return ""
}

// fetchPMASession GETs the phpMyAdmin login page through local nginx, and
// returns the CSRF token + the Set-Cookie values pma issued.
//
// https tells phpMyAdmin that the browser's side is encrypted. It names its
// cookie differently then, so this has to match what pmaProxy sends.
func fetchPMASession(https bool) (string, []*http.Cookie) {
	client := &http.Client{
		Timeout:       8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequest(http.MethodGet, "http://127.0.0.1/phpmyadmin/index.php", nil)
	if err != nil {
		return "", nil
	}
	req.Host = pmaUpstream
	req.Header.Set("User-Agent", "hostQ-pma-signon/1")
	req.Header.Set("Accept", "text/html")
	if https {
		req.Header.Set("X-Forwarded-Proto", "https")
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", nil
	}
	return extractPMAToken(string(body)), resp.Cookies()
}
