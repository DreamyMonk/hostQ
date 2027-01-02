package panel

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// Alerts tell the administrator by email or Telegram what needs a person. They
// are off until somebody sets them up, and then go only to the mail server and
// the chat that this person chose. A message holds the name of the server, the
// names of websites, and the same words as the page of Server Doctor.

const (
	alertAfter  = 110 * time.Second // Server Doctor gets its three attempts first
	alertSolved = 5 * time.Minute   // gone for so long is solved
	alertAgain  = 24 * time.Hour    // the reminder
	alertMax    = 6                 // messages in an hour
	alertRetry  = 10 * time.Minute  // after a message that could not be sent
)

type mailRoute struct {
	Host string `json:"host,omitempty"`
	Port int    `json:"port,omitempty"`
	User string `json:"user,omitempty"`
	Pass string `json:"pass,omitempty"`
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	Err  string `json:"err,omitempty"` // of the last message, "" when it arrived
}

type chatRoute struct {
	Token string `json:"token,omitempty"`
	Bot   string `json:"bot,omitempty"`
	Code  string `json:"code,omitempty"` // proves that the chat belongs to the administrator
	Chat  int64  `json:"chat,omitempty"`
	Name  string `json:"name,omitempty"`
	Err   string `json:"err,omitempty"`
}

func (m mailRoute) On() bool { return m.Host != "" }
func (c chatRoute) On() bool { return c.Token != "" && c.Chat != 0 }

// problem is something that needs a person.
type problem struct {
	Title  string `json:"title"`
	Text   string `json:"text,omitempty"`
	Server bool   `json:"server,omitempty"` // found by Server Doctor
	Bad    bool   `json:"bad,omitempty"`    // not only a warning
	At     bool   `json:"-"`                // certain at once
}

type openAlert struct {
	problem
	Since time.Time `json:"since"`
	Told  time.Time `json:"told"`
	Gone  time.Time `json:"gone"`
}

type alertState struct {
	Mail     mailRoute            `json:"mail"`
	Chat     chatRoute            `json:"chat"`
	Quiet    bool                 `json:"quiet,omitempty"` // says nothing about what was repaired
	Repaired time.Time            `json:"repaired"`        // repairs up to here are known
	Open     map[string]openAlert `json:"open,omitempty"`
	Sent     []time.Time          `json:"sent,omitempty"`
	Failed   time.Time            `json:"failed"`
	Last     time.Time            `json:"last"`
}

func (s alertState) On() bool { return s.Mail.On() || s.Chat.On() }

var alerting struct {
	mu   sync.Mutex // the file
	busy int32
}

func (a *App) alertPath() string { return filepath.Join(a.cfg.DataDir, "alerts.json") }

func (a *App) loadAlerts() (s alertState) {
	if data, err := os.ReadFile(a.alertPath()); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	if s.Open == nil {
		s.Open = map[string]openAlert{}
	}
	return s
}

func (a *App) saveAlerts(change func(*alertState)) error {
	alerting.mu.Lock()
	defer alerting.mu.Unlock()
	s := a.loadAlerts()
	change(&s)
	data, _ := json.MarshalIndent(s, "", " ")
	return system.WriteFileAtomic(a.alertPath(), data, 0600)
}

// ---- What to tell ------------------------------------------------------------

// serverProblems is what Server Doctor found. known is false when nobody looked
// just now, for example because the server is being updated.
func (a *App) serverProblems(now time.Time) (found map[string]problem, known bool) {
	r, ok := healing.report.Load().(DoctorReport)
	if !ok || r.When.IsZero() || now.Sub(r.When) > 5*time.Minute || a.changing(now) != "" {
		return nil, false
	}
	found = map[string]problem{}
	for _, c := range r.Checks {
		if c.Title == "Waiting" {
			return nil, false
		}
		if c.Tell != "" {
			found[c.Tell] = problem{Title: c.Title, Text: c.Text, Server: true, Bad: c.Level == "bad"}
		}
	}
	return found, true
}

