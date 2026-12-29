package panel

import (
	"bytes"
	"compress/gzip"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

type fakeWeb func(*http.Request) (int, string, []byte)

func (f fakeWeb) RoundTrip(r *http.Request) (*http.Response, error) {
	code, kind, body := f(r)
	h := http.Header{"Content-Type": {kind}}
	if code == http.StatusFound {
		h = http.Header{"Location": {string(body)}}
	}
	return &http.Response{StatusCode: code, Header: h, Body: io.NopCloser(bytes.NewReader(body)), Request: r}, nil
}

// The picture is one page that needs nothing else, and only the website's own names
// are asked for it.
func TestPictureHoldsEverythingItself(t *testing.T) {
	a := siteTestApp(t)
	var big bytes.Buffer
	img, noise := image.NewNRGBA(image.Rect(0, 0, 1200, 700)), rand.New(rand.NewSource(1))
	for i := range img.Pix {
		img.Pix[i] = byte(noise.Intn(256)) // hard to pack, so the file is large
	}
	for y := 0; y < 700; y++ {
		for x := 0; x < 1200; x++ {
			c := img.NRGBAAt(x, y)
			img.SetNRGBA(x, y, color.NRGBA{c.R, c.G, c.B, 255})
		}
	}
	if err := png.Encode(&big, img); err != nil {
		t.Fatal(err)
	}
	asked := map[string]int{}
	p := a.newPictureAsker("shop.com")
	p.client.Transport = fakeWeb(func(r *http.Request) (int, string, []byte) {
		asked[r.URL.String()]++
		switch r.URL.String() {
		case "https://shop.com/look/a.css":
			return 200, "text/css", []byte(`@import "https://fonts.test/x.css"; @font-face{src:url(f.woff2)} body{background:url("../sea.png")} i{background:url(https://spy.test/i.png)}`)
		case "https://shop.com/sea.png":
			return 200, "image/png", big.Bytes()
		case "https://www.shop.com/logo.svg":
			return 200, "image/svg+xml; charset=utf-8", []byte("<svg/>")
		case "https://shop.com/away.png":
			return http.StatusFound, "", []byte("https://spy.test/pixel.png")
		case "https://shop.com/odd.png":
			return 200, "text/html", []byte("no image")
		}
		return 404, "text/html", nil
	})
	at, _ := url.Parse("https://shop.com/")
	out := p.inline(context.Background(), `<html><head><base href="https://spy.test/"><meta http-equiv="refresh" content="0;url=https://spy.test/">
<link rel='stylesheet' href='/look/a.css' media="screen"><link rel="stylesheet" href="https://spy.test/b.css"><link rel="icon" href="/icon.png">
<script>bad()</script></head><body style="background:url(&quot;/sea.png&quot;)"><iframe src="https://spy.test/"></iframe>
<img onerror="bad()" class="logo" src="https://www.shop.com/logo.svg"><img src="data:," data-src="/sea.png" srcset="https://spy.test/2x.png 2x">
<img src="/away.png"><img src="/odd.png"><img src="http://127.0.0.1:8090/account"><p>Fresh bread</p></body></html>`, at)
	for address := range asked {
		if u, _ := url.Parse(address); u.Hostname() != "shop.com" && u.Hostname() != "www.shop.com" {
			t.Errorf("asked %s", address)
		}
	}
	if asked["https://shop.com/sea.png"] != 1 {
		t.Errorf("one image was loaded %d times", asked["https://shop.com/sea.png"])
	}
	if strings.Contains(out, "spy.test") || strings.Contains(out, "fonts.test") || strings.Contains(out, "bad()") || regexp.MustCompile(`(?i)<(script|iframe|link|base|meta)`).MatchString(out) {
		t.Errorf("the picture still holds what it must not:\n%.900s", out)
	}
	for _, want := range []string{"Fresh bread", `<style media="screen">`, `class="logo"`, "data:image/svg+xml;base64,", "url(data:image/jpeg;base64,"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is missing", want)
		}
	}
	if len(out) > pictureAll*4/3 || strings.Contains(out, "image/png") {
		t.Errorf("large images stay large: %d bytes", len(out))
	}
	// Another port of this server is another program.
	if _, err := a.newPictureAsker("shop.com").client.Get("http://shop.com:8090/"); err == nil || !strings.Contains(err.Error(), errElsewhere.Error()) {
		t.Errorf("port 8090: %v", err)
	}
}

