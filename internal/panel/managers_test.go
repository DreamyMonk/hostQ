package panel

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/system"
)

func TestAddWebsiteAsksWhoManagesIt(t *testing.T) {
	a, c := toolsApp(t)
	for choice, want := range map[string]string{adminManages: "", c.Username: c.Username} {
		if got, err := a.pickedManager(choice); err != nil || got != want {
			t.Errorf("%q: %q, %v", choice, got, err)
		}
	}
	for _, bad := range []string{"", "nobody"} {
		if _, err := a.pickedManager(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	page := httptest.NewRecorder()
	a.siteAdd(page, httptest.NewRequest("GET", "/sites/add", nil))
	for _, want := range []string{`<option value="">Choose</option>`, `<option value="-">You, the administrator</option>`, "<option>" + c.Username + "</option>"} {
		if !strings.Contains(page.Body.String(), want) {
			t.Errorf("the page has no %s", want)
		}
	}
	made := httptest.NewRecorder()
	a.siteAdd(made, formRequest("/sites/add", url.Values{"domain": {"new.com"}, "docroot": {"htdocs"}}))
	if b := made.Body.String(); !strings.Contains(b, "choose who manages the website") || !strings.Contains(b, `value="new.com"`) || system.PathTaken(filepath.Join(a.cfg.WebRoot, "new.com")) {
		t.Error("a website was added without anybody who manages it")
	}
}

func formRequest(target string, form url.Values) *http.Request {
	r := httptest.NewRequest("POST", target, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}

func TestOneCustomerManagesSeveralWebsites(t *testing.T) {
	a, c := toolsApp(t)
	before := len(c.Sites)
	for i := 0; i < 2; i++ { // twice changes nothing
		if note := a.giveToManager("other.com", c.Username); !strings.Contains(note, "can manage it") {
			t.Errorf("says %q", note)
		}
	}
	c, _ = a.findCustomer(c.Username)
	if len(c.Sites) != before+1 || !c.owns("other.com") || !c.owns("mine.com") {
		t.Errorf("manages %v", c.Sites)
	}
	if len(c.Made) != 0 {
		t.Error("a website from the administrator counts as one that the customer made")
	}
	if note := a.giveToManager("other.com", "nobody"); !strings.Contains(note, "does not see it yet") {
		t.Errorf("a customer who is gone: %q", note)
	}
	list := a.withManagers([]Site{{Domain: "other.com"}, {Domain: "third.com"}})
	if list[0].Managers != c.Username || list[1].Managers != "Administrator" {
		t.Errorf("names %q and %q", list[0].Managers, list[1].Managers)
	}
	for _, s := range a.listSites() {
		if s.Managers != "" {
			t.Error("the shared list has the names, and customers see that one")
		}
	}
}

func TestCustomersCanComeBeforeTheirWebsites(t *testing.T) {
	a, _ := toolsApp(t)
	if err := a.saveAccount(&Account{Username: "admin", PasswordHash: "x"}); err != nil {
		t.Fatal(err)
	}
	r := formRequest("/customers", url.Values{"username": {"bob"}})
	if _, err := a.customerAction("create", "bob", r); err != nil {
		t.Fatal(err)
	}
	if b, ok := a.findCustomer("bob"); !ok || len(b.Sites) != 0 {
		t.Errorf("bob: %v %v", b.Sites, ok)
	}
}
