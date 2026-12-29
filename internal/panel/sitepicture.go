package panel

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// The small picture of a website is its front page, drawn by the browser of the
// person who looks. The panel asks its own Nginx for the page, puts the styles and
// images into it and keeps that as one file. No browser runs on the server and no
// other server is asked.
//
// The page can hold anything, because the owner of the website writes it. So it is
// only ever sent with pictureRules: the browser runs no script of it, gives it no
// access to the panel, and loads nothing that is not inside the file.
const pictureRules = "sandbox; default-src 'none'; img-src data:; style-src 'unsafe-inline'; frame-ancestors 'self'; base-uri 'none'; form-action 'none'"

const (
	pictureKeep  = 12 * time.Hour
	pictureRetry = 10 * time.Minute // after a page that could not be drawn
	pictureTime  = 15 * time.Second
	pictureHTML  = 1 << 20
	pictureCSS   = 3 << 19 // all styles together
	pictureImage = 4 << 20 // one image, before it is made smaller
	pictureAll   = 900 << 10
	pictureCount = 30
	pictureWide  = 640 // pixels; the picture is shown much smaller
)

func (a *App) picturePath(domain string) string {
	return filepath.Join(a.cfg.DataDir, "pictures", domain+".gz")
}

func (a *App) dropPicture(domain string) { _ = os.Remove(a.picturePath(domain)) }

// sitePicture serves /site-picture. Every answer is a whole page, because it is
// shown in a frame: without a picture it is the letter of the website.
func (a *App) sitePicture(w http.ResponseWriter, r *http.Request) {
	site, ok := a.findSite(strings.ToLower(r.URL.Query().Get("domain")))
	if c, is := customerOf(r); is && ok {
		site, ok = a.customerSite(c, site.Domain)
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Security-Policy", pictureRules)
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Type", "text/html; charset=utf-8")
	page := []byte(nil)
	if site.Enabled {
		page = a.pictureOf(site)
	}
	if page == nil {
		fmt.Fprintf(w, `<!doctype html><body style="margin:0;height:100vh;display:grid;place-items:center;background:hsl(%d 48%% 38%%);color:#fff;font:700 360px system-ui,sans-serif">%s</body>`, site.HeroHue, html.EscapeString(site.HeroLetter))
		return
	}
	h.Set("Cache-Control", "private, max-age=3600")
	h.Del("Pragma")
	h.Set("Vary", "Accept-Encoding")
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		_, _ = w.Write(page)
		return
	}
	if z, err := gzip.NewReader(bytes.NewReader(page)); err == nil {
		_, _ = io.Copy(w, z)
	}
}

var pictureBusy = struct {
	sync.Mutex
	of map[string]chan struct{}
}{of: map[string]chan struct{}{}}

// pictureTurn keeps a list of many websites from asking them all at once.
var pictureTurn = make(chan struct{}, 2)

// pictureOf returns the stored picture, packed with gzip, or nil. An old one is
// shown while a new one is made. Only the first look waits.
func (a *App) pictureOf(site Site) []byte {
	path := a.picturePath(site.Domain)
	info, err := os.Stat(path)
	if err == nil {
		keep := pictureKeep
		if info.Size() == 0 {
			keep = pictureRetry
		}
		if time.Since(info.ModTime()) > keep {
			a.makePicture(site)
		}
	} else {
		select {
		case <-a.makePicture(site):
		case <-time.After(pictureTime):
		}
	}
	page, err := os.ReadFile(path)
	if err != nil || len(page) == 0 {
		return nil
	}
	return page
}

// makePicture returns a channel that closes when the picture is there.
func (a *App) makePicture(site Site) <-chan struct{} {
	pictureBusy.Lock()
	defer pictureBusy.Unlock()
	if done, ok := pictureBusy.of[site.Domain]; ok {
		return done
	}
	done := make(chan struct{})
	pictureBusy.of[site.Domain] = done
	go func() {
		defer func() {
			_ = recover() // a strange image must not stop the panel
			pictureBusy.Lock()
			delete(pictureBusy.of, site.Domain)
			pictureBusy.Unlock()
			close(done)
		}()
		pictureTurn <- struct{}{}
		defer func() { <-pictureTurn }()
		page, _ := a.drawPicture(site)
		path := a.picturePath(site.Domain)
		_ = os.MkdirAll(filepath.Dir(path), 0700)
		_ = system.WriteFileAtomic(path, page, 0600) // empty: there is nothing to show
	}()
	return done
}

// pictureAsker loads files of one website from this server.
type pictureAsker struct {
	client *http.Client
	hosts  map[string]bool
	left   int // bytes that images may still add
	images int
	css    int
	seen   map[string]string
}

