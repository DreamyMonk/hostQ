package main

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// AdminAllowlist limits the addresses an administrator may work from. When
// Enabled is false (or the file is missing) everybody with the password may, so
// a fresh install never locks anyone out. When it is true, requireAuth answers
// every admin page with 403 for other addresses. Customers are not affected.
// Loopback (127.0.0.1, ::1) is *always* allowed: the operator can recover
// through an SSH tunnel.
type AdminAllowlist struct {
	Enabled bool                  `json:"enabled"`
	Entries []AdminAllowlistEntry `json:"entries"`
	Updated string                `json:"updated"`
}

type AdminAllowlistEntry struct {
	CIDR    string `json:"cidr"`
	Note    string `json:"note,omitempty"`
	Added   string `json:"added"`
}

const adminAllowlistFile = "admin-allowlist.json"

func (a *App) loadAdminAllowlist() AdminAllowlist {
	var s AdminAllowlist
	data, err := os.ReadFile(filepath.Join(a.cfg.DataDir, adminAllowlistFile))
	if err != nil {
		return s
	}
	_ = json.Unmarshal(data, &s)
	return s
}

func (a *App) saveAdminAllowlist(s AdminAllowlist) error {
	if err := os.MkdirAll(a.cfg.DataDir, 0700); err != nil {
		return err
	}
	s.Updated = time.Now().Format(time.RFC3339)
	data, _ := json.MarshalIndent(s, "", "  ")
	return writeFileAtomic(filepath.Join(a.cfg.DataDir, adminAllowlistFile), data, 0600)
}

// ipMatchesEntry returns true if ip is inside cidr, where cidr may be a bare
// IP ("203.0.113.4"), a CIDR ("203.0.113.0/24"), or an IPv6 form. Bare IPs
// are matched as /32 (or /128 for v6).
func ipMatchesEntry(ip, cidr string) bool {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return false
	}
	if !strings.Contains(cidr, "/") {
		other := net.ParseIP(cidr)
		return other != nil && other.Equal(parsed)
	}
	_, network, err := net.ParseCIDR(cidr)
	if err != nil {
		return false
	}
	return network.Contains(parsed)
}

func (a *App) ipAllowed(r *http.Request) bool {
	list := a.loadAdminAllowlist()
	if !list.Enabled || len(list.Entries) == 0 {
		return true
	}
	return list.allows(clientIP(r))
}

func (l AdminAllowlist) allows(ip string) bool {
	// Loopback always allowed — last-resort recovery.
	if p := net.ParseIP(ip); p != nil && p.IsLoopback() {
		return true
	}
	for _, e := range l.Entries {
		if ipMatchesEntry(ip, e.CIDR) {
			return true
		}
	}
	return false
}

// refuseAddress answers an administrator who is not on the allowlist.
func (a *App) refuseAddress(w http.ResponseWriter, r *http.Request) {
	a.audit("admin.blocked", "failure", clientIP(r)+" "+r.URL.Path)
	http.Error(w, "This control panel is limited to certain addresses, and yours is not on the list.\n\nhostQ sees your address as "+clientIP(r)+". If you are the operator, run this on the server and set the list up again: sudo hostq allowlist-off", http.StatusForbidden)
}

// allowlistAction handles add/remove/toggle from the Account page.
func (a *App) allowlistAction(r *http.Request) string {
	list := a.loadAdminAllowlist()
	switch r.FormValue("action") {
	case "allow-add":
		cidr := strings.TrimSpace(r.FormValue("cidr"))
		note := strings.TrimSpace(r.FormValue("note"))
		if cidr == "" {
			return "Provide an IP or CIDR (eg 203.0.113.5 or 203.0.113.0/24)."
		}
		// Validate.
		if strings.Contains(cidr, "/") {
			if _, _, err := net.ParseCIDR(cidr); err != nil {
				return "Invalid CIDR: " + err.Error()
			}
		} else if net.ParseIP(cidr) == nil {
			return "Invalid IP address."
		}
		for _, e := range list.Entries {
			if e.CIDR == cidr {
				return "Entry already in the allowlist."
			}
		}
		list.Entries = append(list.Entries, AdminAllowlistEntry{
			CIDR: cidr, Note: note, Added: time.Now().Format(time.RFC3339),
		})
		if err := a.saveAdminAllowlist(list); err != nil {
			return "Save failed: " + err.Error()
		}
		a.audit("admin.allowlist-add", "success", cidr)
		return "Added " + cidr + " to allowlist."
	case "allow-remove":
		cidr := r.FormValue("cidr")
		kept := list.Entries[:0]
		for _, e := range list.Entries {
			if e.CIDR != cidr {
				kept = append(kept, e)
			}
		}
		list.Entries = kept
		if list.Enabled && len(kept) > 0 && !list.allows(clientIP(r)) {
			return "Not removed: it would lock you out. Your address is " + clientIP(r) + "."
		}
		if err := a.saveAdminAllowlist(list); err != nil {
			return "Save failed: " + err.Error()
		}
		a.audit("admin.allowlist-remove", "success", cidr)
		return "Removed " + cidr + " from allowlist."
	case "allow-toggle":
		// Safety: refuse to enable an empty list because that would
		// instantly lock the operator out of /account (only loopback
		// would still work). Force them to add at least one entry first.
		want := r.FormValue("enabled") == "1"
		if want && len(list.Entries) == 0 {
			return "Add at least one IP/CIDR before enabling the allowlist."
		}
		if want && !list.allows(clientIP(r)) {
			return "Not enabled: it would lock you out. Add your own address first: " + clientIP(r) + "."
		}
		list.Enabled = want
		if err := a.saveAdminAllowlist(list); err != nil {
			return "Save failed: " + err.Error()
		}
		if want {
			a.audit("admin.allowlist-enable", "success", "")
			return "Allowlist enabled."
		}
		a.audit("admin.allowlist-disable", "success", "")
		return "Allowlist disabled."
	}
	return ""
}
