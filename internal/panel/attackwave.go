package panel

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// Many addresses at once. The attack filter cannot tell them from visitors, since
// each of them does little. What can be seen is that PHP no longer keeps up. From
// then on hostQ lets PHP work only for browsers that have shown that they are
// one: a page sets a cookie with a few lines of JavaScript and loads again, which
// takes about a second. Simple attack programs do not do that.
//
// Pages that Nginx has stored are not touched, so everybody still gets them. For
// the others Nginx is sent to a PHP that does not exist, and shows the check
// instead of the error. It ends by itself.

var waveLog = filepath.Join(nginxLogDir, "hostq-visits.log")

const (
	waveTick     = 15 * time.Second
	waveVisitors = 30               // fewer addresses are not many
	waveTrouble  = 20               // pages in one look that failed or took long
	waveSlow     = 2.5              // seconds
	waveMade     = 75               // pages in one look that keep a server busy
	waveChecks   = 45               // visitors in one look that were checked
	waveCalm     = 10 * time.Minute // it ends when it was calm for so long
	waveByHand   = time.Hour
	waveReadMax  = 8 << 20
)

type filterWave struct {
	Token string    `json:"token"`
	Since time.Time `json:"since"`
	Until time.Time `json:"until"`
	Hand  bool      `json:"hand,omitempty"` // somebody pressed the button
}

var waveTokenRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

// waveConf is the part of the settings for all websites. Payment services and
// apps cannot run JavaScript: they get in, but only a few of them in a second.
// This server itself and its administrators are not checked.
func (a *App) waveConf(s filterState, now time.Time) string {
	inside := map[string]bool{"127.0.0.1/32": true, "::1/128": true}
	own, _ := net.InterfaceAddrs()
	for _, o := range own {
		if n, ok := o.(*net.IPNet); ok && !n.IP.IsLinkLocalUnicast() {
			if addr, ok := netip.AddrFromSlice(n.IP); ok {
				inside[netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()).String()] = true
			}
		}
	}
	for ip, seen := range s.Admins {
		if r, ok := blockRange(ip); ok && now.Sub(seen) < adminMemory {
			inside[r] = true
		}
	}
	list, waves := []string{}, []string{}
	for r := range inside {
		if _, err := netip.ParsePrefix(r); err == nil {
			list = append(list, "    "+r+" 1;\n")
		}
	}
	for site, w := range s.Waves {
		if domainRe.MatchString(site) && waveTokenRe.MatchString(w.Token) && now.Before(w.Until) {
			waves = append(waves, "    "+site+" "+w.Token+";\n")
		}
	}
	sort.Strings(list)
	sort.Strings(waves)
	return `geo $hostq_inside {
    default 0;
` + strings.Join(list, "") + `}
map $server_name $hostq_wave {
    default "";
` + strings.Join(waves, "") + `}
map "$uri?$args" $hostq_api {
    default 0;
    "~*^/(?:wc-api|wp-json)/" 1;
    "~*[?&](?:wc-api|edd-listener|rest_route)=" 1;
}
map "$hostq_inside$hostq_api:$hostq_wave:$cookie_hostq_visitor" $hostq_unknown {
    default 1;
    "~^1" 0;
    "~^01:" 0;
    "~^00::" 0;
    "~^00:([0-9a-f]{32}):\1$" 0;
}
map "$hostq_inside$hostq_api:$hostq_wave" $hostq_api_site {
    default "";
    "~^01:[0-9a-f]" $server_name;
}
limit_req_zone $hostq_api_site zone=HOSTQ_API:1m rate=5r/s;
log_format hostq_visit "$server_name\t$remote_addr\t$status\t$request_time\t$upstream_cache_status\t$hostq_unknown";
upstream hostq_nobody { server 127.0.0.1:9 down; }
`
}

