// Package phpmyadmin passes requests on to the PHP of phpMyAdmin (FastCGI). The panel
// serves phpMyAdmin itself, so that only people who are signed in can reach it.
package phpmyadmin

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"log"
	"math"
	"mime"
	"net"
	"net/http"
	"net/textproto"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// Transport answers requests for /phpmyadmin/: PHP pages through FastCGI, and
// pictures, styles and scripts from the package's folder. See pmauser.go.
type Transport struct {
	Root   string // the package's folder
	Socket string
	Wait   time.Duration // for the start of an answer
}

func New() *Transport {
	return &Transport{Root: distro.Here.PMAProgram, Socket: Socket, Wait: 10 * time.Minute}
}

var (
	pmaPageRe   = regexp.MustCompile(`^(?:js/)?[a-z][a-z0-9_]*\.php$`)
	pmaStaticRe = regexp.MustCompile(`(?i)\.(?:jpe?g|gif|css|png|m?js|ico|html|xml|txt|woff2?|ttf|svg|map)$`)
	pmaClosedRe = regexp.MustCompile(`^(?:templates|libraries|vendor|sql|setup)(?:/|$)`)
	pmaHeaderRe = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
)

func pmaAnswer(r *http.Request, status int, text string) *http.Response {
	return &http.Response{
		StatusCode: status, Status: strconv.Itoa(status) + " " + http.StatusText(status),
		Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1, Request: r,
		Header:        http.Header{"Content-Type": {"text/plain; charset=utf-8"}},
		Body:          io.NopCloser(strings.NewReader(text)),
		ContentLength: int64(len(text)),
	}
}

func (t *Transport) RoundTrip(r *http.Request) (*http.Response, error) {
	name := strings.TrimPrefix(r.URL.Path, "/phpmyadmin/")
	if name == "" {
		name = "index.php"
	}
	file := filepath.Join(t.Root, filepath.FromSlash(name))
	info, err := os.Stat(file)
	known := strings.HasPrefix(r.URL.Path, "/phpmyadmin/") && path.Clean("/"+name) == "/"+name && !strings.ContainsAny(name, "\\\x00") &&
		!pmaClosedRe.MatchString(name) && err == nil && info.Mode().IsRegular()
	switch {
	case known && pmaPageRe.MatchString(name) && name != "autoload.php":
		return t.php(r, name)
	case known && pmaStaticRe.MatchString(name):
		if r.Body != nil {
			r.Body.Close()
		}
		return pmaStatic(r, file)
	}
	if r.Body != nil {
		r.Body.Close()
	}
	return pmaAnswer(r, http.StatusNotFound, "phpMyAdmin has no such page.\n"), nil
}

func pmaStatic(r *http.Request, file string) (*http.Response, error) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return pmaAnswer(r, http.StatusMethodNotAllowed, ""), nil
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	res := pmaAnswer(r, http.StatusOK, "")
	res.Header = http.Header{"Cache-Control": {"private, max-age=86400"}, "Last-Modified": {info.ModTime().UTC().Format(http.TimeFormat)}}
	if since, err := http.ParseTime(r.Header.Get("If-Modified-Since")); err == nil && !info.ModTime().Truncate(time.Second).After(since) {
		f.Close()
		res.StatusCode, res.Status = http.StatusNotModified, "304 Not Modified"
		return res, nil
	}
	kind := mime.TypeByExtension(filepath.Ext(file))
	if kind == "" {
		kind = "application/octet-stream"
	}
	res.Header.Set("Content-Type", kind)
	res.ContentLength = info.Size()
	if r.Method == http.MethodHead {
		f.Close()
		return res, nil
	}
	res.Body = f
	return res, nil
}

// The parts of FastCGI that are needed: one request for each connection.
const (
	fcgiBegin  = 1
	fcgiEnd    = 3
	fcgiParams = 4
	fcgiStdin  = 5
	Stdout     = 6
	fcgiStderr = 7

	fcgiChunk     = 32 << 10
	fcgiMaxHeader = 64 << 10
)

