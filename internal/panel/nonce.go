package panel

import (
	"bytes"
	"html/template"
	"net/http"
	"regexp"
)

// The browser runs only the scripts that carry the secret number of the page
// (Content-Security-Policy). Text that somebody smuggles into a page, such as a
// file name with a script in it, does not know it.

// pageMark stands for that number in the templates. It is never sent, and it
// changes with every start of the panel, so no text can contain it.
var pageMark = "mark" + randomToken()

// data-keep marks a script that only defines functions, see replacePage in panel.js.
var scriptTagRe = regexp.MustCompile(`<script( data-keep)?>`)

func parsePages() (*template.Template, error) {
	buildAssets()
	return template.New("hostq").Funcs(templateFuncs()).Parse(scriptTagRe.ReplaceAllString(pageTemplates, `<script nonce="`+pageMark+`"$1>`))
}

const contentRules = "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'; object-src 'none'; script-src "

func setScriptRule(w http.ResponseWriter, source string) {
	w.Header().Set("Content-Security-Policy", contentRules+source)
}

func (a *App) writePage(w http.ResponseWriter, data map[string]any) error {
	if v := data["View"]; v != "login" && v != "updating" {
		data["Nav"] = buildNav(data)
	}
	var page bytes.Buffer
	if err := a.tpl.ExecuteTemplate(&page, "layout", data); err != nil {
		return err
	}
	nonce := randomToken()
	setScriptRule(w, "'nonce-"+nonce+"'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(bytes.ReplaceAll(page.Bytes(), []byte(pageMark), []byte(nonce)))
	return nil
}