var errElsewhere = errors.New("this address is not on this website")

// newPictureAsker may ask for the names of this website, and only this server.
func (a *App) newPictureAsker(domain string) *pictureAsker {
	p := &pictureAsker{hosts: map[string]bool{}, left: pictureAll, css: pictureCSS, seen: map[string]string{}}
	for _, h := range a.siteHosts(domain) {
		p.hosts[strings.ToLower(h)] = true
	}
	p.client = &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
				_, port, err := net.SplitHostPort(address)
				if err != nil || port != "80" && port != "443" {
					return nil, errElsewhere
				}
				return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", port))
			},
			// Nginx is on this machine, and the certificate is checked elsewhere.
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) > 4 || !p.hosts[strings.ToLower(r.URL.Hostname())] {
				return errElsewhere
			}
			return nil
		},
	}
	return p
}

func (a *App) drawPicture(site Site) ([]byte, error) {
	ctx, stop := context.WithTimeout(context.Background(), pictureTime)
	defer stop()
	p := a.newPictureAsker(site.Domain)
	defer p.client.CloseIdleConnections()
	scheme := "http"
	if site.SSL {
		scheme = "https"
	}
	at := &url.URL{Scheme: scheme, Host: site.Domain, Path: "/"}
	body, kind, at, err := p.get(ctx, at, pictureHTML)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(kind, "text/html") || len(bytes.TrimSpace(body)) == 0 {
		return nil, errors.New("the front page is not a page")
	}
	var out bytes.Buffer
	z := gzip.NewWriter(&out)
	_, _ = z.Write([]byte(p.inline(ctx, string(body), at)))
	_ = z.Close()
	return out.Bytes(), nil
}

func (p *pictureAsker) get(ctx context.Context, u *url.URL, max int64) (body []byte, kind string, at *url.URL, err error) {
	if u.Scheme != "http" && u.Scheme != "https" || !p.hosts[strings.ToLower(u.Hostname())] {
		return nil, "", nil, errElsewhere
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", nil, err
	}
	req.Header.Set("User-Agent", "hostQ")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, "", nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", nil, fmt.Errorf("error %d", resp.StatusCode)
	}
	body, err = io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err == nil && int64(len(body)) > max {
		err = errors.New("too large")
	}
	return body, strings.ToLower(resp.Header.Get("Content-Type")), resp.Request.URL, err
}

