// Package ui holds what people see of hostQ: the pages (templates), the styles and
// scripts (static) and the icons. It knows nothing about servers or websites.
//
// A new page is a file in templates with a {{define}} of its own, and a line in
// layout.html. There is no build step: the files become part of the program.
package ui

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"fmt"
	"html/template"
	"io/fs"
	"regexp"
	"strings"
	"time"
)

//go:embed templates static
var files embed.FS

// The browser runs only the scripts that carry the secret number of the page
// (Content-Security-Policy). Text that somebody smuggles into a page, such as a
// file name with a script in it, does not know it.

// pageMark stands for that number in the templates. It is never sent, and it
// changes with every start of the panel, so no text can contain it.
var pageMark = newMark()

func newMark() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		panic("no random numbers: " + err.Error())
	}
	return "mark" + hex.EncodeToString(buf)
}

// data-keep marks a script that only defines functions, see replacePage in jobs.js.
var scriptTagRe = regexp.MustCompile(`<script( data-keep| src=[^>]*)?>`)

// eachTemplate goes through the files in a fixed order.
func eachTemplate(do func(name, text string) error) error {
	return fs.WalkDir(files, "templates", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := files.ReadFile(path)
		if err != nil {
			return err
		}
		return do(strings.TrimPrefix(path, "templates/"), string(data))
	})
}

// Source is the text of all templates, for tests.
func Source() string {
	var all strings.Builder
	_ = eachTemplate(func(_, text string) error { all.WriteString(text); return nil })
	return all.String()
}

// Parse reads every page. extra are the functions that need to know the server.
func Parse(extra template.FuncMap) (*template.Template, error) {
	pages := template.New("hostq").Funcs(template.FuncMap{
		"now":       time.Now,
		"add":       func(a, b int) int { return a + b },
		"icon":      Icon,
		"tico":      ToolIcon,
		"asset":     assetURL,
		"hasPrefix": strings.HasPrefix,
		"dict": func(kv ...interface{}) map[string]interface{} {
			m := map[string]interface{}{}
			for i := 0; i+1 < len(kv); i += 2 {
				m[fmt.Sprint(kv[i])] = kv[i+1]
			}
			return m
		},
	}).Funcs(extra)
	err := eachTemplate(func(name, text string) error {
		_, err := pages.New(name).Parse(scriptTagRe.ReplaceAllString(text, `<script nonce="`+pageMark+`"$1>`))
		return err
	})
	return pages, err
}

// Render makes one page. Its scripts carry nonce, which the caller also names in
// the Content-Security-Policy.
func Render(pages *template.Template, data map[string]any, nonce string) ([]byte, error) {
	var page bytes.Buffer
	if err := pages.ExecuteTemplate(&page, "layout", data); err != nil {
		return nil, err
	}
	return bytes.ReplaceAll(page.Bytes(), []byte(pageMark), []byte(nonce)), nil
}