// backupProblems also finds the backups that were never started, which nothing
// else would tell.
func (a *App) backupProblems(now time.Time) map[string]problem {
	found := map[string]problem{}
	for _, site := range a.listSites() {
		p := a.backupPolicy(site.Domain)
		if p.LastErr != "" {
			found["backup "+site.Domain] = problem{Title: "The backup of " + site.Domain + " failed", Text: system.Shorten(secretRe.ReplaceAllString(p.LastErr, "${1}[hidden]"), 300), At: true}
		} else if last, late := a.lateBackup(p, now); late && last.IsZero() {
			found["backup "+site.Domain] = problem{Title: "There is still no backup of " + site.Domain, Text: "hostQ has not made one since the website was added. Press Back up now on its page Backups, and look at Server Doctor: perhaps the scheduler does not run."}
		} else if late {
			found["backup "+site.Domain] = problem{Title: "There is no new backup of " + site.Domain, Text: "The last one is from " + last.Format("2 January, 15:04") + ". Perhaps the scheduler does not run, which Server Doctor shows, or other backups take the whole night."}
		}
		if p.Destination != "" && p.LastUploadErr != "" {
			found["copy "+site.Domain] = problem{Title: "The backup of " + site.Domain + " was not copied off this server", Text: system.Shorten(secretRe.ReplaceAllString(p.LastUploadErr, "${1}[hidden]"), 300), At: true}
		}
	}
	return found
}

func (a *App) lastBackup(p BackupPolicy) time.Time {
	last, _ := time.Parse(time.RFC3339, p.LastRun)
	for _, b := range a.listBackups(p.Domain) {
		if b.Taken.After(last) {
			last = b.Taken
		}
	}
	return last
}

// backupLate allows for the hours in which a backup may still start.
func backupLate(frequency string, last, now time.Time) bool {
	days := map[string]int{"weekly": 8, "monthly": 33}[frequency]
	if days == 0 {
		days = 2
	}
	return !last.IsZero() && now.Sub(last) > time.Duration(days)*24*time.Hour
}

// alertNews is one message, in three parts.
type alertNews struct {
	Bad, Repaired, Solved []problem
}

func (n alertNews) empty() bool { return len(n.Bad)+len(n.Repaired)+len(n.Solved) == 0 }

// follow compares what is wrong now with what was told before. It changes s as
// if the message had arrived.
func (s *alertState) follow(found map[string]problem, serverKnown bool, repairs []Repair, now time.Time) (n alertNews) {
	keys := []string{}
	for k := range found {
		keys = append(keys, k)
	}
	for k := range s.Open {
		if _, ok := found[k]; !ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		o, open := s.Open[k]
		p, still := found[k]
		switch {
		case still:
			if !open {
				o.Since = now
			}
			worse := p.Bad && !o.Bad
			o.problem, o.Gone = p, time.Time{}
			if (p.At || now.Sub(o.Since) >= alertAfter) && (o.Told.IsZero() || worse || now.Sub(o.Told) >= alertAgain) {
				o.Told = now
				n.Bad = append(n.Bad, p)
			}
		case o.Server && !serverKnown:
			continue // nobody looked, so nothing is solved
		case o.Told.IsZero():
			delete(s.Open, k)
			continue
		case o.Gone.IsZero():
			o.Gone = now
		case now.Sub(o.Gone) >= alertSolved:
			n.Solved = append(n.Solved, o.problem)
			delete(s.Open, k)
			continue
		}
		s.Open[k] = o
	}
	newest := s.Repaired
	for _, r := range repairs {
		if r.OK && r.When.After(s.Repaired) {
			if r.When.After(newest) {
				newest = r.When
			}
			if !s.Quiet {
				n.Repaired = append(n.Repaired, problem{Title: r.What, Text: r.Note})
			}
		}
	}
	s.Repaired = newest
	return n
}

