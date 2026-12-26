package panel

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/fcgi"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/phpmyadmin"
)

func fakePMA(t *testing.T, h http.HandlerFunc) *phpmyadmin.Transport {
	t.Helper()
	dir, err := os.MkdirTemp("", "pma")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	root := filepath.Join(dir, "phpmyadmin")
	for _, name := range []string{"index.php", "url.php", "autoload.php", "js/messages.php", "js/a.js", "themes/x.css", "doc/html/index.html", "libraries/config.php", "templates/a.html", "sql/create_tables.sql", "config.sample.inc.php"} {
		put(t, filepath.Join(root, name), "file "+name)
	}
	l, err := net.Listen("unix", filepath.Join(dir, "s"))
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { l.Close() })
	go fcgi.Serve(l, h)
	return &phpmyadmin.Transport{Root: root, Socket: filepath.Join(dir, "s"), Wait: 5 * time.Second}
}

func pmaAsk(t *testing.T, tr *phpmyadmin.Transport, method, target string, body io.Reader, head ...string) (*http.Response, string) {
	t.Helper()
	r, err := http.NewRequest(method, "http://127.0.0.1"+target, body)
	if err != nil {
		t.Fatal(err)
	}
	r.Host = pmaUpstream
	for i := 0; i+1 < len(head); i += 2 {
		r.Header.Add(head[i], head[i+1])
	}
	res, err := tr.RoundTrip(r)
	if err != nil {
		t.Fatalf("%s %s: %v", method, target, err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("%s %s: %v", method, target, err)
	}
	return res, string(b)
}

func TestPhpMyAdminPages(t *testing.T) {
	tr := fakePMA(t, func(w http.ResponseWriter, r *http.Request) {
		env := fcgi.ProcessEnv(r)
		http.SetCookie(w, &http.Cookie{Name: "a", Value: "1"})
		http.SetCookie(w, &http.Cookie{Name: "b", Value: "2"})
		if r.URL.Query().Get("go") != "" {
			w.Header().Set("Location", "http://"+pmaUpstream+"/phpmyadmin/index.php")
			w.WriteHeader(302)
			return
		}
		fmt.Fprintf(w, "%s|%s|%s|%s|%s|%s", r.Method, r.URL.RequestURI(), r.Host, r.Header.Get("Cookie"), r.Header.Get("X-Forwarded-Proto"), filepath.Base(env["SCRIPT_FILENAME"]))
		if r.Header.Get("Proxy") != "" || r.Header.Get("X_Forwarded_Proto") != "" || r.Header.Get("Php_value") != "" {
			t.Error("a header that PHP must not get")
		}
	})
	res, body := pmaAsk(t, tr, "GET", "/phpmyadmin/?route=/a&x=%2F", nil, "Cookie", "a=1", "Cookie", "b=2", "X-Forwarded-Proto", "https", "Proxy", "http://evil", "X_Forwarded_Proto", "http")
	if body != "GET|/phpmyadmin/?route=/a&x=%2F|"+pmaUpstream+"|a=1; b=2|https|" && body != "GET|/phpmyadmin/?route=/a&x=%2F|"+pmaUpstream+"|a=1; b=2|https|index.php" {
		t.Error(body)
	}
	if res.StatusCode != 200 || len(res.Cookies()) != 2 {
		t.Error(res.StatusCode, res.Header)
	}
	if res, _ := pmaAsk(t, tr, "GET", "/phpmyadmin/index.php?go=1", nil); res.StatusCode != 302 || res.Header.Get("Location") == "" || res.Header.Get("Status") != "" {
		t.Error(res.StatusCode, res.Header)
	}
	for target, want := range map[string]int{
		"/phpmyadmin/url.php": 200, "/phpmyadmin/js/messages.php": 200, "/phpmyadmin/js/a.js": 200, "/phpmyadmin/themes/x.css": 200, "/phpmyadmin/doc/html/index.html": 200,
		"/phpmyadmin/autoload.php": 404, "/phpmyadmin/config.sample.inc.php": 404, "/phpmyadmin/libraries/config.php": 404, "/phpmyadmin/templates/a.html": 404,
		"/phpmyadmin/sql/create_tables.sql": 404, "/phpmyadmin/themes/": 404, "/phpmyadmin/themes": 404, "/phpmyadmin/none.php": 404, "/phpmyadmin/js/../libraries/config.php": 404,
		"/phpmyadmin/js/..%2Flibraries/config.php": 404, "/phpmyadmin/..%2F..%2Fa.css": 404, "/phpmyadmin/index.php/x.css": 404, "/phpmyadmin//index.php": 404, "/other/index.php": 404,
	} {
		if res, body := pmaAsk(t, tr, "GET", target, nil); res.StatusCode != want {
			t.Errorf("%s: %d, want %d: %s", target, res.StatusCode, want, body)
		}
	}
	res, body = pmaAsk(t, tr, "GET", "/phpmyadmin/themes/x.css", nil)
	if body != "file themes/x.css" || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/css") || res.ContentLength != int64(len(body)) {
		t.Error(body, res.Header)
	}
	if again, _ := pmaAsk(t, tr, "GET", "/phpmyadmin/themes/x.css", nil, "If-Modified-Since", res.Header.Get("Last-Modified")); again.StatusCode != 304 {
		t.Error(again.StatusCode)
	}
	if res, body := pmaAsk(t, tr, "HEAD", "/phpmyadmin/themes/x.css", nil); res.StatusCode != 200 || body != "" {
		t.Error(res.StatusCode, body)
	}
	if res, _ := pmaAsk(t, tr, "POST", "/phpmyadmin/themes/x.css", strings.NewReader("x")); res.StatusCode != 405 {
		t.Error(res.StatusCode)
	}
}

