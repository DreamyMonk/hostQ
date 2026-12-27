// Package cloudflare talks to Cloudflare: its settings, rules and DNS records for one
// domain. Which customer may change what is decided by the panel.
package cloudflare

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

var API = "https://api.cloudflare.com/client/v4"

var client = &http.Client{Timeout: 20 * time.Second}

const AttackTime = time.Hour

type Conn struct {
	Token  string `json:"token"`
	ZoneID string `json:"zone_id"`
	Zone   string `json:"zone"`
	By     string `json:"by"` // the customer who connected it, or cfByAdmin
	// Edge: Cloudflare keeps finished pages of this website.
	Edge bool `json:"edge,omitempty"`
	// Under Attack mode that was turned on here, and what to go back to.
	AttackUntil  time.Time `json:"attack_until,omitempty"`
	AttackBefore string    `json:"attack_before,omitempty"`
	Problem      string    `json:"problem,omitempty"`
}

func (c Conn) On() bool { return c.Token != "" }

// Error is a refusal in words that customers may read too.
type Error struct {
	text   string
	status int
}

func (e *Error) Error() string { return e.text }

// call sends one request. need names the permission the token must have.
func (c Conn) Call(method, path string, in, out any, need string) error {
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, API+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "hostQ")
	resp, err := client.Do(req)
	if err != nil {
		return &Error{text: "Cloudflare could not be reached. Try again in a minute"}
	}
	defer resp.Body.Close()
	var reply struct {
		Success bool `json:"success"`
		Errors  []struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"errors"`
		Result json.RawMessage `json:"result"`
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	bad := json.Unmarshal(data, &reply) != nil
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return &Error{"Cloudflare allows only a few of these each minute. Wait a minute, then try again", resp.StatusCode}
	case resp.StatusCode < 300 && !bad && reply.Success:
		if out == nil || len(reply.Result) == 0 {
			return nil
		}
		if err := json.Unmarshal(reply.Result, out); err != nil {
			return &Error{text: "Cloudflare gave an answer that hostQ does not understand"}
		}
		return nil
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return &Error{"Cloudflare did not allow it. The token is no longer valid, or it lacks the permission \"" + need + "\"", resp.StatusCode}
	case len(reply.Errors) > 0:
		e := reply.Errors[0]
		if e.Code == 6003 || e.Code == 6111 {
			return &Error{"this is not a Cloudflare API token", resp.StatusCode}
		}
		return &Error{"Cloudflare refused: " + system.Shorten(strings.Join(strings.Fields(e.Message), " "), 200), resp.StatusCode}
	}
	return &Error{fmt.Sprintf("Cloudflare answered with error %d. Try again in a minute", resp.StatusCode), resp.StatusCode}
}

func (c Conn) ZonePath(rest string) string { return "/zones/" + c.ZoneID + rest }

func (c Conn) Setting(name string) (string, error) {
	var out struct {
		Value any `json:"value"`
	}
	err := c.Call(http.MethodGet, c.ZonePath("/settings/"+name), nil, &out, "Zone Settings: Edit")
	v, _ := out.Value.(string)
	return v, err
}

func (c Conn) SetSetting(name, value string) error {
	return c.Call(http.MethodPatch, c.ZonePath("/settings/"+name), map[string]string{"value": value}, nil, "Zone Settings: Edit")
}

type Zone struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// findZone looks for the domain at Cloudflare, then for the ones above it:
// shop.example.com is usually part of example.com.
func (c Conn) FindZone(domain string) (Zone, error) {
	for name := domain; strings.Contains(name, "."); name = name[strings.Index(name, ".")+1:] {
		var zones []Zone
		if err := c.Call(http.MethodGet, "/zones?name="+url.QueryEscape(name), nil, &zones, "Zone: Read"); err != nil {
			return Zone{}, err
		}
		for _, z := range zones {
			if strings.EqualFold(z.Name, name) && idRe.MatchString(z.ID) {
				z.Name = name
				return z, nil
			}
		}
	}
	return Zone{}, errors.New("this token does not reach " + domain + ". Add the domain at Cloudflare first, and allow the token to use it")
}

var TokenRe = regexp.MustCompile(`^[A-Za-z0-9_-]{30,200}$`)

var idRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

// TrustsServer checks what Cloudflare checks in its strict mode.
var TrustsServer = func(host string) error {
	conn, err := tls.Dial("tcp", "127.0.0.1:443", &tls.Config{ServerName: host, InsecureSkipVerify: true})
	if err != nil {
		return err
	}
	defer conn.Close()
	certs := conn.ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return errors.New("no certificate")
	}
	if time.Now().After(certs[0].NotAfter) {
		return errors.New("the certificate has expired")
	}
	if err := certs[0].VerifyHostname(host); err != nil {
		return err
	}
	if strings.Contains(strings.ToLower(certs[0].Issuer.String()), "cloudflare origin") {
		return nil // made by Cloudflare for this, and trusted only there
	}
	return verifyChain(certs, host)
}

func verifyChain(certs []*x509.Certificate, host string) error {
	pool := x509.NewCertPool()
	for _, c := range certs[1:] {
		pool.AddCert(c)
	}
	_, err := certs[0].Verify(x509.VerifyOptions{DNSName: host, Intermediates: pool})
	return err
}

var SSLNames = map[string]string{"off": "Off", "flexible": "Flexible", "full": "Full", "strict": "Full (strict)", "origin_pull": "Strict (SSL-Only Origin Pull)"}

const Attack = "under_attack"

var EdgeCookies = []string{"wordpress_logged_in", "wordpress_sec", "wp-postpass", "comment_author", "woocommerce_", "wp_woocommerce_session", "edd_", "PHPSESSID"}

var EdgePaths = []string{"/wp-admin", "/wp-login.php", "/wp-cron.php", "/wp-json", "/xmlrpc.php", "/cart", "/basket", "/checkout", "/my-account", "/account", "/login", "/logout", "/register", "/admin", "/order"}

func EdgeExpression(hosts []string) string {
	parts := []string{
		`http.host in {"` + strings.Join(hosts, `" "`) + `"}`,
		`http.request.uri.query eq ""`,
		`http.request.uri.path.extension in {"" "html" "php"}`,
	}
	for _, p := range EdgePaths {
		parts = append(parts, `not http.request.uri.path contains "`+p+`"`)
	}
	for _, c := range EdgeCookies {
		parts = append(parts, `not http.cookie contains "`+c+`"`)
	}
	return "(" + strings.Join(parts, " and ") + ")"
}

type Rule struct {
	ID          string         `json:"id,omitempty"`
	Action      string         `json:"action"`
	Description string         `json:"description"`
	Enabled     bool           `json:"enabled"`
	Expression  string         `json:"expression"`
	Parameters  map[string]any `json:"action_parameters,omitempty"`
	Position    map[string]any `json:"position,omitempty"`
}

const CachePhase = "/rulesets/phases/http_request_cache_settings/entrypoint"

func ruleName(domain string) string { return "hostQ: finished pages of " + domain }

// edgeRule finds hostQ's rule. set is empty while the domain has no cache rules.
func (c Conn) edgeRule(domain string) (set, rule string, err error) {
	var out struct {
		ID    string `json:"id"`
		Rules []Rule `json:"rules"`
	}
	err = c.Call(http.MethodGet, c.ZonePath(CachePhase), nil, &out, "Cache Rules: Edit")
	var no *Error
	if errors.As(err, &no) && no.status == http.StatusNotFound {
		return "", "", nil
	}
	for _, r := range out.Rules {
		if r.Description == ruleName(domain) {
			rule = r.ID
		}
	}
	if err == nil && (!idRe.MatchString(out.ID) || rule != "" && !idRe.MatchString(rule)) {
		err = &Error{text: "Cloudflare gave an answer that hostQ does not understand"}
	}
	return out.ID, rule, err
}

func (c Conn) PutEdgeRule(domain string, hosts []string) error {
	set, id, err := c.edgeRule(domain)
	if err != nil {
		return err
	}
	rule := Rule{Action: "set_cache_settings", Description: ruleName(domain), Enabled: true, Expression: EdgeExpression(hosts), Parameters: map[string]any{
		"cache":       true,
		"edge_ttl":    map[string]any{"mode": "bypass_by_default"},
		"browser_ttl": map[string]any{"mode": "respect_origin"},
	}}
	if len(rule.Expression) > 4000 {
		return errors.New("this website has too many names for one cache rule")
	}
	const need = "Cache Rules: Edit"
	switch {
	case set == "":
		return c.Call(http.MethodPut, c.ZonePath(CachePhase), map[string]any{"rules": []Rule{rule}}, nil, need)
	case id != "":
		return c.Call(http.MethodPatch, c.ZonePath("/rulesets/"+set+"/rules/"+id), rule, nil, need)
	}
	rule.Position = map[string]any{"index": 1} // the owner's own rules come later and win
	return c.Call(http.MethodPost, c.ZonePath("/rulesets/"+set+"/rules"), rule, nil, need)
}

func (c Conn) DropEdgeRule(domain string) error {
	set, id, err := c.edgeRule(domain)
	if err != nil || id == "" {
		return err
	}
	return c.Call(http.MethodDelete, c.ZonePath("/rulesets/"+set+"/rules/"+id), nil, nil, "Cache Rules: Edit")
}

func (c Conn) Records() ([]Record, error) {
	var all []Record
	if err := c.Call(http.MethodGet, c.ZonePath("/dns_records?per_page=1000"), nil, &all, DNSNeed); err != nil {
		return nil, err
	}
	out := []Record{}
	for _, r := range all {
		if system.Has(types, r.Type) && idRe.MatchString(r.ID) {
			r.Name = strings.ToLower(r.Name)
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID // Cloudflare promises no order, and a plan must stay the same
	})
	return out, nil
}

// ownRecord reads a record again and checks with mayName that it may be changed.
func (c Conn) OwnRecord(id string, mayName func(string) bool) (Record, error) {
	r := Record{}
	if !idRe.MatchString(id) {
		return r, errors.New("this record no longer exists")
	}
	if err := c.Call(http.MethodGet, c.ZonePath("/dns_records/"+id), nil, &r, DNSNeed); err != nil {
		return r, err
	}
	if !system.Has(types, r.Type) || !mayName(strings.ToLower(r.Name)) {
		return r, errors.New("this record belongs to another part of the domain")
	}
	return r, nil
}
