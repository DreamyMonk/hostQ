package panel

import (
	"fmt"
	"html/template"
	"strings"
	"time"
)

// templateFuncs are the helpers every page template can call.
func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"now":     time.Now,
		"add":     func(a, b int) int { return a + b },
		"icon":    icon,
		"tico":    toolIcon,
		"has":     hasString,
		"missing": missingProgram,
		"svcicon": serviceIcon,
		"hasPrefix": func(s, prefix string) bool {
			return strings.HasPrefix(s, prefix)
		},
		"humanBytes": humanSize,
		"dict": func(kv ...interface{}) map[string]interface{} {
			m := map[string]interface{}{}
			for i := 0; i+1 < len(kv); i += 2 {
				m[fmt.Sprint(kv[i])] = kv[i+1]
			}
			return m
		},
	}
}
