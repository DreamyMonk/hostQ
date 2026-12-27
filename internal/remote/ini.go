package remote

import (
	"errors"
	"sort"
	"strings"
)

type iniSection struct {
	name  string
	lines []string
}

func parseINI(text string) []iniSection {
	var out []iniSection
	cur := iniSection{} // preamble (comments) before the first section
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			out = append(out, cur)
			cur = iniSection{name: strings.TrimSpace(t[1 : len(t)-1])}
			continue
		}
		if t != "" {
			cur.lines = append(cur.lines, line)
		}
	}
	return append(out, cur)
}

func renderINI(secs []iniSection) string {
	var b strings.Builder
	for _, s := range secs {
		if s.name == "" {
			for _, l := range s.lines {
				b.WriteString(l + "\n")
			}
			continue
		}
		b.WriteString("[" + s.name + "]\n")
		for _, l := range s.lines {
			b.WriteString(l + "\n")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// SetINISection replaces (or appends) one section. kv is written in key order.
func SetINISection(text, name string, kv map[string]string) string {
	secs := parseINI(text)
	keys := make([]string, 0, len(kv))
	for k := range kv {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, k := range keys {
		lines = append(lines, k+" = "+kv[k])
	}
	out := []iniSection{}
	done := false
	for _, s := range secs {
		if s.name == name {
			if !done {
				out = append(out, iniSection{name: name, lines: lines})
				done = true
			}
			continue
		}
		out = append(out, s)
	}
	if !done {
		out = append(out, iniSection{name: name, lines: lines})
	}
	return renderINI(out)
}

func RemoveINISection(text, name string) string {
	out := []iniSection{}
	for _, s := range parseINI(text) {
		if s.name != name {
			out = append(out, s)
		}
	}
	return renderINI(out)
}

// noNewline guards every value we write into rclone.conf.
func noNewline(vals ...string) error {
	for _, v := range vals {
		if strings.ContainsAny(v, "\r\n") {
			return errors.New("values must be on one line")
		}
	}
	return nil
}
