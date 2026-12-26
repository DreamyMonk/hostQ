package nginxrules

import (
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

// Nginx rules that a customer writes. The text itself never reaches Nginx:
// hostQ reads it, accepts only commands and values that stay inside the website,
// and writes the result again from what it understood.
//
// What must not be possible: naming a file of the server (root, alias, include),
// sending requests elsewhere (proxy_pass, fastcgi_pass), and a rewrite whose path
// is made of what the visitor sent, because Nginx does not clean ".." from it.

const (
	MaxText  = 20000
	MaxCount = 300
)

type ruleToken struct {
	text   string
	quoted bool
	line   int
}

func ruleError(line int, format string, args ...any) error {
	return fmt.Errorf("line %d: %s", line, fmt.Sprintf(format, args...))
}

// ruleTokens splits the text the way Nginx does. ";", "{" and "}" are tokens of
// their own.
func ruleTokens(text string) ([]ruleToken, error) {
	out, line := []ruleToken{}, 1
	for i := 0; i < len(text); {
		c := text[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '#':
			for i < len(text) && text[i] != '\n' {
				i++
			}
		case c == ';' || c == '{' || c == '}':
			out = append(out, ruleToken{string(c), false, line})
			i++
		case c == '"' || c == '\'':
			end := strings.IndexByte(text[i+1:], c)
			if end < 0 {
				return nil, ruleError(line, "a quotation mark is not closed")
			}
			out = append(out, ruleToken{text[i+1 : i+1+end], true, line})
			i += end + 2
			if i < len(text) && !strings.ContainsRune(" \t\r\n;{)", rune(text[i])) {
				return nil, ruleError(line, "a space is missing after the quotation mark")
			}
		default:
			start := i
			for i < len(text) && !strings.ContainsRune(" \t\r\n;{", rune(text[i])) {
				i++
			}
			out = append(out, ruleToken{text[start:i], false, line})
		}
	}
	for _, t := range out {
		for _, c := range t.text {
			if c < 32 || c == 127 || c == '"' || c == '\'' {
				return nil, ruleError(t.line, "a value has a character that is not allowed")
			}
		}
		if strings.Contains(t.text, "${") || strings.Contains(t.text, `\\`) || strings.HasSuffix(t.text, `\`) {
			return nil, ruleError(t.line, "%s cannot be used", t.text)
		}
	}
	return out, nil
}

// ruleVars tell a website nothing it does not know.
var ruleVars = map[string]bool{"uri": true, "request_uri": true, "host": true, "http_host": true, "scheme": true, "args": true, "query_string": true, "is_args": true,
	"request_method": true, "remote_addr": true, "http_user_agent": true, "http_referer": true, "http_origin": true, "http_accept": true, "http_cookie": true, "server_name": true}

var ruleVarRe = regexp.MustCompile(`\$([A-Za-z0-9_]*)`)

func checkRuleVars(t ruleToken) error {
	for _, m := range ruleVarRe.FindAllStringSubmatch(t.text, -1) {
		if !ruleVars[m[1]] && !(len(m[1]) == 1 && m[1] >= "1" && m[1] <= "9") && !strings.HasPrefix(m[1], "arg_") {
			return ruleError(t.line, "the variable %s cannot be used here", m[0])
		}
	}
	return nil
}

// ruleRegexp allows expressions that are quick: a repeated group can keep the
// web server of everybody busy for seconds.
func ruleRegexp(t ruleToken) error {
	if len(t.text) > 300 {
		return ruleError(t.line, "this expression is too long")
	}
	if _, err := regexp.Compile(t.text); err != nil {
		return ruleError(t.line, "this expression cannot be used: %s", t.text)
	}
	if rest := strings.NewReplacer("(?:", "", "(?i)", "").Replace(t.text); strings.Contains(rest, "(?") {
		return ruleError(t.line, "of the groups that start with (? only (?: can be used") // names would set variables
	}
	for i := 1; i < len(t.text); i++ {
		if strings.IndexByte("*+{", t.text[i]) >= 0 && t.text[i-1] == ')' {
			return ruleError(t.line, "a group in brackets cannot be repeated with %c", t.text[i])
		}
	}
	if expressionCost(t.text) > costMax {
		return ruleError(t.line, "%s could keep the web server busy for too long. Begin it with ^ and use * and + less often", t.text)
	}
	return nil
}

// ownPath is a fixed address inside the website. Only the part after "?" may
// have variables.
func ownPath(t ruleToken) error {
	path := strings.SplitN(t.text, "?", 2)[0]
	if !strings.HasPrefix(path, "/") || strings.ContainsAny(path, `$\%`) || strings.Contains(path, "..") {
		return ruleError(t.line, "%s must be a fixed address like /index.php?page=$1. Before the ? there can be no variables", t.text)
	}
	return checkRuleVars(t)
}

func ruleQuote(s string) string { return `"` + s + `"` }

var (
	headerNameRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,60}$`)
	expiresRe    = regexp.MustCompile(`^(?:-1|0|off|epoch|max|[0-9]{1,6}[smhdwMy]?)$`)
	fileTestVar  = "$request_filename"
)

// Build turns the text into rules that are safe to include.
func Build(text string) (string, error) {
	if len(text) > MaxText {
		return "", errors.New("the rules are too long")
	}
	tokens, err := ruleTokens(text)
	if err != nil || len(tokens) == 0 {
		return "", err
	}
	p := ruleParser{tokens: tokens}
	if err := p.block("server"); err != nil {
		return "", err
	}
	return p.out.String(), nil
}

type ruleParser struct {
	tokens []ruleToken
	at     int
	count  int
	depth  int
	out    strings.Builder
}

func (p *ruleParser) block(where string) error {
	for p.at < len(p.tokens) {
		name := p.tokens[p.at]
		if !name.quoted && name.text == "}" {
			if where == "server" {
				return ruleError(name.line, "there is a } too many")
			}
			return nil
		}
		if p.count++; p.count > MaxCount {
			return errors.New("there are too many rules")
		}
		p.at++
		args, end := []ruleToken{}, ""
		for end == "" {
			if p.at >= len(p.tokens) {
				return ruleError(name.line, "a ; is missing after %s", name.text)
			}
			t := p.tokens[p.at]
			p.at++
			switch {
			case !t.quoted && (t.text == ";" || t.text == "{"):
				end = t.text
			case !t.quoted && t.text == "}":
				return ruleError(name.line, "a ; is missing after %s", name.text)
			default:
				args = append(args, t)
			}
		}
		if err := p.directive(where, name, args, end == "{"); err != nil {
			return err
		}
	}
	if where != "server" {
		return errors.New("a } is missing at the end")
	}
	return nil
}

func (p *ruleParser) write(s string) {
	p.out.WriteString(strings.Repeat("    ", p.depth+1) + s + "\n")
}

func (p *ruleParser) directive(where string, name ruleToken, args []ruleToken, opens bool) error {
	bad := func(example string) error {
		return ruleError(name.line, "%s is written like this: %s", name.text, example)
	}
	if opens != (name.text == "location" || name.text == "if") {
		return ruleError(name.line, "%s cannot be used like this", name.text)
	}
	line := name.text
	switch name.text {
	case "rewrite":
		if len(args) < 2 || len(args) > 3 {
			return bad("rewrite ^/shop/([^/]+)$ /index.php?cat=$1 last;")
		}
		flag := ""
		if len(args) == 3 {
			flag = args[2].text
		}
		if err := ruleRegexp(args[0]); err != nil {
			return err
		}
		to := args[1]
		switch flag {
		case "redirect", "permanent": // goes to the browser
			if !strings.HasPrefix(to.text, "/") && !strings.HasPrefix(to.text, "http://") && !strings.HasPrefix(to.text, "https://") {
				return bad("rewrite ^/old$ /new permanent;")
			}
			if err := checkRuleVars(to); err != nil {
				return err
			}
		case "", "last", "break":
			if err := ownPath(to); err != nil {
				return err
			}
			if flag == "break" { // would stay in this place, past the rule that runs PHP
				flag = "last"
			}
		default:
			return bad("rewrite ^/old$ /new permanent;")
		}
		line += " " + ruleQuote(args[0].text) + " " + strings.TrimSpace(ruleQuote(to.text)+" "+flag)
	case "return":
		if len(args) < 1 || len(args) > 2 {
			return bad("return 301 https://example.org/;")
		}
		if code, err := strconv.Atoi(args[0].text); err != nil || code < 200 || code > 599 {
			return bad("return 404;")
		}
		line += " " + args[0].text
		if len(args) == 2 {
			if err := checkRuleVars(args[1]); err != nil {
				return err
			}
			line += " " + ruleQuote(args[1].text)
		}
	case "add_header":
		if len(args) < 2 || len(args) > 3 || !headerNameRe.MatchString(args[0].text) || len(args) == 3 && args[2].text != "always" {
			return bad("add_header X-Frame-Options SAMEORIGIN always;")
		}
		if err := checkRuleVars(args[1]); err != nil {
			return err
		}
		line += " " + args[0].text + " " + ruleQuote(args[1].text)
		if len(args) == 3 {
			line += " always"
		}
	case "expires":
		if len(args) != 1 || !expiresRe.MatchString(args[0].text) {
			return bad("expires 7d;")
		}
		line += " " + args[0].text
	case "deny", "allow":
		if len(args) != 1 {
			return bad("deny 203.0.113.7;")
		}
		ip := "all"
		if args[0].text != "all" {
			var err error
			if ip, err = BlockedAddress(args[0].text); err != nil {
				return ruleError(name.line, "%s", err)
			}
		}
		line += " " + ip
	case "error_page":
		if len(args) < 2 {
			return bad("error_page 404 /404.html;")
		}
		for _, c := range args[:len(args)-1] {
			if code, err := strconv.Atoi(c.text); err != nil || code < 300 || code > 599 {
				return bad("error_page 404 /404.html;")
			}
			line += " " + c.text
		}
		page := args[len(args)-1]
		if err := ownPath(page); err != nil {
			return err
		}
		line += " " + ruleQuote(page.text)
	case "try_files":
		if where != "location" || len(args) < 2 {
			return bad("location / { try_files $uri $uri/ /index.php?$args; }")
		}
		for i, t := range args {
			last := i == len(args)-1
			switch {
			case !last && (t.text == "$uri" || t.text == "$uri/" || t.text == "$uri.html"):
			case last && (t.text == "=404" || t.text == "=403" || t.text == "=410"):
			case !last && strings.Contains(strings.ToLower(t.text), ".php"):
				return ruleError(t.line, "a PHP file can only be the last one, or visitors would see its code")
			default:
				if err := ownPath(t); err != nil {
					return err
				}
				// In front of the last one, a ? is a letter of the file's name.
				if !last && strings.ContainsAny(t.text, "?$") {
					return ruleError(t.line, "%s can only be the last one, because it has a ? or a variable", t.text)
				}
			}
			line += " " + ruleQuote(t.text)
		}
	case "location":
		return p.location(where, name, args, bad)
	case "if":
		return p.condition(where, name, args, bad)
	default:
		return ruleError(name.line, "%s is not allowed here. You can use rewrite, return, location, if, try_files, add_header, expires, error_page, allow and deny", name.text)
	}
	p.write(line + ";")
	return nil
}

func (p *ruleParser) inside(where, line string) error {
	p.write(line + " {")
	p.depth++
	err := p.block(where)
	p.depth--
	p.at++ // the closing bracket
	p.write("}")
	return err
}

func (p *ruleParser) location(where string, name ruleToken, args []ruleToken, bad func(string) error) error {
	if where != "server" {
		return ruleError(name.line, "a location cannot be inside another block")
	}
	switch {
	case len(args) == 1 && strings.HasPrefix(args[0].text, "/"):
	case len(args) == 2 && args[0].text == "=" && strings.HasPrefix(args[1].text, "/"):
		path := strings.ToLower(args[1].text)
		// These come before the rules that run PHP and that hide files like .env.
		if strings.Contains(path, ".php") || strings.Contains(path, "/.") {
			return ruleError(name.line, "use a rewrite or return rule for %s: a location would show the file itself", args[1].text)
		}
	case len(args) == 2 && (args[0].text == "~" || args[0].text == "~*"):
		if err := ruleRegexp(args[1]); err != nil {
			return err
		}
	default:
		return bad("location /shop/ { ... }  or  location ~ ^/shop { ... }")
	}
	line := "location"
	if len(args) == 2 {
		line += " " + args[0].text
	}
	return p.inside("location", line+" "+ruleQuote(args[len(args)-1].text))
}

func (p *ruleParser) condition(where string, name ruleToken, args []ruleToken, bad func(string) error) error {
	const example = `if ($host = www.example.com) { return 301 https://example.com$request_uri; }`
	if where == "if" {
		return ruleError(name.line, "an if cannot be inside another if")
	}
	// Brackets may touch the values or stand alone.
	if len(args) == 0 || !strings.HasPrefix(args[0].text, "(") || args[0].quoted {
		return bad(example)
	}
	args = append([]ruleToken{}, args...)
	args[0].text = args[0].text[1:]
	last := &args[len(args)-1]
	switch {
	case last.quoted && strings.HasSuffix(last.text, ")"), !strings.HasSuffix(last.text, ")"):
		return bad(example)
	}
	last.text = strings.TrimSuffix(last.text, ")")
	parts := []ruleToken{}
	for _, t := range args {
		if t.text != "" || t.quoted {
			parts = append(parts, t)
		}
	}
	tests := map[string]bool{"-f": true, "!-f": true, "-d": true, "!-d": true, "-e": true, "!-e": true}
	line := ""
	switch {
	case len(parts) == 2 && tests[parts[0].text] && parts[1].text == fileTestVar:
		line = parts[0].text + " " + fileTestVar
	case len(parts) == 1 || len(parts) == 3:
		if m := ruleVarRe.FindString(parts[0].text); m == "" || m != parts[0].text {
			return bad(example)
		}
		if err := checkRuleVars(parts[0]); err != nil {
			return err
		}
		line = parts[0].text
		if len(parts) == 1 {
			break
		}
		switch parts[1].text {
		case "=", "!=":
			if err := checkRuleVars(parts[2]); err != nil {
				return err
			}
		case "~", "~*", "!~", "!~*":
			if err := ruleRegexp(parts[2]); err != nil {
				return err
			}
		default:
			return bad(example)
		}
		line += " " + parts[1].text + " " + ruleQuote(parts[2].text)
	default:
		return bad(example)
	}
	return p.inside("if", "if ("+line+")")
}

// BlockedAddress checks an address or a range of visitors.
func BlockedAddress(s string) (string, error) {
	bad := errors.New(s + " is not an address like 203.0.113.7 or 203.0.113.0/24")
	if !strings.Contains(s, "/") {
		ip, err := netip.ParseAddr(s)
		if err != nil || ip.Zone() != "" {
			return "", bad
		}
		if ip.IsLoopback() {
			return "", errors.New(s + " is this server itself")
		}
		return ip.String(), nil
	}
	p, err := netip.ParsePrefix(s)
	if err != nil {
		return "", bad
	}
	if p.Bits() < 8 {
		return "", errors.New(s + " would block a large part of the internet")
	}
	if p.Overlaps(netip.MustParsePrefix("127.0.0.0/8")) || p.Contains(netip.MustParseAddr("::1")) {
		return "", errors.New(s + " is this server itself")
	}
	return p.Masked().String(), nil
}
