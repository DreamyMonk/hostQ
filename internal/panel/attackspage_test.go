package panel

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAttacksPage(t *testing.T) {
	a, _ := filterTest(t)
	now := time.Now()
	for _, d := range []string{"one.com", "two.com", "three.com"} {
		addTestSite(t, a, SiteMeta{Domain: d})
	}
	if err := a.saveWebRules("two.com", WebRules{Filter: true}); err != nil {
		t.Fatal(err)
	}
	line := func(ago time.Duration, site, kind, what string) string {
		return now.Add(-ago).UTC().Format(time.RFC3339) + "\t203.0.113.5\t" + site + "\t" + kind + "\t" + what + "\n"
	}
	put(t, filterLog+".1", line(30*time.Hour, "two.com", "sql", "GET /old")+line(20*time.Hour, "two.com", "file", "GET /.env"))
	b := strings.Builder{}
	for i := 0; i < 250; i++ {
		b.WriteString(line(time.Hour, "two.com", "sql", fmt.Sprintf("GET /?n=%d", i)))
	}
	put(t, filterLog, b.String()+"nonsense\n"+line(time.Minute, "one.com", "script", "GET /?x=<script>alert(1)</script>")+"half a li")
	w, _ := newWave(now, waveCalm, false)
	if err := a.saveFilter(filterState{Waves: map[string]filterWave{"three.com": w}, Blocks: []filterBlock{
		{Addr: "203.0.113.5/32", Site: "two.com", Kind: "sql", Until: now.Add(time.Hour)}, {Addr: "8.8.4.4/32", Site: "two.com", Kind: "sql", Until: now.Add(-time.Hour)}}}); err != nil {
		t.Fatal(err)
	}
	v := a.attacksView(now)
	if v.Refused != 252 || v.Blocked != 1 || v.Off != 2 || len(v.Hits) != attacksList || v.Short || v.Hits[0].Site != "one.com" || v.Hits[1].What != "GET /?n=249" || v.Top[0].Count != 250 {
		t.Errorf("%d refused, %d blocked, %d off, %d shown, %v", v.Refused, v.Blocked, v.Off, len(v.Hits), v.Top)
	}
	if s := v.Sites; s[0].Domain != "three.com" || s[1].Domain != "two.com" || s[1].Refused != 251 || s[1].Blocked != 1 || !s[1].On {
		t.Errorf("%+v", s)
	}
	page := func(method string, form url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/attacks", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		out := httptest.NewRecorder()
		a.attacks(out, r)
		return out
	}
	html := page("GET", nil).Body.String()
	for _, want := range []string{"three.com has very many visitors", "203.0.113.5", "&lt;script&gt;alert(1)", `href="/attacks"`} {
		if !strings.Contains(html, want) {
			t.Error("the page does not show", want)
		}
	}
	if strings.Contains(html, "<script>alert(1)") || strings.Contains(html, w.Token) {
		t.Error("the page shows what it must not")
	}
	// Only the website that blocked an address can be named with it.
	page("POST", url.Values{"action": {"unblock"}, "domain": {"one.com"}, "addr": {"203.0.113.5/32"}})
	if a.attacksView(now).Blocked != 1 {
		t.Error("unblocked for the wrong website")
	}
	page("POST", url.Values{"action": {"unblock"}, "domain": {"two.com"}, "addr": {"203.0.113.5/32"}})
	if n := a.attacksView(now).Blocked; n != 0 {
		t.Error("still blocked", n)
	}
	if out := page("POST", url.Values{"action": {"filter-all"}}); !strings.Contains(out.Header().Get("Location"), "Failed") || a.loadWebRules("one.com").Filter {
		t.Error("on without support by Nginx")
	}
	if data, _ := os.ReadFile("routes.go"); !strings.Contains(string(data), `mux.HandleFunc("/attacks", app.requireAuth(app.attacks))`) {
		t.Error("everybody can open the page")
	}
}

func TestAttacksLongLog(t *testing.T) {
	filterTest(t)
	one := time.Now().UTC().Format(time.RFC3339) + "\t203.0.113.5\ttwo.com\tsql\tGET /?id=1\n"
	put(t, filterLog, strings.Repeat(one, 100))
	n := 0
	if !eachHit(int64(len(one)*20), func(filterHit) { n++ }) || n < 8 || n > 10 {
		t.Errorf("read %d", n)
	}
}
