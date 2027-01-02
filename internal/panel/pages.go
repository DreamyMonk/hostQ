package panel

import (
	"html/template"
	"net/http"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/ui"
)

func parsePages() (*template.Template, error) {
	return ui.Parse(template.FuncMap{
		"has":        system.Has,
		"missing":    missingProgram,
		"svcicon":    serviceIcon,
		"humanBytes": humanSize,
		"asroot":     distro.AsRoot,
		"ago":        ago,
		"sentence":   sentence,
	})
}

const contentRules = "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'; object-src 'none'; script-src "

func setScriptRule(w http.ResponseWriter, source string) {
	w.Header().Set("Content-Security-Policy", contentRules+source)
}

func (a *App) writePage(w http.ResponseWriter, data map[string]any) error {
	if v := data["View"]; v != "login" && v != "updating" {
		data["Nav"] = buildNav(data)
	}
	nonce := randomToken()
	page, err := ui.Render(a.tpl, data, nonce)
	if err != nil {
		return err
	}
	setScriptRule(w, "'nonce-"+nonce+"'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(page)
	return nil
}
