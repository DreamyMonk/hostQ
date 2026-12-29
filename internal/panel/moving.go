package panel

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DreamyMonk/hostQ/internal/certs"
	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/oldserver"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// Moving websites here from another server. This server fetches everything itself;
// the old one is only read, and its websites stay online. A copied website waits
// until somebody says that visitors come here now: until then its scheduled tasks
// do not run, or orders and mails would be handled twice.

const moveDays = 7 // how long the old server accepts the key

// Move is move/state.json.
type Move struct {
	ID          string     `json:"id"`
	Address     string     `json:"address"`
	Port        int        `json:"port"`
	Until       time.Time  `json:"until"`
	Line        string     `json:"line"`      // for the old server
	Connected   bool       `json:"connected"` // it was read once
	Closed      bool       `json:"closed"`    // this server cannot get in any more
	Panel       string     `json:"panel"`
	Fingerprint string     `json:"fingerprint"`
	Busy        bool       `json:"busy"`
	Sites       []MoveSite `json:"sites"`
}

const (
	moveQueued  = "queued"
	moveCopying = "copying"
	moveFailed  = "failed"
	moveCopied  = "copied"
	moveLive    = "live"
)

type MoveSite struct {
	oldserver.Site
	State string    `json:"state"`
	Step  string    `json:"step"`
	Done  int64     `json:"done"` // bytes
	Total int64     `json:"total"`
	Err   string    `json:"err"`
	Told  []string  `json:"told"` // what the user should know about the copy
	At    time.Time `json:"at"`
	Ours  bool      `json:"ours"` // this move made the website here
	Set   bool      `json:"set"`  // it got its settings
	// Databases can have another name here.
	Names map[string]string `json:"names"`
	// What both servers answered for the front page.
	Old, New  string
	Same      bool
	Elsewhere string `json:"elsewhere"` // where DNS leads instead
}

// Waiting tells that the copy is here, but visitors still go to the old server.
func (m MoveSite) Waiting() bool { return m.State == moveCopied || m.Ours && m.State != moveLive }

func (m MoveSite) Working() bool { return m.State == moveQueued || m.State == moveCopying }

func (m MoveSite) Percent() int {
	if m.Total < 1 {
		return 0
	}
	return int(system.Min(m.Done*100/m.Total, 100))
}

func (m MoveSite) SizeHuman() string {
	size := m.Size
	for _, db := range m.Databases {
		size += db.Size
	}
	return humanSize(size)
}

func (m MoveSite) Moved() string { return humanSize(m.Done) + " of " + humanSize(m.Total) }

// OwnCert tells that its certificate is not one of those that hostQ gets by itself,
// for example a bought one. It stays in use.
func (m MoveSite) OwnCert() bool {
	return m.Cert != "" && !m.Renews && !strings.HasPrefix(m.Cert, "/etc/letsencrypt/")
}

// moveKeeper has the move in memory. Every change of more than a number is written
// down at once.
type moveKeeper struct {
	mu   sync.Mutex
	now  *Move
	stop context.CancelFunc
}

func (a *App) moveDir() string { return filepath.Join(a.cfg.DataDir, "move") }

func (a *App) movePath() string { return filepath.Join(a.moveDir(), "state.json") }

// moveState needs the lock of the keeper.
func (a *App) moveState() *Move {
	if a.move.now != nil {
		return a.move.now
	}
	m := &Move{}
	if data, err := os.ReadFile(a.movePath()); err == nil {
		_ = json.Unmarshal(data, m)
	}
	// Nothing runs yet in this process, so the panel was restarted.
	m.Busy = false
	for i := range m.Sites {
		if s := &m.Sites[i]; s.Working() {
			s.State, s.Err = moveFailed, "The panel was restarted during the copy. Copy the website again: files that are here already are not fetched twice."
		}
	}
	a.move.now = m
	return m
}

func (a *App) editMove(change func(*Move)) error {
	a.move.mu.Lock()
	defer a.move.mu.Unlock()
	m := a.moveState()
	change(m)
	data, err := json.MarshalIndent(m, "", " ")
	if err == nil {
		err = os.MkdirAll(a.moveDir(), 0700)
	}
	if err == nil {
		err = system.WriteFileAtomic(a.movePath(), data, 0600)
	}
	return err
}

func (a *App) editMoveSite(domain string, change func(*MoveSite)) error {
	return a.editMove(func(m *Move) {
		if s := m.site(domain); s != nil {
			change(s)
		}
	})
}

