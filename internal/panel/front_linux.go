//go:build linux

package panel

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	frontUser = "hostq-web"
	frontSock = "/run/hostq-front/back.sock"
)

var certCheck = time.Hour

// frontCert is all that the front gets: the certificate it answers with.
type frontCert struct{ Cert, Key []byte }

// frontIDs returns the user of the front, and makes it at the first start.
func frontIDs() (uid, gid int, err error) {
	u, err := user.Lookup(frontUser)
	if err != nil {
		if out, err := exec.Command("useradd", "--system", "--user-group", "--no-create-home", "--home-dir", "/nonexistent", "--shell", "/usr/sbin/nologin", frontUser).CombinedOutput(); err != nil {
			return 0, 0, fmt.Errorf("%v: %s", err, out)
		}
		if u, err = user.Lookup(frontUser); err != nil {
			return 0, 0, err
		}
	}
	uid, _ = strconv.Atoi(u.Uid)
	gid, _ = strconv.Atoi(u.Gid)
	if uid <= 0 || gid <= 0 {
		return 0, 0, fmt.Errorf("%s has no rights of its own", frontUser)
	}
	return uid, gid, nil
}

// peerListener accepts only the front's own user.
type peerListener struct {
	*net.UnixListener
	uid uint32
}

func (l peerListener) Accept() (net.Conn, error) {
	for {
		c, err := l.AcceptUnix()
		if err != nil {
			return nil, err
		}
		var cred *syscall.Ucred
		raw, err := c.SyscallConn()
		if err == nil {
			_ = raw.Control(func(fd uintptr) {
				cred, err = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
			})
		}
		if err == nil && cred != nil && cred.Uid == l.uid {
			return c, nil
		}
		c.Close()
	}
}

// serveSplit starts the front and answers it. Only without root rights, as on a
// developer's computer, there is nothing to give up and one part is enough.
func (a *App) serveSplit(h http.Handler) error {
	if os.Geteuid() != 0 {
		return a.servePanel(h)
	}
	uid, gid, err := frontIDs()
	if err != nil {
		return fmt.Errorf("the panel did not start, because the user %s for its public part could not be made: %w", frontUser, err)
	}
	inner, err := net.Listen("tcp", a.cfg.Addr)
	if err != nil {
		return err
	}
	// The port stays open here, so visitors wait while the front starts again.
	port, err := inner.(*net.TCPListener).File()
	inner.Close()
	if err != nil {
		return err
	}
	sock, err := frontSocket(gid)
	if err != nil {
		return err
	}
	cert := &panelCert{dir: a.cfg.DataDir, made: a.refreshPanelVhost}
	if _, err := cert.get(nil); err != nil {
		return fmt.Errorf("cannot make the panel's certificate: %w", err)
	}
	go func() {
		runtime.LockOSThread() // the front ends together with this thread
		for quick := 0; ; {
			began := time.Now()
			err := runFront(port, cert, uid, gid)
			if quick++; time.Since(began) > time.Minute {
				quick = 0
			}
			if quick >= 5 {
				log.Fatalf("the public part of the panel does not start: %v", err)
			}
			log.Printf("the public part of the panel stopped (%v) and is started again", err)
			time.Sleep(time.Second)
		}
	}()
	log.Printf("hostQ panel listening on https://%s", a.cfg.Addr)
	server := &http.Server{
		Handler:           a.fromFront(a.encryptedOnly(h)),
		ReadHeaderTimeout: 20 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    128 << 10,
	}
	return server.Serve(peerListener{sock, uint32(uid)})
}

