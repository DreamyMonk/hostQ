package panel

import (
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/web"
)

// UFWRule is one rule from `ufw show added`. Raw is the exact text ufw printed;
// deletes look the rule up again by Raw, so a stale page can never remove a
// different rule than the one the operator clicked.
type UFWRule struct {
	Raw     string
	Action  string // allow, limit, deny, reject
	Target  string // "443/tcp", "Any port", "OpenSSH"
	From    string // "Anywhere" or an address
	Comment string
	Args    []string // the rule as ufw arguments, without its comment
	ports   []portRange
	out     bool // for traffic that leaves the server
	partly  bool // only on one network card or one of the server's addresses
	anyPort bool
}

type portRange struct{ lo, hi int }

// UFWState is the port-firewall half of the Firewall page.
type UFWState struct {
	Installed bool
	Active    bool
	Rules     []UFWRule
	Error     string
	NoNotes   bool // firewalld cannot keep a note with a rule
}

var (
	ufwPortRe    = regexp.MustCompile(`^\d{1,5}(:\d{1,5})?$`)
	ufwCommentRe = regexp.MustCompile(`[^A-Za-z0-9 ._-]+`)
	ufwApps      = map[string][]portRange{
		"OpenSSH":       {{22, 22}},
		"Nginx Full":    {{80, 80}, {443, 443}},
		"Nginx HTTP":    {{80, 80}},
		"Nginx HTTPS":   {{443, 443}},
		"Apache Full":   {{80, 80}, {443, 443}},
		"Apache":        {{80, 80}},
		"Apache Secure": {{443, 443}},
	}
)

// splitQuoted splits a ufw rule line on spaces, honouring single quotes.
func splitQuoted(s string) []string {
	var out []string
	cur, inQuote, has := strings.Builder{}, false, false
	for _, c := range s {
		switch {
		case c == '\'':
			inQuote, has = !inQuote, true
		case c == ' ' && !inQuote:
			if has {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(c)
			has = true
		}
	}
	if has {
		out = append(out, cur.String())
	}
	return out
}

func parsePorts(spec string) []portRange {
	if app, ok := ufwApps[spec]; ok {
		return app
	}
	if i := strings.IndexByte(spec, '/'); i >= 0 {
		if spec[i+1:] == "udp" {
			return nil // SSH, web and the panel are all TCP
		}
		spec = spec[:i]
	}
	var out []portRange
	for _, p := range strings.Split(spec, ",") {
		lo, hi := p, p
		if i := strings.IndexByte(p, ':'); i >= 0 {
			lo, hi = p[:i], p[i+1:]
		}
		l, err1 := strconv.Atoi(lo)
		h, err2 := strconv.Atoi(hi)
		if err1 == nil && err2 == nil {
			out = append(out, portRange{l, h})
		}
	}
	return out
}

// parseUFWRules reads the output of `ufw show added`, which lists rules in the
// same form ufw accepts them and works while the firewall is off.
func parseUFWRules(out string) []UFWRule {
	rules := []UFWRule{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "ufw ") {
			continue
		}
		f := splitQuoted(line)[1:]
		if len(f) > 1 && f[0] == "route" {
			continue // forwarding rules are not port rules
		}
		if len(f) < 2 {
			continue
		}
		r := UFWRule{Raw: line, Action: f[0], From: "Anywhere", Target: "Any port"}
		for i, w := range f {
			if w == "comment" && i+1 < len(f) {
				r.Comment = f[i+1]
				f = f[:i]
				break
			}
		}
		r.Args = f
		rest := f[1:]
		for len(rest) > 1 {
			switch rest[0] {
			case "in", "out":
				r.out = rest[0] == "out"
				rest = rest[1:]
				continue
			case "on":
				r.partly, r.Target = true, "Any port on "+rest[1]
				rest = rest[2:]
				continue
			case "log", "log-all":
				rest = rest[1:]
				continue
			}
			break
		}
		if len(rest) == 1 {
			r.Target = rest[0]
			r.ports = parsePorts(rest[0])
		} else {
			port, proto := "", ""
			for i := 1; i+1 < len(f); i++ {
				switch f[i] {
				case "from":
					if f[i+1] != "any" {
						r.From = f[i+1]
					}
				case "to":
					r.partly = r.partly || f[i+1] != "any"
				case "port", "app":
					port = f[i+1]
				case "proto":
					proto = f[i+1]
				}
			}
			switch {
			case port != "" && proto != "":
				r.Target = port + "/" + proto
			case port != "":
				r.Target = port
			}
			if port == "" {
				r.ports, r.anyPort = []portRange{{1, 65535}}, true
			} else {
				r.ports = parsePorts(r.Target)
			}
		}
		rules = append(rules, r)
	}
	return rules
}

