package panel

import (
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// The firewall of Rocky Linux and AlmaLinux is firewalld. ufw can be installed there,
// but the kernel lacks what it needs: it then closes every port, SSH included. The
// rest of hostQ speaks the language of ufw, and this file translates.

// panelService is the name in firewalld for the port of the panel.
const panelService = "hostq"

func usesFirewalld() bool { return distro.Here.UsesDNF() }

// firewallCmd runs a program of firewalld. Tests replace it.
var firewallCmd = func(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return string(out), errors.New(strings.TrimSpace(system.Tail(string(out), 200)))
	}
	return string(out), nil
}

func firewalldRuns() bool {
	out, err := firewallCmd("firewall-cmd", "--state")
	return err == nil && strings.TrimSpace(out) == "running"
}

// firewalldState reads the rules of the zone that new network cards get.
func firewalldState() UFWState {
	s := UFWState{Installed: ufwInstalled(), NoNotes: true}
	if !s.Installed {
		return s
	}
	tool := "firewall-offline-cmd"
	if s.Active = firewalldRuns(); s.Active {
		tool = "firewall-cmd"
	}
	out, err := firewallCmd(tool, "--list-all")
	if err != nil {
		s.Error = err.Error()
		return s
	}
	s.Rules = parseFirewalld(out, func(service string) string {
		text, _ := firewallCmd(tool, "--info-service="+service)
		return firewalldLine(text, "ports")
	})
	return s
}

// firewalldLine gives what stands behind "name:" in a list of firewalld.
func firewalldLine(text, name string) string {
	for _, line := range strings.Split(text, "\n") {
		if key, value, ok := strings.Cut(strings.TrimSpace(line), ":"); ok && key == name {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

var richRuleRe = regexp.MustCompile(`^rule(?: priority="-?\d+")?(?: family="ipv[46]")?(?: source address="([^"]+)")?(?: port port="(\d+(?:-\d+)?)" protocol="(tcp|udp)")? (accept|drop|reject)$`)

// parseFirewalld reads "--list-all". ports tells which ports a service has. The Args
// of a rule are what removes it again.
func parseFirewalld(text string, ports func(service string) string) []UFWRule {
	rules := []UFWRule{}
	for _, name := range strings.Fields(firewalldLine(text, "services")) {
		r := UFWRule{Raw: "service " + name, Action: "allow", From: "Anywhere", Target: name, Args: []string{"--remove-service=" + name}}
		list := strings.Fields(ports(name))
		for _, p := range list {
			r.ports = append(r.ports, firewalldPorts(p)...)
		}
		if len(list) > 0 {
			r.Target, r.Comment = strings.Join(list, ", "), name
		}
		rules = append(rules, r)
	}
	for _, p := range strings.Fields(firewalldLine(text, "ports")) {
		rules = append(rules, UFWRule{Raw: "port " + p, Action: "allow", From: "Anywhere", Target: p, Args: []string{"--remove-port=" + p}, ports: firewalldPorts(p)})
	}
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); !strings.HasPrefix(line, "rule ") {
			continue
		}
		r := UFWRule{Raw: line, Action: "deny", From: "Anywhere", Target: line, Args: []string{"--remove-rich-rule=" + line}, partly: true}
		if m := richRuleRe.FindStringSubmatch(line); m != nil {
			r.partly, r.Target = false, "Any port"
			if m[4] == "accept" {
				r.Action = "allow"
			}
			if m[1] != "" {
				r.From = m[1]
			}
			if m[2] != "" {
				r.Target = m[2] + "/" + m[3]
				r.ports = firewalldPorts(r.Target)
			} else {
				r.ports, r.anyPort = []portRange{{1, 65535}}, true
			}
		} else if strings.Contains(line, " accept") {
			r.Action = "allow" // shown as it is; hostQ does not rely on it
		}
		rules = append(rules, r)
	}
	return rules
}

func firewalldPorts(spec string) []portRange { return parsePorts(strings.Replace(spec, "-", ":", 1)) }

// runFirewalld does what ufw would do with these arguments.
func runFirewalld(args ...string) error {
	line := strings.Join(args, " ")
	switch {
	case line == "--force enable":
		_, err := firewallCmd("systemctl", "enable", "--now", "firewalld")
		return err
	case line == "disable":
		_, err := firewallCmd("systemctl", "disable", "--now", "firewalld")
		return err
	case len(args) == 3 && args[0] == "--force" && args[1] == "delete" && strings.HasPrefix(args[2], "--remove-"):
		return changeFirewalld(args[2])
	}
	option, err := firewalldOption(args)
	if err != nil {
		return err
	}
	return changeFirewalld(option)
}

// firewalldOption translates a rule of ufw. firewalld keeps no notes.
func firewalldOption(args []string) (string, error) {
	verb := "--add-"
	if len(args) > 1 && args[0] == "delete" {
		verb, args = "--remove-", args[1:]
	}
	if len(args) > 2 && args[len(args)-2] == "comment" {
		args = args[:len(args)-2]
	}
	family := func(address string) string {
		if strings.Contains(address, ":") {
			return "ipv6"
		}
		return "ipv4"
	}
	dash := func(port string) string { return strings.Replace(port, ":", "-", 1) }
	switch {
	case len(args) == 2 && args[0] == "allow" && strings.Contains(args[1], "/"):
		return verb + "port=" + dash(args[1]), nil
	case len(args) == 9 && args[0] == "allow" && args[1] == "from":
		return verb + fmt.Sprintf(`rich-rule=rule family="%s" source address="%s" port port="%s" protocol="%s" accept`, family(args[2]), args[2], dash(args[6]), args[8]), nil
	case len(args) == 4 && args[0] == "prepend" && args[1] == "deny":
		return verb + fmt.Sprintf(`rich-rule=rule family="%s" source address="%s" drop`, family(args[3]), args[3]), nil
	}
	return "", errors.New("hostQ does not know this rule: " + strings.Join(args, " "))
}

// changeFirewalld changes the stored settings, and the ones in use when it runs.
func changeFirewalld(option string) error {
	if !firewalldRuns() {
		_, err := firewallCmd("firewall-offline-cmd", option)
		return err
	}
	if _, err := firewallCmd("firewall-cmd", "--permanent", option); err != nil {
		return err
	}
	_, err := firewallCmd("firewall-cmd", option)
	return err
}
