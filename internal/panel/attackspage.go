package panel

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

// The page Attacks: what the attack filter does on all websites together.

type attackSite struct {
	Domain    string
	On, Fits  bool
	Attacked  bool // right now
	Refused   int  // in the last 24 hours
	Blocked   int
	Wave      filterWave
	Suspended bool
}

type AttacksView struct {
	Ready            bool
	Sites            []attackSite
	Off              int // websites without the filter
	Refused, Blocked int
	Top              []attackKind
	Blocks           []filterBlock
	Hits             []filterHit
	Short            bool // the log was too long to count all of it
}

type attackKind struct {
	Name  string
	Count int
}

const (
	attacksRead = 16 << 20 // most that is read of the log for one look at the page
	attacksList = 100
)

// eachHit goes through the end of the log, and of the one before it was rotated.
func eachHit(max int64, use func(filterHit)) (short bool) {
	for _, path := range []string{filterLog + ".1", filterLog} {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		if info, err := f.Stat(); err == nil && info.Mode().IsRegular() {
			from := info.Size() - max/2
			if from > 0 {
				short = true
			} else {
				from = 0
			}
			in := bufio.NewReader(io.NewSectionReader(f, from, max/2))
			if from > 0 {
				_, _ = in.ReadString('\n') // half a line
			}
			for {
				line, err := in.ReadString('\n')
				if h, ok := readHit(strings.TrimRight(line, "\r\n")); ok && err == nil {
					use(h)
				}
				if err != nil {
					break
				}
			}
		}
		f.Close()
	}
	return short
}

func (a *App) attacksView(now time.Time) AttacksView {
	v := AttacksView{Ready: fileExists(filterPath)}
	s := a.loadFilter()
	refused, kinds, blocked := map[string]int{}, map[string]int{}, map[string]int{}
	v.Short = eachHit(attacksRead, func(h filterHit) {
		t, err := time.Parse(time.RFC3339, h.When)
		if err != nil || now.Sub(t) > 24*time.Hour {
			return
		}
		refused[h.Site]++
		kinds[h.Kind]++
		v.Refused++
		h.When, h.What = t.Local().Format("2 Jan, 15:04"), tailCut(h.What, 160)
		if v.Hits = append(v.Hits, h); len(v.Hits) > 2*attacksList {
			v.Hits = append([]filterHit{}, v.Hits[len(v.Hits)-attacksList:]...)
		}
	})
	if len(v.Hits) > attacksList {
		v.Hits = v.Hits[len(v.Hits)-attacksList:]
	}
	for i, j := 0, len(v.Hits)-1; i < j; i, j = i+1, j-1 { // newest first
		v.Hits[i], v.Hits[j] = v.Hits[j], v.Hits[i]
	}
	for _, b := range s.Blocks {
		if !now.Before(b.Until) {
			continue
		}
		v.Blocked++
		blocked[b.Site]++
		if len(v.Blocks) < attacksList {
			b.Until = b.Until.Local()
			v.Blocks = append(v.Blocks, b)
		}
	}
	for kind, n := range kinds {
		v.Top = append(v.Top, attackKind{filterKinds[kind], n})
	}
	sort.Slice(v.Top, func(i, j int) bool {
		if v.Top[i].Count != v.Top[j].Count {
			return v.Top[i].Count > v.Top[j].Count
		}
		return v.Top[i].Name < v.Top[j].Name
	})
	open := attackProblems()
	for _, site := range a.listSites() {
		one := attackSite{Domain: site.Domain, On: a.loadWebRules(site.Domain).Filter, Suspended: !site.Enabled,
			Refused: refused[site.Domain], Blocked: blocked[site.Domain]}
		_, one.Attacked = open["attack "+site.Domain]
		if w := s.Waves[site.Domain]; now.Before(w.Until) {
			w.Until = w.Until.Local()
			one.Wave = w
		}
		if !one.On {
			v.Off++
		}
		v.Sites = append(v.Sites, one)
	}
	sort.SliceStable(v.Sites, func(i, j int) bool {
		x, y := v.Sites[i], v.Sites[j]
		if bx, by := x.Attacked || x.Wave.Token != "", y.Attacked || y.Wave.Token != ""; bx != by {
			return bx
		}
		if x.Refused != y.Refused {
			return x.Refused > y.Refused
		}
		return x.Domain < y.Domain
	})
	return v
}