func TestPhpMyAdminLargeFiles(t *testing.T) {
	data := make([]byte, 5<<20+123)
	_, _ = rand.Read(data)
	tr := fakePMA(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Sum", fmt.Sprintf("%x", sha256.Sum256(b)))
		_, _ = w.Write(b)
	})
	res, body := pmaAsk(t, tr, "POST", "/phpmyadmin/index.php", bytes.NewReader(data), "X-Long", strings.Repeat("y", 70000))
	if res.Header.Get("X-Sum") != fmt.Sprintf("%x", sha256.Sum256(data)) || body != string(data) {
		t.Error("a large import or export is damaged")
	}
	r, _ := http.NewRequest("POST", "http://127.0.0.1/phpmyadmin/index.php", io.MultiReader(strings.NewReader("x")))
	r.ContentLength = -1
	if res, err := tr.RoundTrip(r); err != nil || res.StatusCode != 411 {
		t.Error(res, err)
	}
}

// Answers that are broken, endless or never come must not hold the panel up.
func TestPhpMyAdminBadAnswers(t *testing.T) {
	dir, err := os.MkdirTemp("", "pma")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	put(t, filepath.Join(dir, "phpmyadmin/index.php"), "")
	l, err := net.Listen("unix", filepath.Join(dir, "s"))
	if err != nil {
		t.Skip(err)
	}
	defer l.Close()
	send := make(chan func(net.Conn), 1)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go io.Copy(io.Discard, c)
			go func(f func(net.Conn)) { f(c) }(<-send)
		}
	}()
	tr := &phpmyadmin.Transport{Root: filepath.Join(dir, "phpmyadmin"), Socket: filepath.Join(dir, "s"), Wait: 400 * time.Millisecond}
	out := func(s string) func(net.Conn) {
		return func(c net.Conn) { _ = phpmyadmin.Write(c, phpmyadmin.Stdout, []byte(s)); c.Close() }
	}
	for name, f := range map[string]func(net.Conn){
		"nothing":    func(c net.Conn) { c.Close() },
		"silent":     func(net.Conn) {},
		"no headers": out("hello"),
		"bad status": out("Status: 99999 x\r\n\r\n"),
		"status 100": out("Status: 100 Continue\r\n\r\n"),
		"endless header": func(c net.Conn) {
			for phpmyadmin.Write(c, phpmyadmin.Stdout, []byte("X-A: "+strings.Repeat("a", 30000)+"\r\n")) == nil {
			}
		},
	} {
		send <- f
		r, _ := http.NewRequest("GET", "http://127.0.0.1/phpmyadmin/", nil)
		start := time.Now()
		if res, err := tr.RoundTrip(r); err == nil {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
		if time.Since(start) > 3*time.Second {
			t.Errorf("%s: waited %s", name, time.Since(start))
		}
	}
	send <- out("Content-Type: text/html\r\n\r\nhalf a page") // PHP dies halfway
	r, _ := http.NewRequest("GET", "http://127.0.0.1/phpmyadmin/", nil)
	res, err := tr.RoundTrip(r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(res.Body); err == nil {
		t.Error("half a page looks complete")
	}
	res.Body.Close()

	send <- func(net.Conn) {}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	start := time.Now()
	r, _ = http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1/phpmyadmin/", nil)
	if _, err := tr.RoundTrip(r); err == nil || time.Since(start) > 300*time.Millisecond {
		t.Error("a visitor who left still waits", err, time.Since(start))
	}
}

func TestPhpMyAdminIsOnItsOwn(t *testing.T) {
	conf := pmaPoolConf()
	for _, want := range []string{"user = hostq-pma\n", "group = hostq-pma\n", "listen.owner = root\n", "listen.group = root\n", "listen.mode = 0600\n", "pm = ondemand\n", "opcache.enable] = 0\n", "session.save_path] = " + pmaHome, "disable_functions"} {
		if !strings.Contains(conf, want) {
			t.Error("missing: " + want)
		}
	}
	if strings.Contains(conf, "www-data") || strings.Contains(pmaSnippet, "location") {
		t.Error("websites can reach phpMyAdmin")
	}
	if !strings.Contains(strings.ReplaceAll(text("../../install.sh"), "\r", ""), strings.TrimSpace(pmaSnippet)) || strings.Contains(text("../../install.sh"), "/phpmyadmin/(") {
		t.Error("the installer still lets Nginx serve phpMyAdmin")
	}
	a, _, _ := tuneServerForTest(t)
	put(t, onServer("/etc/nginx/snippets/hostq-pma.conf"), pmaSnippet)
	put(t, onServer("/etc/php/8.2/fpm/pool.d/"+pmaPoolName), conf)
	found := ""
	for _, u := range a.phpInUse() {
		found += fmt.Sprintf("%s:%v ", u.Version, u.Admin)
	}
	if found != "8.2:true 8.4:false " {
		t.Errorf("the PHP of phpMyAdmin would be switched off: %s", found)
	}
}
