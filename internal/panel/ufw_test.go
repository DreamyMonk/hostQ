package panel

import (
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

const ufwAdded = `Added user rules (see 'ufw status' for running firewall):
ufw allow 22/tcp comment 'SSH'
ufw allow 80,443/tcp
ufw allow 'Nginx Full'
ufw allow from 203.0.113.4 to any port 3306 proto tcp comment 'office db'
ufw allow 6000:6010/udp
ufw limit OpenSSH
ufw deny from 198.51.100.0/24
ufw route allow in on eth0 out on eth1
`

func TestParseUFWRules(t *testing.T) {
	rules := parseUFWRules(ufwAdded)
	if len(rules) != 7 {
		t.Fatalf("got %d rules, want 7 (route rules skipped): %+v", len(rules), rules)
	}
	db := rules[3]
	if db.Target != "3306/tcp" || db.From != "203.0.113.4" || db.Comment != "office db" {
		t.Errorf("db rule parsed wrong: %+v", db)
	}
	if want := []string{"allow", "from", "203.0.113.4", "to", "any", "port", "3306", "proto", "tcp"}; !reflect.DeepEqual(db.Args, want) {
		t.Errorf("delete arguments = %v, want %v", db.Args, want)
	}
	if want := []string{"allow", "Nginx Full"}; !reflect.DeepEqual(rules[2].Args, want) {
		t.Errorf("app rule arguments = %v", rules[2].Args)
	}
	if !rules[1].opens(443) || rules[1].opens(22) || rules[4].opens(6005) || rules[6].opens(22) {
		t.Error("opens() is wrong for a port list, a UDP range or a deny rule")
	}
	if got := parseUFWRules("Added user rules (see 'ufw status' for running firewall):\n(None)\n"); len(got) != 0 {
		t.Errorf("empty list gave %v", got)
	}
}

func TestCannotCloseLastEssentialPort(t *testing.T) {
	essential := []int{22, 80, 443}
	only := parseUFWRules("ufw allow 22/tcp\nufw allow 80/tcp\nufw allow 443/tcp\nufw allow 3306/tcp\n")
	for i, want := range []int{22, 80, 443, 0} {
		if got := lastOpener(only, i, essential); got != want {
			t.Errorf("rule %d: lastOpener = %d, want %d", i, got, want)
		}
	}
	// A narrower SSH rule in place makes the open one removable.
	two := parseUFWRules("ufw allow 22/tcp\nufw allow from 203.0.113.4 to any port 22 proto tcp\n")
	if got := lastOpener(two, 0, essential); got != 0 {
		t.Errorf("SSH still open for one address, but removal refused (%d)", got)
	}
	// A deny rule does not count as keeping the port open.
	deny := parseUFWRules("ufw allow 22/tcp\nufw deny 22/tcp\n")
	if got := lastOpener(deny, 0, essential); got != 22 {
		t.Errorf("deny rule counted as an opener: %d", got)
	}
}

func TestOpenPortArgs(t *testing.T) {
	got, err := openPortArgs("6000-6010", "udp", "", "game's; server")
	if want := []string{"allow", "6000:6010/udp", "comment", "game s server"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v %v, want %v", got, err, want)
	}
	got, err = openPortArgs("3306", "tcp", "203.0.113.9/24", "")
	if want := "allow from 203.0.113.0/24 to any port 3306 proto tcp"; err != nil || strings.Join(got, " ") != want {
		t.Errorf("got %v %v, want %s", got, err, want)
	}
	for _, bad := range [][3]string{{"0", "tcp", ""}, {"70000", "tcp", ""}, {"90-80", "tcp", ""}, {"22; reboot", "tcp", ""}, {"--force", "tcp", ""}, {"22", "icmp", ""}, {"22", "tcp", "example.com"}} {
		if args, err := openPortArgs(bad[0], bad[1], bad[2], ""); err == nil {
			t.Errorf("%v was accepted as %v", bad, args)
		}
	}
}

func TestBlockIPRefusesOwnAddress(t *testing.T) {
	r := httptest.NewRequest("POST", "/firewall", nil)
	r.RemoteAddr = "203.0.113.50:4000"
	for _, own := range []string{"203.0.113.50", "203.0.113.0/24", "127.0.0.0/8", "0.0.0.0/0", "::/0", "nonsense"} {
		if args, err := blockIPArgs(own, r); err == nil {
			t.Errorf("%s was accepted as %v", own, args)
		}
	}
	got, err := blockIPArgs("198.51.100.7", r)
	if err != nil || strings.Join(got, " ") != "prepend deny from 198.51.100.7" {
		t.Errorf("got %v %v", got, err)
	}
}
