package panel

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math/big"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func alertForm(kv ...string) *http.Request {
	v := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	r := httptest.NewRequest("POST", "/alerts", strings.NewReader(v.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}

func titles(ps []problem) string {
	out := []string{}
	for _, p := range ps {
		out = append(out, p.Title)
	}
	return strings.Join(out, "|")
}

func TestAlertsTellOnceRemindAndSolve(t *testing.T) {
	t0 := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
	s := alertState{Open: map[string]openAlert{}, Repaired: t0}
	down := map[string]problem{"service nginx": {Title: "Nginx has stopped", Server: true, Bad: true}}
	none := map[string]problem{}
	step := func(after time.Duration, found map[string]problem, known bool, bad, solved string) {
		t.Helper()
		n := s.follow(found, known, nil, t0.Add(after))
		if titles(n.Bad) != bad || titles(n.Solved) != solved {
			t.Errorf("after %s: bad %q solved %q", after, titles(n.Bad), titles(n.Solved))
		}
	}
	step(0, down, true, "", "")
	step(time.Minute, none, true, "", "") // repaired before anybody had to know
	step(2*time.Minute, down, true, "", "")
	step(4*time.Minute, down, true, "Nginx has stopped", "")
	step(5*time.Minute, down, true, "", "")
	step(6*time.Minute, none, false, "", "") // nobody looked
	step(20*time.Minute, none, false, "", "")
	step(21*time.Minute, none, true, "", "")
	step(23*time.Minute, down, true, "", "") // it came back at once: not solved, not new
	step(4*time.Minute+24*time.Hour, down, true, "Nginx has stopped", "")
	step(25*time.Hour, none, true, "", "")
	step(25*time.Hour+6*time.Minute, none, true, "", "Nginx has stopped")
	step(26*time.Hour, none, true, "", "")
	if len(s.Open) != 0 {
		t.Errorf("still open: %v", s.Open)
	}

	// The same disk gets worse, which is not a solved problem and a new one.
	disk := func(title string, bad bool) map[string]problem {
		return map[string]problem{"disk": {Title: title, Server: true, Bad: bad}}
	}
	step(30*time.Hour, disk("90%", false), true, "", "")
	step(30*time.Hour+2*time.Minute, disk("90%", false), true, "90%", "")
	step(30*time.Hour+3*time.Minute, disk("91%", false), true, "", "")
	step(30*time.Hour+4*time.Minute, disk("96%", true), true, "96%", "")
	step(30*time.Hour+5*time.Minute, disk("97%", true), true, "", "")

	repairs := []Repair{{When: t0.Add(31 * time.Hour), What: "Started PHP 8.4 again", OK: true}, {When: t0.Add(31 * time.Hour), What: "failed one"}, {When: t0.Add(-time.Hour), What: "old", OK: true}}
	if n := s.follow(none, false, repairs, t0.Add(31*time.Hour)); titles(n.Repaired) != "Started PHP 8.4 again" {
		t.Errorf("repaired: %q", titles(n.Repaired))
	}
	if n := s.follow(none, false, repairs, t0.Add(32*time.Hour)); !n.empty() {
		t.Error("told twice")
	}
	s.Quiet, s.Repaired = true, t0
	if n := s.follow(none, false, repairs, t0.Add(32*time.Hour)); !n.empty() || !s.Repaired.Equal(t0.Add(31*time.Hour)) {
		t.Error("tells about repairs although nobody wants that")
	}
}

func TestBackupsThatNeverRanAreNoticed(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	addTestSite(t, a, SiteMeta{Domain: "new.com"})
	now := time.Now()
	save := func(change func(*BackupPolicy)) {
		p := a.backupPolicy("one.com")
		change(&p)
		if err := a.saveBackupPolicy(p); err != nil {
			t.Fatal(err)
		}
	}
	save(func(p *BackupPolicy) { p.LastRun = now.Add(-30 * time.Hour).Format(time.RFC3339) })
	if got := a.backupProblems(now); len(got) != 0 {
		t.Errorf("a backup of yesterday is fine: %v", got)
	}
	save(func(p *BackupPolicy) { p.LastRun = now.Add(-49 * time.Hour).Format(time.RFC3339) })
	if got := a.backupProblems(now); len(got) != 1 || !strings.Contains(got["backup one.com"].Title, "no new backup of one.com") {
		t.Errorf("%v", got)
	}
	save(func(p *BackupPolicy) { p.Frequency = "weekly" })
	if got := a.backupProblems(now); len(got) != 0 {
		t.Errorf("weekly: %v", got)
	}
	a.noteBackup("one.com", errors.New("mysqldump: password=geheim123 wrong"))
	save(func(p *BackupPolicy) { p.Destination, p.LastUploadErr = "x", "403" })
	got := a.backupProblems(now)
	if len(got) != 2 || got["backup one.com"].Title != "The backup of one.com failed" || strings.Contains(got["backup one.com"].Text, "geheim") || !strings.Contains(got["copy one.com"].Title, "not copied") {
		t.Errorf("%v", got)
	}
	a.noteBackup("one.com", nil)
	if p := a.backupPolicy("one.com"); p.LastErr != "" || p.Frequency != "weekly" {
		t.Errorf("%+v", p)
	}
}

// ---- A mail server for the tests -------------------------------------------------

type testMail struct {
	mu       sync.Mutex
	got      []string
	auth     []string
	secure   []bool // was the sign-in encrypted
	login    bool   // offers only AUTH LOGIN
	noTLS    bool
	refuse   bool
	implicit bool
	port     int
}

func testCert(t *testing.T, name string) (tls.Certificate, *x509.CertPool) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	c := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, c, c, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}

