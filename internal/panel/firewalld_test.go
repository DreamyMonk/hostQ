package panel

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

const firewalldList = `public (default, active)
  target: default
  interfaces: ens3 ens4
  sources: 
  services: dhcpv6-client hostq ssh
  ports: 80/tcp 443/tcp 6000-6010/udp
  forward-ports: 
  source-ports: 
  rich rules: 
	rule family="ipv4" source address="192.0.2.0/24" port port="3306" protocol="tcp" accept
	rule family="ipv6" source address="2001:db8::7" drop
	rule family="ipv4" source NOT address="192.0.2.9" service name="ssh" accept
`

func servicePorts(name string) string {
	return map[string]string{"ssh": "22/tcp", "hostq": "8090/tcp", "dhcpv6-client": "546/udp"}[name]
}

func TestFirewalldRules(t *testing.T) {
	rules := parseFirewalld(firewalldList, servicePorts)
	got := []string{}
	for _, r := range rules {
		got = append(got, r.Action+" "+r.Target+" "+r.From)
	}
	want := []string{"allow 546/udp Anywhere", "allow 8090/tcp Anywhere", "allow 22/tcp Anywhere", "allow 80/tcp Anywhere", "allow 443/tcp Anywhere", "allow 6000-6010/udp Anywhere",
		"allow 3306/tcp 192.0.2.0/24", "deny Any port 2001:db8::7", `allow rule family="ipv4" source NOT address="192.0.2.9" service name="ssh" accept Anywhere`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
	// The only rule for SSH stays, also when a rule that hostQ cannot read names it.
	if port := lastOpener(rules, 2, []int{22, 80, 443}); port != 22 {
		t.Error("SSH can be closed", port)
	}
	if port := lastOpener(rules, 5, []int{22, 80, 443}); port != 0 {
		t.Error("6000-6010 is not needed", port)
	}
	if missing, err := portsToOpen(rules, []int{80, 443}, []int{22, 8090}, "198.51.100.1"); err != nil || len(missing) != 0 {
		t.Error(missing, err)
	}
	if missing, _ := portsToOpen(parseFirewalld("  services: \n  ports: \n", servicePorts), []int{80}, []int{22}, "198.51.100.1"); len(missing) != 2 {
		t.Error("an empty firewall would lock everybody out", missing)
	}
}

func TestFirewalldCommands(t *testing.T) {
	old, on, calls := firewallCmd, true, []string{}
	t.Cleanup(func() { firewallCmd = old })
	firewallCmd = func(name string, args ...string) (string, error) {
		line := name + " " + strings.Join(args, " ")
		if line == "firewall-cmd --state" {
			if on {
				return "running\n", nil
			}
			return "not running\n", errors.New("not running")
		}
		calls = append(calls, line)
		return "success", nil
	}
	from, _ := openPortArgs("3306", "tcp", "2001:db8::/32", "office")
	many, _ := openPortArgs("6000-6010", "udp", "", "")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"allow", "80/tcp", "comment", "HTTP"}, "--add-port=80/tcp"},
		{many, "--add-port=6000-6010/udp"},
		{from, `--add-rich-rule=rule family="ipv6" source address="2001:db8::/32" port port="3306" protocol="tcp" accept`},
		{[]string{"prepend", "deny", "from", "192.0.2.7"}, `--add-rich-rule=rule family="ipv4" source address="192.0.2.7" drop`},
		{[]string{"delete", "allow", ftpPorts + "/tcp"}, "--remove-port=30000-30049/tcp"},
		{[]string{"--force", "delete", "--remove-service=ssh"}, "--remove-service=ssh"},
	} {
		on, calls = true, nil
		if err := runFirewalld(c.args...); err != nil || strings.Join(calls, "|") != "firewall-cmd --permanent "+c.want+"|firewall-cmd "+c.want {
			t.Errorf("%v: %v %q", c.args, err, calls)
		}
		on, calls = false, nil
		if err := runFirewalld(c.args...); err != nil || strings.Join(calls, "|") != "firewall-offline-cmd "+c.want {
			t.Errorf("off, %v: %v %q", c.args, err, calls)
		}
	}
	calls = nil
	_, _ = runFirewalld("--force", "enable"), runFirewalld("disable")
	if len(calls) != 2 || calls[0] != "systemctl enable --now firewalld" || calls[1] != "systemctl disable --now firewalld" {
		t.Error(calls)
	}
	if runFirewalld("limit", "22/tcp") == nil || runFirewalld("allow") == nil {
		t.Error("an unknown rule was accepted")
	}
}