// words makes the subject and the text of a message.
func (n alertNews) words(server string) (subject, body string) {
	list := func(title string, ps []problem) {
		if len(ps) == 0 {
			return
		}
		body += title + "\n"
		for _, p := range ps {
			body += "- " + strings.TrimSuffix(p.Title, ".") + "\n"
			if p.Text != "" {
				body += "  " + strings.Join(strings.Fields(system.Shorten(p.Text, 500)), " ") + "\n"
			}
		}
		body += "\n"
	}
	list("Needs you:", n.Bad)
	list("Repaired by hostQ:", n.Repaired)
	list("Solved:", n.Solved)
	body += "Server: " + server + "\nMore is on the page Server Doctor in hostQ. Change these messages under Alerts.\n"
	first := func(ps []problem) string {
		if len(ps) == 1 {
			return ps[0].Title
		}
		return fmt.Sprintf("%s and %d more", ps[0].Title, len(ps)-1)
	}
	switch {
	case len(n.Bad) > 0:
		subject = first(n.Bad)
	case len(n.Repaired) > 0:
		subject = "Repaired: " + first(n.Repaired)
	default:
		subject = "Solved: " + first(n.Solved)
	}
	return "[" + server + "] " + subject, body
}

func serverName() string {
	if h, _ := os.Hostname(); h != "" {
		return h
	}
	return "hostQ"
}

// watchAlerts is called once a minute.
func (a *App) watchAlerts(now time.Time) {
	if !atomic.CompareAndSwapInt32(&alerting.busy, 0, 1) {
		return // the last message is still on its way
	}
	defer atomic.StoreInt32(&alerting.busy, 0)
	defer func() {
		if p := recover(); p != nil {
			noteCrash("Alerts", p)
		}
	}()
	if err := a.tellNews(now); err != nil {
		log.Printf("alerts: %v", err)
	}
}

func (a *App) tellNews(now time.Time) error {
	s := a.loadAlerts()
	before, _ := json.Marshal(s)
	if !s.On() || now.Sub(s.Failed) < alertRetry {
		return nil
	}
	heal := a.loadHeal()
	if heal.Mode == healOff { // it no longer looks, so there is nothing to say
		for k, o := range s.Open {
			if o.Server {
				delete(s.Open, k)
			}
		}
	}
	found, known := map[string]problem{}, false
	if heal.Mode != healOff {
		if server, ok := a.serverProblems(now); ok {
			found, known = server, true
		}
	}
	for k, p := range a.backupProblems(now) {
		found[k] = p
	}
	for _, c := range a.gitTrouble() {
		found["git "+c.Title] = problem{Title: c.Title, Text: system.Shorten(c.Text, 300), At: true}
	}
	for k, p := range attackProblems() {
		found[k] = p
	}
	for k, p := range a.waveProblems(now) {
		found[k] = p
	}
	s.Sent = recent(s.Sent, now)
	news := s.follow(found, known, heal.List, now)
	if !news.empty() && len(s.Sent) >= alertMax {
		return nil // the next one tells it all together
	}
	var mailErr, chatErr error
	if !news.empty() {
		subject, body := news.words(serverName())
		if mailErr, chatErr = s.send(subject, body); allFailed(s, mailErr, chatErr) {
			return a.saveAlerts(func(to *alertState) {
				to.Failed = now
				to.note(s, mailErr, chatErr)
			})
		}
		s.Sent, s.Last = append(s.Sent, now), now
	}
	if after, _ := json.Marshal(s); bytes.Equal(before, after) {
		return nil
	}
	return a.saveAlerts(func(to *alertState) {
		to.Open, to.Repaired, to.Sent, to.Last, to.Failed = s.Open, s.Repaired, s.Sent, s.Last, time.Time{}
		if !news.empty() {
			to.note(s, mailErr, chatErr)
		}
	})
}