// wavePage is what an unknown visitor gets. $hostq_wave is filled in by Nginx.
const wavePage = `<!doctype html><html lang=en><meta charset=utf-8><meta name=viewport content="width=device-width"><meta name=robots content=noindex><title>One moment</title>` +
	`<style>body{font:17px/1.5 system-ui,sans-serif;margin:20vh auto;max-width:26em;padding:0 1.5em;text-align:center;color:#223;background:#fff}@media(prefers-color-scheme:dark){body{color:#dde;background:#141a22}}</style>` +
	`<h1>One moment</h1><p id=m>This website has very many visitors right now. Your page opens in a second.</p><noscript><p>Please turn on JavaScript for this website.</p></noscript>` +
	`<script>document.cookie="hostq_visitor=$hostq_wave;path=/;max-age=7200;samesite=lax";if(document.cookie.indexOf("hostq_visitor=$hostq_wave")<0)document.getElementById("m").textContent="Please allow cookies for this website, then load the page again.";else setTimeout(function(){location.reload()},700)</script></html>`

var ownErrorRe = regexp.MustCompile(`(?m)^[^#\n]*\berror_page\s[^;]*\b502\b`)

// waveFits: a website with a page of its own for this error keeps it, and one
// that runs through Apache has no PHP that Nginx could keep free.
func waveFits(web WebRules, backend, extra string) bool {
	return web.Filter && backend != "apache" && system.FileExists(filterPath) && !ownErrorRe.MatchString(extra)
}

// waveLines are for the server block. php is where PHP listens.
func waveLines(php string) string {
	return `    access_log ` + filepath.ToSlash(waveLog) + ` hostq_visit if=$hostq_page_visitor;
    set $hostq_php unix:` + php + `;
    if ($hostq_unknown) { set $hostq_php hostq_nobody; }
    error_page 502 = @hostq_check;
    location @hostq_check {
        default_type text/html;
        add_header Cache-Control no-store always;
        add_header Retry-After 30 always;
        if ($hostq_unknown) { return 503 '` + wavePage + `'; }
        return 502;
    }
`
}

func waveLimit(extra string) string {
	if strings.Contains(extra, "limit_req_status") {
		return ""
	}
	return "    limit_req zone=HOSTQ_API burst=20 nodelay;\n"
}

// ---- Seeing it -------------------------------------------------------------------

type waveCount struct {
	Made, Failed, Slow, Checks int
	from                       map[string]bool
}

// countVisits reads one line for each page that was asked for. Pages that Nginx
// had stored cost nothing and do not count.
func countVisits(text string) map[string]*waveCount {
	out := map[string]*waveCount{}
	for _, line := range strings.Split(text, "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 6 {
			continue
		}
		c := out[f[0]]
		if c == nil {
			c = &waveCount{from: map[string]bool{}}
			out[f[0]] = c
		}
		switch {
		case f[4] == "HIT" || f[4] == "STALE" || f[4] == "UPDATING":
			continue
		case f[5] == "1":
			c.Checks++
		default:
			c.Made++
			if took, _ := strconv.ParseFloat(f[3], 64); f[2] == "502" || f[2] == "504" {
				c.Failed++
			} else if took >= waveSlow {
				c.Slow++
			}
		}
		if len(c.from) < 5000 {
			c.from[f[1]] = true
		}
	}
	return out
}

// tooMuch: PHP cannot keep up, and that is not the doing of a few.
func (c *waveCount) tooMuch(load float64) bool {
	if len(c.from) < waveVisitors {
		return false
	}
	return c.Failed >= waveTrouble && c.Failed*5 >= c.Made ||
		c.Failed+c.Slow >= waveTrouble && (c.Failed+c.Slow)*2 >= c.Made ||
		load >= 4 && c.Made >= waveMade
}

// goesOn: people pass the check once and go on to open pages. Attackers do not.
func (c *waveCount) goesOn() bool { return c.Checks >= waveChecks && c.Checks >= 2*c.Made }

// takeVisits returns what was written since the last look and empties the file,
// which would otherwise grow fast during an attack.
func takeVisits() string {
	f, err := os.OpenFile(waveLog, os.O_RDWR, 0)
	if err != nil {
		return ""
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return ""
	}
	from := info.Size() - waveReadMax
	if from < 0 {
		from = 0
	}
	data, err := io.ReadAll(io.NewSectionReader(f, from, waveReadMax))
	if err != nil {
		return ""
	}
	_ = f.Truncate(0)
	return string(data)
}

