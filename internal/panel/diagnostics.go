package panel

import (
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// Diagnostics are made on this server, shown on this page, and go nowhere by
// themselves. An administrator can copy them into a bug report. scrubber takes
// out everything that identifies the server, its websites or its people.

var (
	scrubPEM     = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]+-----.*?(?:-----END [A-Z0-9 ]+-----|$)`)
	scrubHeader  = regexp.MustCompile(`(?im)\b((?:set-)?cookie|(?:proxy-)?authorization|x-[a-z-]*(?:key|token)[a-z-]*)(["']?\s*[:=]\s*)[^\r\n]+`)
	scrubPair    = regexp.MustCompile(`(?i)([\w-]*(?:pass(?:word|wd|phrase)?|pwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|credential|session|signature|salt|nonce)[\w-]*["'\]]*\s*(?:=>|[:=,])\s*)("[^"\r\n]*"|'[^'\r\n]*'|[^\s,;&"'<>)]+)`)
	scrubSQLPass = regexp.MustCompile(`(?i)(identified\s+by\s+)('[^']*'|"[^"]*"|\S+)`)
	scrubBearer  = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{8,}`)
	scrubJWT     = regexp.MustCompile(`\beyJ[\w-]+(?:\.[\w-]+)*`)
	scrubURLUser = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)[^/\s@]+@`)
	scrubQuery   = regexp.MustCompile(`(\?)[^\s"'<>]+`)
	scrubEmail   = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*`)
	scrubIPv4    = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	scrubIPv6    = regexp.MustCompile(`[0-9A-Fa-f]*:[0-9A-Fa-f:.]*:[0-9A-Fa-f:.]*(?:%\w+)?`)
	scrubPath    = regexp.MustCompile(`(/(?:var/www|home|srv|sites|backups/hostq/sites)/)[^/\s"':,;)]+`)
	scrubDB      = regexp.MustCompile(`\bhostq_[A-Za-z0-9_]+`)
	scrubName    = regexp.MustCompile(`(?i)\b(?:[a-z0-9_](?:[a-z0-9_-]*[a-z0-9])?\.)+(?:xn--[a-z0-9-]+|[a-z]{2,24})\b\.?`)
	scrubLong    = regexp.MustCompile(`[A-Za-z0-9_+/=-]{20,}`)
	scrubUser    = regexp.MustCompile(`(?i)\b(user(?:name)?|login|customer|by)(["']?\s*[:=]?\s+|["']?[:=])("[^"\r\n]*"|'[^'\r\n]*'|[A-Za-z0-9._-]+)`)
	fileNameRe   = regexp.MustCompile(`(?i)^(?:php\d\.\d-fpm\.(?:service|sock|conf|log)|[a-z0-9_@-]+\.(?:go|php|conf|service|socket|sock|timer|log|json|sh|gz|sql|js|css|html|ini|crt|pem|key|txt|lock|deb|slice|mount|target))$`)
	hasDigitRe   = regexp.MustCompile(`\d`)
	hasLetterRe  = regexp.MustCompile(`[A-Za-z]`)
)

// scrub removes secrets, addresses and names from text. known are names this
// server uses: websites, the panel's address, the host name and customers.
func scrub(text string, known []string) string {
	text = scrubPEM.ReplaceAllString(text, "[key]")
	text = scrubURLUser.ReplaceAllString(text, "${1}[login]@")
	text = scrubHeader.ReplaceAllString(text, "${1}${2}[hidden]")
	text = scrubSQLPass.ReplaceAllString(text, "${1}[hidden]")
	text = scrubPair.ReplaceAllString(text, "${1}[hidden]")
	text = scrubBearer.ReplaceAllString(text, "${1} [hidden]")
	text = scrubJWT.ReplaceAllString(text, "[hidden]")
	text = scrubQuery.ReplaceAllString(text, "${1}[hidden]")
	text = scrubEmail.ReplaceAllString(text, "[email]")
	// Longer names first, so that a part of one does not stay behind.
	names := append([]string{}, known...)
	sort.Slice(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	for _, n := range names {
		if n = strings.TrimSpace(n); len(n) > 2 {
			text = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(n)).ReplaceAllString(text, "[name]")
		}
	}
	text = scrubPath.ReplaceAllString(text, "${1}[site]")
	text = scrubDB.ReplaceAllString(text, "[database]")
	text = scrubIPv4.ReplaceAllStringFunc(text, func(s string) string {
		if s == "127.0.0.1" || s == "0.0.0.0" {
			return s
		}
		return "[ip]"
	})
	text = scrubIPv6.ReplaceAllStringFunc(text, func(s string) string {
		addr := strings.Trim(strings.SplitN(s, "%", 2)[0], ".")
		for _, try := range []string{addr, strings.TrimSuffix(addr, ":")} {
			if ip := net.ParseIP(try); ip != nil && !ip.IsLoopback() && !ip.IsUnspecified() {
				return "[ip]"
			}
		}
		return s
	})
	text = scrubName.ReplaceAllStringFunc(text, func(s string) string {
		if fileNameRe.MatchString(s) {
			return s
		}
		return "[domain]"
	})
	text = scrubUser.ReplaceAllString(text, "${1}${2}[user]")
	return scrubLong.ReplaceAllStringFunc(text, func(s string) string {
		if hasDigitRe.MatchString(s) && hasLetterRe.MatchString(s) && !strings.Contains(s, "/") || len(s) >= 40 {
			return "[hidden]"
		}
		return s
	})
}

// knownNames lists the names on this server that a log could repeat.
func (a *App) knownNames() []string {
	names := []string{a.systemStats().Hostname, a.loadPanelHostState().Hostname}
	for _, s := range a.listSites() {
		names = append(names, s.Domain, strings.ReplaceAll(s.Domain, ".", "_"))
		names = append(names, a.loadAliases(s.Domain)...)
	}
	list, _ := a.readCustomers()
	for _, c := range list {
		names = append(names, c.Username)
	}
	return names
}

var troubleRe = regexp.MustCompile(`(?i)error|panic|fatal|fail|refused|denied|goroutine|\.go:\d+`)

// recentTrouble returns the last lines of the panel's own log that tell of a problem.
func recentTrouble() []string {
	out, err := exec.Command("journalctl", "-u", "hostq-panel", "-n", "600", "--no-pager", "-o", "cat").Output()
	if err != nil {
		return nil
	}
	lines := []string{}
	for _, line := range strings.Split(string(out), "\n") {
		if troubleRe.MatchString(line) {
			lines = append(lines, system.Shorten(strings.TrimSpace(line), 300))
		}
	}
	if len(lines) > 40 {
		lines = lines[len(lines)-40:]
	}
	return lines
}

func (a *App) diagnostics() string {
	var b strings.Builder
	machine, software := a.serverFacts()
	fmt.Fprintf(&b, "hostQ diagnostics, %s\n\nhostQ: %s\nBuilt with: %s (%s/%s)\n", time.Now().UTC().Format("2006-01-02 15:04 MST"), panelVersion, runtime.Version(), runtime.GOOS, runtime.GOARCH)
	for _, f := range append(machine, software...) {
		switch f.Name {
		case "Hostname", "IP address", "hostQ", "Server time":
		default:
			fmt.Fprintf(&b, "%s: %s\n", f.Name, f.Value)
		}
	}
	apache, wp := 0, 0
	sites := a.listSites()
	for _, s := range sites {
		if s.Backend == "apache" {
			apache++
		}
		if _, ok := a.siteWP(s); ok {
			wp++
		}
	}
	fmt.Fprintf(&b, "Websites: %d (%d with WordPress, %d through Apache)\n\nServices\n", len(sites), wp, apache)
	for _, s := range a.listServices() {
		if s.Installed && s.Service != "" {
			state := "stopped"
			if s.Active {
				state = "running"
			} else if s.Off {
				state = "off, not in use"
			}
			fmt.Fprintf(&b, "%s: %s\n", s.Service, state)
		}
	}
	b.WriteString("\nCrashes\n")
	list := crashList()
	if len(list) == 0 {
		b.WriteString("none\n")
	}
	for _, c := range list {
		fmt.Fprintf(&b, "%s, %d times, in %s\n  %s\n", c.When.UTC().Format("2006-01-02 15:04 MST"), c.Count, c.Where, c.What)
		for _, at := range c.Stack {
			b.WriteString("    at " + at + "\n")
		}
	}
	b.WriteString("\nRecent problems in the panel's log\n")
	trouble := recentTrouble()
	if len(trouble) == 0 {
		b.WriteString("none\n")
	}
	for _, line := range trouble {
		b.WriteString(line + "\n")
	}
	return scrub(b.String(), a.knownNames())
}

func (a *App) support(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		msg := "The list of crashes is empty now."
		if err := clearCrashes(); err != nil {
			w.Header().Set(resultHeader, "failed")
			msg = "Failed: the list was not deleted"
		}
		http.Redirect(w, r, "/support?output="+queryEscape(msg), http.StatusSeeOther)
		return
	}
	a.render(w, "support", map[string]any{"Title": "Send a report", "Report": a.diagnostics(), "Crashes": crashList(), "Output": r.URL.Query().Get("output")})
}
