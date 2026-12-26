package web

import (
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestLoginLimit(t *testing.T) {
	l := &LoginLimiter{Seen: map[string]LoginCount{}}
	now := time.Now()
	for i := 0; i < LoginTries; i++ {
		if l.Try("203.0.113.1", now) != 0 {
			t.Fatalf("try %d refused", i+1)
		}
	}
	if l.Try("203.0.113.1", now) == 0 {
		t.Error("no limit")
	}
	if l.Try("203.0.113.2", now) != 0 {
		t.Error("another address is locked out too")
	}
	if l.Try("203.0.113.1", now.Add(loginWindow)) != 0 {
		t.Error("the limit never ends")
	}
	if loginKey("2001:db8::1") != loginKey("2001:db8::ffff") || loginKey("2001:db8::1") == loginKey("2001:db8:0:1::1") {
		t.Error("IPv6 addresses are not grouped by /64")
	}
}

func TestManyAddressesSlowDownTogether(t *testing.T) {
	l := &LoginLimiter{Seen: map[string]LoginCount{}}
	now := time.Now()
	for i := 0; i <= loginMany; i++ {
		if done, ok := l.Turn(time.Second); !ok {
			t.Fatalf("try %d had to wait", i)
		} else {
			done()
		}
		if l.Try("198.51."+strconv.Itoa(i/250)+"."+strconv.Itoa(i%250), now) != 0 {
			t.Fatal("a new address is refused")
		}
	}
	for i := 0; i < 2; i++ {
		done, ok := l.Turn(time.Second)
		if !ok {
			t.Fatal("nobody can sign in any more")
		}
		done()
	}
	if _, ok := l.Turn(100 * time.Millisecond); ok {
		t.Error("tries from many addresses are not slowed down")
	}
	done, ok := l.Turn(3 * time.Second)
	if !ok {
		t.Fatal("waiting does not help")
	}
	done()
	time.Sleep(1100 * time.Millisecond) // leave no slot taken for other tests
}

func TestForwardedAddressIsOnlyBelievedFromNginx(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Real-IP", "198.51.100.1")
	r.Header.Set("X-Forwarded-Proto", "https")
	r.RemoteAddr = "203.0.113.5:1234"
	if ClientIP(r) != "203.0.113.5" || IsHTTPS(r) {
		t.Errorf("a visitor chose their own address: %s", ClientIP(r))
	}
	r.RemoteAddr = "127.0.0.1:1234"
	if ClientIP(r) != "198.51.100.1" || !IsHTTPS(r) {
		t.Errorf("address behind Nginx = %s", ClientIP(r))
	}
}

func TestVisitorBehindCloudflare(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:1"
	r.Header.Set("CF-Connecting-IP", "198.51.100.9")
	r.Header.Set("X-Real-IP", "172.68.1.1")
	if got := ClientIP(r); got != "198.51.100.9" {
		t.Errorf("behind Cloudflare: %s", got)
	}
	r.Header.Set("X-Real-IP", "203.0.113.7")
	if got := ClientIP(r); got != "203.0.113.7" {
		t.Errorf("a visitor pretended to be Cloudflare: %s", got)
	}
}