// send uses every way that is set up.
func (s alertState) send(subject, body string) (mailErr, chatErr error) {
	if s.Mail.On() {
		mailErr = s.Mail.send(subject, body)
	}
	if s.Chat.On() {
		chatErr = s.Chat.send(subject + "\n\n" + body)
	}
	return mailErr, chatErr
}

func allFailed(s alertState, mailErr, chatErr error) bool {
	return !(s.Mail.On() && mailErr == nil || s.Chat.On() && chatErr == nil)
}

// note writes down how it went, unless somebody changed the settings meanwhile.
func (s *alertState) note(used alertState, mailErr, chatErr error) {
	say := func(err error) string {
		if err == nil {
			return ""
		}
		return system.Shorten(err.Error(), 400)
	}
	if s.Mail.On() && s.Mail.Host == used.Mail.Host && s.Mail.To == used.Mail.To {
		s.Mail.Err = say(mailErr)
	}
	if s.Chat.On() && s.Chat.Chat == used.Chat.Chat {
		s.Chat.Err = say(chatErr)
	}
}

// alertsBroken is for Home: alerts that cannot be sent are worse than none.
func (a *App) alertsBroken() string {
	s := a.loadAlerts()
	if s.Mail.On() && s.Mail.Err != "" {
		return "Email: " + s.Mail.Err
	}
	if s.Chat.On() && s.Chat.Err != "" {
		return "Telegram: " + s.Chat.Err
	}
	return ""
}

// ---- Email -------------------------------------------------------------------

var mailRoots *x509.CertPool // nil: those of the system

var mailPorts = []int{587, 465, 2525}

// loginAuth is for mail servers that know only this older way. It is used after
// the connection is encrypted.
type loginAuth struct{ user, pass string }

func (l loginAuth) Start(*smtp.ServerInfo) (string, []byte, error) { return "LOGIN", nil, nil }

func (l loginAuth) Next(from []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	if strings.HasPrefix(strings.ToLower(string(from)), "user") {
		return []byte(l.user), nil
	}
	return []byte(l.pass), nil
}

func (m mailRoute) send(subject, body string) error {
	conn, err := (&net.Dialer{Timeout: 15 * time.Second}).Dial("tcp", net.JoinHostPort(m.Host, strconv.Itoa(m.Port)))
	if err != nil {
		var name *net.DNSError
		if errors.As(err, &name) {
			return fmt.Errorf("the mail server %s was not found. Check its name", m.Host)
		}
		return fmt.Errorf("%s did not answer on port %d. Many hosting companies close the ports for mail. Try port 2525 if your mail service offers it, or use Telegram", m.Host, m.Port)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(40 * time.Second))
	secure := &tls.Config{ServerName: m.Host, RootCAs: mailRoots, MinVersion: tls.VersionTLS12}
	if m.Port == 465 {
		conn = tls.Client(conn, secure)
	}
	c, err := smtp.NewClient(conn, m.Host)
	if err != nil {
		return fmt.Errorf("%s did not answer like a mail server: %w", m.Host, err)
	}
	defer c.Close()
	if name := serverName(); domainRe.MatchString(name) {
		_ = c.Hello(name)
	}
	if m.Port != 465 {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return fmt.Errorf("%s offers no encrypted connection on port %d, so nothing was sent", m.Host, m.Port)
		}
		if err := c.StartTLS(secure); err != nil {
			return fmt.Errorf("the connection to %s is not safe: %w", m.Host, err)
		}
	}
	if m.User != "" {
		ok, ways := c.Extension("AUTH")
		if !ok {
			return fmt.Errorf("%s does not accept a sign-in here", m.Host)
		}
		var auth smtp.Auth = smtp.PlainAuth("", m.User, m.Pass, m.Host)
		if ways = " " + strings.ToUpper(ways) + " "; !strings.Contains(ways, " PLAIN ") && strings.Contains(ways, " LOGIN ") {
			auth = loginAuth{m.User, m.Pass}
		}
		if err := c.Auth(auth); err != nil {
			return fmt.Errorf("%s refused the user name or password. Some services want an app password: %w", m.Host, err)
		}
	}
	if err := c.Mail(m.From); err != nil {
		return fmt.Errorf("%s does not accept the sender %s: %w", m.Host, m.From, err)
	}
	if err := c.Rcpt(m.To); err != nil {
		return fmt.Errorf("%s does not accept the address %s: %w", m.Host, m.To, err)
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(m.letter(subject, body, time.Now())); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("%s did not take the message: %w", m.Host, err)
	}
	_ = c.Quit()
	return nil
}

