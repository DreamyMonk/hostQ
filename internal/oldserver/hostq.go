package oldserver

import (
	"context"
	"encoding/json"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/certs"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// The Nginx configurations are what every version of hostQ has. The files next to
// them came later.
const hostQScript = helpers + `for f in /etc/nginx/sites-available/*; do case "$f" in *.prev|*.bak|*.tmp) ;; *) grep -qs "hostQ managed" "$f" && file "$f";; esac; done
for f in /etc/nginx/sites-enabled/*; do printf 'on\t%s\n' "${f##*/}"; done
for f in /etc/hostq/sites/*; do file "$f"; done
for f in /etc/systemd/system/hostq-redis-*.service; do printf 'redis\t%s\n' "${f##*/}"; done
file /etc/cron.d/hostq-user-jobs
databases`

const sizeScript = helpers + `while [ $# -ge 3 ]; do domain=$1 top=$2 root=$3; shift 3
printf 'size\t%s\t%s\n' "$domain" "$(du -sk -- "$top" 2>/dev/null | cut -f1)"
printf 'words\t%s\n' "$domain"
` + settingsFiles + `done`

const hostQSites = "/etc/hostq/sites/"

func (s Server) lookHostQ(ctx context.Context) ([]Site, error) {
	out, err := s.run(ctx, hostQScript)
	if err != nil {
		return nil, err
	}
	f := readFacts(out)
	sites := hostQSitesOf(f)
	more, err := s.measure(ctx, sites)
	if err != nil {
		return nil, err
	}
	addDatabases(sites, f, more)
	return sites, nil
}

// measure asks how big the websites are, and fetches their settings files.
func (s Server) measure(ctx context.Context, sites []Site) (facts, error) {
	args := []string{}
	for _, site := range sites {
		top := site.Folder
		if len(site.Only) > 0 {
			top = path.Join(top, site.Only[0])
		}
		args = append(args, site.Domain, top, site.root())
	}
	if len(args) == 0 {
		return facts{}, nil
	}
	out, err := s.run(ctx, sizeScript, args...)
	return readFacts(out), err
}

// root is the folder that the old web server shows.
func (s Site) root() string { return path.Join(s.Folder, strings.TrimPrefix(s.Docroot, s.Into)) }

// here is where the copied folder is on this server.
func (s Site) here() string { return path.Join("/var/www", s.Domain, s.Into) }

// moved gives a command the new folder.
func (s Site) moved(command string) string {
	for _, old := range append([]string{s.Folder}, s.OldNames...) {
		command = regexp.MustCompile(regexp.QuoteMeta(old)+`($|[/\s"';&|)])`).ReplaceAllStringFunc(command, func(m string) string {
			return s.here() + strings.TrimPrefix(m, old)
		})
	}
	return command
}

// Inside returns where a path of the old server is below the folder of the website.
func (s Site) Inside(to string) (string, bool) {
	for _, old := range append([]string{s.Folder}, s.OldNames...) {
		if to == old || strings.HasPrefix(to, old+"/") {
			return strings.TrimPrefix(to, old), true
		}
	}
	return "", false
}

// settingsOf goes through the settings files of a website.
func (s Site) settingsOf(more facts, each func(name, text string)) {
	root := s.root()
	for _, dir := range []string{root, path.Dir(root)} {
		for _, name := range strings.Fields(settingsNames) {
			if name = path.Join(dir, name); strings.HasPrefix(name, s.Folder+"/") && more.files[name] != "" {
				each(name, more.files[name])
			}
		}
	}
}

// look takes over the size, and returns the values in the settings files.
func (s *Site) look(more facts) map[string]bool {
	for _, l := range more.lines["size"] {
		if len(l) == 2 && l[0] == s.Domain {
			kb, _ := strconv.ParseInt(l[1], 10, 64)
			s.Size = kb << 10
		}
	}
	words := map[string]bool{}
	s.settingsOf(more, func(_, text string) { wordsIn(text, words) })
	return words
}

// named returns the first settings file that has the old folder in it.
func (s Site) named(more facts) (file string) {
	s.settingsOf(more, func(name, text string) {
		for _, old := range append([]string{s.Folder}, s.OldNames...) {
			if old != s.here() && strings.Contains(text, old) && (file == "" || name < file) {
				file = name
			}
		}
	})
	return strings.TrimPrefix(file, s.Folder+"/")
}

// hostQSitesOf reads the websites and their settings.
func hostQSitesOf(f facts) (sites []Site) {
	on, redis := map[string]bool{}, map[string]bool{}
	for _, l := range f.lines["on"] {
		on[strings.Join(l, "")] = true
	}
	for _, l := range f.lines["redis"] {
		redis[strings.Join(l, "")] = true
	}
	jobs := cronLines(f.files["/etc/cron.d/hostq-user-jobs"])
	for name, conf := range f.files {
		if !strings.HasPrefix(name, "/etc/nginx/sites-available/") {
			continue
		}
		domain := strings.TrimSpace(system.FirstMatch(conf, `hostQ managed - ([^\n]+)`))
		root := path.Clean(strings.Trim(strings.TrimSpace(system.FirstMatch(conf, `(?m)^\s*root\s+([^;]+);`)), `"`))
		if domain == "" || path.Base(name) != domain || !path.IsAbs(root) || strings.Count(root, "/") < 2 {
			continue
		}
		site := Site{Domain: domain, Suspended: !on[domain]}
		site.PHP = system.FirstMatch(conf, `hostQ php: (\d\.\d)`)
		if site.PHP == "" {
			site.PHP = system.FirstMatch(conf, `php(\d\.\d)-fpm`)
		}
		site.place(root)
		site.Cert, site.Key = certOf(conf)

		get := func(end string) string { return f.files[hostQSites+domain+end] }
		var m struct {
			Cache, Smart, WebP, Locked, NoPrograms bool
			NoPHP                                  bool
			App                                    *App
			CacheMin                               int
			PHP, User                              string
			Extensions                             []string
		}
		_ = json.Unmarshal([]byte(get(".json")), &m)
		if m.PHP != "" {
			site.PHP = m.PHP
		}
		site.Settings = Settings{
			Cache: m.Cache || strings.Contains(conf, "hostQ fastcgi cache: on"), CacheMin: m.CacheMin, Smart: m.Smart, WebP: m.WebP,
			App: m.App, NoPHP: m.NoPHP,
			Locked: m.Locked, FreePrograms: m.User != "" && !m.NoPrograms, Extensions: m.Extensions,
			Redis:  redis["hostq-redis-"+siteuser.Name(domain)+".service"],
			Apache: strings.TrimSpace(get(".backend")) == "apache",
			PHPIni: get(".php.ini"), WebRules: get(".web.json"), Nginx: get(".extra.conf"),
		}
		_ = json.Unmarshal([]byte(get(".aliases.json")), &site.Aliases)
		for _, j := range jobs {
			switch {
			case j.user == siteuser.Name(domain), j.user != "root" && mentions(j.Command, domain):
				site.Jobs = append(site.Jobs, j.Job)
			case mentions(j.Command, domain):
				site.Notes = append(site.Notes, "The scheduled task \""+system.Shorten(j.Name, 60)+"\" runs as root on the old server, so it is not copied.")
			}
		}
		sites = append(sites, site)
	}
	sort.Slice(sites, func(i, j int) bool { return sites[i].Domain < sites[j].Domain })
	return sites
}

// place decides which folder is copied. hostQ keeps a website in a folder with its
// name, and shows a folder inside it. Anything else is put in htdocs here.
func (s *Site) place(root string) {
	top := "/var/www/" + s.Domain
	if strings.HasPrefix(root, top+"/") {
		s.Folder, s.Into, s.Docroot = top, "", strings.TrimPrefix(root, top+"/")
		return
	}
	s.Folder, s.Into, s.Docroot = root, "htdocs", "htdocs"
	if up := path.Dir(root); path.Base(root) == "public" && strings.Count(up, "/") >= 2 { // the app itself is one level up
		s.Folder, s.Docroot = up, "htdocs/public"
	}
}

// certOf returns the certificate that a configuration names.
func certOf(conf string) (cert, key string) {
	for _, m := range certs.LineRe.FindAllStringSubmatch(conf, -1) {
		if m[1] == "" && cert == "" {
			cert = m[2]
		} else if m[1] != "" && key == "" {
			key = m[2]
		}
	}
	return cert, key
}

func mentions(command, domain string) bool {
	return regexp.MustCompile(`(^|[/\s"'=.])` + regexp.QuoteMeta(domain) + `($|[/\s"':?])`).MatchString(command)
}

type cronLine struct {
	Job
	user string
}

var cronLineRe = regexp.MustCompile(`(?m)^[ \t]*((?:[-\d*/,]+[ \t]+){4}[-\d*/,]+)[ \t]+(\S+)[ \t]+(.*)$`)

func cronLines(text string) (jobs []cronLine) {
	for _, m := range cronLineRe.FindAllStringSubmatch(text, -1) {
		command, name := m[3], "Task"
		if at := strings.LastIndex(command, "# hostq:"); at >= 0 {
			if _, n, ok := strings.Cut(command[at+len("# hostq:"):], ":"); ok {
				name = strings.TrimSpace(n)
			}
			command = strings.TrimSpace(command[:at])
		}
		jobs = append(jobs, cronLine{Job{Name: name, Schedule: strings.Join(strings.Fields(m[1]), " "), Command: strings.ReplaceAll(command, `\%`, "%")}, m[2]})
	}
	return jobs
}

// addDatabases gives every website its databases: those that were linked to it,
// those with its name, and those that its settings files name.
func addDatabases(sites []Site, f, more facts) {
	linked, owner := map[string]string{}, map[string]string{}
	for _, site := range sites {
		var list []string
		_ = json.Unmarshal([]byte(f.files[hostQSites+site.Domain+".dbs.json"]), &list)
		for _, name := range list {
			linked[name] = site.Domain
		}
	}
	for _, l := range f.lines["db"] {
		best := 0
		for _, site := range sites {
			p := "hostq_" + strings.NewReplacer(".", "_", "-", "_").Replace(site.Domain)
			if (l[0] == p || strings.HasPrefix(l[0], p+"_")) && len(p) > best {
				owner[l[0]], best = site.Domain, len(p)
			}
		}
		if linked[l[0]] != "" {
			owner[l[0]] = linked[l[0]]
		}
	}
	for i := range sites {
		site := &sites[i]
		words := site.look(more)
		for _, l := range f.lines["db"] {
			if o := owner[l[0]]; o == site.Domain || o == "" && words[l[0]] {
				if db, ok := f.database(l[0], words); ok {
					site.Databases = append(site.Databases, db)
				}
			}
		}
		sort.Slice(site.Databases, func(a, b int) bool { return site.Databases[a].Name < site.Databases[b].Name })
	}
}