// opens reports whether the rule lets traffic in to a TCP port, for anyone at all.
func (r UFWRule) opens(port int) bool {
	if r.out || r.Action != "allow" && r.Action != "limit" {
		return false
	}
	for _, p := range r.ports {
		if port >= p.lo && port <= p.hi {
			return true
		}
	}
	return false
}

// keepsOpen reports whether the port can be relied on when other rules go. A
// rule for one network card, or one that trusts an address without naming a
// port (a VPN, an office), is not meant as the way in to this port.
func (r UFWRule) keepsOpen(port int) bool {
	return r.opens(port) && !r.partly && (r.From == "Anywhere" || !r.anyPort)
}

// lastOpener returns the first essential port that only the rule at index i
// keeps open, or 0. Closing that port would cut off SSH, the websites, or the
// panel page the operator is using.
func lastOpener(rules []UFWRule, i int, essential []int) int {
	for _, port := range essential {
		if !rules[i].opens(port) {
			continue
		}
		others := false
		for j, r := range rules {
			if j != i && r.keepsOpen(port) {
				others = true
				break
			}
		}
		if !others {
			return port
		}
	}
	return 0
}

var ssListenRe = regexp.MustCompile(`:(\d+)\s.*"sshd"`)

var socketPortRe = regexp.MustCompile(`:(\d+) \(Stream\)`)

// socketPorts reads what systemd listens on: Listen=0.0.0.0:22 (Stream).
func socketPorts(text string) (ports []int) {
	seen := map[int]bool{}
	for _, m := range socketPortRe.FindAllStringSubmatch(text, -1) {
		if p, err := strconv.Atoi(m[1]); err == nil && !seen[p] {
			seen[p] = true
			ports = append(ports, p)
		}
	}
	return ports
}

// readSSHPorts joins what the settings, the open connections and systemd say. They
// differ after somebody changed the settings without a restart. "Port" stays 22 in the
// settings when only ListenAddress names another one.
func readSSHPorts(settings, listening, socket string) (ports []int) {
	seen := map[int]bool{}
	add := func(text string) {
		if p, err := strconv.Atoi(text); err == nil && p > 0 && !seen[p] {
			seen[p] = true
			ports = append(ports, p)
		}
	}
	general := []string{}
	for _, line := range strings.Split(settings, "\n") {
		f := strings.Fields(strings.ToLower(line))
		if len(f) >= 2 && f[0] == "port" {
			general = append(general, f[1])
		} else if len(f) >= 2 && f[0] == "listenaddress" {
			if _, p, err := net.SplitHostPort(f[1]); err == nil {
				add(p)
			}
		}
	}
	if len(ports) == 0 {
		for _, p := range general {
			add(p)
		}
	}
	for _, m := range ssListenRe.FindAllStringSubmatch(listening, -1) {
		add(m[1])
	}
	for _, p := range socketPorts(socket) {
		add(strconv.Itoa(p))
	}
	return ports
}

// sshPorts returns the ports sshd really listens on, so a custom SSH port gets
// the same protection as 22. known is false when nothing could tell.
func sshPorts() (ports []int, known bool) {
	settings, _ := exec.Command("/usr/sbin/sshd", "-T").Output()
	listening, _ := exec.Command("ss", "-Htlnp").Output()
	socket := []byte{} // since Ubuntu 24.04 sshd starts with the first visitor
	if out, err := exec.Command("systemctl", "is-active", "ssh.socket").Output(); err == nil && strings.TrimSpace(string(out)) == "active" {
		socket, _ = exec.Command("systemctl", "show", "-p", "Listen", "ssh.socket").Output()
	}
	ports = readSSHPorts(string(settings), string(listening), string(socket))
	if len(ports) == 0 {
		return []int{22}, !system.FileExists("/usr/sbin/sshd")
	}
	return ports, true
}