var lineEnds = strings.NewReplacer("\r", " ", "\n", " ")

func (m mailRoute) letter(subject, body string, now time.Time) []byte {
	var b bytes.Buffer
	line := func(k, v string) { b.WriteString(k + ": " + lineEnds.Replace(v) + "\r\n") }
	line("From", (&mail.Address{Name: "hostQ", Address: m.From}).String())
	line("To", m.To)
	line("Subject", mime.QEncoding.Encode("utf-8", lineEnds.Replace(subject)))
	line("Date", now.Format(time.RFC1123Z))
	line("Message-ID", "<"+randomHex(12)+"@"+m.From[strings.LastIndex(m.From, "@")+1:]+">")
	line("Auto-Submitted", "auto-generated")
	line("MIME-Version", "1.0")
	line("Content-Type", "text/plain; charset=utf-8")
	line("Content-Transfer-Encoding", "quoted-printable")
	b.WriteString("\r\n")
	q := quotedprintable.NewWriter(&b)
	_, _ = q.Write([]byte(strings.ReplaceAll(body, "\n", "\r\n")))
	_ = q.Close()
	return b.Bytes()
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// plainAddress takes one address without a name.
func plainAddress(v string) (string, error) {
	v = strings.TrimSpace(v)
	p, err := mail.ParseAddress(v)
	if err != nil || p.Address != v || strings.ContainsAny(v, "\r\n <>\"") {
		return "", fmt.Errorf("%q is not an email address", system.Shorten(v, 80))
	}
	return v, nil
}

// mailFrom reads the form. The old password is used only for the same account:
// otherwise it could be sent to another server.
func mailFrom(r *http.Request, old mailRoute) (m mailRoute, err error) {
	m = mailRoute{Host: strings.ToLower(strings.TrimSpace(r.FormValue("host"))), User: strings.TrimSpace(r.FormValue("user")), Pass: r.FormValue("pass")}
	if !domainRe.MatchString(m.Host) {
		return m, errors.New("type the name of the mail server, such as smtp.gmail.com")
	}
	port, _ := strconv.Atoi(r.FormValue("port"))
	for _, p := range mailPorts {
		if p == port {
			m.Port = p
		}
	}
	if m.Port == 0 {
		return m, errors.New("choose a port from the list")
	}
	if m.To, err = plainAddress(r.FormValue("to")); err != nil {
		return m, err
	}
	from := r.FormValue("from")
	if strings.TrimSpace(from) == "" {
		if from = m.User; !strings.Contains(from, "@") {
			from = m.To
		}
	}
	if m.From, err = plainAddress(from); err != nil {
		return m, err
	}
	if strings.ContainsAny(m.User+m.Pass, "\r\n\x00") {
		return m, errors.New("the user name or password holds a line break")
	}
	if m.User != "" && m.Pass == "" {
		if old.Pass == "" || old.Host != m.Host || old.User != m.User {
			return m, errors.New("type the password")
		}
		m.Pass = old.Pass
	}
	if m.User == "" {
		m.Pass = ""
	}
	return m, nil
}

// ---- Telegram ------------------------------------------------------------------

var (
	telegramAPI = "https://api.telegram.org"
	botTokenRe  = regexp.MustCompile(`^\d{5,15}:[A-Za-z0-9_-]{30,80}$`)
	botNameRe   = regexp.MustCompile(`^[A-Za-z0-9_]{3,40}$`)
)

// call sends one request. The address holds the token, so no error may show it.
func (c chatRoute) call(method string, values url.Values, into interface{}) error {
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.PostForm(telegramAPI+"/bot"+c.Token+"/"+method, values)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return fmt.Errorf("Telegram cannot be reached: %w", err)
	}
	defer resp.Body.Close()
	var answer struct {
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&answer); err != nil {
		return fmt.Errorf("Telegram gave an answer that hostQ does not understand (HTTP %d)", resp.StatusCode)
	}
	if !answer.OK {
		switch resp.StatusCode {
		case 401, 404:
			return errors.New("Telegram does not know this token. Copy it again from BotFather")
		case 403:
			return errors.New("the bot may not write to you. Open it in Telegram and press Start")
		case 409:
			return errors.New("another program uses this bot. Make a new bot only for hostQ")
		}
		return fmt.Errorf("Telegram said: %s", system.Shorten(answer.Description, 200))
	}
	if into == nil {
		return nil
	}
	return json.Unmarshal(answer.Result, into)
}