func (m *Move) site(domain string) *MoveSite {
	for i := range m.Sites {
		if m.Sites[i].Domain == domain {
			return &m.Sites[i]
		}
	}
	return nil
}

func (m *Move) server(dir string) oldserver.Server {
	return oldserver.Server{Address: m.Address, Port: m.Port, ID: m.ID, Dir: dir}
}

// moveNow returns a copy that nobody else changes.
func (a *App) moveNow() (m Move) {
	a.move.mu.Lock()
	defer a.move.mu.Unlock()
	data, _ := json.Marshal(a.moveState())
	_ = json.Unmarshal(data, &m)
	return m
}

func (a *App) notLiveYet(domain string) bool {
	a.move.mu.Lock()
	defer a.move.mu.Unlock()
	s := a.moveState().site(domain)
	return s != nil && s.Waiting()
}

// startMove makes the key and the line for the old server. Copies that are not live
// yet stay in the list.
func (a *App) startMove(address string, port int) error {
	s := oldserver.Server{Address: strings.Trim(strings.TrimSpace(address), "[]"), Port: port, ID: hex.EncodeToString([]byte(randomToken())[:6]), Dir: a.moveDir()}
	for _, own := range certs.PublicIPs() {
		if s.Address == own {
			return errors.New("this is the address of this server. Type the one of the old server")
		}
	}
	if m := a.moveNow(); m.Busy || m.Address != "" && !m.Closed {
		return errors.New("end the move from " + m.Address + " first")
	}
	if err := s.MakeKey(); err != nil {
		return err
	}
	until := time.Now().AddDate(0, 0, moveDays)
	line, err := s.Line(until)
	if err != nil {
		return err
	}
	return a.editMove(func(m *Move) {
		kept := []MoveSite{}
		for _, site := range m.Sites {
			if site.Ours && site.State != moveLive {
				kept = append(kept, site)
			}
		}
		*m = Move{ID: s.ID, Address: s.Address, Port: s.Port, Until: until, Line: line, Sites: kept}
	})
}

// lookAtOld reads the list of websites, and keeps what is known about the copies.
func (a *App) lookAtOld(ctx context.Context) error {
	m := a.moveNow()
	if m.Address == "" || m.Closed {
		return errors.New("start a move first")
	}
	if m.Busy {
		return errors.New("wait until the websites are copied")
	}
	server := m.server(a.moveDir())
	found, err := server.Look(ctx)
	if err != nil {
		return err
	}
	return a.editMove(func(m *Move) {
		sites := []MoveSite{}
		for _, f := range found.Sites {
			if !domainRe.MatchString(f.Domain) {
				continue
			}
			site := MoveSite{}
			if old := m.site(f.Domain); old != nil {
				site = *old
			}
			site.Site = f
			sites = append(sites, site)
		}
		for _, old := range m.Sites { // of an earlier move
			if n := (&Move{Sites: sites}).site(old.Domain); n == nil && old.Ours {
				sites = append(sites, old)
			}
		}
		m.Connected, m.Panel, m.Fingerprint, m.Sites = true, found.Panel, server.Fingerprint(), sites
	})
}

// copyBlocked says why a website cannot be copied, or "".
func (a *App) copyBlocked(s MoveSite) string {
	if _, here := a.findSite(s.Domain); here {
		if s.Ours {
			return ""
		}
		return "This server already has a website with this name."
	}
	if s.Not != "" {
		return s.Not
	}
	if err := a.checkNewSite(s.Domain); err != nil {
		return err.Error()
	}
	if left, _ := os.ReadDir(filepath.Join(a.cfg.WebRoot, s.Domain)); len(left) > 0 && !s.Ours {
		return "The folder " + filepath.Join(a.cfg.WebRoot, s.Domain) + " already has files in it."
	}
	return ""
}

