package cloudflare

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/system"
)

type Record struct {
	ID       string `json:"id,omitempty"`
	Type     string `json:"type"`
	Name     string `json:"name"`
	Content  string `json:"content"`
	Priority *int   `json:"priority,omitempty"`
	Proxied  *bool  `json:"proxied,omitempty"`
	TTL      int    `json:"ttl,omitempty"`
}

func (r Record) Orange() bool { return r.Proxied != nil && *r.Proxied }

func (r Record) Prio() int {
	if r.Priority == nil {
		return 10
	}
	return *r.Priority
}

// Text shows a TXT record without the quotes that DNS puts around it.
func (r Record) Text() string {
	if r.Type == "TXT" && len(r.Content) > 1 && strings.HasPrefix(r.Content, `"`) && strings.HasSuffix(r.Content, `"`) {
		return strings.ReplaceAll(r.Content[1:len(r.Content)-1], `" "`, "")
	}
	return r.Content
}

const DNSNeed = "DNS: Edit"

var types = []string{"A", "AAAA", "CNAME", "MX", "TXT"}

var nameRe = regexp.MustCompile(`^(?:\*\.)?(?:[a-z0-9_](?:[a-z0-9_-]{0,61}[a-z0-9_])?\.)+[a-z0-9-]{2,63}$`)

// RecordFrom checks what somebody typed.
func RecordFrom(form url.Values, zone string) (Record, error) {
	get := func(k string) string { return strings.TrimSpace(form.Get(k)) }
	host := func(s string) string { return strings.TrimSuffix(strings.ToLower(s), ".") }
	r := Record{Type: strings.ToUpper(get("type")), Name: host(get("name")), Content: get("content"), TTL: 1}
	if r.Name == "" || r.Name == "@" {
		r.Name = zone
	} else if r.Name != zone && !strings.HasSuffix(r.Name, "."+zone) {
		r.Name += "." + zone
	}
	if !nameRe.MatchString(r.Name) || len(r.Name) > 253 {
		return r, errors.New("the name can have letters, numbers, dots and dashes. Use @ for the domain itself")
	}
	ip := net.ParseIP(r.Content)
	switch r.Type {
	case "A":
		if ip == nil || ip.To4() == nil {
			return r, errors.New("an A record needs an IPv4 address, such as 203.0.113.7")
		}
	case "AAAA":
		if ip == nil || ip.To4() != nil {
			return r, errors.New("an AAAA record needs an IPv6 address, such as 2001:db8::7")
		}
	case "CNAME", "MX":
		r.Content = host(r.Content)
		if !nameRe.MatchString(r.Content) {
			return r, errors.New("this kind of record needs a name, such as mail.example.com")
		}
		if r.Type == "MX" {
			p, err := strconv.Atoi(get("priority"))
			if err != nil || p < 0 || p > 65535 {
				return r, errors.New("the priority is a number, usually 10")
			}
			r.Priority = &p
		}
	case "TXT":
		text := Record{Type: "TXT", Content: r.Content}.Text()
		if text == "" || len(text) > 2000 || strings.ContainsAny(text, "\r\n\"\\") {
			return r, errors.New("paste the text in one line, without quotes")
		}
		r.Content = quoteTXT(text)
	default:
		return r, errors.New("choose A, AAAA, CNAME, MX or TXT")
	}
	if r.Type == "A" || r.Type == "AAAA" || r.Type == "CNAME" {
		on := form.Get("proxied") == "1"
		r.Proxied = &on
	}
	return r, nil
}

// quoteTXT writes the form that DNS uses: parts of at most 255 bytes.
func quoteTXT(text string) string {
	parts := []string{}
	for len(text) > 255 {
		parts, text = append(parts, `"`+text[:255]+`"`), text[255:]
	}
	return strings.Join(append(parts, `"`+text+`"`), " ")
}

// Change is one step, shown before it is done.
type Change struct {
	Do       string // add, change or delete
	Name     string
	Old, New string
	ID       string
	OldType  string
	Rec      Record
}

// PointPlan finds what keeps names from leading here. It looks only at A, AAAA
// and CNAME records, so that mail and proofs of ownership stay as they are.
func PointPlan(records []Record, names []string, ip4, ip6 string, orange bool) []Change {
	plan := []Change{}
	for _, name := range names {
		var v4, v6, alias []Record
		for _, r := range records {
			if r.Name != name {
				continue
			}
			switch r.Type {
			case "A":
				v4 = append(v4, r)
			case "AAAA":
				v6 = append(v6, r)
			case "CNAME":
				alias = append(alias, r)
			}
		}
		if len(alias) > 0 && alias[0].Content != name && system.Has(names, strings.ToLower(alias[0].Content)) {
			continue // www that follows the main name, which is in this list
		}
		proxied := orange
		set := func(old *Record, kind, ip string) {
			next := Change{Do: "add", Name: name, New: kind + " " + ip}
			if old != nil {
				on := old.Orange()
				next.Do, next.Old, next.ID, next.OldType, proxied = "change", old.Type+" "+old.Content, old.ID, old.Type, on
			}
			on := proxied
			next.Rec = Record{Type: kind, Name: name, Content: ip, Proxied: &on, TTL: 1}
			plan = append(plan, next)
		}
		drop := func(r Record) {
			plan = append(plan, Change{Do: "delete", Name: name, Old: r.Type + " " + r.Content, ID: r.ID, OldType: r.Type})
		}
		// One record of each kind may stay: the one that is right already.
		keep := func(list []Record, kind, ip string) {
			right := -1
			for i, r := range list {
				if ip != "" && net.ParseIP(r.Content).Equal(net.ParseIP(ip)) {
					right = i
				}
			}
			for i := range list {
				switch {
				case i == right:
				case right < 0 && i == 0 && ip != "":
					set(&list[0], kind, ip)
				default:
					drop(list[i])
				}
			}
		}
		if len(alias) > 0 {
			set(&alias[0], "A", ip4)
			continue
		}
		if keep(v4, "A", ip4); len(v4) == 0 {
			set(nil, "A", ip4)
		}
		keep(v6, "AAAA", ip6)
	}
	return plan
}

// PlanKey names a plan, so that only what was shown is done.
func PlanKey(plan []Change) string {
	h := sha256.New()
	for _, c := range plan {
		fmt.Fprintf(h, "%s|%s|%s|%s|%s|%v\n", c.Do, c.Name, c.Old, c.New, c.ID, c.Rec.Orange())
	}
	return hex.EncodeToString(h.Sum(nil)[:12])
}

// Orange tells whether the new record goes through Cloudflare.
func (c Change) Orange() bool { return c.Rec.Orange() }

// TokenURL opens Cloudflare's page for a new token with most permissions
// chosen. It names nothing about this server.
func TokenURL() string {
	keys, _ := json.Marshal([]map[string]string{{"key": "zone", "type": "read"}, {"key": "zone_settings", "type": "edit"}, {"key": "dns", "type": "edit"}, {"key": "cache", "type": "purge"}})
	return "https://dash.cloudflare.com/profile/api-tokens?permissionGroupKeys=" + url.QueryEscape(string(keys)) + "&accountId=*&zoneId=all&name=hostQ"
}
