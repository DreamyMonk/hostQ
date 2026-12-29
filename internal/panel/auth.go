package panel

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/web"
	"golang.org/x/crypto/bcrypt"
)

func (a *App) initAdmin() error {
	username := system.Env("HOSTQ_ADMIN_USER", "admin")
	password := system.Env("HOSTQ_ADMIN_PASS", "")
	if password == "" {
		password = randomToken()[:20]
	}
	if err := os.MkdirAll(a.cfg.DataDir, 0700); err != nil {
		return err
	}
	adminPath := filepath.Join(a.cfg.DataDir, "admin.json")
	if _, err := os.Stat(adminPath); err == nil {
		fmt.Println("Existing admin account found; not regenerating credentials.")
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return err
	}
	account := map[string]any{
		"username":     username,
		"passwordHash": string(hash),
		"role":         "admin",
		"otpEnabled":   false,
		"createdAt":    time.Now().Format(time.RFC3339),
	}
	data, _ := json.MarshalIndent(account, "", "  ")
	if err := system.WriteFileAtomic(adminPath, data, 0600); err != nil {
		return err
	}
	_ = a.saveWelcome(newsSeen) // nothing is new to somebody who starts today
	fmt.Println("Initial hostQ admin login:")
	fmt.Println("  Username:", username)
	fmt.Println("  Password:", password)
	return nil
}

// resetAdminPassword gives the admin a new random password, for owners who
// forgot it and have root on the server.
func (a *App) resetAdminPassword() error {
	acc, err := a.readAccount()
	if err != nil {
		return fmt.Errorf("cannot read the admin account (run this with sudo): %w", err)
	}
	password := randomToken()[:20]
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return err
	}
	acc.PasswordHash = string(hash)
	if err := a.saveAccount(acc); err != nil {
		return err
	}
	fmt.Println("New hostQ login:")
	fmt.Println("  Username:", acc.Username)
	fmt.Println("  Password:", password)
	return nil
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		setScriptRule(w, "'none'") // pages with scripts set their own, see nonce.go
		// Pages are session-authenticated and full of mutable state; never cache.
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func (a *App) readAccount() (*Account, error) {
	data, err := os.ReadFile(filepath.Join(a.cfg.DataDir, "admin.json"))
	if err != nil {
		return nil, err
	}
	var account Account
	if err := json.Unmarshal(data, &account); err != nil {
		return nil, err
	}
	if account.Role == "" {
		account.Role = "admin"
	}
	return &account, nil
}

func randomToken() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		panic("no random numbers: " + err.Error()) // passwords must never be guessable
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}

func (a *App) sign(value string) string {
	mac := hmac.New(sha256.New, []byte(a.cfg.JWTSecret))
	mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}

func (a *App) sessionCookie(username string) *http.Cookie {
	return a.signedSession(username, a.adminTag())
}

const adminSessionTag = "adm."

// adminTag ties the admin's session to the current password and second step:
// changing one signs out every other browser.
func (a *App) adminTag() string {
	name, hash := "", ""
	if acc, err := a.readAccount(); err == nil {
		name, hash = acc.Username, acc.PasswordHash
		if acc.TOTPSecret != "" {
			hash += ":" + acc.TOTPSecret
		}
	}
	return adminSessionTag + a.sign("admin:" + name + ":" + hash)[:32]
}

var panelStarted = time.Now()

// adminSession checks a session that verifySession has already accepted.
// Sessions of releases before v0.20.0 carry no tag; those made before this
// process started stay valid until they run out, which is within a day.
func (a *App) adminSession(r *http.Request) bool {
	fields := sessionFields(r)
	if len(fields) < 3 {
		return false
	}
	tag := fields[len(fields)-1]
	if strings.HasPrefix(tag, adminSessionTag) {
		return tag == a.adminTag()
	}
	expires, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || strings.Contains(tag, ".") || expires > panelStarted.Add(24*time.Hour).Unix() {
		return false
	}
	// Sessions last a day, so this one began a day before it ends.
	acc, err := a.readAccount()
	if err != nil {
		return true
	}
	changed, err := time.Parse(time.RFC3339, acc.UpdatedAt)
	return err != nil || time.Unix(expires, 0).Add(-24*time.Hour).After(changed)
}