func (c chatRoute) send(text string) error {
	if r := []rune(text); len(r) > 3900 { // Telegram takes 4096
		text = string(r[:3900]) + "…"
	}
	return c.call("sendMessage", url.Values{"chat_id": {strconv.FormatInt(c.Chat, 10)}, "text": {text}, "disable_web_page_preview": {"true"}}, nil)
}

// findChat looks for the chat in which somebody sent the code. Everybody can
// write to a bot, so the code shows which chat is the right one.
func (c chatRoute) findChat() (id int64, name string, err error) {
	var updates []struct {
		Message struct {
			Text string `json:"text"`
			Chat struct {
				ID        int64  `json:"id"`
				Title     string `json:"title"`
				FirstName string `json:"first_name"`
			} `json:"chat"`
		} `json:"message"`
	}
	if err := c.call("getUpdates", url.Values{"limit": {"100"}}, &updates); err != nil {
		return 0, "", err
	}
	for _, u := range updates {
		words := strings.Fields(u.Message.Text)
		if c.Code != "" && len(words) > 0 && words[len(words)-1] == c.Code && u.Message.Chat.ID != 0 {
			if name = u.Message.Chat.Title; name == "" {
				name = u.Message.Chat.FirstName
			}
			return u.Message.Chat.ID, system.Shorten(name, 60), nil
		}
	}
	return 0, "", errors.New("the bot has no message from you yet. Open it, press Start, and try again")
}

// Link opens the bot and hands it the code.
func (c chatRoute) Link() string { return "https://t.me/" + c.Bot + "?start=" + c.Code }

// ---- The page --------------------------------------------------------------------

func (a *App) alerts(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		msg, err := a.alertAction(r)
		status := "success"
		if err != nil {
			status, msg = "failure", "Failed: "+err.Error()
			w.Header().Set(resultHeader, "failed")
		}
		a.audit("alerts."+system.Shorten(r.FormValue("action"), 20), status, "panel")
		http.Redirect(w, r, "/alerts?output="+queryEscape(msg), http.StatusSeeOther)
		return
	}
	s := a.loadAlerts()
	open := []openAlert{}
	for _, o := range s.Open {
		if !o.Told.IsZero() && o.Gone.IsZero() {
			open = append(open, o)
		}
	}
	sort.Slice(open, func(i, j int) bool { return open[i].Since.Before(open[j].Since) })
	s.Mail.Pass, s.Chat.Token = "", "" // the page never needs them
	a.render(w, "alerts", map[string]any{"Title": "Alerts", "A": s, "MailOn": s.Mail.On(), "ChatOn": s.Chat.Chat != 0, "ChatHalf": s.Chat.Bot != "" && s.Chat.Chat == 0,
		"Open": open, "Ports": mailPorts, "HealOff": a.loadHeal().Mode == healOff, "Server": serverName()})
}