// portsToOpen returns the ports that need a new rule before the firewall goes
// on. It refuses when a port the operator needs is limited to other addresses:
// opening it to everyone would undo what somebody decided.
func portsToOpen(rules []UFWRule, public, own []int, ip string) ([]int, error) {
	var missing []int
	for _, port := range append(append([]int{}, own...), public...) {
		mine := false
		for _, p := range own {
			mine = mine || p == port
		}
		open, limited := false, ""
		for _, r := range rules {
			if !r.keepsOpen(port) {
				continue
			}
			if r.From == "Anywhere" || !mine || web.AddressMatches(ip, r.From) {
				open = true
			} else {
				limited = r.From
			}
		}
		if open {
			continue
		}
		if limited != "" {
			return nil, fmt.Errorf("Not turned on: port %d is only open to %s, and your address is %s. You would be locked out. Open port %d for your address first", port, limited, ip, port)
		}
		missing = append(missing, port)
	}
	return missing, nil
}

func portOf(addr string) int {
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(p)
	return n
}

// essentialPorts are the ports the operator cannot close from the panel. The
// direct panel port counts only while the operator is connected through it.
func (a *App) essentialPorts(r *http.Request) []int {
	ports, _ := sshPorts()
	ports = append(ports, 80, 443)
	if p := portOf(a.cfg.Addr); p != 0 && portOf(r.Host) == p {
		ports = append(ports, p)
	}
	return ports
}

func ufwInstalled() bool {
	name := "ufw"
	if usesFirewalld() {
		name = "firewall-cmd"
	}
	_, err := exec.LookPath(name)
	return err == nil
}

func ufwState() UFWState {
	if usesFirewalld() {
		return firewalldState()
	}
	s := UFWState{Installed: ufwInstalled()}
	if !s.Installed {
		return s
	}
	out, err := exec.Command("ufw", "status").CombinedOutput()
	if err != nil {
		s.Error = system.Tail(string(out), 200)
		return s
	}
	s.Active = strings.Contains(string(out), "Status: active")
	out, err = exec.Command("ufw", "show", "added").CombinedOutput()
	if err != nil {
		s.Error = system.Tail(string(out), 200)
		return s
	}
	s.Rules = parseUFWRules(string(out))
	return s
}

// openPortArgs validates the "open a port" form and turns it into ufw arguments.
func openPortArgs(port, proto, from, comment string) ([]string, error) {
	port = strings.ReplaceAll(strings.TrimSpace(port), "-", ":")
	if !ufwPortRe.MatchString(port) {
		return nil, fmt.Errorf("enter a port such as 3306, or a range such as 6000-6010")
	}
	for _, p := range parsePorts(port) {
		if p.lo < 1 || p.hi > 65535 || p.lo > p.hi {
			return nil, fmt.Errorf("ports go from 1 to 65535")
		}
	}
	if proto != "tcp" && proto != "udp" {
		return nil, fmt.Errorf("choose TCP or UDP")
	}
	args := []string{"allow"}
	from = strings.TrimSpace(from)
	if from == "" {
		args = append(args, port+"/"+proto)
	} else {
		addr, err := cleanAddress(from)
		if err != nil {
			return nil, err
		}
		args = append(args, "from", addr, "to", "any", "port", port, "proto", proto)
	}
	if c := strings.Join(strings.Fields(ufwCommentRe.ReplaceAllString(comment, " ")), " "); c != "" {
		if len(c) > 60 {
			c = c[:60]
		}
		args = append(args, "comment", c)
	}
	return args, nil
}

