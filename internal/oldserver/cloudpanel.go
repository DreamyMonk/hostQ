package oldserver

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// CloudPanel keeps its settings in an SQLite file, which is opened for reading only.
// Passwords, keys and the text of its certificates are not asked for.
const cloudPanelScript = helpers + `d=/home/clp/htdocs/app/data/db.sq3
[ -r "$d" ] && command -v sqlite3 >/dev/null || { echo "The settings of CloudPanel were not found in $d" >&2; exit 1; }
ask() { local out; out=$(sqlite3 -readonly -json "$d" "$2") || exit 1; printf 'file\t%s\t%s\n' "$(printf %s "$1" | base64 -w0)" "$(printf %s "$out" | base64 -w0)"; }
ask sites 'SELECT s.id, s.type, s.domain_name AS domain, s.root_directory AS root, s.user, s.application, s.vhost_template AS vhost, t.template,
 COALESCE(s.basic_auth_id,0) AS auth, s.allow_traffic_from_cloudflare_only AS cloudflare, c.type AS cert,
 p.php_version AS php, p.memory_limit, p.max_execution_time, p.max_input_time, p.max_input_vars, p.post_max_size, p.upload_max_file_size AS upload_max_filesize, p.additional_configuration AS more,
 n.nodejs_version AS node, n.port AS nodeport, y.python_version AS python, y.port AS pythonport
 FROM site s LEFT JOIN php_settings p ON p.site_id=s.id LEFT JOIN nodejs_settings n ON n.site_id=s.id LEFT JOIN python_settings y ON y.site_id=s.id
 LEFT JOIN certificate c ON c.id=s.certificate_id LEFT JOIN vhost_template t ON t.name=s.application'
ask jobs 'SELECT site_id AS site, minute, hour, day, month, weekday, command FROM cron_job ORDER BY id'
ask databases 'SELECT site_id AS site, name FROM "database" ORDER BY id'
for f in /etc/nginx/sites-enabled/*.conf; do file "$f"; done
databases`

const cloudPanelVhosts = "/etc/nginx/sites-enabled/"

// What a certificate is in CloudPanel.
const (
	clpSelfSigned  = "1"
	clpLetsEncrypt = "2"
)

type clpSite struct {
	ID                           int
	Type, Domain, Root, User     string
	Application, Vhost, Template string
	Auth, Cloudflare             int
	Cert                         string
	PHP, Node, Python            string
	NodePort, PythonPort         int
	Memory                       string `json:"memory_limit"`
	Time                         string `json:"max_execution_time"`
	InputTime                    string `json:"max_input_time"`
	Vars                         string `json:"max_input_vars"`
	Post                         string `json:"post_max_size"`
	Upload                       string `json:"upload_max_filesize"`
	More                         string
}

func (s Server) lookCloudPanel(ctx context.Context) ([]Site, error) {
	out, err := s.run(ctx, cloudPanelScript)
	if err != nil {
		return nil, err
	}
	f := readFacts(out)
	sites, dbs, err := cloudPanelSitesOf(f)
	if err != nil {
		return nil, err
	}
	more, err := s.measure(ctx, sites)
	if err != nil {
		return nil, err
	}
	for i := range sites {
		site := &sites[i]
		words := site.look(more)
		for _, name := range dbs[i] {
			if db, ok := f.database(name, words); ok {
				site.Databases = append(site.Databases, db)
			} else {
				site.Notes = append(site.Notes, "The database "+system.Shorten(name, 64)+" was not found on the old server, so it is not copied.")
			}
		}
		if at := site.named(more); at != "" {
			site.Notes = append(site.Notes, "Its file "+at+" names the folder "+site.Folder+" of the old server. Here that folder is "+site.here()+".")
		}
	}
	return sites, nil
}

// cloudPanelSitesOf reads the websites, and which databases belong to each.
func cloudPanelSitesOf(f facts) (sites []Site, dbs [][]string, err error) {
	var list []clpSite
	var jobs []struct {
		Site                                       int
		Minute, Hour, Day, Month, Weekday, Command string
	}
	var owned []struct {
		Site int
		Name string
	}
	for name, into := range map[string]any{"sites": &list, "jobs": &jobs, "databases": &owned} {
		if text := f.files[name]; strings.TrimSpace(text) != "" && json.Unmarshal([]byte(text), into) != nil {
			return nil, nil, errors.New("the settings of CloudPanel could not be read. Is it version 2?")
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Domain < list[j].Domain })
	names := map[string]bool{}
	for _, c := range list {
		names[strings.ToLower(c.Domain)] = true
	}
	for _, c := range list {
		host := strings.ToLower(c.Domain)
		conf := f.files[cloudPanelVhosts+c.Domain+".conf"]
		site := Site{Domain: host, Host: host, PHP: c.PHP, HTTPS: strings.Contains(conf, "ssl_certificate"), Suspended: conf == ""}
		// A website is called shop.com here, and answers for www.shop.com too.
		if bare := strings.TrimPrefix(host, "www."); bare != host && !names[bare] && strings.Contains(bare, ".") {
			site.Domain = bare
		}
		if !site.placeCloudPanel(c) {
			continue
		}
		site.Aliases = otherNames(conf, site.Domain, host)
		if c.Cert != clpSelfSigned { // nobody trusts one that CloudPanel signed itself
			site.Cert, site.Key = certOf(conf)
			site.Renews = c.Cert == clpLetsEncrypt
		}
		site.Settings.PHPIni = c.phpIni()
		site.fromCloudPanel(c, conf)
		for _, j := range jobs {
			if j.Site == c.ID {
				site.Jobs = append(site.Jobs, Job{Name: "Task", Schedule: strings.Join([]string{j.Minute, j.Hour, j.Day, j.Month, j.Weekday}, " "), Command: site.moved(j.Command)})
			}
		}
		mine := []string{}
		for _, db := range owned {
			if db.Site == c.ID {
				mine = append(mine, db.Name)
			}
		}
		sites, dbs = append(sites, site), append(dbs, mine)
	}
	return sites, dbs, nil
}

