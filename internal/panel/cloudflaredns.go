package panel

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"

	"github.com/DreamyMonk/hostQ/internal/certs"
	"github.com/DreamyMonk/hostQ/internal/cloudflare"
)

// DNS records at Cloudflare: the five kinds that websites and mail need.

func (a *App) cfSaveRecord(r *http.Request, site Site, c cloudflare.Conn, who string) (string, error) {
	next, err := cloudflare.RecordFrom(r.Form, c.Zone)
	if err != nil {
		return "", err
	}
	if !cfMayName(c, site, who, next.Name) {
		return "", errors.New("you can only add names of " + site.Domain)
	}
	id := r.FormValue("id")
	if id == "" {
		return next.Type + " record for " + next.Name + " added.", c.Call(http.MethodPost, c.ZonePath("/dns_records"), next, nil, cloudflare.DNSNeed)
	}
	old, err := c.OwnRecord(id, func(name string) bool { return cfMayName(c, site, who, name) })
	if err != nil {
		return "", err
	}
	if old.Type != next.Type {
		return "", errors.New("the kind of a record cannot change. Delete it and add a new one")
	}
	if next.TTL = old.TTL; next.TTL < 1 {
		next.TTL = 1
	}
	return next.Type + " record for " + next.Name + " saved.", c.Call(http.MethodPatch, c.ZonePath("/dns_records/"+id), next, nil, cloudflare.DNSNeed)
}

func (a *App) cfDeleteRecord(id string, site Site, c cloudflare.Conn, who string) (string, error) {
	old, err := c.OwnRecord(id, func(name string) bool { return cfMayName(c, site, who, name) })
	if err != nil {
		return "", err
	}
	return old.Type + " record for " + old.Name + " deleted.", c.Call(http.MethodDelete, c.ZonePath("/dns_records/"+id), nil, nil, cloudflare.DNSNeed)
}

// ---- Point the domain to this server ---------------------------------------

// serverIPs picks one public address of each kind.
var serverIPs = func() (ip4, ip6 string) {
	for _, s := range certs.PublicIPs() {
		if ip := net.ParseIP(s); ip.To4() != nil && ip4 == "" {
			ip4 = s
		} else if ip.To4() == nil && ip6 == "" && !strings.HasPrefix(s, "fd") {
			ip6 = s
		}
	}
	return ip4, ip6
}

func (a *App) cfPointPlan(site Site, c cloudflare.Conn, records []cloudflare.Record) ([]cloudflare.Change, error) {
	ip4, ip6 := serverIPs()
	if ip4 == "" {
		return nil, errors.New("this server does not know its own public address, as is usual behind a provider's firewall. Set the A record below yourself")
	}
	if !hasIPv6() {
		ip6 = ""
	}
	return cloudflare.PointPlan(records, a.cfHosts(c, site.Domain), ip4, ip6, site.SSL), nil
}

func (a *App) cfPoint(site Site, c cloudflare.Conn, shown string) (string, error) {
	records, err := c.Records()
	if err != nil {
		return "", err
	}
	plan, err := a.cfPointPlan(site, c, records)
	if err != nil {
		return "", err
	}
	if len(plan) == 0 {
		return site.Domain + " already points to this server.", nil
	}
	if cloudflare.PlanKey(plan) != shown {
		return "", errors.New("the DNS records changed meanwhile, so nothing was done. Look at the new list and try again")
	}
	for i, p := range plan {
		path, method := "/dns_records", http.MethodPost
		var in any = p.Rec
		switch {
		case p.Do == "delete":
			path, method, in = path+"/"+p.ID, http.MethodDelete, nil
		case p.Do == "change" && p.OldType == p.Rec.Type:
			path, method = path+"/"+p.ID, http.MethodPatch
		case p.Do == "change":
			path, method = path+"/"+p.ID, http.MethodPut // another kind of record
		}
		if err := c.Call(method, c.ZonePath(path), in, nil, cloudflare.DNSNeed); err != nil {
			if i > 0 {
				return "", fmt.Errorf("%d of %d changes were made, then this one failed: %s: %w", i, len(plan), p.Name, err)
			}
			return "", err
		}
	}
	return site.Domain + " now points to this server. It can take a few minutes until everybody sees it.", nil
}

// ---- The page --------------------------------------------------------------

type cfView struct {
	On, Whole, Mine  bool
	Zone, Err        string
	SSL, SSLName     string
	SSLBad, Attack   bool
	Until, Problem   string
	Records          []cloudflare.Record
	Plan             []cloudflare.Change
	PlanKey, PlanErr string
	Edge, Orange     bool
	EdgeMissing      string
	Others           []string
	TokenURL         string
}

func (a *App) cfTab(r *http.Request, site Site, customer bool, data map[string]any) {
	c := a.loadCF(site.Domain)
	who, err := cfWho(r, customer)
	if err != nil {
		return
	}
	v := cfView{On: c.On(), Zone: c.Zone, Edge: c.Edge, Problem: c.Problem, Mine: who == cfByAdmin || c.By == who}
	defer func() { data["CF"] = v }()
	if !v.On {
		v.Others, v.TokenURL = a.cfOthers(site.Domain, who), cloudflare.TokenURL()
		return
	}
	v.Whole, v.EdgeMissing = cfWhole(c, site, who), a.cfEdgeMissing(site)
	if _, o := a.attackTimer(c.ZoneID); !o.AttackUntil.IsZero() {
		v.Until = o.AttackUntil.Local().Format("15:04")
	}
	var records []cloudflare.Record
	var errs [3]error
	var level string
	var wg sync.WaitGroup
	for _, work := range []func(){
		func() { v.SSL, errs[0] = c.Setting("ssl") },
		func() { level, errs[1] = c.Setting("security_level") },
		func() { records, errs[2] = c.Records() },
	} {
		wg.Add(1)
		go func(work func()) { defer wg.Done(); work() }(work)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil && v.Err == "" {
			v.Err = err.Error() + "."
		}
	}
	v.Attack, v.SSLName = level == cloudflare.Attack, cloudflare.SSLNames[v.SSL]
	v.SSLBad = v.SSL == "off" || v.SSL == "flexible"
	for _, rec := range records {
		if cfMayName(c, site, who, rec.Name) {
			v.Records = append(v.Records, rec)
		}
		v.Orange = v.Orange || rec.Name == site.Domain && rec.Orange()
	}
	if errs[2] == nil {
		var err error
		if v.Plan, err = a.cfPointPlan(site, c, records); err != nil {
			v.PlanErr = err.Error() + "."
		}
		v.PlanKey = cloudflare.PlanKey(v.Plan)
	}
}
