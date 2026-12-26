package panel

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestActivityInPlainWords(t *testing.T) {
	now := time.Now().UTC().Format(time.RFC3339)
	line := func(action, status, target string) string {
		b, _ := json.Marshal(map[string]string{"ts": now, "action": action, "status": status, "target": target})
		return string(b)
	}
	for _, c := range []struct {
		action, status, want string
		bad, news            bool
	}{
		{"ssl.issue", "success", "HTTPS certificate", false, false},
		{"ssl.issue", "failure", "HTTPS certificate failed", true, true},
		{"panel.update", "started", "hostQ update started", false, false},
		{"server.repair", "success", "Repaired by Server Doctor", false, true},
		{"file.new-folder", "success", "File new folder", false, false},
		{"brand-new.thing", "success", "Thing", false, false},
	} {
		e, ok := parseActivity(line(c.action, c.status, "x"))
		if !ok || e.Text != c.want || e.Bad != c.bad || e.News != c.news {
			t.Errorf("%s %s: %+v", c.action, c.status, e)
		}
	}
	for _, bad := range []string{"", "{", `{"ts":"yesterday","action":"x"}`, `{"ts":"` + now + `"}`} {
		if _, ok := parseActivity(bad); ok {
			t.Errorf("%q was read", bad)
		}
	}
}

// A customer sees what happened to their own websites, and nothing else.
func TestCustomerSeesOnlyOwnActivity(t *testing.T) {
	a, c := customerTestApp(t)
	a.audit("backup.auto", "success", "mine.com")
	a.audit("backup.auto", "failure", "other.com")
	a.audit("site.purge-cache", "success", "other.com: also mine.com")
	a.audit("customer.site.ssl", "failure", "mine.com by anna: /etc/secret of other.com")
	a.audit("auth.login", "failure", "mine.com from 192.0.2.1")
	a.audit("firewall.allow", "success", "mine.com")
	a.audit("site.create", "success", "notmine.com")
	w, admin := ask(a, a.signedSession(c.Username, a.customerTag(c)), "GET", "/api/activity", nil)
	var got struct {
		Now  int64
		List []Activity
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || admin || w.Code != 200 || got.Now == 0 {
		t.Fatal(w.Code, admin, err)
	}
	if len(got.List) != 2 || got.List[0].About != "mine.com" || got.List[1].About != "mine.com" || !got.List[0].Bad {
		t.Errorf("%+v", got.List)
	}
	for _, secret := range []string{"other.com", "secret", "192.0.2.1", "firewall", "notmine"} {
		if strings.Contains(w.Body.String(), secret) {
			t.Errorf("%s is shown", secret)
		}
	}
}

func TestOnlyTheEndOfALongLogIsRead(t *testing.T) {
	a := updateTestApp(t)
	old := `{"ts":"2026-01-02T03:04:05Z","action":"site.create","status":"success","target":"` + strings.Repeat("x", 300) + `"}` + "\n"
	text := strings.Repeat(old, 2000) + `{"ts":"2026-01-03T03:04:05Z","action":"site.delete","status":"success","target":"last"}` + "\n"
	if err := os.WriteFile(filepath.Join(a.cfg.DataDir, "audit.log"), []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	list := a.readActivity(5000, nil)
	if len(list) == 0 || list[0].About != "last" || len(list) > activityTail/300 {
		t.Error(len(list))
	}
	if n := len(a.readActivity(3, nil)); n != 3 {
		t.Error(n)
	}
}