func TestPictureIsShownSafely(t *testing.T) {
	a, c := toolsApp(t)
	listTestSites(a)
	store := func(domain, page string) {
		var b bytes.Buffer
		if page != "" {
			z := gzip.NewWriter(&b)
			_, _ = z.Write([]byte(page))
			_ = z.Close()
		}
		put(t, a.picturePath(domain), b.String())
	}
	store("mine.com", "<script>bad()</script>front page")
	store("other.com", "secret of other.com")
	anna := a.signedSession(c.Username, a.customerTag(c))
	w, admin := ask(a, anna, "GET", "/site-picture?domain=mine.com", nil)
	h := w.Header()
	if admin || w.Code != 200 || !strings.Contains(w.Body.String(), "front page") {
		t.Fatalf("%d %q", w.Code, w.Body.String())
	}
	// These rules are what keeps a page of a customer away from the panel.
	rules := h.Get("Content-Security-Policy")
	if !strings.HasPrefix(rules, "sandbox;") || strings.Contains(rules, "allow-") || strings.Contains(rules, "script-src") || !strings.Contains(rules, "default-src 'none'") || h.Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Errorf("rules: %v", h)
	}
	for _, d := range []string{"other.com", "unknown.com", "../users", ""} {
		if w, _ := ask(a, anna, "GET", "/site-picture?domain="+url.QueryEscape(d), nil); w.Code != 404 || strings.Contains(w.Body.String(), "secret") {
			t.Errorf("%q: %d %s", d, w.Code, w.Body.String())
		}
	}
	// Without a picture there is the letter.
	store("mine.com", "")
	list := a.listSites()
	list[0].HeroLetter = "M"
	a.cache.set("sites", list, time.Hour)
	if w, _ := ask(a, anna, "GET", "/site-picture?domain=mine.com", nil); w.Code != 200 || !strings.Contains(w.Body.String(), ">M</body>") || w.Header().Get("Content-Security-Policy") != rules {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
	a.dropPicture("mine.com")
	if _, err := os.Stat(filepath.Join(a.cfg.DataDir, "pictures", "mine.com.gz")); !os.IsNotExist(err) {
		t.Errorf("the picture is still there: %v", err)
	}
}

func TestHealthRows(t *testing.T) {
	now := time.Now()
	for n, want := range map[int]string{wpAsking: "info", wpSilent: "info", 0: "ok", 3: "warn"} {
		if r := updatesRow(n); r.Level != want || r.Wait != (n == wpAsking) || (r.Tab != "") != (n == 3 || n == wpSilent) {
			t.Errorf("%d updates: %+v", n, r)
		}
	}
	if r := malwareRow(nil, now); r.Level != "info" || r.Label != "Scan" {
		t.Errorf("never scanned: %+v", r)
	}
	s := SiteSummary{Rows: []HealthRow{{Level: "ok"}, {Level: "info"}, {Level: "warn"}, {Level: "bad"}}}
	if s.Attention() != 2 {
		t.Errorf("%d need attention", s.Attention())
	}
}

// go.js changes pages without loading everything. It has to know which addresses are
// pages, and must leave everything else to the browser.
func TestPagesThatOpenInPlace(t *testing.T) {
	src := readFile(t, "../ui/static/go.js")
	m := regexp.MustCompile(`var hqPages=/(.+)/;`).FindStringSubmatch(src)
	if m == nil {
		t.Fatal("go.js has no list of pages")
	}
	pages := regexp.MustCompile(m[1])
	groups := append(adminNav(1, 1), append(siteNav("a.com", true, true), customerNav()...)...)
	for _, g := range groups {
		for _, i := range g.Items {
			if u, _ := url.Parse(i.Href); !pages.MatchString(u.Path) {
				t.Errorf("%s loads the whole panel", i.Href)
			}
		}
	}
	for _, p := range []string{"/logout", "/login", "/pma-login", "/phpmyadmin", "/site-picture", "/site-action", "/site-tool", "/api/job", "/assets/panel.js"} {
		if pages.MatchString(p) {
			t.Errorf("%s is not a page", p)
		}
	}
	routes := readFile(t, "routes.go")
	for _, p := range strings.Split(regexp.MustCompile(`[()^$?\\]`).ReplaceAllString(strings.Replace(m[1], `(\/add)?`, "", 1), ""), "|") {
		if p = "/" + strings.Trim(p, "/"); !strings.Contains(routes, `"`+p+`", app.requireAuth`) {
			t.Errorf("%s does not exist", p)
		}
	}
}
