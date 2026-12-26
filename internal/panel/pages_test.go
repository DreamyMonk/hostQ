package panel

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/ui"
	"github.com/DreamyMonk/hostQ/internal/web"
)

func TestSharedFilesAreCached(t *testing.T) {
	a := updateTestApp(t)
	w := httptest.NewRecorder()
	a.monitoring(w, httptest.NewRequest("GET", "/monitoring", nil))
	page := w.Body.String()
	script := regexp.MustCompile(`/assets/\w+/panel\.js`).FindString(page)
	for _, address := range []string{ui.StyleURL(), script} {
		if address == "" || strings.Count(page, address) != 1 {
			t.Errorf("%q is on the page %d times", address, strings.Count(page, address))
		}
	}
	h := web.Gzip(securityHeaders(http.HandlerFunc(ui.ServeAsset)))
	get := func(path string, head ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		for i := 0; i < len(head); i += 2 {
			r.Header.Set(head[i], head[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	code := get(script).Body.String()
	for _, fn := range []string{"function toast(", "function openPalette(", "hqActions", "function follow(", "'X-HostQ-Job'", "function hqConfirm("} {
		if !strings.Contains(code, fn) || strings.Contains(page, fn) {
			t.Errorf("%s is not in the shared file only", fn)
		}
	}
	w = get(ui.StyleURL(), "Accept-Encoding", "gzip")
	if w.Code != 200 || w.Header().Get("Content-Encoding") != "gzip" || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") || w.Body.Len() > 20000 {
		t.Error(w.Code, w.Header(), w.Body.Len())
	}
	if again := get(ui.StyleURL(), "Accept-Encoding", "gzip", "If-None-Match", w.Header().Get("ETag")); again.Code != 304 {
		t.Error(again.Code)
	}
	if old := get("/assets/0000/panel.css"); old.Code != 200 || strings.Contains(old.Header().Get("Cache-Control"), "immutable") {
		t.Error("a page from before an update must get the styles, and not keep them")
	}
	if get("/assets/x/other.css").Code != 404 {
		t.Error("unknown files must not be found")
	}
}