func (a *App) attacks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		a.render(w, "attacks", map[string]any{"Title": "Attacks", "A": a.attacksView(time.Now()), "Output": r.URL.Query().Get("output")})
		return
	}
	var msg string
	var err error
	switch r.FormValue("action") {
	case "unblock":
		addr := r.FormValue("addr")
		msg = strings.TrimSuffix(addr, "/32") + " is no longer blocked."
		a.withConfigLock(func() { err = a.unblock(Site{Domain: r.FormValue("domain")}, addr) })
		a.audit("filter.unblock", statusOf(err), addr)
	case "filter-all":
		msg, err = a.filterAll()
	default:
		err = fmt.Errorf("hostQ does not know this button")
	}
	if err != nil {
		w.Header().Set(resultHeader, "failed")
		msg = "Failed: " + err.Error()
	}
	http.Redirect(w, r, "/attacks?output="+queryEscape(msg), http.StatusSeeOther)
}

func statusOf(err error) string {
	if err != nil {
		return "failure"
	}
	return "success"
}

// filterAll turns the filter on for every website that does not have it. One
// whose settings Nginx does not accept stays as it was.
func (a *App) filterAll() (string, error) {
	if !fileExists(filterPath) {
		return "", fmt.Errorf("the web server of this server does not support the attack filter")
	}
	done, failed := 0, []string{}
	a.withConfigLock(func() {
		a.cache.invalidate("sites")
		metas, old := []SiteMeta{}, map[string]WebRules{}
		for _, s := range a.listSites() {
			m, ok := a.siteMetaOf(s.Domain)
			rules := a.loadWebRules(s.Domain)
			if !ok || rules.Filter {
				continue
			}
			old[s.Domain] = rules
			rules.Filter = true
			if err := a.saveWebRules(s.Domain, rules); err != nil {
				failed = append(failed, s.Domain+": "+err.Error())
				continue
			}
			metas = append(metas, m)
		}
		for _, res := range a.rebuildSites(metas, false) {
			if res.OK {
				done++
				continue
			}
			_ = a.saveWebRules(res.Domain, old[res.Domain])
			failed = append(failed, res.Domain+": "+res.Err)
		}
	})
	a.cache.invalidate("sites")
	if len(failed) > 0 {
		a.audit("filter.all", "failure", fmt.Sprintf("%d done, %d failed", done, len(failed)))
		return "", fmt.Errorf("%d websites have it now. These stay as they were: %s", done, strings.Join(failed, "; "))
	}
	a.audit("filter.all", "success", fmt.Sprintf("%d websites", done))
	return "The attack filter is on for every website.", nil
}

