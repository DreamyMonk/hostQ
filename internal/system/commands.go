// Package system has the small tools for the files and commands of the server that
// everything else builds on.
package system

import (
	"errors"
	"regexp"
	"strings"
)

// AptWait makes apt wait while another program, such as Ubuntu's own automatic
// updates, installs something. By default it gives up at once.
const AptWait = "DPkg::Lock::Timeout=600"

// Tail keeps the last n bytes, where the output of a command tells what went wrong.
func Tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return "…" + s[len(s)-n:]
}

// Shorten keeps the first n bytes.
func Shorten(s string, n int) string {
	if len(s) > n {
		return strings.ToValidUTF8(s[:n], "") + " …"
	}
	return s
}

// CommandError prefers what a command printed over its bare exit status.
func CommandError(out []byte, err error) error {
	if s := strings.TrimSpace(Tail(string(out), 400)); s != "" {
		return errors.New(s)
	}
	return err
}

// FirstMatch returns what the first group of expr finds in text.
func FirstMatch(text, expr string) string {
	match := regexp.MustCompile(expr).FindStringSubmatch(text)
	if len(match) > 1 {
		return strings.TrimSpace(match[1])
	}
	return ""
}