func (m *testMail) start(t *testing.T, cert tls.Certificate) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	m.port = l.Addr().(*net.TCPAddr).Port
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go m.talk(c, &tls.Config{Certificates: []tls.Certificate{cert}})
		}
	}()
}

func (m *testMail) talk(c net.Conn, conf *tls.Config) {
	defer func() { c.Close() }()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	secure := m.implicit
	if secure {
		c = tls.Server(c, conf)
	}
	r := bufio.NewReader(c)
	say := func(s string) { _, _ = io.WriteString(c, s+"\r\n") }
	line := func() string { s, _ := r.ReadString('\n'); return strings.TrimSpace(s) }
	word := func(s string) string { b, _ := base64.StdEncoding.DecodeString(s); return string(b) }
	say("220 test")
	for {
		s := line()
		switch up := strings.ToUpper(s); {
		case s == "":
			return
		case strings.HasPrefix(up, "EHLO"):
			say("250-test")
			if !secure && !m.noTLS {
				say("250-STARTTLS")
			}
			if m.login {
				say("250 AUTH LOGIN")
			} else {
				say("250 AUTH PLAIN LOGIN")
			}
		case up == "STARTTLS":
			say("220 go")
			c = tls.Server(c, conf)
			r, secure = bufio.NewReader(c), true
		case strings.HasPrefix(up, "AUTH"):
			who := word(s[strings.LastIndex(s, " ")+1:])
			if m.login {
				say("334 " + base64.StdEncoding.EncodeToString([]byte("Username:")))
				who = word(line())
				say("334 " + base64.StdEncoding.EncodeToString([]byte("Password:")))
				who = "\x00" + who + "\x00" + word(line())
			}
			m.mu.Lock()
			m.auth, m.secure = append(m.auth, who), append(m.secure, secure)
			m.mu.Unlock()
			if m.refuse {
				say("535 no")
			} else {
				say("235 ok")
			}
		case up == "DATA":
			say("354 go")
			text := ""
			for {
				l, err := r.ReadString('\n')
				if err != nil || l == ".\r\n" {
					break
				}
				text += l
			}
			m.mu.Lock()
			m.got = append(m.got, text)
			m.mu.Unlock()
			say("250 ok")
		case up == "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func TestAlertsByEmail(t *testing.T) {
	cert, pool := testCert(t, "localhost")
	oldRoots, oldPorts := mailRoots, mailPorts
	t.Cleanup(func() { mailRoots, mailPorts = oldRoots, oldPorts })
	mailRoots = pool
	route := func(m *testMail) mailRoute {
		m.start(t, cert)
		return mailRoute{Host: "localhost", Port: m.port, User: "me@example.com", Pass: "p w:1", From: "me@example.com", To: "you@example.com"}
	}
	for _, m := range []*testMail{{}, {login: true}} {
		r := route(m)
		if err := r.send("Größe\r\nBcc: spy@example.com", "Zeile 1\n.\nPreis 5 €\n"); err != nil {
			t.Fatal(err)
		}
		if len(m.got) != 1 || m.auth[0] != "\x00me@example.com\x00p w:1" || !m.secure[0] {
			t.Fatalf("%q %q %v", m.got, m.auth, m.secure)
		}
		letter, err := mail.ReadMessage(strings.NewReader(m.got[0]))
		if err != nil {
			t.Fatal(err)
		}
		subject, _ := new(mime.WordDecoder).DecodeHeader(letter.Header.Get("Subject"))
		body, _ := io.ReadAll(quotedprintable.NewReader(letter.Body))
		if letter.Header.Get("Bcc") != "" || !strings.HasPrefix(subject, "Größe") || !strings.Contains(string(body), "Preis 5 €") || letter.Header.Get("Auto-Submitted") == "" {
			t.Errorf("%v %q %q", letter.Header, subject, body)
		}
	}
	// The password never goes over an open connection, nor to a server with a false certificate.
	open := &testMail{noTLS: true}
	if err := route(open).send("x", "y"); err == nil || !strings.Contains(err.Error(), "no encrypted connection") || len(open.auth) != 0 {
		t.Errorf("%v %v", err, open.auth)
	}
	mailRoots = x509.NewCertPool()
	false_ := &testMail{}
	if err := route(false_).send("x", "y"); err == nil || !strings.Contains(err.Error(), "not safe") || len(false_.auth) != 0 {
		t.Errorf("%v %v", err, false_.auth)
	}
	mailRoots = pool
	if err := route(&testMail{refuse: true}).send("x", "y"); err == nil || !strings.Contains(err.Error(), "refused the user name or password") {
		t.Error(err)
	}
	if err := (mailRoute{Host: "127.0.0.1", Port: 1}).send("x", "y"); err == nil || !strings.Contains(err.Error(), "did not answer on port 1") {
		t.Error(err)
	}
}

func TestAlertSettingsForEmail(t *testing.T) {
	old := mailRoute{Host: "smtp.example.com", Port: 587, User: "me@example.com", Pass: "secret"}
	form := func(kv ...string) (mailRoute, error) {
		base := []string{"host", "smtp.example.com", "port", "587", "user", "me@example.com", "to", "you@example.com"}
		return mailFrom(alertForm(append(base, kv...)...), old)
	}
	if m, err := form(); err != nil || m.Pass != "secret" || m.From != "me@example.com" {
		t.Errorf("%+v %v", m, err)
	}
	for _, kv := range [][]string{
		{"host", "evil.example.net"}, {"user", "other"}, // the old password would go somewhere else
		{"host", "a b"}, {"host", "127.0.0.1:25"}, {"port", "25"}, {"to", "x"}, {"to", "a@b.com\r\nBcc: c@d.com"}, {"to", "Me <a@b.com>"}, {"from", "nobody"},
	} {
		if m, err := form(kv...); err == nil {
			t.Errorf("%q was accepted: %+v", kv, m)
		}
	}
}

// testTelegram answers like the real one. Everybody's messages are in chats.
func testTelegram(t *testing.T, token string) (sent *[]url.Values, chats *[]string, down *bool) {
	sent, chats, down = &[]url.Values{}, &[]string{}, new(bool)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		no := func(code int, why string) {
			w.WriteHeader(code)
			fmt.Fprintf(w, `{"ok":false,"description":%q}`, why)
		}
		switch {
		case *down:
			no(500, "Internal")
		case !strings.HasPrefix(r.URL.Path, "/bot"+token+"/"):
			no(401, "Unauthorized")
		case strings.HasSuffix(r.URL.Path, "/getMe"):
			fmt.Fprint(w, `{"ok":true,"result":{"username":"my_bot"}}`)
		case strings.HasSuffix(r.URL.Path, "/getUpdates"):
			fmt.Fprintf(w, `{"ok":true,"result":[%s]}`, strings.Join(*chats, ","))
		default:
			*sent = append(*sent, r.PostForm)
			fmt.Fprint(w, `{"ok":true,"result":{}}`)
		}
	}))
	old := telegramAPI
	telegramAPI = srv.URL
	t.Cleanup(func() { srv.Close(); telegramAPI = old })
	return sent, chats, down
}