func Write(w io.Writer, kind byte, data []byte) error {
	buf := make([]byte, 8, 8+len(data))
	buf[0], buf[1], buf[3] = 1, kind, 1
	binary.BigEndian.PutUint16(buf[4:], uint16(len(data)))
	_, err := w.Write(append(buf, data...))
	return err
}

func fcgiPair(b *bytes.Buffer, name, value string) {
	for _, n := range []int{len(name), len(value)} {
		if n < 128 {
			b.WriteByte(byte(n))
		} else {
			_ = binary.Write(b, binary.BigEndian, uint32(n)|1<<31)
		}
	}
	b.WriteString(name)
	b.WriteString(value)
}

func (t *Transport) params(r *http.Request, name string) []byte {
	host := r.Host
	if host == "" {
		host = r.URL.Host
	}
	b := &bytes.Buffer{}
	for _, kv := range [][2]string{
		{"GATEWAY_INTERFACE", "CGI/1.1"},
		{"SERVER_SOFTWARE", "hostQ"},
		{"SERVER_PROTOCOL", "HTTP/1.1"},
		{"SERVER_NAME", host},
		{"SERVER_ADDR", "127.0.0.1"},
		{"SERVER_PORT", "80"},
		{"REMOTE_ADDR", "127.0.0.1"},
		{"REMOTE_PORT", "0"},
		{"REDIRECT_STATUS", "200"},
		{"REQUEST_METHOD", r.Method},
		{"REQUEST_URI", r.URL.RequestURI()},
		{"QUERY_STRING", r.URL.RawQuery},
		{"DOCUMENT_ROOT", filepath.ToSlash(filepath.Dir(t.Root))},
		{"DOCUMENT_URI", "/phpmyadmin/" + name},
		{"SCRIPT_NAME", "/phpmyadmin/" + name},
		{"SCRIPT_FILENAME", filepath.ToSlash(t.Root) + "/" + name},
		{"CONTENT_TYPE", r.Header.Get("Content-Type")},
		{"CONTENT_LENGTH", strconv.FormatInt(system.Max(r.ContentLength, 0), 10)},
		{"HTTP_HOST", host},
	} {
		fcgiPair(b, kv[0], kv[1])
	}
	for key, values := range r.Header {
		// "Proxy" would become a setting of the programs that PHP uses.
		if !pmaHeaderRe.MatchString(key) || key == "Proxy" || key == "Host" || key == "Content-Type" || key == "Content-Length" {
			continue
		}
		sep := ", "
		if key == "Cookie" {
			sep = "; "
		}
		fcgiPair(b, "HTTP_"+strings.ToUpper(strings.ReplaceAll(key, "-", "_")), strings.Join(values, sep))
	}
	return b.Bytes()
}