// loadPerCPU is how many programs wait for each processor.
var loadPerCPU = func() float64 {
	data, err := os.ReadFile("/proc/loadavg")
	f := strings.Fields(string(data))
	if err != nil || len(f) == 0 {
		return 0
	}
	load, _ := strconv.ParseFloat(f[0], 64)
	return load / float64(runtime.NumCPU())
}

func newWave(now time.Time, lasts time.Duration, hand bool) (filterWave, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return filterWave{}, err
	}
	return filterWave{Token: hex.EncodeToString(b), Since: now, Until: now.Add(lasts), Hand: hand}, nil
}

// waveLook starts the check, keeps it on and ends it.
func (a *App) waveLook(now time.Time) error {
	visits, load := countVisits(takeVisits()), loadPerCPU()
	begin, longer := []string{}, []string{}
	s := a.loadFilter()
	for site, c := range visits {
		w, on := s.Waves[site]
		switch {
		case !on && c.tooMuch(load):
			begin = append(begin, site)
		case on && w.Until.Before(now.Add(waveCalm-time.Minute)) && (c.goesOn() || c.tooMuch(load)):
			longer = append(longer, site)
		}
	}
	due := false
	for _, w := range s.Waves {
		due = due || !now.Before(w.Until)
	}
	if len(s.Waves) > 0 {
		a.capLogs() // an attack fills them faster than the hourly look allows
	}
	if len(begin)+len(longer) == 0 && !due {
		return nil
	}
	var err error
	a.withConfigLock(func() {
		s := a.loadFilter()
		if s.Waves == nil {
			s.Waves = map[string]filterWave{}
		}
		for _, site := range longer {
			if w, ok := s.Waves[site]; ok {
				w.Until = now.Add(waveCalm)
				s.Waves[site] = w
			}
		}
		for _, site := range begin {
			if _, on := s.Waves[site]; on || !a.loadWebRules(site).Filter {
				continue
			}
			w, e := newWave(now, waveCalm, false)
			if e != nil {
				err = e
				return
			}
			s.Waves[site] = w
			c := visits[site]
			a.audit("filter.wave", "success", fmt.Sprintf("%s: %d addresses, %d slow or failed pages", site, len(c.from), c.Failed+c.Slow))
		}
		for site, w := range s.Waves {
			if !now.Before(w.Until) {
				delete(s.Waves, site)
				a.audit("filter.wave-end", "success", site)
			}
		}
		err = a.applyFilter(s, now)
	})
	return err
}

// setWave is the button on the page. The caller holds the configuration lock.
func (a *App) setWave(site Site, on bool, now time.Time) (string, error) {
	s := a.loadFilter()
	if s.Waves == nil {
		s.Waves = map[string]filterWave{}
	}
	if !on {
		delete(s.Waves, site.Domain)
		return "Visitors are no longer checked.", a.applyFilter(s, now)
	}
	extra := a.loadExtraNginx(site.Domain)
	if data, err := os.ReadFile(a.ownRulesPath(site.Domain)); err == nil {
		extra += string(data)
	}
	if !waveFits(a.loadWebRules(site.Domain), site.Backend, extra) {
		return "", errors.New("this does not work for this website")
	}
	w, err := newWave(now, waveByHand, true)
	if err != nil {
		return "", err
	}
	s.Waves[site.Domain] = w
	return "New visitors are checked for one hour.", a.applyFilter(s, now)
}

func (a *App) watchWaves() {
	for {
		time.Sleep(waveTick)
		func() {
			defer func() {
				if p := recover(); p != nil {
					noteCrash("Attack filter", p)
				}
			}()
			if err := a.waveLook(time.Now()); err != nil {
				log.Printf("attack filter: %v", err)
			}
		}()
	}
}

func (a *App) waveProblems(now time.Time) map[string]problem {
	found := map[string]problem{}
	for site, w := range a.loadFilter().Waves {
		if !w.Hand && now.Before(w.Until) {
			found["wave "+site] = problem{Title: site + " has more visitors than this server can handle", At: true,
				Text: "This can be an attack or a very busy moment. Stored pages stay online. New visitors see a check for about a second, which keeps simple attack programs out. It ends by itself."}
		}
	}
	return found
}