// copyWebsites starts the copy in the background, one website after the other.
func (a *App) copyWebsites(domains []string) error {
	var pick []string
	need := int64(0)
	m := a.moveNow()
	switch {
	case !m.Connected || m.Closed:
		return errors.New("connect to the old server first")
	case m.Busy:
		return errors.New("websites are being copied already")
	}
	for _, d := range domains {
		s := m.site(d)
		if s == nil {
			return errors.New(d + " is not on the old server")
		}
		if s.State == moveLive {
			return errors.New(d + " is live here already. A copy would undo what happened since")
		}
		if why := a.copyBlocked(*s); why != "" {
			return errors.New(d + ": " + why)
		}
		if !s.Ours {
			need += s.Size
			for _, db := range s.Databases {
				need += db.Size
			}
		}
		pick = append(pick, d)
	}
	if len(pick) == 0 {
		return errors.New("choose a website first")
	}
	if used, total, ok := diskUsage(a.cfg.WebRoot); ok && int64(total-used) < need+need/10+512<<20 {
		return fmt.Errorf("the disk of this server is too small: these websites need %s, and %s are free", humanSize(need), humanSize(int64(total-used)))
	}
	ctx, stop := context.WithCancel(context.Background())
	busy := false
	err := a.editMove(func(m *Move) {
		if busy = m.Busy; busy {
			return
		}
		m.Busy = true
		a.move.stop = stop
		for _, d := range pick {
			if s := m.site(d); s != nil {
				s.State, s.Err, s.Step, s.Done, s.Total, s.Elsewhere = moveQueued, "", "", 0, 0, ""
			}
		}
	})
	if busy {
		stop()
		return errors.New("websites are being copied already")
	}
	if err != nil {
		stop()
		_ = a.editMove(func(m *Move) { m.Busy = false })
		return err
	}
	go func() {
		defer stop()
		atomic.AddInt32(&activeWork, 1) // an update of hostQ would end the copy
		defer atomic.AddInt32(&activeWork, -1)
		defer func() { _ = a.editMove(func(m *Move) { m.Busy = false }) }()
		for _, d := range pick {
			a.copyWebsite(ctx, m.server(a.moveDir()), d)
		}
	}()
	return nil
}

func (a *App) stopCopy() {
	a.move.mu.Lock()
	defer a.move.mu.Unlock()
	if a.move.stop != nil {
		a.move.stop()
	}
}

// copyWebsite copies one website and writes down how it went.
func (a *App) copyWebsite(ctx context.Context, server oldserver.Server, domain string) {
	err := errors.New("hostQ crashed while doing this. The administrator can report it under Send a report")
	defer func() {
		if p := recover(); p != nil {
			noteCrash("copying a website", p)
		}
		status := "success"
		_ = a.editMoveSite(domain, func(s *MoveSite) {
			s.At, s.Step = time.Now(), ""
			switch {
			case ctx.Err() != nil:
				s.State, s.Err, status = moveFailed, "You stopped the copy.", "failure"
			case err != nil:
				s.State, s.Err, status = moveFailed, system.Shorten(err.Error(), 600), "failure"
			default:
				s.State, s.Err = moveCopied, ""
			}
		})
		if err != nil {
			log.Printf("move of %s: %v", domain, err)
		}
		a.audit("site.move", status, domain)
	}()
	if err = ctx.Err(); err != nil {
		return
	}
	_ = a.editMoveSite(domain, func(s *MoveSite) { s.State, s.Step, s.Told = moveCopying, "Looking at the website", nil })
	// The list is read again: the passwords are not kept, and it can be days old.
	found, e := server.Look(ctx)
	if err = e; err != nil {
		return
	}
	for _, f := range found.Sites {
		if f.Domain == domain {
			c := siteCopy{a: a, ctx: ctx, server: server, from: f}
			err = c.run()
			return
		}
	}
	err = errors.New("it is no longer on the old server")
}

// goLive is for the moment when visitors come here. force skips the look at DNS.
func (a *App) goLive(domain string, force bool) (string, error) {
	m := a.moveNow()
	s := m.site(domain)
	if s == nil || s.State != moveCopied {
		return "", errors.New("copy the website first")
	}
	if !force {
		if why := leadsElsewhere(domain); why != "" {
			_ = a.editMoveSite(domain, func(s *MoveSite) { s.Elsewhere = why })
			return "", errors.New(why + " Nothing was started")
		}
	}
	var jobErr error
	var cert certs.Result
	wantCert := false
	a.withConfigLock(func() {
		meta, ok := a.siteMetaOf(domain)
		if !ok {
			jobErr = errors.New("the website is no longer on this server")
			return
		}
		if jobErr = a.addMovedJobs(meta, s.Jobs); jobErr != nil {
			return
		}
		wantCert = (s.Cert != "" || s.HTTPS) && !s.OwnCert() && !a.certExists(domain)
	})
	if jobErr != nil {
		return "", jobErr
	}
	if wantCert {
		cert = a.issueCert(domain, "", a.lookUpNames(domain))
	}
	if err := a.editMoveSite(domain, func(s *MoveSite) { s.State, s.At, s.Elsewhere = moveLive, time.Now(), "" }); err != nil {
		return "", err
	}
	a.cache.invalidate("sites", "certs")
	a.audit("site.move-live", "success", domain)
	msg := domain + " is live on this server."
	if n := len(s.Jobs); n > 0 {
		msg += " It has " + certs.Plural(n, "scheduled task") + "."
	}
	switch {
	case cert.OK:
		msg += " It has a new certificate that renews itself."
	case cert.Domain != "" && a.hasCert(domain):
		msg += " It uses the certificate from the old server for now. Get a new one on its page Domains & HTTPS before that one ends."
	case cert.Domain != "":
		msg += " It has no certificate yet: get one on its page Domains & HTTPS."
	}
	return msg, nil
}