// cleanAddress accepts a single IP or a CIDR range and returns it normalised.
func cleanAddress(s string) (string, error) {
	s = strings.TrimSpace(s)
	if ip := net.ParseIP(s); ip != nil {
		return ip.String(), nil
	}
	if _, n, err := net.ParseCIDR(s); err == nil {
		return n.String(), nil
	}
	return "", fmt.Errorf("%q is not an IP address or range", s)
}

// blockIPArgs builds the rule that blocks an address, refusing ones that would
// block the server itself or the operator. ufw stops at the first match, so the
// block has to go in front of the allow rules.
func blockIPArgs(ip string, r *http.Request) ([]string, error) {
	addr, err := cleanAddress(ip)
	if err != nil {
		return nil, err
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	for _, own := range []string{"127.0.0.1", "::1", web.ClientIP(r), r.Header.Get("X-Real-IP"), host} {
		if own != "" && web.AddressMatches(own, addr) {
			return nil, fmt.Errorf("%s includes your own address or this server, so it was not blocked", addr)
		}
	}
	return []string{"prepend", "deny", "from", addr}, nil
}

func runUFW(args ...string) error {
	if usesFirewalld() {
		return runFirewalld(args...)
	}
	out, err := exec.Command("ufw", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s", strings.TrimSpace(system.Tail(string(out), 200)))
	}
	return nil
}

// ufwAction handles the port-firewall forms and returns the message to show.
func (a *App) ufwAction(r *http.Request) string {
	action := r.FormValue("action")
	done := func(target, ok string, err error) string {
		status := "success"
		if err != nil {
			status, ok = "failure", err.Error()
		}
		a.audit("firewall."+strings.TrimPrefix(action, "ufw-"), status, target)
		return ok
	}
	if action == "ufw-install" {
		out, err := aptInstall("ufw")
		if err != nil {
			err = fmt.Errorf("install failed: %s", system.Tail(string(out), 200))
		}
		return done("", "Firewall installed. Turn it on when you are ready.", err)
	}
	if !ufwInstalled() {
		return "The firewall is not installed."
	}
	switch action {
	case "ufw-open":
		args, err := openPortArgs(r.FormValue("port"), r.FormValue("proto"), r.FormValue("from"), r.FormValue("comment"))
		if err == nil {
			err = runUFW(args...)
		}
		return done(strings.Join(args, " "), "Port "+r.FormValue("port")+" is open.", err)
	case "ufw-block":
		args, err := blockIPArgs(r.FormValue("ip"), r)
		if err == nil {
			err = runUFW(args...)
		}
		return done(r.FormValue("ip"), "Blocked "+r.FormValue("ip")+".", err)
	case "ufw-delete":
		raw := r.FormValue("rule")
		rules := ufwState().Rules
		for i, rule := range rules {
			if rule.Raw != raw {
				continue
			}
			if port := lastOpener(rules, i, a.essentialPorts(r)); port != 0 {
				return done(raw, "", fmt.Errorf("kept: this is the only rule that opens port %d, and closing it would cut off SSH, your websites or this panel. Add a narrower rule for that port first, then remove this one", port))
			}
			return done(raw, "Rule removed.", runUFW(append([]string{"--force", "delete"}, rule.Args...)...))
		}
		return "That rule no longer exists."
	case "ufw-enable":
		// Make sure turning it on cannot lock anyone out.
		ssh, known := sshPorts()
		if !known {
			return done("", "", fmt.Errorf("Not turned on: hostQ could not find out which port SSH uses, and you could be locked out. Check it on the server with: sudo sshd -T"))
		}
		own := ssh
		if p := portOf(a.cfg.Addr); p != 0 {
			own = append(own, p)
		}
		missing, err := portsToOpen(ufwState().Rules, []int{80, 443}, own, web.ClientIP(r))
		if err != nil {
			return done("", "", err)
		}
		for _, port := range missing {
			if err := runUFW("allow", strconv.Itoa(port)+"/tcp", "comment", "hostQ"); err != nil {
				return done("", "", err)
			}
		}
		return done("", "Firewall is on.", runUFW("--force", "enable"))
	case "ufw-disable":
		return done("", "Firewall is off. Every port that a service listens on is now reachable.", runUFW("disable"))
	}
	return "Unknown action."
}