const testBotToken = "123456789:AAEabcdefghijklmnopqrstuvwxyz012345"

func TestAlertsByTelegram(t *testing.T) {
	a, units, _, fail := sickServer(t)
	sent, chats, down := testTelegram(t, testBotToken)
	act := func(kv ...string) (string, error) { return a.alertAction(alertForm(kv...)) }
	page := func() string {
		w := httptest.NewRecorder()
		a.alerts(w, httptest.NewRequest("GET", "/alerts", nil))
		return w.Body.String()
	}
	now := time.Now()

	// Nothing leaves the server until somebody sets it up.
	units["nginx"], fail["systemctl restart nginx"] = "failed", errors.New("no")
	for i := 0; i < 5; i++ {
		a.checkIfOn(now.Add(time.Duration(i) * time.Minute))
		if err := a.tellNews(now.Add(time.Duration(i) * time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(a.alertPath()); err == nil || len(*sent) != 0 {
		t.Fatal("it did something although alerts are off")
	}

	for _, token := range []string{"", "x", testBotToken + "/../x", strings.Replace(testBotToken, "A", "B", 1)} {
		if _, err := act("action", "chat-token", "token", token); err == nil || strings.Contains(err.Error(), "AAE") && token != "" && strings.Contains(err.Error(), token) {
			t.Errorf("%q: %v", token, err)
		}
	}
	if _, err := act("action", "chat-token", "token", testBotToken); err != nil {
		t.Fatal(err)
	}
	code := a.loadAlerts().Chat.Code
	if p := page(); !strings.Contains(p, "https://t.me/my_bot?start="+code) || strings.Contains(p, testBotToken) {
		t.Error("the page does not show the next step, or shows the token")
	}
	// A stranger who writes to the bot does not get the messages.
	message := func(id int, text string) string {
		return fmt.Sprintf(`{"message":{"text":%q,"chat":{"id":%d,"first_name":"<b>Ann</b>"}}}`, text, id)
	}
	*chats = []string{message(66, "/start"), message(67, "/start hq00")}
	if _, err := act("action", "chat-find"); err == nil || a.loadAlerts().On() {
		t.Fatal("a stranger was connected")
	}
	*chats = append(*chats, `{"edited_message":{}}`, message(42, "/start "+code))
	if _, err := act("action", "chat-find"); err != nil {
		t.Fatal(err)
	}
	if s := a.loadAlerts(); s.Chat.Chat != 42 || s.Chat.Code != "" || len(*sent) != 1 || (*sent)[0].Get("chat_id") != "42" {
		t.Fatalf("%+v %v", s.Chat, *sent)
	}
	if p := page(); !strings.Contains(p, "&lt;b&gt;Ann") || strings.Contains(p, testBotToken) || strings.Contains(p, "<b>Ann</b>") {
		t.Error("the page is wrong after connecting")
	}

	// Now Nginx is down and cannot be repaired.
	*sent = nil
	at := func(min int) time.Time { return time.Now().Add(time.Duration(min) * time.Minute) }
	for _, i := range []int{0, 2, 3} {
		a.checkIfOn(at(i))
		if err := a.tellNews(at(i)); err != nil {
			t.Fatal(err)
		}
	}
	if len(*sent) != 1 || !strings.Contains((*sent)[0].Get("text"), "Nginx has stopped") || !strings.Contains((*sent)[0].Get("text"), "No website can be opened.") {
		t.Fatalf("%v", *sent)
	}
	if !strings.Contains(page(), "Nginx has stopped.</b> Since") {
		t.Error("the page does not show it")
	}

	// It is repaired. Telegram is down at first: nothing gets lost.
	*sent, *down = nil, true
	delete(fail, "systemctl restart nginx")
	for _, i := range []int{70, 71} {
		a.checkIfOn(at(i))
		_ = a.tellNews(at(i))
	}
	if units["nginx"] != "active" || len(*sent) != 0 || a.alertsBroken() == "" || strings.Contains(a.alertsBroken(), testBotToken) {
		t.Fatalf("%v %v %q", units["nginx"], *sent, a.alertsBroken())
	}
	w := httptest.NewRecorder()
	a.serverDoctor(w, httptest.NewRequest("GET", "/server-doctor", nil))
	if p := w.Body.String(); !strings.Contains(p, "Alerts do not reach you") || strings.Contains(p, "Alerts are on") {
		t.Error("Server Doctor says that alerts are fine")
	}
	w = httptest.NewRecorder()
	a.dashboard(w, httptest.NewRequest("GET", "/", nil))
	if !strings.Contains(w.Body.String(), "Alerts do not reach you") {
		t.Error("Home does not say that alerts are broken")
	}
	*down = false
	for _, i := range []int{78, 82, 88, 94} {
		a.checkIfOn(at(i))
		if err := a.tellNews(at(i)); err != nil {
			t.Fatal(err)
		}
	}
	all := ""
	for _, m := range *sent {
		all += m.Get("text")
	}
	if len(*sent) < 1 || len(*sent) > 2 || !strings.Contains(all, "Started Nginx again") || !strings.Contains(all, "Solved:\n- Nginx has stopped") || a.alertsBroken() != "" {
		t.Errorf("%d %s", len(*sent), all)
	}

	// Nothing changes, so nothing is written or sent.
	before, _ := os.ReadFile(a.alertPath())
	n := len(*sent)
	a.checkIfOn(at(96))
	_ = a.tellNews(at(96))
	if after, _ := os.ReadFile(a.alertPath()); string(after) != string(before) || len(*sent) != n {
		t.Error("it writes the file every minute")
	}
	if _, err := act("action", "chat-off"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(a.alertPath()); strings.Contains(string(data), "AAE") {
		t.Error("the token was not forgotten")
	}
}

func TestTelegramErrorsHideTheToken(t *testing.T) {
	old := telegramAPI
	telegramAPI = "http://127.0.0.1:1"
	defer func() { telegramAPI = old }()
	err := chatRoute{Token: testBotToken, Chat: 1}.send("x")
	if err == nil || strings.Contains(err.Error(), "AAE") || !strings.Contains(err.Error(), "cannot be reached") {
		t.Error(err)
	}
}

func TestAlertsAreFewAndOnlyForAdministrators(t *testing.T) {
	a, _, _, _ := sickServer(t)
	sent, _, _ := testTelegram(t, testBotToken)
	now := time.Now()
	_ = a.saveAlerts(func(s *alertState) {
		s.Chat, s.Repaired = chatRoute{Token: testBotToken, Bot: "my_bot", Chat: 1}, now.Add(-time.Hour)
	})
	for i := 0; i < 20; i++ {
		_ = a.saveHeal(func(s *healState) {
			s.List = append([]Repair{{When: now.Add(time.Duration(i) * time.Minute), What: fmt.Sprintf("repair %d", i), OK: true}}, s.List...)
		})
		_ = a.tellNews(now.Add(time.Duration(i) * time.Minute))
	}
	if len(*sent) != alertMax {
		t.Errorf("%d messages in 20 minutes", len(*sent))
	}
	_ = a.tellNews(now.Add(70 * time.Minute))
	if last := (*sent)[len(*sent)-1].Get("text"); !strings.Contains(last, "repair 6") || !strings.Contains(last, "repair 19") {
		t.Errorf("what was held back is lost: %s", last)
	}
	if !strings.Contains(text("routes.go"), `mux.HandleFunc("/alerts", app.requireAuth(app.alerts))`) {
		t.Error("the page is open to everybody")
	}
	for _, g := range siteNav("one.com", false, true) {
		for _, i := range g.Items {
			if i.Href == "/alerts" {
				t.Error("customers see it")
			}
		}
	}
	if m := filepath.Base(a.alertPath()); m != "alerts.json" {
		t.Error(m)
	}
}
