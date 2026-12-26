package panel

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/certs"
	"github.com/DreamyMonk/hostQ/internal/phpmyadmin"
	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/web"
)

// The panel's own port speaks HTTPS from the first start, with a certificate
// it made itself, so that no password crosses the network in the clear. Nginx,
// the updater's health check and SSH tunnels reach the same port over loopback
// and may keep using plain HTTP there.

const (
	panelCertFile = "panel-cert.crt"
	panelKeyFile  = "panel-cert.key"
	// Apple refuses certificates that are valid for more than 825 days.
	panelCertDays = 800
	panelCertLeft = 30 * 24 * time.Hour
)

type panelCert struct {
	dir  string
	mu   sync.Mutex
	cert *tls.Certificate
	made func() // called after a new one was saved
}

// get returns the certificate, and makes a new one when there is none, when it
// is about to end, or when the server has got another public address.
func (p *panelCert) get(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	if p.cert != nil && now.Add(panelCertLeft).Before(p.cert.Leaf.NotAfter) {
		return p.cert, nil
	}
	certPath, keyPath := filepath.Join(p.dir, panelCertFile), filepath.Join(p.dir, panelKeyFile)
	if c, err := tls.LoadX509KeyPair(certPath, keyPath); err == nil {
		if c.Leaf, err = x509.ParseCertificate(c.Certificate[0]); err == nil && certFits(c.Leaf, certs.PublicIPs(), now) {
			p.cert = &c
			return p.cert, nil
		}
	}
	host, _ := os.Hostname()
	certPEM, keyPEM, err := makePanelCert(host, ownIPs(), now)
	if err != nil {
		return nil, err
	}
	c, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	if c.Leaf, err = x509.ParseCertificate(c.Certificate[0]); err != nil {
		return nil, err
	}
	if err = os.MkdirAll(p.dir, 0700); err == nil {
		if err = system.WriteFileAtomic(keyPath, keyPEM, 0600); err == nil {
			err = system.WriteFileAtomic(certPath, certPEM, 0644)
		}
	}
	if err != nil {
		// It still works, but browsers will ask again after a restart.
		log.Printf("the panel's certificate could not be saved: %v", err)
	} else if p.made != nil {
		go p.made()
	}
	p.cert = &c
	return p.cert, nil
}

// certFits ignores IPv6: servers change those addresses on their own, and each
// new certificate makes every browser warn again.
func certFits(c *x509.Certificate, public []string, now time.Time) bool {
	if now.Before(c.NotBefore) || now.Add(panelCertLeft).After(c.NotAfter) {
		return false
	}
	for _, ip := range public {
		if p := net.ParseIP(ip); p.To4() != nil && c.VerifyHostname(ip) != nil {
			return false
		}
	}
	return true
}

func ownIPs() []net.IP {
	ips := []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback}
	addrs, _ := net.InterfaceAddrs()
	for _, addr := range addrs {
		if n, ok := addr.(*net.IPNet); ok && n.IP.IsGlobalUnicast() {
			ips = append(ips, n.IP)
		}
	}
	return ips
}

func makePanelCert(host string, ips []net.IP, now time.Time) (certPEM, keyPEM []byte, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return nil, nil, err
	}
	names := []string{"localhost"}
	if host = strings.ToLower(host); domainRe.MatchString(host) {
		names = append(names, host)
	}
	tpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "hostQ setup certificate"},
		NotBefore:             now.Add(-time.Hour), // clocks differ a little
		NotAfter:              now.Add(panelCertDays * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              names,
		IPAddresses:           ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), nil
}

// certFingerprint is what browsers show, for comparing the two.
func certFingerprint(c *tls.Certificate) string {
	sum := sha256.Sum256(c.Certificate[0])
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, ":")
}

// eitherListener answers HTTPS and plain HTTP on one port. A TLS connection
// always begins with the byte 0x16, which no HTTP request does.
type eitherListener struct {
	net.Listener
	tls   *tls.Config
	ready chan accepted
	done  chan struct{}
	once  sync.Once
}

type accepted struct {
	conn net.Conn
	err  error
}

func listenEither(inner net.Listener, conf *tls.Config) *eitherListener {
	l := &eitherListener{Listener: inner, tls: conf, ready: make(chan accepted), done: make(chan struct{})}
	go l.run()
	return l
}

func (l *eitherListener) run() {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			select {
			case l.ready <- accepted{err: err}:
				continue
			case <-l.done:
				return
			}
		}
		// On its own, so that a silent visitor does not hold up the others.
		go l.sort(conn)
	}
}