// These only make the picture good and small. What keeps the panel safe is
// pictureRules, not the search for tags.
var (
	picDropRe  = regexp.MustCompile(`(?is)<script\b.*?</script\s*>|<iframe\b.*?</iframe\s*>|<(?:video|object)\b.*?</(?:video|object)\s*>|<(?:base|meta\s+http-equiv)\b[^>]*>|<!--.*?-->`)
	picLinkRe  = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	picImgRe   = regexp.MustCompile(`(?is)<img\b[^>]*>`)
	picStyleRe = regexp.MustCompile(`(?is)</style`)
	picURLRe   = regexp.MustCompile(`(?i)url\(\s*(?:"([^"]*)"|'([^']*)'|&quot;(.*?)&quot;|&#0?39;(.*?)&#0?39;|([^)"'\s]+))\s*\)`)
	picImpRe   = regexp.MustCompile(`(?i)@import[^;]*;`)
	picFontRe  = regexp.MustCompile(`(?is)@font-face\s*\{[^}]*\}`)
	picAttrRe  = regexp.MustCompile(`(?is)\s([a-z][a-z0-9-]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
)

func tagAttrs(tag string) map[string]string {
	m := map[string]string{}
	for _, g := range picAttrRe.FindAllStringSubmatch(tag, -1) {
		if name := strings.ToLower(g[1]); m[name] == "" {
			m[name] = html.UnescapeString(g[2] + g[3] + g[4])
		}
	}
	return m
}

// inline makes one page that needs nothing else.
func (p *pictureAsker) inline(ctx context.Context, page string, at *url.URL) string {
	page = picDropRe.ReplaceAllString(page, "")
	page = picLinkRe.ReplaceAllStringFunc(page, func(tag string) string {
		attr := tagAttrs(tag)
		if !strings.Contains(strings.ToLower(attr["rel"]), "stylesheet") || strings.EqualFold(attr["media"], "print") && attr["onload"] == "" {
			return ""
		}
		u, err := at.Parse(attr["href"])
		if err != nil {
			return ""
		}
		css, _, from, err := p.get(ctx, u, int64(p.css))
		if err != nil {
			return ""
		}
		p.css -= len(css)
		text := picFontRe.ReplaceAllString(picImpRe.ReplaceAllString(string(css), ""), "")
		text = picStyleRe.ReplaceAllString(p.urls(ctx, text, from), "")
		if media := attr["media"]; media != "" && !strings.EqualFold(media, "print") {
			return `<style media="` + html.EscapeString(media) + `">` + text + `</style>`
		}
		return "<style>" + text + "</style>"
	})
	page = picImgRe.ReplaceAllStringFunc(page, func(tag string) string {
		attr := tagAttrs(tag)
		src := attr["src"]
		for _, lazy := range []string{"data-src", "data-lazy-src", "data-original"} {
			if attr[lazy] != "" {
				src = attr[lazy]
			}
		}
		out := "<img"
		for _, keep := range []string{"class", "id", "style", "width", "height", "alt"} {
			if v, ok := attr[keep]; ok {
				out += " " + keep + `="` + html.EscapeString(v) + `"`
			}
		}
		return out + ` src="` + p.image(ctx, src, at) + `">`
	})
	page = p.urls(ctx, page, at) // backgrounds in style="…" and <style>
	// Some themes fade the page in with a script.
	return "<!doctype html><style>html{background:#fff;overflow:hidden!important}body{opacity:1!important;visibility:visible!important}</style>" + page
}

func (p *pictureAsker) urls(ctx context.Context, text string, at *url.URL) string {
	return picURLRe.ReplaceAllStringFunc(text, func(m string) string {
		g := picURLRe.FindStringSubmatch(m)
		ref := html.UnescapeString(g[1] + g[2] + g[3] + g[4] + g[5])
		if strings.HasPrefix(ref, "data:") || strings.HasPrefix(ref, "#") {
			return m
		}
		return "url(" + p.image(ctx, ref, at) + ")"
	})
}

const noImage = "data:,"

// image returns an image as text that can stand in the page itself.
func (p *pictureAsker) image(ctx context.Context, ref string, at *url.URL) string {
	if strings.HasPrefix(ref, "data:image/") {
		return html.EscapeString(ref)
	}
	u, err := at.Parse(strings.TrimSpace(ref))
	if err != nil || ref == "" {
		return noImage
	}
	u.Fragment = ""
	if known, ok := p.seen[u.String()]; ok {
		return known
	}
	p.seen[u.String()] = noImage
	if p.images >= pictureCount || p.left <= 0 {
		return noImage
	}
	p.images++
	body, kind, _, err := p.get(ctx, u, pictureImage)
	if err != nil || !strings.HasPrefix(kind, "image/") {
		return noImage
	}
	kind = strings.TrimSpace(strings.SplitN(kind, ";", 2)[0])
	body, kind = smallerImage(body, kind)
	if len(body) > p.left || !regexp.MustCompile(`^image/[a-z0-9.+-]+$`).MatchString(kind) {
		return noImage
	}
	p.left -= len(body)
	p.seen[u.String()] = "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(body)
	return p.seen[u.String()]
}

// smallerImage shrinks what Go can read. Others stay as they are.
func smallerImage(body []byte, kind string) ([]byte, string) {
	if len(body) < 30<<10 {
		return body, kind
	}
	size, _, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil || size.Width < 1 || size.Height < 1 || size.Width*size.Height > 8<<20 {
		return body, kind
	}
	src, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return body, kind
	}
	step := (size.Width + pictureWide - 1) / pictureWide
	b := src.Bounds()
	w, h := (b.Dx()+step-1)/step, (b.Dy()+step-1)/step
	dst, solid := image.NewNRGBA(image.Rect(0, 0, w, h)), true
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			// Four points of each square are enough at this size.
			var sum [4]uint32
			for i := 0; i < 4; i++ {
				px, py := b.Min.X+x*step+(i&1)*step/2, b.Min.Y+y*step+(i>>1)*step/2
				if px >= b.Max.X {
					px = b.Max.X - 1
				}
				if py >= b.Max.Y {
					py = b.Max.Y - 1
				}
				r, g, bl, al := src.At(px, py).RGBA()
				sum[0], sum[1], sum[2], sum[3] = sum[0]+r, sum[1]+g, sum[2]+bl, sum[3]+al
			}
			c := color.RGBA64{uint16(sum[0] / 4), uint16(sum[1] / 4), uint16(sum[2] / 4), uint16(sum[3] / 4)}
			solid = solid && c.A > 0xfe00
			dst.Set(x, y, c)
		}
	}
	var out bytes.Buffer
	if solid {
		kind, err = "image/jpeg", jpeg.Encode(&out, dst, &jpeg.Options{Quality: 65})
	} else {
		kind, err = "image/png", png.Encode(&out, dst)
	}
	if err != nil {
		return body, kind
	}
	return out.Bytes(), kind
}