// signedSession makes a session whose last part says whose it is: customer
// sessions carry a customerTag, the admin's an adminTag.
func (a *App) signedSession(username, tag string) *http.Cookie {
	payload := fmt.Sprintf("%s:%d:%s", username, time.Now().Add(24*time.Hour).Unix(), tag)
	return &http.Cookie{
		Name:     "hostq_session",
		Value:    base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + a.sign(payload),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   86400,
	}
}

func (a *App) verifySession(r *http.Request) bool {
	cookie, err := r.Cookie("hostq_session")
	if err != nil {
		return false
	}
	parts := strings.Split(cookie.Value, ".")
	if len(parts) != 2 {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return false
	}
	payload := string(raw)
	if subtle.ConstantTimeCompare([]byte(a.sign(payload)), []byte(parts[1])) != 1 {
		return false
	}
	fields := strings.Split(payload, ":")
	if len(fields) < 2 {
		return false
	}
	expires, err := strconv.ParseInt(fields[1], 10, 64)
	return err == nil && time.Now().Unix() < expires && !a.sessionEnded(cookie.Value)
}

// sessionFields returns the parts of a session cookie without checking them;
// verifySession does that.
func sessionFields(r *http.Request) []string {
	cookie, err := r.Cookie("hostq_session")
	if err != nil {
		return nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.Split(cookie.Value, ".")[0])
	if err != nil {
		return nil
	}
	return strings.Split(string(raw), ":")
}

func (a *App) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.verifySession(r) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		// From here on a customer can only reach customerPortal, never the
		// admin handler of this route.
		handler := next
		if c, isCustomer, valid := a.sessionCustomer(r); isCustomer {
			if !valid {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}
			if a.updateState().Running() {
				http.Error(w, "The control panel is being updated. Your websites stay online. Try again in a few minutes.", http.StatusServiceUnavailable)
				return
			}
			handler = func(w http.ResponseWriter, r *http.Request) { a.customerPortal(w, r, c) }
		} else if !a.adminSession(r) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		} else if !a.ipAllowed(r) {
			a.refuseAddress(w, r)
			return
		} else if a.lockedForUpdate(w, r) {
			return
		} else {
			knowAdmin(web.ClientIP(r), time.Now())
		}
		if r.Method == http.MethodPost {
			// Counted, so that an update cannot interrupt it.
			run := counted(handler)
			if r.Header.Get(jobHeader) != "" {
				runAsJob(w, r, run)
				return
			}
			run(w, r)
			return
		}
		handler(w, r)
	}
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		a.render(w, "login", map[string]any{"Title": "Sign in", "Host": r.Host})
		return
	}
	account, err := a.readAccount()
	if err != nil {
		a.render(w, "login", map[string]any{"Title": "Sign in", "Error": "Admin account is not initialized. Run install.sh first.", "Host": r.Host})
		return
	}
	// Nobody has signed in yet, so a large body would only fill the disk.
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	username := r.FormValue("username")
	password := r.FormValue("password")
	count, ip := loginFrom(r)
	if wait := web.Logins.Try(count, time.Now()); wait > 0 {
		if web.Logins.FirstRefusal(count) {
			a.audit("auth.login", "failure", "blocked after "+strconv.Itoa(web.LoginTries)+" tries: "+ip)
		}
		w.WriteHeader(http.StatusTooManyRequests)
		a.render(w, "login", map[string]any{"Title": "Sign in", "Error": fmt.Sprintf("Too many tries. Wait %d minutes, then try again.", int(wait.Minutes())+1), "Username": username, "Host": r.Host})
		return
	}
	done, ok := web.Logins.Turn(15 * time.Second)
	if !ok {
		w.WriteHeader(http.StatusServiceUnavailable)
		a.render(w, "login", map[string]any{"Title": "Sign in", "Error": "Too many people are signing in right now. Try again in a moment.", "Username": username, "Host": r.Host})
		return
	}
	defer done()
	if code := r.FormValue("code"); r.PostForm.Has("code") {
		a.loginSecondStep(w, r, account, code, ip)
		return
	}
	// Exactly one password check in every case, so that the time taken does not
	// tell which names exist.
	hash, session, who := account.PasswordHash, (*http.Cookie)(nil), username
	secret, customer, tag := "", "", ""
	if username == account.Username {
		session, who = a.sessionCookie(username), username+" from "+ip
		secret, tag = account.TOTPSecret, a.adminTag()
	} else if c, ok := a.findCustomer(strings.ToLower(strings.TrimSpace(username))); ok {
		secret, customer, tag = c.TOTPSecret, c.Username, a.customerTag(c)
		hash, session, who = c.PasswordHash, a.signedSession(c.Username, tag), c.Username+" (customer)"
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil || session == nil {
		a.audit("auth.login", "failure", username+" from "+ip)
		a.render(w, "login", map[string]any{"Title": "Sign in", "Error": "Wrong username or password.", "Username": username, "Host": r.Host})
		return
	}
	if secret != "" {
		step := a.stepCookie(time.Now(), customer, tag)
		step.Secure = web.IsHTTPS(r)
		http.SetCookie(w, step)
		a.render(w, "login", map[string]any{"Title": "Sign in", "Step": true, "Host": r.Host, "Customer": customer})
		return
	}
	a.finishLogin(w, r, session, who)
}