// leadsElsewhere says where a name points when that is certainly not this server.
func leadsElsewhere(domain string) string {
	ips, err := net.LookupHost(domain)
	if err != nil {
		return domain + " has no working DNS record yet."
	}
	why := certs.DescribeDNS(domain, ips, certs.PublicIPs())
	if strings.Contains(why, "Cloudflare") {
		return "" // it hides where it sends visitors
	}
	return why
}

func (a *App) addMovedJobs(m SiteMeta, jobs []oldserver.Job) error {
	have := map[string]bool{}
	for _, j := range a.listCronJobs() {
		have[j.Schedule+" "+j.Command] = true
	}
	for i, old := range jobs {
		f := strings.Fields(old.Schedule)
		job := CronJob{ID: fmt.Sprintf("%d%d", time.Now().UnixNano(), i), Name: cleanCronName(system.Shorten(old.Name, 60)), Command: cleanCronCommand(phpOfHere(old.Command, m.PHPVersion)), Source: "managed", User: webUserOf(m)}
		if len(f) == 5 {
			job.Schedule = cleanCronSchedule(f[0], f[1], f[2], f[3], f[4])
		}
		if job.Name == "" {
			job.Name = "Task"
		}
		if job.Schedule == "" || job.Command == "" || len(strings.ReplaceAll(job.Command, "%", `\%`)) > maxCronCommand || have[job.Schedule+" "+job.Command] {
			continue
		}
		if err := a.addCronJob(job); err != nil {
			return err
		}
	}
	return nil
}

var phpNameRe = regexp.MustCompile(`(^|[\s;&|(])((?:/usr/bin/)?php)(\d)\.?(\d)($|[\s;&|)])`)

// phpOfHere gives a scheduled task the PHP of this server. The program has another name
// on other systems, and the version may be missing here.
func phpOfHere(command, version string) string {
	if !phpVersionRe.MatchString(version) {
		return command
	}
	return phpNameRe.ReplaceAllStringFunc(command, func(s string) string {
		m := phpNameRe.FindStringSubmatch(s)
		v := m[3] + "." + m[4]
		if !phpVersionRe.MatchString(v) || !phpInstalled(v) {
			v = version
		}
		return m[1] + distro.Here.PHPCommand(v) + m[5]
	})
}

// forgetMoved is for a website that was deleted here. It can be copied again.
func (a *App) forgetMoved(domain string) {
	if m := a.moveNow(); m.site(domain) == nil {
		return
	}
	_ = a.editMoveSite(domain, func(s *MoveSite) { *s = MoveSite{Site: s.Site} })
}

// endMove takes the key off the old server. The copies stay.
func (a *App) endMove(ctx context.Context) (string, error) {
	m := a.moveNow()
	if m.Busy {
		return "", errors.New("stop the copy first")
	}
	msg := "The move has ended."
	if m.Address != "" && !m.Closed {
		server := m.server(a.moveDir())
		msg = "The move has ended. This server can no longer sign in to the old one."
		if err := server.Leave(ctx); err != nil && m.Connected {
			msg = "The move has ended, but the old server did not answer. Its key stops working on " + m.Until.Format("January 2") + ". You can also delete the line that ends with hostq-move-" + m.ID + " in /root/.ssh/authorized_keys there."
		}
		server.DropKey()
	}
	return msg, a.editMove(func(m *Move) {
		kept := []MoveSite{}
		for _, s := range m.Sites {
			if s.Ours {
				kept = append(kept, s)
			}
		}
		m.Closed, m.Line, m.Sites = true, "", kept
	})
}

// ---- The certificate that came along --------------------------------------------

func (a *App) movedCertPath(domain, end string) string {
	return filepath.Join(a.cfg.DataDir, "moved-certs", domain+"."+end)
}

func (a *App) movedCert(domain string) (cert, key string) {
	if !domainRe.MatchString(domain) {
		return "", ""
	}
	return a.movedCertPath(domain, "crt"), a.movedCertPath(domain, "key")
}
