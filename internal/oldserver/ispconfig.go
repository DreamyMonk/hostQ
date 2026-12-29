package oldserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// ISPConfig keeps its settings in a database of the server. Passwords and keys are not
// asked for. A website in it is a row in web_domain, and so are its other names.
const ispConfigScript = helpers + `ask() { local c; c=$(command -v mariadb || command -v mysql) && "$c" "${login[@]}" --default-character-set=utf8mb4 -N -B -r -D "$db" -e "$1"; }
rows() { local out; out=$(ask "$2") || exit 1; printf 'file\t%s\t%s\n' "$(printf %s "$1" | base64 -w0)" "$(printf %s "$out" | base64 -w0)"; }
read -r db id < <(php -n -r 'error_reporting(0); include "/usr/local/ispconfig/server/lib/config.inc.php"; echo $conf["db_database"], " ", (int) $conf["server_id"], "\n";' 2>/dev/null)
[ "${id:-0}" -gt 0 ] || { echo "The settings of ISPConfig were not found in /usr/local/ispconfig/server/lib" >&2; exit 1; }
rows sites "SELECT JSON_OBJECT('id',d.domain_id,'domain',d.domain,'type',d.type,'parent',d.parent_domain_id,'root',d.document_root,'folder',d.web_folder,
 'php',d.php,'version',CONCAT_WS(' ',p.php_fpm_ini_dir,p.php_fpm_init_script,p.php_fastcgi_ini_dir,p.name),'ini',d.custom_php_ini,'le',d.ssl_letsencrypt,'ssl',d.ssl,'subdomain',d.subdomain,
 'redirect',d.redirect_type,'to',d.redirect_path,'active',d.active,'apache',d.apache_directives,'nginx',d.nginx_directives,'rewrite',d.rewrite_rules,'stats',d.stats_type)
 FROM web_domain d LEFT JOIN server_php p ON p.server_php_id=d.server_php_id AND d.server_php_id>0 WHERE d.server_id=$id"
rows jobs "SELECT JSON_OBJECT('site',parent_domain_id,'type',type,'command',command,'minute',run_min,'hour',run_hour,'day',run_mday,'month',run_month,'weekday',run_wday) FROM cron WHERE active='y' AND server_id=$id ORDER BY id"
rows databases "SELECT JSON_OBJECT('site',parent_domain_id,'name',database_name,'type',type) FROM web_database WHERE server_id=$id ORDER BY database_id"
rows locked "SELECT JSON_OBJECT('site',parent_domain_id,'path',path) FROM web_folder WHERE active='y' AND server_id=$id"
ask "SELECT config FROM server WHERE server_id=$id" | sed -n 's/^php_fpm_ini_path=/php\t/p'
for f in /etc/apache2/sites-available/*.vhost /etc/httpd/conf/sites-available/*.vhost /etc/nginx/sites-available/*.vhost; do
  file "$f"
  c=$(sed -nE 's/^[[:space:]]*(SSLCertificateFile|ssl_certificate)[[:space:]]+([^;[:space:]]+).*/\2/p' "$f" 2>/dev/null | head -n1)
  [ -f "$c" ] && [ "$(openssl x509 -noout -subject_hash -in "$c" 2>/dev/null)" = "$(openssl x509 -noout -issuer_hash -in "$c" 2>/dev/null)" ] && printf 'self\t%s\n' "$c"
done
databases`

type ispSite struct {
	ID, Parent                 int
	Domain, Type, Root, Folder string
	PHP, Version, Ini          string
	SSL, LE, Subdomain         string
	Redirect, To, Active       string
	Apache, Nginx, Rewrite     string
	Stats                      string
}

// ispRows are the answers of the panel's own database, one JSON object after the other.
func ispRows[T any](f facts, name string) (list []T, err error) {
	d := json.NewDecoder(strings.NewReader(f.files[name]))
	for {
		var one T
		if err := d.Decode(&one); err == io.EOF {
			return list, nil
		} else if err != nil {
			return nil, errors.New("the settings of ISPConfig could not be read. Is it version 3.2 or newer?")
		}
		list = append(list, one)
	}
}

type ispDatabase struct {
	Site       int
	Name, Type string
}