// loginSecondStep checks the code of the authenticator app. The number of tries
// is limited together with the passwords.
func (a *App) loginSecondStep(w http.ResponseWriter, r *http.Request, account *Account, code, ip string) {
	now := time.Now()
	s, ok := a.passwordWasRight(r, account, now)
	if !ok {
		a.render(w, "login", map[string]any{"Title": "Sign in", "Error": "That took too long. Type your password again.", "Host": r.Host})
		return
	}
	// Only somebody with the password comes this far, from any number of addresses.
	state := twoStepOf(s.customer)
	if state.tooMany(now) {
		help := "Wait an hour, or run " + distro.AsRoot("hostq 2fa-off") + " on the server and change the password."
		if s.customer != "" {
			help = "Wait an hour, then change the password, or ask your hosting provider."
		}
		a.render(w, "login", map[string]any{"Title": "Sign in", "Error": "Too many wrong codes. Somebody knows the password. " + help, "Host": r.Host})
		return
	}
	if !state.accept(s.secret, code, now) {
		state.wrong(now)
		a.audit("auth.login", "failure", "wrong code for "+s.who+" from "+ip)
		a.render(w, "login", map[string]any{"Title": "Sign in", "Step": true, "Error": "Wrong code. Wait for a new one, then type it.", "Host": r.Host, "Customer": s.customer})
		return
	}
	http.SetCookie(w, &http.Cookie{Name: stepCookieName, Path: "/login", MaxAge: -1})
	who := s.who
	if s.customer == "" {
		who += " from " + ip
	}
	a.finishLogin(w, r, s.session, who)
}

func (a *App) finishLogin(w http.ResponseWriter, r *http.Request, session *http.Cookie, who string) {
	count, _ := loginFrom(r)
	web.Logins.Succeeded(count)
	session.Secure = web.IsHTTPS(r)
	http.SetCookie(w, session)
	a.audit("auth.login", "success", who)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	if !web.SameOrigin(r) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if c, err := r.Cookie("hostq_session"); err == nil && a.verifySession(r) {
		if err := a.endSession(c.Value); err != nil {
			log.Printf("sign out: %v", err)
		}
	}
	http.SetCookie(w, &http.Cookie{Name: "hostq_session", Value: "", Path: "/", MaxAge: -1})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
