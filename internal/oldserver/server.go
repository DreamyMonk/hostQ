// Package oldserver reads from the server that websites move away from. Nothing is
// changed there: the only thing that is added is the key for the move, and Leave
// takes it away again.
//
// The old server may have been hacked. What it says is only data here, and whoever
// uses it has to check names, folders and settings like those of a stranger.
package oldserver

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// Server is the old server, and the folder here that holds the key for it.
type Server struct {
	Address string
	Port    int
	ID      string // names the key, so that it can be found again
	Dir     string
}

var (
	addressRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.:-]{0,252}$`)
	idRe      = regexp.MustCompile(`^[a-z0-9]{6,32}$`)
)

// Check refuses addresses that ssh could take for an option or a command.
func (s Server) Check() error {
	if !addressRe.MatchString(s.Address) {
		return errors.New("the address looks like 203.0.113.5 or old.example.com")
	}
	if s.Port < 1 || s.Port > 65535 {
		return errors.New("the port is a number from 1 to 65535. SSH usually has 22")
	}
	if !idRe.MatchString(s.ID) {
		return errors.New("this move has no name")
	}
	return nil
}

func (s Server) keyPath() string   { return filepath.Join(s.Dir, "key") }
func (s Server) knownPath() string { return filepath.Join(s.Dir, "known_hosts") }
func (s Server) mark() string      { return "hostq-move-" + s.ID }

// MakeKey makes a key that only this move uses.
func (s Server) MakeKey() error {
	if err := s.Check(); err != nil {
		return err
	}
	s.DropKey()
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return err
	}
	out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", s.mark(), "-f", s.keyPath()).CombinedOutput()
	if err != nil {
		return system.CommandError(out, err)
	}
	return nil
}

// DropKey forgets the key here.
func (s Server) DropKey() {
	for _, p := range []string{s.keyPath(), s.keyPath() + ".pub", s.knownPath(), s.knownPath() + ".old"} {
		_ = os.Remove(p)
	}
}

// Line is what the user runs on the old server. The key can do nothing but run
// commands, and it stops working by itself. The last command shows who the old
// server is, to compare it with Fingerprint.
func (s Server) Line(until time.Time) (string, error) {
	pub, err := os.ReadFile(s.keyPath() + ".pub")
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`mkdir -p -m 700 /root/.ssh && printf '\n%%s\n' 'restrict,expiry-time="%s" %s' >> /root/.ssh/authorized_keys && chmod 600 /root/.ssh/authorized_keys && ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`,
		until.Format("20060102"), strings.TrimSpace(string(pub))), nil
}

// Fingerprint names the server that answered first. ssh refuses any other one from
// then on.
func (s Server) Fingerprint() string {
	out, _ := exec.Command("ssh-keygen", "-lf", s.knownPath()).Output()
	return system.FirstMatch(string(out), `(SHA256:\S+)`)
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// command runs a bash script on the old server. args are $1, $2 and so on in it.
func (s Server) command(ctx context.Context, script string, args ...string) *exec.Cmd {
	remote := "exec bash -c " + quote(script) + " hostq"
	for _, arg := range args {
		remote += " " + quote(arg)
	}
	return exec.CommandContext(ctx, "ssh", "-F", "/dev/null", "-i", s.keyPath(), "-p", strconv.Itoa(s.Port), "-l", "root",
		"-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=accept-new",
		"-o", "UserKnownHostsFile="+s.knownPath(), "-o", "HashKnownHosts=no", "-o", "ConnectTimeout=15",
		"-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=6", "--", s.Address, remote)
}

// stream gives what a script prints to read. The script gets in as its input.
func (s Server) stream(ctx context.Context, in io.Reader, read func(io.Reader) error, script string, args ...string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := s.command(ctx, script, args...)
	cmd.Stdin = in
	errText := &lastBytes{max: 4000}
	cmd.Stderr = errText
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	readErr := read(out)
	if readErr != nil {
		cancel() // it may still have a lot to say
	} else {
		_, _ = io.Copy(io.Discard, out)
	}
	err = cmd.Wait()
	if readErr != nil {
		return readErr
	}
	if err != nil {
		return explain(errText.String(), err)
	}
	return nil
}

const maxAnswer = 64 << 20

// run returns what a script prints.
func (s Server) run(ctx context.Context, script string, args ...string) (string, error) {
	var out []byte
	err := s.stream(ctx, nil, func(r io.Reader) (err error) {
		out, err = io.ReadAll(io.LimitReader(r, maxAnswer))
		return err
	}, script, args...)
	return string(out), err
}

// lastBytes keeps the end of what is written to it.
type lastBytes struct {
	max  int
	data []byte
}

func (l *lastBytes) Write(b []byte) (int, error) {
	l.data = append(l.data, b...)
	if len(l.data) > l.max {
		l.data = append([]byte(nil), l.data[len(l.data)-l.max:]...)
	}
	return len(b), nil
}

func (l *lastBytes) String() string { return string(l.data) }

func explain(text string, err error) error {
	has := func(part string) bool { return strings.Contains(text, part) }
	switch {
	case has("Permission denied") && has("publickey"), has("Too many authentication failures"):
		return errors.New("the old server did not accept the key. Run the line there as root. If root may not sign in over SSH there, set PermitRootLogin prohibit-password in /etc/ssh/sshd_config and restart SSH")
	case has("Host key verification failed"), has("REMOTE HOST IDENTIFICATION HAS CHANGED"):
		return errors.New("another server answers at this address than before. Check the address, then start the move again")
	case has("Could not resolve hostname"):
		return errors.New("this address does not exist. Use the IP address of the old server")
	case has("Connection timed out"), has("Operation timed out"), has("Connection refused"), has("No route to host"), has("Network is unreachable"):
		return errors.New("the old server does not answer. Check the address and the port of SSH, and whether its firewall lets this server in")
	case has("closed by remote host"), has("Connection reset"), has("Broken pipe"), has("not responding"):
		return errors.New("the connection to the old server broke off")
	}
	return system.CommandError([]byte(text), err)
}

// ---- Files --------------------------------------------------------------------

// Entry is one file, folder or link of the old server.
type Entry struct {
	Kind string // f, d or l
	Size int64
	Time int64 // seconds
	Mode os.FileMode
	Link string
	Name string // from the folder that was asked for, with /
}

// List goes through a folder without keeping it in memory. Folders come before
// what is in them. With only and skip, the list has just a part of the folder.
func (s Server) List(ctx context.Context, folder string, only, skip []string, each func(Entry) error) error {
	script := `cd -- "$1" || exit 1; n=$2; shift 2; part=()