func (l *eitherListener) sort(conn net.Conn) {
	first := make([]byte, 1)
	_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	if _, err := io.ReadFull(conn, first); err != nil {
		conn.Close()
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	var out net.Conn = &peekedConn{Conn: conn, first: first}
	if first[0] == 0x16 {
		out = tls.Server(out, l.tls)
	}
	select {
	case l.ready <- accepted{conn: out}:
	case <-l.done:
		conn.Close()
	}
}

func (l *eitherListener) Accept() (net.Conn, error) {
	select {
	case a := <-l.ready:
		return a.conn, a.err
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *eitherListener) Close() error {
	l.once.Do(func() { close(l.done) })
	return l.Listener.Close()
}

// peekedConn gives back the byte that was read to look at it.
type peekedConn struct {
	net.Conn
	first []byte
}

func (c *peekedConn) Read(b []byte) (int, error) {
	if len(c.first) > 0 && len(b) > 0 {
		n := copy(b, c.first)
		c.first = c.first[n:]
		return n, nil
	}
	return c.Conn.Read(b)
}

// encryptedOnly sends plain HTTP from other machines to HTTPS on the same port.
// The redirect is temporary on purpose: browsers remember permanent ones.
func (a *App) encryptedOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS != nil || web.FromProxy(r) || r.URL.Path == "/healthz" {
			next.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/api/update" {
			a.plainUpdate(w)
			return
		}
		http.Redirect(w, r, "https://"+r.Host+r.URL.RequestURI(), http.StatusFound)
	})
}

// plainUpdate answers the update screen of releases before v0.20.0. Somebody who
// opened it with http:// still has it in the browser when this version starts,
// and it cannot follow a redirect to HTTPS: it would wait for ever. It learns how
// far the update is and nothing else, because nobody is signed in here. Once the
// update is over it opens /updates, and that redirect works.
func (a *App) plainUpdate(w http.ResponseWriter) {
	s := a.updateState()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	out := map[string]any{"state": "done"}
	if s.Running() {
		out = map[string]any{"state": "running", "step": s.Step, "message": "Finishing", "log": ""}
	}
	_ = json.NewEncoder(w).Encode(out)
}

// quietTLS drops the handshake errors that scanners, and browsers looking at a
// self-made certificate for the first time, would fill the journal with.
type quietTLS struct{}

func (quietTLS) Write(b []byte) (int, error) {
	if !bytes.Contains(b, []byte("TLS handshake error")) {
		log.Print(strings.TrimSpace(string(b)))
	}
	return len(b), nil
}

func (a *App) servePanel(h http.Handler) error {
	inner, err := net.Listen("tcp", a.cfg.Addr)
	if err != nil {
		return err
	}
	cert := &panelCert{dir: a.cfg.DataDir}
	if _, err := cert.get(nil); err != nil {
		return fmt.Errorf("cannot make the panel's certificate: %w", err)
	}
	server := &http.Server{
		Handler:  a.encryptedOnly(h),
		ErrorLog: log.New(quietTLS{}, "", 0),
		// Without these, slow or idle connections pile up until the panel stops
		// answering. Uploads and downloads have no limit of their own.
		ReadHeaderTimeout: 20 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	log.Printf("hostQ panel listening on https://%s", a.cfg.Addr)
	return server.Serve(listenEither(inner, &tls.Config{
		MinVersion:     tls.VersionTLS12,
		NextProtos:     []string{"http/1.1"},
		GetCertificate: cert.get,
	}))
}

// pmaUpstream is the name that phpMyAdmin sees for itself. No website has it.
const pmaUpstream = "hostq-default.invalid"

// pmaProxy serves phpMyAdmin on the panel's own port. The browser then stays on
// one address, encrypted, and the sign-in from the Databases page keeps working.
func (a *App) pmaProxy() http.HandlerFunc {
	proxy := &httputil.ReverseProxy{
		Transport: phpmyadmin.New(),
		Director: func(r *http.Request) {
			proto := "http"
			if web.IsHTTPS(r) {
				proto = "https"
			}
			r.URL.Scheme, r.URL.Host, r.Host = "http", "127.0.0.1", pmaUpstream
			r.Header.Set("X-Forwarded-Proto", proto)
			r.Header.Del("Accept-Encoding")
			// phpMyAdmin has its own login; the panel's session is not its business.
			dropCookie(r, "hostq_session")
		},
		ModifyResponse: func(res *http.Response) error {
			if loc, err := url.Parse(res.Header.Get("Location")); err == nil && loc.Host == pmaUpstream {
				loc.Scheme, loc.Host = "", ""
				res.Header.Set("Location", loc.String())
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "phpMyAdmin did not answer. Check on the Services page that it is installed and that PHP is running.", http.StatusBadGateway)
		},
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/phpmyadmin" {
			http.Redirect(w, r, "/phpmyadmin/", http.StatusFound)
			return
		}
		a.readyPMA()
		// phpMyAdmin sends its own rules; both sets together would block it.
		w.Header().Del("Content-Security-Policy")
		w.Header().Del("X-Frame-Options")
		w.Header().Del("X-Content-Type-Options")
		w.Header().Del("Referrer-Policy")
		w.Header().Del("Cache-Control")
		w.Header().Del("Pragma")
		proxy.ServeHTTP(w, r)
	}
}

func dropCookie(r *http.Request, name string) {
	kept := []string{}
	for _, c := range r.Cookies() {
		if c.Name != name {
			kept = append(kept, c.Name+"="+c.Value)
		}
	}
	r.Header.Del("Cookie")
	if len(kept) > 0 {
		r.Header.Set("Cookie", strings.Join(kept, "; "))
	}
}
