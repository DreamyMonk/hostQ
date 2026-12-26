package panel

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// The styles and scripts that every page shares are files of their own, which
// browsers keep. Their address holds a fingerprint of the content, so a new
// version of hostQ is picked up at once.

type panelAsset struct {
	name, mime string
	body, gz   []byte
	etag       string
}

func newAsset(name, mime, body string) *panelAsset {
	sum := sha256.Sum256([]byte(body))
	var z bytes.Buffer
	gz, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
	_, _ = gz.Write([]byte(body))
	_ = gz.Close()
	return &panelAsset{name: name, mime: mime, body: []byte(body), gz: z.Bytes(), etag: hex.EncodeToString(sum[:8])}
}

func (p *panelAsset) url() string { return "/assets/" + p.etag + "/" + p.name }

var (
	sharedStyleRe  = regexp.MustCompile(`(?s)\{\{define "styles"\}\}<style>(.*?)</style>`)
	sharedScriptRe = regexp.MustCompile(`(?s)<script data-shared>(.*?)</script>`)
	sharedIconRe   = regexp.MustCompile(`\{\{icon "(\w+)"\}\}`)

	assetsOnce          sync.Once
	styleFile, codeFile *panelAsset
	pageTemplates       string // uiTemplates without the shared parts
)

func buildAssets() {
	assetsOnce.Do(func() {
		styleFile = newAsset("panel.css", "text/css; charset=utf-8", strings.TrimSpace(sharedStyleRe.FindStringSubmatch(uiTemplates)[1]))
		code := ""
		for _, m := range sharedScriptRe.FindAllStringSubmatch(uiTemplates, -1) {
			code += sharedIconRe.ReplaceAllStringFunc(m[1], func(s string) string { return lucideIcons[sharedIconRe.FindStringSubmatch(s)[1]] })
		}
		codeFile = newAsset("panel.js", "text/javascript; charset=utf-8", code)
		page := strings.Replace(uiTemplates, sharedStyleRe.FindString(uiTemplates), `{{define "styles"}}<link rel="stylesheet" href="`+styleFile.url()+`">`, 1)
		first := true
		pageTemplates = sharedScriptRe.ReplaceAllStringFunc(page, func(string) string {
			if !first {
				return "" // all of them are in the one file
			}
			first = false
			return `<script nonce="` + pageMark + `" src="` + codeFile.url() + `"></script>`
		})
	})
}

// serveAsset needs no login: the sign-in page uses these files, and they hold
// nothing about the server.
func serveAsset(w http.ResponseWriter, r *http.Request) {
	buildAssets()
	for _, f := range []*panelAsset{styleFile, codeFile} {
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
