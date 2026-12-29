package ui

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// The styles and scripts that every page shares are files of their own, which
// browsers keep. Their address holds a fingerprint of the content, so a new
// version of hostQ is picked up at once.

type asset struct {
	name, mime string
	body, gz   []byte
	etag       string
}

func newAsset(name, mime, body string) *asset {
	sum := sha256.Sum256([]byte(body))
	var z bytes.Buffer
	gz, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
	_, _ = gz.Write([]byte(body))
	_ = gz.Close()
	return &asset{name: name, mime: mime, body: []byte(body), gz: z.Bytes(), etag: hex.EncodeToString(sum[:8])}
}

func (p *asset) url() string { return "/assets/" + p.etag + "/" + p.name }

var assets = []*asset{
	newAsset("panel.css", "text/css; charset=utf-8", strings.TrimSpace(static("panel.css"))),
	newAsset("panel.js", "text/javascript; charset=utf-8", script("frame.js", "page.js", "jobs.js", "go.js")),
}

// static reads a file that is part of the program.
func static(name string) string {
	data, err := files.ReadFile("static/" + name)
	if err != nil {
		panic(err)
	}
	return string(data)
}

var scriptIconRe = regexp.MustCompile(`\{\{icon "(\w+)"\}\}`)

// script joins the shared scripts to one file. {{icon "name"}} works in them too.
func script(names ...string) string {
	code := ""
	for _, name := range names {
		code += "\n" + scriptIconRe.ReplaceAllStringFunc(static(name), func(s string) string {
			return lucideIcons[scriptIconRe.FindStringSubmatch(s)[1]]
		})
	}
	return code
}

// assetURL is the address of panel.css or panel.js.
func assetURL(name string) string {
	for _, f := range assets {
		if f.name == name {
			return f.url()
		}
	}
	return ""
}

// StyleURL is the address of the stylesheet, for a page without a template.
func StyleURL() string { return assetURL("panel.css") }

// ServeAsset needs no login: the sign-in page uses these files, and they hold
// nothing about the server.
func ServeAsset(w http.ResponseWriter, r *http.Request) {
	for _, f := range assets {
		if !strings.HasSuffix(r.URL.Path, "/"+f.name) {
			continue
		}
		h := w.Header()
		h.Del("Pragma")
		h.Set("Content-Type", f.mime)
		h.Set("Vary", "Accept-Encoding")
		h.Set("Cache-Control", "no-cache") // a page from before an update
		if r.URL.Path == f.url() {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		body, tag := f.body, `"`+f.etag+`"`
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			body, tag = f.gz, `"`+f.etag+`-gz"`
			h.Set("Content-Encoding", "gzip")
		}
		h.Set("ETag", tag)
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
		return
	}
	http.NotFound(w, r)
}