while [ "$n" -gt 0 ]; do part+=(-path "./$1" -o -path "./$1/*" -o); shift; n=$((n-1)); done
[ ${#part[@]} -gt 0 ] && part=(\( "${part[@]}" -prune -false \))
for no; do part=(-not \( -path "./$no" -prune \) "${part[@]}"); done
nice find . -mindepth 1 "${part[@]}" \( -type f -o -type d -o -type l \) -printf '%y\0%s\0%T@\0%m\0%l\0%P\0'`
	return s.stream(ctx, nil, func(r io.Reader) error {
		scan := newZeroReader(r)
		for {
			field := [6]string{}
			for i := range field {
				text, err := scan.next()
				if err == io.EOF && i == 0 {
					return nil
				}
				if err != nil {
					return fmt.Errorf("the list of files broke off: %w", err)
				}
				field[i] = text
			}
			e := Entry{Kind: field[0], Link: field[4], Name: field[5]}
			e.Size, _ = strconv.ParseInt(field[1], 10, 64)
			secs, _, _ := strings.Cut(field[2], ".")
			e.Time, _ = strconv.ParseInt(secs, 10, 64)
			mode, _ := strconv.ParseUint(field[3], 8, 32)
			e.Mode = os.FileMode(mode).Perm()
			if err := each(e); err != nil {
				return err
			}
		}
	}, script, append(append([]string{folder, strconv.Itoa(len(only))}, only...), skip...)...)
}

// Fetch brings the files that names lists, each ended by a zero byte. Files that
// vanish meanwhile are left out.
func (s Server) Fetch(ctx context.Context, folder string, names io.Reader, each func(*tar.Header, io.Reader) error) error {
	script := `cd -- "$1" && nice tar --null --no-recursion --hard-dereference --ignore-failed-read --warning=no-file-changed --format=gnu -T - -cf -; code=$?; [ $code -le 2 ]`
	return s.stream(ctx, names, func(r io.Reader) error {
		tr := tar.NewReader(r)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return fmt.Errorf("the copy broke off: %w", err)
			}
			if err := each(h, tr); err != nil {
				return err
			}
		}
	}, script, folder)
}

// ReadPair returns the two files of a certificate.
func (s Server) ReadPair(ctx context.Context, cert, key string) (certPEM, keyPEM []byte, err error) {
	out, err := s.run(ctx, `head -c 200000 -- "$1" && printf '\0' && head -c 200000 -- "$2"`, cert, key)
	if err != nil {
		return nil, nil, err
	}
	parts := bytes.SplitN([]byte(out), []byte{0}, 2)
	if len(parts) != 2 {
		return nil, nil, errors.New("the certificate could not be read")
	}
	return parts[0], parts[1], nil
}

// Page asks the old server itself for the front page of a website, so that DNS
// plays no part. The number at the end keeps page caches out of it.
func (s Server) Page(ctx context.Context, domain string, https bool) (code int, body string) {
	scheme, port := "http", "80"
	if https {
		scheme, port = "https", "443"
	}
	out, err := s.run(ctx, `curl -sk -m 20 -A hostQ --resolve "$1:$3:127.0.0.1" -w '\n%{http_code}' "$2://$1/?hostq=$(date +%s)" | tail -c 400000`, domain, scheme, port)
	at := strings.LastIndex(out, "\n")
	if err != nil || at < 0 {
		return 0, ""
	}
	code, _ = strconv.Atoi(out[at+1:])
	return code, out[:at]
}

// Leave takes the key off the old server.
func (s Server) Leave(ctx context.Context) error {
	if !idRe.MatchString(s.ID) {
		return errors.New("this move has no name")
	}
	_, err := s.run(ctx, `f=/root/.ssh/authorized_keys; [ -f "$f" ] || exit 0
new="$(grep -v -- " $1\$" "$f")"; [ $? -le 1 ] && printf '%s\n' "$new" > "$f"`, s.mark())
	return err
}