func (s Server) lookISPConfig(ctx context.Context) ([]Site, error) {
	out, err := s.run(ctx, ispConfigScript)
	if err != nil {
		return nil, err
	}
	f := readFacts(out)
	sites, ids, err := ispConfigSitesOf(f)
	if err != nil {
		return nil, err
	}
	dbs, err := ispRows[ispDatabase](f, "databases")
	if err != nil {
		return nil, err
	}
	more, err := s.measure(ctx, sites)
	if err != nil {
		return nil, err
	}
	finishISPConfig(sites, ids, dbs, f, more)
	return sites, nil
}

// ispID says which row of the panel a website comes from.
type ispID struct{ id, parent int }

func ispConfigSitesOf(f facts) (sites []Site, ids []ispID, err error) {
	rows, err := ispRows[ispSite](f, "sites")
	if err != nil {
		return nil, nil, err
	}
	jobs, err := ispRows[ispJob](f, "jobs")
	if err != nil {
		return nil, nil, err
	}
	locked, err := ispRows[struct {
		Site int
		Path string
	}](f, "locked")
	if err != nil {
		return nil, nil, err
	}
	self := map[string]bool{}
	for _, l := range f.lines["self"] {
		self[strings.Join(l, "")] = true
	}
	standard := ""
	if l := f.lines["php"]; len(l) > 0 {
		standard = strings.Join(l[0], "")
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Domain < rows[j].Domain })
	names, byID := map[string]bool{}, map[int]ispSite{}
	for _, r := range rows {
		names[strings.ToLower(r.Domain)] = true
		byID[r.ID] = r
	}
	for _, r := range rows {
		if !r.website() {
			continue
		}
		host := strings.ToLower(r.Domain)
		site := Site{Domain: host, Host: host, Suspended: r.Active != "y"}
		if bare := strings.TrimPrefix(host, "www."); bare != host && !names[bare] && strings.Contains(bare, ".") {
			site.Domain = bare
		}
		own := r.Nginx
		conf, apache := f.files["/etc/nginx/sites-available/"+r.Domain+".vhost"], false
		for _, dir := range []string{"/etc/apache2/sites-available/", "/etc/httpd/conf/sites-available/"} {
			if text := f.files[dir+r.Domain+".vhost"]; text != "" {
				conf, apache, own = text, true, r.Apache
			}
		}
		if !site.placeISPConfig(r, byID[r.Parent], own) {
			continue
		}
		site.Settings.Apache = apache // the look at its .htaccess decides
		site.fromISPConfig(r, own, standard)
		for _, a := range rows {
			if a.Parent == r.ID && !a.website() {
				site.otherName(a)
			}
		}
		if r.SSL == "y" {
			site.HTTPS = true
			if site.Cert, site.Key = anyCertOf(conf); r.LE == "y" {
				site.Renews = true
			} else if self[site.Cert] {
				site.Cert, site.Key = "", "" // nobody trusts one that the panel signed itself
			}
		}
		for _, l := range locked {
			if l.Site == r.ID {
				site.note("Visitors needed a password for the folder /" + system.Shorten(strings.Trim(l.Path, "/"), 80) + " on the old server. Here everybody can open it.")
			}
		}
		for _, j := range jobs {
			if j.Site == r.ID {
				site.addISPJob(j, host, path.Join(r.Root, "web"))
			}
		}
		sites, ids = append(sites, site), append(ids, ispID{r.ID, r.Parent})
	}
	return sites, ids, nil
}

// website tells those with a folder of their own from other names of one.
func (r ispSite) website() bool {
	return r.Type == "vhost" || r.Type == "vhostsubdomain" || r.Type == "vhostalias"
}

func (s *Site) note(text string) { s.Notes = append(s.Notes, text) }

var docrootLineRe = regexp.MustCompile(`(?im)^[ \t]*(?:DocumentRoot|root)[ \t]+"?([^\s;"]+)"?[ \t]*;?`)