// begin forgets old repairs when the first way is set up.
func (s *alertState) begin(wasOn bool, now time.Time) {
	if !wasOn {
		s.Repaired, s.Open, s.Sent, s.Failed = now, map[string]openAlert{}, nil, time.Time{}
	}
}

func (a *App) alertAction(r *http.Request) (string, error) {
	s := a.loadAlerts()
	hello := "Alerts work"
	text := "This is a test from hostQ. From now on, " + serverName() + " writes to you here when something needs you.\n"
	switch r.FormValue("action") {
	case "mail-save":
		m, err := mailFrom(r, s.Mail)
		if err != nil {
			return "", err
		}
		sent := m.send("["+serverName()+"] "+hello, text)
		if sent != nil && s.Mail.On() && s.Mail.Err == "" {
			return "", fmt.Errorf("%w. Your old settings were kept", sent)
		}
		if sent != nil {
			m.Err = system.Shorten(sent.Error(), 400)
		}
		if err := a.saveAlerts(func(to *alertState) { to.begin(to.On(), time.Now()); to.Mail = m }); err != nil {
			return "", err
		}
		if sent != nil {
			return "", sent
		}
		return "A test message went to " + m.To + ". Look into the spam folder if it is not there.", nil
	case "mail-off":
		return "hostQ no longer sends email, and forgot the password.", a.saveAlerts(func(to *alertState) { to.Mail = mailRoute{} })
	case "chat-token":
		c := chatRoute{Token: strings.TrimSpace(r.FormValue("token")), Code: "hq" + randomHex(8)}
		if !botTokenRe.MatchString(c.Token) {
			return "", errors.New("this is not the token of a bot. It looks like 123456789:AAE and many more letters")
		}
		var me struct {
			Username string `json:"username"`
		}
		if err := c.call("getMe", nil, &me); err != nil {
			return "", err
		}
		if !botNameRe.MatchString(me.Username) {
			return "", errors.New("Telegram did not say the name of the bot")
		}
		c.Bot = me.Username
		return "Now open the bot and press Start.", a.saveAlerts(func(to *alertState) { to.Chat = c })
	case "chat-find":
		if s.Chat.Token == "" {
			return "", errors.New("paste the token of the bot first")
		}
		id, name, err := s.Chat.findChat()
		if err != nil {
			return "", err
		}
		c := s.Chat
		c.Chat, c.Name, c.Code, c.Err = id, name, "", ""
		if err := c.send(hello + "\n\n" + text); err != nil {
			return "", err
		}
		return "Connected. The bot has just written to you.", a.saveAlerts(func(to *alertState) { to.begin(to.On(), time.Now()); to.Chat = c })
	case "chat-off":
		return "hostQ no longer writes to Telegram, and forgot the token. Delete the bot in BotFather if you do not need it.", a.saveAlerts(func(to *alertState) { to.Chat = chatRoute{} })
	case "repairs":
		quiet := r.FormValue("value") != "1"
		says := "You also hear about what was repaired."
		if quiet {
			says = "You only hear about what needs you."
		}
		return says, a.saveAlerts(func(to *alertState) { to.Quiet = quiet })
	case "test":
		if !s.On() {
			return "", errors.New("set up email or Telegram first")
		}
		mailErr, chatErr := s.send("["+serverName()+"] "+hello, text)
		if err := a.saveAlerts(func(to *alertState) { to.note(s, mailErr, chatErr); to.Failed = time.Time{} }); err != nil {
			return "", err
		}
		if mailErr != nil {
			return "", fmt.Errorf("email: %w", mailErr)
		}
		if chatErr != nil {
			return "", fmt.Errorf("Telegram: %w", chatErr)
		}
		return "The test was sent.", nil
	}
	return "", errors.New("unknown action")
}