func frontSocket(gid int) (*net.UnixListener, error) {
	dir := filepath.Dir(frontSock)
	if err := os.MkdirAll(dir, 0750); err != nil {
		return nil, err
	}
	if err := os.Chown(dir, 0, gid); err != nil {
		return nil, err
	}
	if err := os.Chmod(dir, 0750); err != nil {
		return nil, err
	}
	_ = os.Remove(frontSock)
	sock, err := net.ListenUnix("unix", &net.UnixAddr{Name: frontSock, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chown(frontSock, 0, gid); err != nil {
		return nil, err
	}
	return sock, os.Chmod(frontSock, 0660)
}

// runFront runs the front until it ends.
func runFront(port *os.File, cert *panelCert, uid, gid int) error {
	read, write, err := os.Pipe()
	if err != nil {
		return err
	}
	defer write.Close()
	cmd := exec.Command("/proc/self/exe", "front") // the same version, also after an update
	cmd.Args[0] = "hostq-front"
	cmd.Env = []string{"PATH=/usr/bin:/bin"} // none of the panel's settings
	cmd.Dir = "/"
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.ExtraFiles = []*os.File{port, read}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)},
		Pdeathsig:  syscall.SIGKILL,
	}
	err = cmd.Start()
	read.Close()
	if err != nil {
		return err
	}
	ended := make(chan struct{})
	defer close(ended)
	go sendCerts(write, cert, ended)
	return cmd.Wait()
}

// sendCerts gives the front the certificate, and later each new one.
func sendCerts(to io.Writer, cert *panelCert, ended <-chan struct{}) {
	var sent *tls.Certificate
	for {
		if c, err := cert.get(nil); err != nil {
			log.Printf("the panel's certificate: %v", err)
		} else if c != sent {
			key, err := x509.MarshalPKCS8PrivateKey(c.PrivateKey)
			if err == nil {
				err = json.NewEncoder(to).Encode(frontCert{
					pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Certificate[0]}),
					pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}),
				})
			}
			if err != nil {
				return
			}
			sent = c
		}
		select {
		case <-ended:
			return
		case <-time.After(certCheck):
		}
	}
}

func noNewRights() bool {
	status, err := os.ReadFile("/proc/thread-self/status")
	return err == nil && strings.Contains(string(status), "\nNoNewPrivs:\t1\n")
}

// frontMain is the program of the front.
func frontMain() error {
	if os.Getuid() == 0 || os.Geteuid() == 0 || os.Getegid() == 0 {
		return errors.New("the panel starts this part itself, and never as root")
	}
	if !noNewRights() {
		// It counts for one thread and for what that thread starts, so the
		// program starts itself once more. From then on no other program, such
		// as sudo, can give it more rights.
		if len(os.Args) > 2 {
			return errors.New("the public part could not give up its rights")
		}
		runtime.LockOSThread()
		const setNoNewPrivs = 38
		if _, _, e := syscall.RawSyscall6(syscall.SYS_PRCTL, setNoNewPrivs, 1, 0, 0, 0, 0); e != 0 {
			return fmt.Errorf("the public part could not give up its rights: %v", e)
		}
		return syscall.Exec("/proc/self/exe", []string{"hostq-front", "front", "ready"}, os.Environ())
	}
	pipe := json.NewDecoder(os.NewFile(4, "certificates"))
	var current atomic.Value
	next := func() error {
		var c frontCert
		if err := pipe.Decode(&c); err != nil {
			return err
		}
		pair, err := tls.X509KeyPair(c.Cert, c.Key)
		if err == nil {
			current.Store(&pair)
		}
		return err
	}
	if err := next(); err != nil {
		return err
	}
	go func() {
		for next() == nil {
		}
		os.Exit(0) // the back is gone
	}()
	port := os.NewFile(3, "port")
	inner, err := net.FileListener(port)
	if err != nil {
		return err
	}
	port.Close()
	back := &http.Transport{
		DisableCompression:  true,
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     time.Minute,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", frontSock)
		},
	}
	server := &http.Server{
		Handler:  newFront(back),
		ErrorLog: log.New(quietTLS{}, "", 0),
		// As in servePanel: uploads and downloads have no limit of their own.
		ReadHeaderTimeout: 20 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
	return server.Serve(listenEither(inner, &tls.Config{
		MinVersion:     tls.VersionTLS12,
		NextProtos:     []string{"http/1.1"},
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return current.Load().(*tls.Certificate), nil },
	}))
}
