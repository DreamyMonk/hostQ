package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Two-step login for the administrator: six digits from an authenticator app
// (RFC 6238, the standard 30 seconds and SHA-1), and sessions that really end
// when somebody signs out.

const totpStep = 30

func totpCode(secret string, counter int64) string {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil || len(key) == 0 {
		return ""
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(counter))
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	at := sum[len(sum)-1] & 15
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[at:])&0x7fffffff)%1000000)
}

// totpMatch returns the counter that a code belongs to, or 0. The clock of a
// phone may be one step off.
func totpMatch(secret, code string, now time.Time) int64 {
	code = strings.Join(strings.Fields(code), "")
	for _, off := range []int64{0, -1, 1} {
		counter := now.Unix()/totpStep + off
		if want := totpCode(secret, counter); want != "" && subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return counter
		}
	}
	return 0
}

type twoStepState struct {
	mu      sync.Mutex
	used    int64 // the last counter that signed somebody in: a code works once
	pending string
	until   time.Time
	misses  loginCount
}

const wrongCodesMax = 20 // in an hour, from all addresses together

func (t *twoStepState) tooMany(now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.misses.n >= wrongCodesMax && now.Sub(t.misses.since) < time.Hour
}

func (t *twoStepState) wrong(now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if now.Sub(t.misses.since) >= time.Hour {
		t.misses = loginCount{since: now}
	}
	t.misses.n++
}

var twoStep twoStepState

func (t *twoStepState) accept(secret, code string, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	counter := totpMatch(secret, code, now)
	if counter == 0 || counter <= t.used {
		return false
	}
	t.used = counter
	return true
}

// begin makes a new key. It counts only after a code from the app has confirmed it.
func (t *twoStepState) begin(now time.Time) {
	key := make([]byte, 20)
	if _, err := rand.Read(key); err != nil {
		panic("no random numbers: " + err.Error())
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pending, t.until = base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(key), now.Add(10*time.Minute)
}

func (t *twoStepState) waiting(now time.Time) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if now.After(t.until) {
		t.pending = ""
	}
	return t.pending
}

func (t *twoStepState) clear() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pending = ""
}

func groupKey(key string) string {
	parts := []string{}
	for ; len(key) > 4; key = key[4:] {
		parts = append(parts, key[:4])
	}
	return strings.Join(append(parts, key), " ")
}

func totpLink(username, host, key string) string {
	return "otpauth://totp/" + url.PathEscape("hostQ:"+username+"@"+host) + "?" + url.Values{"secret": {key}, "issuer": {"hostQ"}}.Encode()
}

func (a *App) saveAccount(acc *Account) error {
	acc.UpdatedAt = time.Now().Format(time.RFC3339)
	data, err := json.MarshalIndent(acc, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(a.cfg.DataDir, "admin.json"), data, 0600)
}

// twoStepOff is the way back in for an owner who lost the phone.
func (a *App) twoStepOff() error {
	acc, err := a.readAccount()
	if err != nil {
		return fmt.Errorf("cannot read the admin account (run this with sudo): %w", err)
	}
	acc.TOTPSecret = ""
	return a.saveAccount(acc)
}

func (a *App) twoStepAction(w http.ResponseWriter, r *http.Request) (msg string) {
	acc, err := a.readAccount()
	if err != nil {
		return "Cannot load account"
	}
	action := r.FormValue("action")
	if action != "2fa-confirm" && bcrypt.CompareHashAndPassword([]byte(acc.PasswordHash), []byte(r.FormValue("current"))) != nil {
		a.audit("account.2fa", "failure", "wrong password")
		return "Failed: the password is wrong."
	}
	switch action {
	case "2fa-start":
		twoStep.begin(time.Now())
		return "Add the key to your app, then type the code it shows."
	case "2fa-off":
		acc.TOTPSecret = ""
		msg = "Two-step login is off."
	default:
		key := twoStep.waiting(time.Now())
		if key == "" {
			return "Failed: that took longer than ten minutes. Start again."
		}
		if !twoStep.accept(key, r.FormValue("code"), time.Now()) {
			return "Failed: that code is wrong. Type the newest one, and check that the clocks of your phone and this server are right."
		}
		acc.TOTPSecret = key
		msg = "Two-step login is on. Every other browser is signed out."
	}
	if err := a.saveAccount(acc); err != nil {
		return "Failed: " + err.Error()
	}
	twoStep.clear()
	c := a.sessionCookie(acc.Username)
	c.Secure = isHTTPS(r)
	http.SetCookie(w, c)
	a.audit("account.2fa", "success", action)
	return msg
}

const stepCookieName = "hostq_step"

// stepProof is signed with the key of the sessions. Its second part is no date,
// so that verifySession never takes it for one.
func (a *App) stepProof(until string) string {
	return a.sign("step:only the password was right:" + until + ":" + a.adminTag())
}

// stepCookie proves, for five minutes, that the password was right.
func (a *App) stepCookie(now time.Time) *http.Cookie {
	until := strconv.FormatInt(now.Add(5*time.Minute).Unix(), 10)
	return &http.Cookie{Name: stepCookieName, Value: until + "." + a.stepProof(until), Path: "/login",
		HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 300}
}

func (a *App) passwordWasRight(r *http.Request, now time.Time) bool {
	c, err := r.Cookie(stepCookieName)
	if err != nil {
		return false
	}
	parts := strings.SplitN(c.Value, ".", 2)
	until, err := strconv.ParseInt(parts[0], 10, 64)
	return err == nil && len(parts) == 2 && now.Unix() < until &&
		subtle.ConstantTimeCompare([]byte(a.stepProof(parts[0])), []byte(parts[1])) == 1
}

// Sessions are signed, not stored, so the panel keeps a list of those that were
// ended before their time.

var endedMu sync.Mutex

func (a *App) endedPath() string { return filepath.Join(a.cfg.DataDir, "ended-sessions.json") }

func sessionHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func (a *App) loadEnded() map[string]int64 {
	list := map[string]int64{}
	if data, err := os.ReadFile(a.endedPath()); err == nil {
		_ = json.Unmarshal(data, &list)
	}
	return list
}

func (a *App) endSession(value string) error {
	endedMu.Lock()
	defer endedMu.Unlock()
	list, now := a.loadEnded(), time.Now()
	for hash, until := range list {
		if until < now.Unix() {
			delete(list, hash)
		}
	}
	list[sessionHash(value)] = now.Add(25 * time.Hour).Unix()
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return writeFileAtomic(a.endedPath(), data, 0600)
}

func (a *App) sessionEnded(value string) bool {
	endedMu.Lock()
	defer endedMu.Unlock()
	_, ended := a.loadEnded()[sessionHash(value)]
	return ended
}