// placeCloudPanel decides which folder is copied. A website is in a folder with its
// name in the home of its user, and may show a folder inside it.
func (s *Site) placeCloudPanel(c clpSite) bool {
	home := "/home/" + c.User + "/htdocs"
	root := strings.Trim(path.Clean("/"+c.Root), "/")
	if c.User == "" || strings.ContainsAny(c.User, "/\x00") || c.User == "." || c.User == ".." {
		return false
	}
	first, rest, _ := strings.Cut(root, "/")
	if strings.EqualFold(first, c.Domain) {
		s.Folder, s.Into, s.Docroot = home+"/"+first, "htdocs", path.Join("htdocs", rest)
		return true
	}
	// Another folder can be a link to the newest of several versions next to it.
	s.Folder, s.Into, s.Docroot = home, "htdocs", path.Join("htdocs", root)
	return true
}

func (s *Site) fromCloudPanel(c clpSite, conf string) {
	set, note := &s.Settings, func(text string) { s.Notes = append(s.Notes, text) }
	switch c.Type {
	case "static":
		set.NoPHP = true
	case "nodejs":
		set.App = &App{Kind: "node", Version: c.Node, OldPort: c.NodePort}
	case "python":
		set.App = &App{Kind: "python", Version: "3", OldPort: c.PythonPort}
	case "reverse-proxy":
		s.Not = "CloudPanel only passes its visitors on to another program or server. hostQ has no websites of that kind."
	}
	if strings.Contains(conf, "proxy_pass http://127.0.0.1:6081") { // Varnish
		if strings.EqualFold(c.Application, "WordPress") {
			set.Cache = true
		} else {
			note("It used the page cache Varnish. If all visitors see the same pages, turn on Page cache on its page Speed.")
		}
	}
	if c.Auth > 0 {
		note("Visitors needed a password on the old server. Here everybody can open it.")
	}
	if c.Cloudflare > 0 {
		note("It let in only visitors who come through Cloudflare. Here everybody can open it.")
	}
	if own := ownLines(c.Vhost, c.Template); len(own) > 0 {
		note("Its Vhost in CloudPanel has rules of its own, which are not copied, for example: " + system.Shorten(own[0], 80) + " Compare it with its page Web server here.")
	}
}

// phpIni has what somebody chose. Everything else gets the values of this server.
func (c clpSite) phpIni() string {
	out := ""
	for _, v := range [][3]string{
		{"memory_limit", c.Memory, ""}, // a website that got more than here can need it
		{"max_execution_time", c.Time, "60"}, {"max_input_time", c.InputTime, "60"}, {"max_input_vars", c.Vars, "10000"},
		{"post_max_size", c.Post, "64M"}, {"upload_max_filesize", c.Upload, "64M"},
	} {
		if v[1] != "" && v[1] != v[2] {
			out += v[0] + " = " + v[1] + "\n"
		}
	}
	for _, line := range strings.SplitAfter(plainPHPIni(c.More), "\n") {
		if line != "date.timezone = UTC\n" && line != "display_errors = Off\n" {
			out += line
		}
	}
	return out
}

// plainPHPIni writes settings for PHP the way hostQ checks them.
func plainPHPIni(text string) (out string) {
	for _, line := range strings.Split(text, "\n") {
		key, value, ok := strings.Cut(strings.TrimSuffix(strings.TrimSpace(line), ";"), "=")
		key, value = strings.TrimSpace(key), strings.Trim(strings.TrimSpace(value), `"'`)
		switch strings.ToLower(value) {
		case "on", "yes", "true":
			value = "On"
		case "off", "no", "false":
			value = "Off"
		}
		if ok && key != "" && !strings.HasPrefix(key, ";") && !strings.HasPrefix(key, "#") {
			out += key + " = " + value + "\n"
		}
	}
	return out
}

var serverNameRe = regexp.MustCompile(`(?m)^\s*server_name\s+([^;]+);`)

// otherNames are the extra domains of a website. www1 is one that CloudPanel gives to
// every website.
func otherNames(conf, domain, host string) (names []string) {
	seen := map[string]bool{"": true, "_": true, "localhost": true}
	for _, n := range []string{domain, host} {
		seen[n], seen["www."+n], seen["www1."+strings.TrimPrefix(n, "www.")] = true, true, true
	}
	for _, m := range serverNameRe.FindAllStringSubmatch(conf, -1) {
		for _, n := range strings.Fields(strings.ToLower(m[1])) {
			if !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	return names
}

// ownLines are those that somebody added to the template of CloudPanel.
func ownLines(vhost, template string) (own []string) {
	if strings.TrimSpace(template) == "" {
		return nil // a template of the user, which is gone
	}
	known := map[string]bool{}
	line := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	for _, l := range strings.Split(template, "\n") {
		known[line(l)] = true
	}
	for _, l := range strings.Split(vhost, "\n") {
		if l = line(l); l == "" || strings.HasPrefix(l, "#") || known[l] || strings.HasPrefix(l, "server_name ") || strings.HasPrefix(l, "return 301 https://") {
			continue
		}
		own = append(own, l)
	}
	return own
}