func (t *Transport) php(r *http.Request, name string) (*http.Response, error) {
	body := r.Body
	if body == nil {
		body = http.NoBody
	}
	if r.ContentLength < 0 {
		body.Close()
		return pmaAnswer(r, http.StatusLengthRequired, "The size of the upload is missing.\n"), nil
	}
	conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(r.Context(), "unix", t.Socket)
	if err != nil {
		body.Close()
		return nil, err
	}
	done := make(chan struct{})
	go func() { // a visitor who leaves stops the page
		select {
		case <-r.Context().Done():
		case <-done:
		}
		conn.Close()
	}()

	go func() {
		defer body.Close()
		w := bufio.NewWriterSize(conn, fcgiChunk+8)
		if Write(w, fcgiBegin, []byte{0, 1, 0, 0, 0, 0, 0, 0}) != nil {
			return
		}
		for params := t.params(r, name); len(params) > 0; {
			n := system.Min(len(params), fcgiChunk)
			if Write(w, fcgiParams, params[:n]) != nil {
				return
			}
			params = params[n:]
		}
		if Write(w, fcgiParams, nil) != nil || w.Flush() != nil {
			return
		}
		buf, left := make([]byte, fcgiChunk), r.ContentLength
		for left > 0 {
			n, err := body.Read(buf[:system.Min(len(buf), int(system.Min(left, fcgiChunk)))])
			if n > 0 && (Write(w, fcgiStdin, buf[:n]) != nil || w.Flush() != nil) {
				return // PHP answered before it read everything
			}
			left -= int64(n)
			if err != nil && left > 0 {
				conn.Close() // an upload that stopped halfway must not be used
				return
			}
		}
		if Write(w, fcgiStdin, nil) == nil {
			_ = w.Flush()
		}
	}()

	out, in := io.Pipe()
	go func() {
		in.CloseWithError(fcgiRead(conn, in))
		close(done)
	}()

	late := time.AfterFunc(t.Wait, func() { conn.Close() })
	limited := &io.LimitedReader{R: out, N: fcgiMaxHeader}
	br := bufio.NewReader(limited)
	head, err := textproto.NewReader(br).ReadMIMEHeader()
	late.Stop()
	if err != nil {
		out.Close()
		conn.Close()
		return nil, errors.New("PHP gave no valid answer: " + err.Error())
	}
	limited.N = math.MaxInt64

	res := pmaAnswer(r, http.StatusOK, "")
	res.Header, res.ContentLength = http.Header(head), -1
	if s := head.Get("Status"); s != "" {
		code, err := strconv.Atoi(strings.SplitN(strings.TrimSpace(s), " ", 2)[0])
		if err != nil || code < 200 || code > 599 {
			out.Close()
			conn.Close()
			return nil, errors.New("PHP gave no valid answer")
		}
		res.StatusCode = code
	} else if head.Get("Location") != "" {
		res.StatusCode = http.StatusFound
	}
	res.Header.Del("Status")
	res.Status = strconv.Itoa(res.StatusCode) + " " + http.StatusText(res.StatusCode)
	if n, err := strconv.ParseInt(head.Get("Content-Length"), 10, 64); err == nil && n >= 0 {
		res.ContentLength = n
	} else {
		res.Header.Del("Content-Length")
	}
	res.Body = &fcgiBody{Reader: br, out: out, conn: conn}
	return res, nil
}

type fcgiBody struct {
	io.Reader
	out  *io.PipeReader
	conn net.Conn
}

func (b *fcgiBody) Close() error {
	b.out.Close()
	return b.conn.Close()
}

// fcgiRead passes the page on until PHP says that it is complete.
func fcgiRead(conn io.Reader, page io.Writer) error {
	br, head, told := bufio.NewReader(conn), make([]byte, 8), 0
	for {
		if _, err := io.ReadFull(br, head); err != nil {
			return io.ErrUnexpectedEOF
		}
		size, pad := int64(binary.BigEndian.Uint16(head[4:])), int64(head[6])
		switch head[1] {
		case Stdout:
			if _, err := io.CopyN(page, br, size); err != nil {
				return err
			}
		case fcgiStderr:
			text := make([]byte, size)
			if _, err := io.ReadFull(br, text); err != nil {
				return io.ErrUnexpectedEOF
			}
			if line := strings.TrimSpace(string(text)); line != "" && told < 5 {
				told++
				log.Printf("phpMyAdmin: %q", system.Tail(line, 400))
			}
		case fcgiEnd:
			return nil // CloseWithError(nil) is a normal end
		default:
			if _, err := io.CopyN(io.Discard, br, size); err != nil {
				return io.ErrUnexpectedEOF
			}
		}
		if _, err := io.CopyN(io.Discard, br, pad); err != nil {
			return io.ErrUnexpectedEOF
		}
	}
}

const Socket = "/run/php/hostq-pma.sock"
