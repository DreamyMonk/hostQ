package panel

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
)

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
}

func text(path string) string {
	data, _ := os.ReadFile(path)
	return string(data)
}

func TestLinksCannotLeaveTheWebRoot(t *testing.T) {
	a := siteTestApp(t)
	outside := filepath.Join(t.TempDir(), "secret")
	put(t, filepath.Join(outside, "key"), "top secret")
	site := filepath.Join(a.cfg.WebRoot, "one.com")
	put(t, filepath.Join(site, "index.php"), "x")
	if err := os.Symlink(outside, filepath.Join(site, "out")); err != nil {
		t.Skip("links need extra rights here: ", err)
	}
	for _, p := range []string{"out", "out/key", "out/new"} {
		full := filepath.Join(site, filepath.FromSlash(p))
		if a.staysInWebRoot(full) || a.canMutateWebPath(full) {
			t.Errorf("%s can be reached", p)
		}
	}
	if !a.canRemoveWebPath(filepath.Join(site, "out")) {
		t.Error("the link itself cannot be removed")
	}
	if _, err := a.readSmall(filepath.Join(site, "out", "key")); err == nil {
		t.Error("a settings file was read through the link")
	}
	if !a.canMutateWebPath(filepath.Join(site, "index.php")) || !a.staysInWebRoot(filepath.Join(site, "a", "b", "new.txt")) {
		t.Error("ordinary paths are refused")
	}
}

func TestWebRootItselfIsProtected(t *testing.T) {
	a := siteTestApp(t)
	for _, p := range []string{a.cfg.WebRoot, filepath.Join(a.cfg.WebRoot, ".."), a.cfg.WebRoot + "-other"} {
		if a.inWebRoot(p) || a.canMutateWebPath(p) || a.canRemoveWebPath(p) {
			t.Errorf("%s can be changed", p)
		}
	}
}

func TestSavingAFileKeepsItsLineEndings(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.txt")
	put(t, p, "one\r\ntwo\r\n")
	if err := saveEditedFile(p, "one\r\nthree\r\n"); err != nil || text(p) != "one\r\nthree\r\n" {
		t.Errorf("CRLF file became %q (%v)", text(p), err)
	}
	put(t, p, "one\n")
	if err := saveEditedFile(p, "one\r\ntwo\r\n"); err != nil || text(p) != "one\ntwo\n" {
		t.Errorf("LF file became %q (%v)", text(p), err)
	}
}

func TestSiteOnAnotherDisk(t *testing.T) {
	a := siteTestApp(t)
	disk := filepath.Join(t.TempDir(), "example.com")
	put(t, filepath.Join(disk, "htdocs", "index.php"), "x")
	link := filepath.Join(a.cfg.WebRoot, "example.com")
	if err := os.Symlink(disk, link); err != nil {
		t.Skip("links need extra rights here: ", err)
	}
	if !siteuser.MadeByRoot(link) {
		t.Skip("only a link that root made counts, and this test does not run as root")
	}
	if p := filepath.Join(link, "htdocs", "index.php"); !a.canMutateWebPath(p) {
		t.Error("a website that the operator moved to another disk cannot be managed")
	}
	if a.staysInWebRoot(filepath.Dir(disk)) {
		t.Error("the folder around it is open too")
	}
}

func TestPathsFromFormsStayInTheWebRoot(t *testing.T) {
	a := siteTestApp(t)
	put(t, filepath.Join(filepath.Dir(a.cfg.WebRoot), "secret.txt"), "top secret")
	put(t, filepath.Join(a.cfg.WebRoot, "one.com", "index.php"), "x")
	for _, p := range []string{"../secret.txt", "/../secret.txt", "one.com/../../secret.txt", "//..//secret.txt", `..\secret.txt`, "/etc/passwd", "\x00"} {
		if full := a.safeWebPath(p); full != a.cfg.WebRoot && !a.inWebRoot(full) {
			t.Errorf("%q leads to %s", p, full)
		}
		w := httptest.NewRecorder()
		a.files(w, httptest.NewRequest("GET", "/files?download="+url.QueryEscape(p), nil))
		if w.Code == 200 || strings.Contains(w.Body.String(), "top secret") {
			t.Errorf("download of %q: %d", p, w.Code)
		}
	}
}

func TestUploadCannotEscape(t *testing.T) {
	a := siteTestApp(t)
	put(t, filepath.Join(a.cfg.WebRoot, "one.com", "index.php"), "x")
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("path", "/one.com")
	for _, name := range []string{"../../evil.php", "../evil.php", "a/../../evil.php", ".env", "id_rsa", "ok/fine.php"} {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", `form-data; name="upload"; filename="`+name+`"`)
		part, err := mw.CreatePart(h)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = part.Write([]byte("body"))
	}
	_ = mw.Close()
	r := httptest.NewRequest("POST", "/files", &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	a.files(httptest.NewRecorder(), r)
	found := []string{}
	_ = filepath.Walk(filepath.Dir(a.cfg.WebRoot), func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			rel, _ := filepath.Rel(a.cfg.WebRoot, p)
			found = append(found, filepath.ToSlash(rel))
		}
		return nil
	})
	if want := []string{"one.com/index.php", "one.com/ok/fine.php"}; !reflect.DeepEqual(found, want) {
		t.Errorf("files after the upload: %v", found)
	}
}

func TestFileActionsRefuseTheWebRoot(t *testing.T) {
	a := siteTestApp(t)
	put(t, filepath.Join(a.cfg.WebRoot, "one.com", "index.php"), "x")
	for _, action := range []string{"delete", "chmod", "rename", "move", "bulk-delete"} {
		for _, target := range []string{"/", "", "..", "/one.com/.."} {
			form := url.Values{"action": {action}, "path": {"/"}, "target": {target}, "dest": {"/x"}, "mode": {"000"}}
			r := httptest.NewRequest("POST", "/files", strings.NewReader(form.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			a.files(httptest.NewRecorder(), r)
			if text(filepath.Join(a.cfg.WebRoot, "one.com", "index.php")) != "x" {
				t.Fatalf("%s %q touched the web root", action, target)
			}
		}
	}
}