// placeISPConfig decides which folder is copied. ISPConfig shows /var/www/shop.com/web,
// and private next to it is for files that no visitor may open. Both keep their place, so
// that settings with that folder in them stay right.
func (s *Site) placeISPConfig(r, parent ispSite, own string) bool {
	top, web := path.Clean(r.Root), "web"
	if r.Type != "vhost" {
		if web = strings.Trim(path.Clean("/"+r.Folder), "/"); web == "" {
			return false
		}
		if parent.Root != "" {
			top = path.Clean(parent.Root)
		}
	}
	if !path.IsAbs(top) || strings.Count(top, "/") < 2 {
		return false
	}
	s.Folder, s.Docroot = top, web
	for _, name := range []string{"/var/www/" + r.Domain, path.Dir(top) + "/" + r.Domain} {
		s.OldNames = append(s.OldNames, name)
	}
	stats := "stats" // the visitor numbers of the old panel, which had a password
	if r.Type == "vhost" {
		s.Only, stats = []string{"web", "private"}, "web/stats"
	} else { // it lives in the folder of another website
		s.Folder, s.Into = top+"/"+web, web
		for i := range s.OldNames {
			s.OldNames[i] += "/" + web
		}
	}
	if r.Stats != "" {
		s.Skip = []string{stats}
	}
	if m := docrootLineRe.FindStringSubmatch(own); m != nil { // its rules show another folder
		shown := top + "/" + web
		for _, word := range []string{"{DOCROOT_CLIENT}", "{DOCROOT}"} {
			m[1] = strings.Replace(m[1], word, shown+"/", 1)
		}
		to := path.Clean(m[1])
		for _, name := range []string{top, "/var/www/" + r.Domain, path.Dir(top) + "/" + r.Domain} {
			if strings.HasPrefix(to, name+"/"+web+"/") {
				s.Docroot = strings.TrimPrefix(to, name+"/")
			}
		}
	}
	return true
}

func (s *Site) fromISPConfig(r ispSite, own, standard string) {
	set := &s.Settings
	if r.PHP == "no" || r.PHP == "" {
		set.NoPHP = true
	} else {
		if s.PHP = versionIn(r.Version); s.PHP == "" {
			s.PHP = versionIn(standard)
		}
		set.PHPIni = plainPHPIni(r.Ini)
	}
	if r.Redirect != "" && r.To != "" {
		s.note("The old server sent its visitors on to " + system.Shorten(r.To, 120) + ". Set that on its page Web server here, if you still need it.")
	}
	if r.Subdomain == "*" {
		s.note("It answered for every name in front of " + s.Domain + ". Here it answers for " + s.Domain + " and www." + s.Domain + ". Add the others that you need.")
	}
	rules := ""
	for _, l := range strings.Split(docrootLineRe.ReplaceAllString(own, "")+"\n"+r.Rewrite, "\n") {
		if l = strings.Join(strings.Fields(l), " "); l != "" && !strings.HasPrefix(l, "#") && rules == "" {
			rules = l
		}
	}
	if rules != "" {
		s.note("It has rules of its own in ISPConfig, which are not copied, for example: " + system.Shorten(rules, 80) + " Compare it with its page Web server here.")
	}
}

var versionRe = regexp.MustCompile(`(?:^|[^\d.])([4-9])\.?(\d)(?:[^\d]|$)`)

// versionIn finds the version of PHP in the name of its folder or service.
func versionIn(text string) string {
	for _, word := range strings.Fields(text) {
		if m := versionRe.FindStringSubmatch(word); m != nil {
			return m[1] + "." + m[2]
		}
	}
	return ""
}

// otherName is a name that shows the same website, or sends visitors to another place.
func (s *Site) otherName(a ispSite) {
	name := strings.ToLower(a.Domain)
	if a.Active != "y" || name == s.Domain || name == "www."+s.Domain {
		return
	}
	if a.Redirect != "" && a.To != "" {
		s.note("The old server sent visitors of " + system.Shorten(name, 100) + " on to " + system.Shorten(a.To, 120) + ". That name is not copied.")
		return
	}
	s.Aliases = append(s.Aliases, name)
	switch a.Subdomain {
	case "www":
		s.Aliases = append(s.Aliases, "www."+name)
	case "*":
		s.note("Every name in front of " + system.Shorten(name, 100) + " showed it too. Add those that you need.")
	}
}

var apacheCertRe = regexp.MustCompile(`(?im)^\s*SSLCertificate(Key)?File\s+"?([^\s"]+)`)

// anyCertOf reads the configuration of Nginx or Apache.
func anyCertOf(conf string) (cert, key string) {
	for _, m := range apacheCertRe.FindAllStringSubmatch(conf, -1) {
		if m[1] == "" && cert == "" {
			cert = m[2]
		} else if m[1] != "" && key == "" {
			key = m[2]
		}
	}
	if cert == "" {
		return certOf(conf)
	}
	return cert, key
}

type ispJob struct {
	Site                              int
	Type, Command                     string
	Minute, Hour, Day, Month, Weekday string
}

