// Command demo records a hostQ panel as plain files, for a public demo.
//
// A real panel must never be open to everybody: it works as root. So the demo is
// a recording. Every page is one that the panel itself has made, links lead to
// other recorded pages, and a small script answers in place of the server.
// Nothing runs behind it, and it can be hosted anywhere as it is.
//
// Record only from a server that was made for this, with example websites:
//
//	DEMO_ADMIN=admin DEMO_ADMIN_PASS=… DEMO_CUSTOMER=anna DEMO_CUSTOMER_PASS=… \
//	  go run ./scripts/demo -url https://127.0.0.1:8090 -out demo-site -replace "web-1=demo-server"
package main

import (
	"crypto/sha1"
	"crypto/tls"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

//go:embed demo.js
var demoJS []byte

//go:embed demo.css
var demoCSS []byte

const maxPages = 700 // for each of the two people

var (
	hrefRe   = regexp.MustCompile(`(href|src|action)="(/[^"]*)"`)
	optionRe = regexp.MustCompile(`data-range="([^"]+)"`)
	waitRe   = regexp.MustCompile(`<section class="health[^>]* data-wait`)
	slugRe   = regexp.MustCompile(`[^a-z0-9]+`)
	goRe     = regexp.MustCompile(`(?:window\.)?location(?:\.href)?\s*=\s*([^=\s;}][^;}]*)`)
	assignRe = regexp.MustCompile(`(?:window\.)?location\.assign\(`)
	shapeRe  = regexp.MustCompile(` d="[^"]*"`) // icons are full of numbers
	ipRe     = regexp.MustCompile(`\b\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}\b`)
	ip6Re    = regexp.MustCompile(`(?i)\b2[0-9a-f]{3}:[0-9a-f:]{6,}\b`)
)

type recorder struct {
	base   string
	out    string
	folder string // "" for the administrator, "customer/" for the customer
	client *http.Client
	files  map[string]string // address -> file, for both people
	assets map[string]bool
	swap   *strings.Replacer
	bad    map[string]string
}

func main() {
	base := flag.String("url", "https://127.0.0.1:8090", "the panel to record")
	out := flag.String("out", "demo-site", "folder for the files")
	replace := flag.String("replace", "", "a=b,c=d: words that must not be public")
	flag.Parse()
	log.SetFlags(0)
	pairs := []string{}
	for _, p := range strings.Split(*replace, ",") {
		if a := strings.SplitN(p, "=", 2); len(a) == 2 && a[0] != "" {
			pairs = append(pairs, a[0], a[1])
		}
	}
	r := &recorder{base: strings.TrimRight(*base, "/"), out: *out, assets: map[string]bool{}, swap: strings.NewReplacer(pairs...), bad: map[string]string{}}
	maps := map[string]map[string]string{}
	for _, who := range []struct{ name, pass, folder string }{
		{os.Getenv("DEMO_ADMIN"), os.Getenv("DEMO_ADMIN_PASS"), ""},
		{os.Getenv("DEMO_CUSTOMER"), os.Getenv("DEMO_CUSTOMER_PASS"), "customer/"},
	} {
		if who.name == "" || who.pass == "" {
			log.Fatal("Set DEMO_ADMIN, DEMO_ADMIN_PASS, DEMO_CUSTOMER and DEMO_CUSTOMER_PASS.")
		}
		r.folder, r.files = who.folder, map[string]string{}
		if err := r.signIn(who.name, who.pass); err != nil {
			log.Fatal(err)
		}
		if err := r.crawl(); err != nil {
			log.Fatal(err)
		}
		maps[who.folder] = r.files
		log.Printf("%s: %d pages", who.name, len(r.files))
	}
	r.folder, r.files = "", maps[""]
	if err := r.login(); err != nil {
		log.Fatal(err)
	}
	list, _ := json.Marshal(maps)
	r.write("assets/demo.js", append([]byte("var DEMO="+string(list)+",DEMO_AT="+fmt.Sprint(time.Now().Unix())+";\n"), demoJS...))
	r.write("assets/demo.css", demoCSS)
	r.write(".nojekyll", nil)
	if len(r.bad) > 0 {
		for what, file := range r.bad {
			log.Printf("still in %s: %s", file, what)
		}
		log.Fatal("This recording must not be published. Use -replace for these.")
	}
}

func (r *recorder) signIn(name, pass string) error {
	jar, _ := cookiejar.New(nil)
	r.client = &http.Client{Jar: jar, Timeout: time.Minute,
		// The panel's own certificate, on this machine.
		Transport:     &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: r.local()}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequest(http.MethodPost, r.base+"/login", strings.NewReader(url.Values{"username": {name}, "password": {pass}}.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", r.base)
	res, err := r.client.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		return fmt.Errorf("%s could not sign in (%d)", name, res.StatusCode)
	}
	return nil
}

func (r *recorder) local() bool {
	u, err := url.Parse(r.base)
	return err == nil && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())
}

// moved is the answer that a page is at another address.
type moved string

func (m moved) Error() string { return "moved to " + string(m) }

func (r *recorder) get(address string) (body []byte, kind string, err error) {
	res, err := r.client.Get(r.base + address)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	body, err = io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if to := res.Header.Get("Location"); err == nil && res.StatusCode == http.StatusSeeOther && to != "/login" {
		err = moved(to)
	} else if err == nil && res.StatusCode != http.StatusOK {
		err = fmt.Errorf("%s answered %d", address, res.StatusCode)
	}
	return body, strings.SplitN(res.Header.Get("Content-Type"), ";", 2)[0], err
}

// address brings a link into one form, so that the same page is recorded once.
func address(link string) string {
	u, err := url.Parse(html.UnescapeString(link))
	if err != nil || u.Host != "" {
		return ""
	}
	q := u.Query()
	q.Del("output")
	if q.Get("tab") == "overview" {
		q.Del("tab")
	}
	if len(q) == 0 {
		return u.Path
	}
	return u.Path + "?" + q.Encode()
}

// wanted leaves out what changes something, what is a download, and most files.
func wanted(a string) bool {
	u, err := url.Parse(a)
	if err != nil {
		return false
	}
	q := u.Query()
	switch {
	case u.Path == "/logout", u.Path == "/login", u.Path == "/pma-login", u.Path == "/support", strings.HasPrefix(u.Path, "/phpmyadmin"), strings.HasPrefix(u.Path, "/api/"), strings.HasPrefix(u.Path, "/assets/"):
		return false
	case q.Get("download") != "", q.Get("trash") != "", q.Get("v") != "":
		return false
	case u.Path == "/files":
		return strings.Count(strings.Trim(q.Get("path"), "/"), "/") <= 2 && !strings.Contains(q.Get("path"), "/wp-includes")
	case u.Path == "/file-edit":
		name := path.Base(q.Get("path"))
		return name == "index.php" && strings.Count(q.Get("path"), "/") <= 4 || name == "robots.txt" || name == "index.html"
	}
	return true
}

func fileFor(a string) string {
	if a == "/" {
		return "home.html"
	}
	slug := strings.Trim(slugRe.ReplaceAllString(strings.ToLower(a), "-"), "-")
	if len(slug) > 90 {
		slug = slug[:80] + fmt.Sprintf("-%x", sha1.Sum([]byte(a)))[:9]
	}
	return slug + ".html"
}

func (r *recorder) crawl() error {
	pages, queue, ranges := map[string][]byte{}, []string{"/"}, map[string]bool{}
	domains, seen, other := map[string]bool{}, map[string]bool{"/": true}, map[string]string{}
	for len(queue) > 0 && len(pages) < maxPages {
		a := queue[0]
		queue = queue[1:]
		body, kind, err := r.get(a)
		for i := 0; i < 8 && err == nil && waitRe.Match(body); i++ { // WordPress needs a few seconds to tell its updates
			time.Sleep(2 * time.Second)
			body, kind, err = r.get(a)
		}
		if m, ok := err.(moved); ok {
			if to := address(string(m)); to != "" && to != a && wanted(to) {
				if other[a] = to; !seen[to] {
					seen[to] = true
					queue = append(queue, to)
				}
				continue
			}
		}
		if err != nil || kind != "text/html" {
			log.Printf("left out: %s (%s, %v)", a, kind, err)
			continue
		}
		pages[a], r.files[a] = body, r.folder+fileFor(a)
		if u, _ := url.Parse(a); u.Path == "/site" {
			domains[u.Query().Get("domain")] = true
		}
		for _, m := range optionRe.FindAllSubmatch(body, -1) {
			ranges[string(m[1])] = true
		}
		for _, m := range hrefRe.FindAllSubmatch(body, -1) {
			next := address(string(m[2]))
			if string(m[1]) == "href" && next != "" && !seen[next] && wanted(next) {
				seen[next] = true
				queue = append(queue, next)
			}
			if strings.HasPrefix(next, "/site-picture?") && r.files[next] == "" {
				if err := r.picture(next); err != nil {
					return err
				}
			}
			if strings.HasPrefix(next, "/assets/") {
				if err := r.asset(string(m[2])); err != nil {
					return err
				}
			}
		}
	}
	for a, to := range other {
		if body := pages[to]; body != nil && a == "/" { // the page that everybody starts on
			pages[a], r.files[a] = body, r.folder+fileFor(a)
		} else if body != nil {
			r.files[a] = r.files[to]
		} else {
			log.Printf("left out: %s, moved to %s", a, to)
		}
	}
	// What the pages ask for by themselves.
	asks := []string{"/api/activity"}
	if r.folder == "" {
		domains[""] = true
	}
	for d := range domains {
		for k := range ranges {
			asks = append(asks, "/api/metrics?"+url.Values{"domain": {d}, "range": {k}}.Encode())
		}
		if d != "" {
			for _, k := range []string{"access", "error"} {
				asks = append(asks, "/api/site-logs?"+url.Values{"after": {"-1"}, "domain": {d}, "kind": {k}}.Encode())
			}
		}
	}
	sort.Strings(asks)
	for _, a := range asks {
		body, _, err := r.get(a)
		if err != nil {
			log.Printf("left out: %v", err)
			continue
		}
		a = strings.Replace(a, "after=-1&", "", 1)
		r.files[a] = r.folder + strings.TrimSuffix(fileFor(a), ".html") + ".json"
		r.write(r.files[a], body)
	}
	for a, body := range pages {
		r.write(r.files[a], r.page(body))
	}
	return nil
}

// picture records the front page of a website in small. The panel sends it with rules
// that a plain file cannot carry, so they are written into it.
func (r *recorder) picture(a string) error {
	body, _, err := r.get(a)
	if err != nil {
		return err
	}
	r.files[a] = r.folder + fileFor(a)
	rules := `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'">`
	r.write(r.files[a], []byte(strings.Replace(string(body), "<!doctype html>", "<!doctype html>"+rules, 1)))
	return nil
}

func (r *recorder) asset(link string) error {
	u, _ := url.Parse(html.UnescapeString(link))
	if r.assets[u.Path] {
		return nil
	}
	r.assets[u.Path] = true
	body, _, err := r.get(link)
	if err != nil {
		return err
	}
	if strings.HasSuffix(u.Path, ".js") {
		body = script(body)
	}
	r.write(strings.TrimPrefix(u.Path, "/"), body)
	return nil
}

// script lets the panel's own code go to recorded pages.
func script(b []byte) []byte {
	b = assignRe.ReplaceAll(b, []byte("demoGo("))
	return goRe.ReplaceAll(b, []byte("demoGo($1)"))
}

var scriptRe = regexp.MustCompile(`(?s)(<script[^>]*>)(.*?)(</script>)`)

func (r *recorder) page(body []byte) []byte {
	up := strings.Repeat("../", strings.Count(r.folder, "/"))
	text := hrefRe.ReplaceAllStringFunc(string(body), func(m string) string {
		p := hrefRe.FindStringSubmatch(m)
		a := address(p[2])
		switch {
		case strings.HasPrefix(a, "/assets/"):
			return p[1] + `="` + up + strings.TrimPrefix(strings.SplitN(a, "?", 2)[0], "/") + `"`
		case p[1] == "src" && r.files[a] != "":
			return `src="` + strings.TrimPrefix(r.files[a], r.folder) + `"`
		case p[1] == "action":
			return m // demo.js answers forms
		case a == "/logout":
			return `href="` + up + `index.html"`
		case r.files[a] != "":
			return `href="` + strings.TrimPrefix(r.files[a], r.folder) + `"`
		}
		return `href="#" data-demo="1"`
	})
	text = scriptRe.ReplaceAllStringFunc(text, func(m string) string {
		p := scriptRe.FindStringSubmatch(m)
		return p[1] + string(script([]byte(p[2]))) + p[3]
	})
	head := `<head><meta name="robots" content="noindex"><link rel="stylesheet" href="` + up + `assets/demo.css"><script src="` + up + `assets/demo.js"></script>`
	return []byte(strings.Replace(text, "<head>", head, 1))
}

func (r *recorder) login() error {
	r.client.Jar, _ = cookiejar.New(nil)
	body, _, err := r.get("/login")
	if err == nil {
		r.write("index.html", r.page(body))
	}
	return err
}

func (r *recorder) write(name string, body []byte) {
	text := r.swap.Replace(string(body))
	if name != "assets/panel.js" && name != "assets/panel.css" {
		look := shapeRe.ReplaceAllString(text, "")
		for _, ip := range append(ipRe.FindAllString(look, -1), ip6Re.FindAllString(look, -1)...) {
			if !harmless(ip) {
				r.bad[ip] = name
			}
		}
	}
	file := filepath.Join(r.out, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0644); err != nil {
		log.Fatal(err)
	}
}

// harmless addresses belong to nobody: local ones and those for examples. What is
// no address at all, such as the version 5.2.2.1, is one below 16.
func harmless(s string) bool {
	ip := net.ParseIP(s)
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() {
		return true
	}
	for _, n := range []string{"192.0.2.0/24", "198.51.100.0/24", "203.0.113.0/24", "2001:db8::/32", "0.0.0.0/4", "1.1.1.1/32", "8.8.8.8/32", "255.0.0.0/8"} {
		if _, block, err := net.ParseCIDR(n); err == nil && block.Contains(ip) {
			return true
		}
	}
	return false
}