const attacksTemplates = `
{{define "attacks"}}{{$a := .A}}
<div class="page-head"><div><h1>Attacks</h1><p>What the attack filter refused on all websites in the last 24 hours.</p></div>
  {{if and $a.Ready $a.Off}}<div class="actions"><form method="post" action="/attacks" data-busy="Turning on…" data-confirm="Turn on the attack filter for {{$a.Off}} website{{if gt $a.Off 1}}s{{end}}? You can turn it off again for each website."><button class="btn primary" name="action" value="filter-all">{{icon "shield"}} Turn on for all websites</button></form></div>{{end}}</div>
{{if not $a.Ready}}<div class="pk-alert warn">{{icon "alert"}}<div class="grow"><b>The web server here does not support the attack filter.</b></div></div>{{end}}
{{range $a.Sites}}{{if .Wave.Token}}<div class="pk-alert warn">{{icon "alert"}}<div class="grow"><b>{{.Domain}} has very many visitors.</b> New ones are checked since {{.Wave.Since.Local.Format "15:04"}}, at least until {{.Wave.Until.Format "15:04"}}. Stored pages stay open to everybody.</div><a class="btn" href="/site?domain={{.Domain}}&tab=nginx">Open</a></div>
{{else if .Attacked}}<div class="pk-alert bad">{{icon "alert"}}<div class="grow"><b>{{.Domain}} is being attacked.</b> The harmful requests are refused and the website stays online. Check that WordPress and its plugins are up to date.</div><a class="btn" href="/site?domain={{.Domain}}&tab=nginx">Open</a></div>{{end}}{{end}}

<div class="card" style="padding:0"><div style="overflow-x:auto"><table>
  <thead><tr><th>Website</th><th>Attack filter</th><th>Refused</th><th>Blocked now</th></tr></thead><tbody>
  {{range $a.Sites}}<tr><td><a href="/site?domain={{.Domain}}&tab=nginx">{{.Domain}}</a>{{if .Suspended}} <span class="badge">suspended</span>{{end}}</td>
    <td><span class="badge{{if .Wave.Token}} warn{{else if .Attacked}} bad{{else if .On}} ok{{end}}">{{if .Wave.Token}}visitors are checked{{else if .Attacked}}attacked{{else if .On}}on{{else}}off{{end}}</span></td>
    <td>{{if or .On .Refused}}{{.Refused}}{{else}}<span class="muted">not watched</span>{{end}}</td><td>{{.Blocked}}</td></tr>
  {{else}}<tr><td colspan="4" class="muted">No websites yet.</td></tr>{{end}}</tbody></table></div></div>
{{if $a.Short}}<p class="muted">The log is very long, so only its newest part is counted. There were more.</p>{{end}}

{{if $a.Top}}<div class="card"><h3>What it was</h3><div style="overflow-x:auto"><table><tbody>{{range $a.Top}}<tr><td>{{.Name}}</td><td class="right-col">{{.Count}}</td></tr>{{end}}</tbody></table></div></div>{{end}}

<div class="card"><h3>Blocked now</h3>
  {{if $a.Blocks}}<div style="overflow-x:auto"><table><thead><tr><th>Address</th><th>Website</th><th>Why</th><th>Until</th><th></th></tr></thead><tbody>
  {{range $a.Blocks}}<tr><td class="mono">{{.Show}}</td><td>{{.Site}}</td><td>{{.What}}</td><td style="white-space:nowrap">{{.Until.Format "2 Jan, 15:04"}}</td><td class="right-col"><form method="post" action="/attacks"><input type="hidden" name="domain" value="{{.Site}}"><input type="hidden" name="addr" value="{{.Addr}}"><button class="btn mini" name="action" value="unblock">Unblock</button></form></td></tr>{{end}}</tbody></table></div>
  {{if gt $a.Blocked (len $a.Blocks)}}<p class="muted">{{$a.Blocked}} addresses are blocked. These are the ones that stay longest.</p>{{end}}
  {{else}}<p class="muted">Nobody.</p>{{end}}</div>

<div class="card"><h3>Refused last</h3>
  {{if $a.Hits}}<div style="overflow-x:auto"><table><thead><tr><th>When</th><th>Website</th><th>Address</th><th>What it was</th><th>Request</th></tr></thead><tbody>
  {{range $a.Hits}}<tr><td style="white-space:nowrap">{{.When}}</td><td>{{.Site}}</td><td class="mono">{{.IP}}</td><td>{{.Means}}</td><td class="mono" style="overflow-wrap:anywhere">{{.What}}</td></tr>{{end}}</tbody></table></div>
  {{else}}<p class="muted">Nothing in the last 24 hours.</p>{{end}}</div>
<p class="muted">It is a basic protection. It does not replace updates, and very large attacks need Cloudflare or your hosting company.</p>
{{end}}
`