var (
	jailRe = regexp.MustCompile(`(^|[\s"'=;&|(])/(web|private)($|[/\s"';&|)])`)
	stepRe = regexp.MustCompile(`(^|,)(\d+)/(\d+)`)
)

// addISPJob writes a task the way cron has it. ISPConfig opens addresses for its users,
// and some of its tasks see the folder of the website as the whole disk.
func (s *Site) addISPJob(j ispJob, host, web string) {
	if strings.HasPrefix(j.Month, "@") {
		s.note("The scheduled task \"" + system.Shorten(j.Command, 60) + "\" ran when the old server started. hostQ has no tasks of that kind, so it is not copied.")
		return
	}
	when := []string{}
	for i, v := range []string{j.Minute, j.Hour, j.Day, j.Month, j.Weekday} {
		v = strings.ReplaceAll(v, " ", "")
		when = append(when, stepRe.ReplaceAllString(v, "${1}${2}-"+[]string{"59", "23", "31", "12", "7"}[i]+"/${3}"))
	}
	command := strings.ReplaceAll(j.Command, "{DOMAIN}", host)
	if j.Type == "url" {
		command = "curl -fsS -o /dev/null --max-time 7200 '" + strings.ReplaceAll(strings.TrimSpace(command), "'", `'\''`) + "'"
	} else {
		php := "/usr/bin/php" + s.PHP
		command = strings.NewReplacer("[web_root]", web, "{DOCROOT_CLIENT}", web, "{SITE_PHP}", php).Replace(command)
		if command = s.moved(command); j.Type == "chrooted" {
			command = jailRe.ReplaceAllString(command, "${1}/var/www/"+s.Domain+"/${2}${3}")
		}
	}
	s.Jobs = append(s.Jobs, Job{Name: "Task", Schedule: strings.Join(when, " "), Command: command})
}

// finishISPConfig adds what the files of the websites say.
func finishISPConfig(sites []Site, ids []ispID, dbs []ispDatabase, f, more facts) {
	words := make([]map[string]bool, len(sites))
	for i := range sites {
		site := &sites[i]
		words[i] = site.look(more)
		if at := site.named(more); at != "" {
			site.note("Its file " + at + " names a folder of the old server. Here the website is in " + site.here() + ".")
		}
		rules := ownHtaccess(more.files[path.Join(site.root(), ".htaccess")])
		if site.Settings.Apache = site.Settings.Apache && rules != "" && !site.Settings.NoPHP; site.Settings.Apache {
			site.note("Its .htaccess has rules of its own, for example: " + system.Shorten(rules, 80) + " They work only with Apache.")
		}
	}
	for _, db := range dbs {
		at := -1
		for i := range sites {
			// A website inside the folder of another one uses a database that the
			// panel gave to the other one.
			family := db.Site == ids[i].id || db.Site == ids[i].parent && db.Site > 0
			switch {
			case words[i][db.Name] && (family || db.Site == 0):
				if at < 0 || !words[at][db.Name] || db.Site == ids[i].id {
					at = i
				}
			case at < 0 && db.Site == ids[i].id && db.Site > 0:
				at = i
			}
		}
		if at < 0 {
			continue
		}
		if db.Type != "mysql" {
			sites[at].note("Its database " + system.Shorten(db.Name, 64) + " is a PostgreSQL database. hostQ has only MariaDB, so it is not copied.")
		} else if one, ok := f.database(db.Name, words[at]); ok {
			sites[at].Databases = append(sites[at].Databases, one)
		} else {
			sites[at].note("The database " + system.Shorten(db.Name, 64) + " was not found on the old server, so it is not copied.")
		}
	}
}

// usualHtaccess are the lines that send everything to index.php. hostQ does that anyway.
var usualHtaccess = regexp.MustCompile(`(?i)^(</?IfModule|RewriteEngine|RewriteBase|RewriteCond|Options\s+-|DirectoryIndex|RewriteRule\s+\S+\s+-\s+\[(L|E=HTTP_)|RewriteRule\s+\S+\s+(\S*/)?index\.php(\s|$)|RewriteRule\s+\^\s+%1\s)`)

// ownHtaccess returns the first line that does something else.
func ownHtaccess(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if l = strings.Join(strings.Fields(l), " "); l != "" && !strings.HasPrefix(l, "#") && !usualHtaccess.MatchString(l) {
			return l
		}
	}
	return ""
}
