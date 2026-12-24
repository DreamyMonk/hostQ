package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func (a *App) files(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		a.fileAction(w, r)
		return
	}
	reqPath := webPath(r.URL.Query().Get("path"))
	full := a.readableWebPath(reqPath)
	// Download intercept: ?download=<path>
	if dl := strings.TrimSpace(r.URL.Query().Get("download")); dl != "" {
		a.fileDownload(w, r, dl)
		return
	}
	var entries []os.DirEntry
	infos := map[string]os.FileInfo{}
	if _, ok := customerOf(r); ok && !a.inWebRoot(full) {
		http.Redirect(w, r, "/", http.StatusSeeOther) // a link that was changed just now
		return
	}
	if err := asFileOwner(a.safeWebPath(reqPath), func() {
		entries, _ = os.ReadDir(full)
		for _, e := range entries {
			if info, err := e.Info(); err == nil {
				infos[e.Name()] = info
			}
		}
	}); err != nil {
		log.Printf("file manager: %v", err)
	}
	items := []FileItem{}
	for _, entry := range entries {
		if blockedFileName(entry.Name()) {
			continue
		}
		kind := "file"
		if entry.IsDir() {
			kind = "dir"
		}
		info := infos[entry.Name()]
		size := "-"
		modTime := "-"
		mode := "-"
		if info != nil {
			if !entry.IsDir() {
				size = humanSize(info.Size())
			}
			modTime = info.ModTime().Format("2006-01-02 15:04")
			mode = fmt.Sprintf("%o", info.Mode().Perm())
		}
		items = append(items, FileItem{
			Name: entry.Name(), Kind: kind,
			Path: filepath.ToSlash(filepath.Join(reqPath, entry.Name())),
			Size: size, Mode: mode, ModTime: modTime,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Kind != items[j].Kind {
			return items[i].Kind == "dir"
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})
	// Site-aware view: when the path is inside a website (/<domain>/…) the
	// page shows that site's context and the sites pane highlights it.
	var fmSite any
	if seg := strings.SplitN(strings.Trim(reqPath, "/"), "/", 2)[0]; seg != "" {
		if s, ok := a.findSite(seg); ok {
			fmSite = s
		}
	}
	a.page(w, r, "files", map[string]any{
		"Title":  "File Manager",
		"FMSite": fmSite,
		"Path":   reqPath,
		"Items":  items,
		"Crumbs": breadcrumbs(reqPath),
		"Output": r.URL.Query().Get("output"),
		"Site":   fmSite,
	})
}

func breadcrumbs(p string) []Crumb {
	out := []Crumb{{Name: "/", Path: "/"}}
	parts := strings.Split(strings.Trim(p, "/"), "/")
	cur := ""
	for _, part := range parts {
		if part == "" {
			continue
		}
		cur += "/" + part
		out = append(out, Crumb{Name: part, Path: cur})
	}
	return out
}

func (a *App) safeWebPath(reqPath string) string {
	full := filepath.Join(a.cfg.WebRoot, webPath(reqPath))
	root := filepath.Clean(a.cfg.WebRoot)
	if full != root && !strings.HasPrefix(full, root+string(os.PathSeparator)) {
		return root
	}
	return full
}

func safeName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, "/", "-")
	name = strings.ReplaceAll(name, "\\", "-")
	name = regexp.MustCompile(`[^a-zA-Z0-9._ -]+`).ReplaceAllString(name, "-")
	// Trim trailing dots/spaces only — leading dots are valid for hidden
	// files (.htaccess, .gitignore, .user.ini). Reject the bare path
	// indicators "." and ".." explicitly.
	name = strings.TrimRight(name, ". ")
	if name == "." || name == ".." {
		return ""
	}
	return name
}

func blockedFileName(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasPrefix(lower, ".env") ||
		strings.Contains(lower, ".key") ||
		strings.Contains(lower, "id_rsa") ||
		strings.Contains(lower, "id_ed25519") ||
		strings.HasSuffix(lower, ".pem") ||
		strings.HasSuffix(lower, ".p12") ||
		strings.HasSuffix(lower, ".pfx")
}

func (a *App) canMutateWebPath(path string) bool {
	return a.inWebRoot(path) && a.staysInWebRoot(path) && !blockedFileName(filepath.Base(path))
}

// apiDirs lists subdirectories under the requested path so the browser-side
// folder picker can navigate the tree without needing a separate /files
// render. JSON shape: {path, up?, items:[{name, path}]}.
func (a *App) apiDirs(w http.ResponseWriter, r *http.Request) {
	reqPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if reqPath == "" {
		reqPath = "/"
	}
	reqPath = webPath(reqPath)
	full := a.readableWebPath(reqPath)
	type item struct {
		Name string `json:"name"`
		Path string `json:"path"`
	}
	resp := struct {
		Path  string `json:"path"`
		Up    string `json:"up,omitempty"`
		Items []item `json:"items"`
	}{Path: reqPath, Items: []item{}}
	_, customer := customerOf(r)
	if customer && !a.inWebRoot(full) {
		http.Error(w, "this folder was not found", http.StatusNotFound)
		return
	}
	if reqPath != "/" && !(customer && filepath.Dir(reqPath) == filepath.Dir("/x")) {
		resp.Up = filepath.ToSlash(filepath.Dir(reqPath))
	}
	var entries []os.DirEntry
	if err := asFileOwner(a.safeWebPath(reqPath), func() { entries, _ = os.ReadDir(full) }); err == nil {
		for _, e := range entries {
			if !e.IsDir() || blockedFileName(e.Name()) {
				continue
			}
			resp.Items = append(resp.Items, item{
				Name: e.Name(),
				Path: filepath.ToSlash(filepath.Join(reqPath, e.Name())),
			})
		}
	}
	sort.Slice(resp.Items, func(i, j int) bool {
		return strings.ToLower(resp.Items[i].Name) < strings.ToLower(resp.Items[j].Name)
	})
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(resp)
}

// looksTextual is a cheap heuristic: a NUL byte in the first 8 KB means binary.
// Good enough to keep the in-browser editor from being handed an image or zip.
func looksTextual(data []byte) bool {
	n := len(data)
	if n > 8000 {
		n = 8000
	}
	for i := 0; i < n; i++ {
		if data[i] == 0 {
			return false
		}
	}
	return true
}

// fileEditMaxBytes caps in-browser editing. Bigger files should be downloaded
// and edited locally. The cap also matches Go's default form-parse budget
// (10 MB) with a comfortable margin.
const fileEditMaxBytes = 2 * 1024 * 1024

// fileEdit renders the in-browser text editor, or saves a POSTed edit.
// Handles dot-files like .htaccess natively — the only files it refuses are
// the secret patterns blockedFileName() already filters everywhere.
func (a *App) fileEdit(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		a.fileEditSave(w, r)
		return
	}
	reqPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if reqPath == "" {
		http.Redirect(w, r, "/files?path=/", http.StatusSeeOther)
		return
	}
	full := a.safeWebPath(reqPath)
	parent := filepath.ToSlash(filepath.Dir(reqPath))
	if !a.canMutateWebPath(full) {
		http.Redirect(w, r, "/files?path="+url.QueryEscape(parent)+"&output="+queryEscape("Cannot edit that path"), http.StatusSeeOther)
		return
	}
	src, info, err := openWebFile(full)
	if err != nil {
		http.Redirect(w, r, "/files?path="+url.QueryEscape(parent)+"&output="+queryEscape("Cannot open "+filepath.Base(full)+": "+fileError(err)), http.StatusSeeOther)
		return
	}
	defer src.Close()
	if info.Size() > fileEditMaxBytes {
		http.Redirect(w, r, "/files?path="+url.QueryEscape(parent)+"&output="+queryEscape("File too large to edit in browser (>2 MB) — download instead"), http.StatusSeeOther)
		return
	}
	data, err := io.ReadAll(io.LimitReader(src, fileEditMaxBytes))
	if err != nil {
		http.Redirect(w, r, "/files?path="+url.QueryEscape(parent)+"&output="+queryEscape("read failed: "+err.Error()), http.StatusSeeOther)
		return
	}
	if !looksTextual(data) {
		http.Redirect(w, r, "/files?path="+url.QueryEscape(parent)+"&output="+queryEscape("Looks like a binary file — download and edit locally"), http.StatusSeeOther)
		return
	}
	var site any
	if s, ok := a.findSite(pathDomain(reqPath)); ok {
		site = s
	}
	a.page(w, r, "fileedit", map[string]any{
		"Site":    site,
		"Title":   "Edit " + info.Name(),
		"Path":    reqPath,
		"Parent":  parent,
		"Name":    info.Name(),
		"Content": string(data),
		"Mode":    fmt.Sprintf("%o", info.Mode().Perm()),
		"Size":    humanSize(info.Size()),
		"ModTime": info.ModTime().Format("2006-01-02 15:04"),
		"Output":  r.URL.Query().Get("output"),
	})
}

func (a *App) fileEditSave(w http.ResponseWriter, r *http.Request) {
	reqPath := strings.TrimSpace(r.FormValue("path"))
	content := r.FormValue("content")
	full := a.safeWebPath(reqPath)
	parent := filepath.ToSlash(filepath.Dir(reqPath))
	if !a.canMutateWebPath(full) {
		http.Redirect(w, r, "/files?path="+url.QueryEscape(parent)+"&output="+queryEscape("Cannot save to that path"), http.StatusSeeOther)
		return
	}
	var err error
	if e := asFileOwner(full, func() { err = saveEditedFile(full, content) }); e != nil {
		err = e
	}
	if err != nil {
		w.Header().Set(resultHeader, "failed")
		http.Redirect(w, r, "/file-edit?path="+url.QueryEscape(reqPath)+"&output="+queryEscape("save failed: "+fileError(err)), http.StatusSeeOther)
		return
	}
	a.audit("file.edit", "success", full)
	http.Redirect(w, r, "/files?path="+url.QueryEscape(parent)+"&output="+queryEscape("Saved "+filepath.Base(full)), http.StatusSeeOther)
}

// saveEditedFile replaces a text file in one step, so a full disk cannot leave
// it empty, and keeps its owner, mode and line endings (browsers send CRLF).
func saveEditedFile(full, content string) error {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	mode, own := os.FileMode(0644), ownerOf(filepath.Dir(full))
	if real, err := filepath.EvalSymlinks(full); err == nil {
		full = real
		old, err := os.ReadFile(full)
		if err != nil {
			return err
		}
		if strings.Contains(string(old), "\r\n") {
			content = strings.ReplaceAll(content, "\n", "\r\n")
		}
		if info, err := os.Stat(full); err == nil {
			mode = info.Mode().Perm()
		}
		own = ownerOf(full)
	}
	if err := writeFileAtomic(full, []byte(content), mode); err != nil {
		return err
	}
	own(full)
	return nil
}

func (a *App) fileDownload(w http.ResponseWriter, r *http.Request, reqPath string) {
	full := a.readableWebPath(reqPath)
	root := filepath.Clean(a.cfg.WebRoot)
	if full == root || blockedFileName(filepath.Base(full)) {
		http.Error(w, "blocked", http.StatusForbidden)
		return
	}
	src, info, err := openWebFile(full)
	if err != nil {
		http.Error(w, "This file cannot be downloaded: "+fileError(err), http.StatusNotFound)
		return
	}
	defer src.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(full)}))
	a.audit("file.download", "success", full)
	http.ServeContent(w, r, "", info.ModTime(), src)
}

// openWebFile opens a file with the website's own rights.
func openWebFile(full string) (src *os.File, info os.FileInfo, err error) {
	if e := asFileOwner(full, func() {
		if info, err = os.Stat(full); err == nil {
			src, err = openRegular(full, info)
		}
	}); e != nil {
		err = e
	}
	return src, info, err
}

// fileError explains what to do when the website itself may not touch a file.
func fileError(err error) string {
	if errors.Is(err, os.ErrPermission) {
		return "it does not belong to the website. Use \"Make writable\" on it or its folder, or \"Reset file permissions\" in Site Doctor, then try again"
	}
	return err.Error()
}

func (a *App) fileAction(w http.ResponseWriter, r *http.Request) {
	// Multipart uploads need a much larger parse budget than the rest of
	// the actions. Dispatch *before* FormValue triggers the default 32 MB
	// ParseMultipartForm — once the body is parsed at that limit, calling
	// ParseMultipartForm again with a larger budget is a no-op.
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
		a.fileUpload(w, r)
		return
	}
	action := r.FormValue("action")
	if action == "upload" {
		a.fileUpload(w, r)
		return
	}
	// The work is done with the rights of the website that the files are in.
	basePath := r.FormValue("path")
	where := a.safeWebPath(basePath)
	if t := r.FormValue("target"); t != "" {
		where = a.safeWebPath(t)
	}
	output := ""
	if dest := r.FormValue("dest"); strings.Contains(dest, "/") && runnerName(where) != runnerName(a.safeWebPath(dest)) {
		output = "Failed: these websites have separate users, so files cannot go from one to the other directly. Download them and upload them there"
	} else if err := asFileOwner(where, func() { output = a.changeFiles(r, action, basePath) }); err != nil {
		output = "Failed: " + err.Error()
	}
	http.Redirect(w, r, "/files?path="+url.QueryEscape(basePath)+"&output="+queryEscape(output), http.StatusSeeOther)
}

// changeFiles does what the file manager's buttons ask for and says how it went.
func (a *App) changeFiles(r *http.Request, action, basePath string) (output string) {
	full := a.readableWebPath(basePath)
	name := safeName(r.FormValue("name"))
	switch action {
	case "mkdir":
		if name == "" {
			output = "Folder name required"
			break
		}
		target := filepath.Join(full, name)
		if !a.canMutateWebPath(target) {
			output = "Path is not writable"
			break
		}
		if err := mkdirOwned(target); err != nil {
			output = "mkdir failed: " + fileError(err)
			break
		}
		output = "Folder created: " + name
		a.audit("file.mkdir", "success", target)
	case "touch":
		if name == "" {
			output = "File name required"
			break
		}
		target := filepath.Join(full, name)
		if !a.canMutateWebPath(target) {
			output = "Path is not writable"
			break
		}
		f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			output = "create failed: " + fileError(err)
			break
		}
		_ = f.Close()
		ownerOf(full)(target)
		output = "File created: " + name
		a.audit("file.create", "success", target)
	case "delete":
		deletePath := a.safeWebPath(r.FormValue("target"))
		if !a.canRemoveWebPath(deletePath) {
			output = "Cannot delete this path"
			break
		}
		if err := os.RemoveAll(deletePath); err != nil {
			output = "delete failed: " + fileError(err)
			break
		}
		output = "Deleted: " + filepath.Base(deletePath)
		a.audit("file.delete", "success", deletePath)
	case "chmod":
		chmodPath := a.safeWebPath(r.FormValue("target"))
		if !a.canMutateWebPath(chmodPath) {
			output = "Cannot chmod this path"
			break
		}
		mode := r.FormValue("mode")
		if !regexp.MustCompile(`^[0-7]{3,4}$`).MatchString(mode) {
			output = "Invalid mode: use octal like 755 or 644"
			break
		}
		parsed, _ := strconv.ParseUint(mode, 8, 32)
		if err := os.Chmod(chmodPath, os.FileMode(parsed)); err != nil {
			output = "chmod failed: " + fileError(err)
			break
		}
		output = "Permissions updated to " + mode
		a.audit("file.chmod", "success", chmodPath)
	case "writable":
		targetPath := a.safeWebPath(r.FormValue("target"))
		if !a.canMutateWebPath(targetPath) {
			output = "Cannot make that path writable"
			break
		}
		if err := a.makePathWritable(targetPath); err != nil {
			output = "make writable failed: " + fileError(err)
			a.audit("file.writable", "failure", targetPath)
			break
		}
		output = "Made writable for the website: " + filepath.Base(targetPath)
		a.audit("file.writable", "success", targetPath)
	case "bulk-writable":
		_ = r.ParseForm()
		count, failed := 0, 0
		for _, t := range r.PostForm["target"] {
			p := a.safeWebPath(t)
			if !a.canMutateWebPath(p) {
				failed++
				continue
			}
			if err := a.makePathWritable(p); err != nil {
				failed++
				continue
			}
			count++
			a.audit("file.writable", "success", p)
		}
		output = fmt.Sprintf("Made %d item(s) writable for the website", count)
		if failed > 0 {
			output += fmt.Sprintf(" · %d failed", failed)
		}
	case "rename":
		from := a.safeWebPath(r.FormValue("target"))
		newName := safeName(r.FormValue("dest"))
		if newName == "" || !a.canRemoveWebPath(from) {
			output = "Cannot rename"
			break
		}
		to := filepath.Join(filepath.Dir(from), newName)
		if !a.canMutateWebPath(to) {
			output = "New name is blocked"
			break
		}
		if pathTaken(to) {
			output = "rename failed: " + newName + " already exists"
			break
		}
		if err := os.Rename(from, to); err != nil {
			output = "rename failed: " + fileError(err)
			break
		}
		output = "Renamed to " + newName
		a.audit("file.rename", "success", from+" -> "+to)
	case "bulk-delete":
		_ = r.ParseForm()
		count, failed := 0, 0
		for _, t := range r.PostForm["target"] {
			p := a.safeWebPath(t)
			if !a.canRemoveWebPath(p) {
				failed++
				continue
			}
			if err := os.RemoveAll(p); err == nil {
				count++
				a.audit("file.delete", "success", p)
			} else {
				failed++
			}
		}
		output = fmt.Sprintf("Deleted %d item(s)", count)
		if failed > 0 {
			output += fmt.Sprintf(" · %d blocked or failed", failed)
		}
	case "bulk-chmod":
		_ = r.ParseForm()
		mode := r.FormValue("mode")
		if !regexp.MustCompile(`^[0-7]{3,4}$`).MatchString(mode) {
			output = "Invalid mode: use octal like 755 or 644"
			break
		}
		parsed, _ := strconv.ParseUint(mode, 8, 32)
		count := 0
		for _, t := range r.PostForm["target"] {
			p := a.safeWebPath(t)
			if !a.canMutateWebPath(p) {
				continue
			}
			if err := os.Chmod(p, os.FileMode(parsed)); err == nil {
				count++
				a.audit("file.chmod", "success", p)
			}
		}
		output = fmt.Sprintf("Set mode %s on %d item(s)", mode, count)
	case "bulk-move":
		_ = r.ParseForm()
		dest := strings.TrimSpace(r.FormValue("dest"))
		if dest == "" {
			output = "Destination required"
			break
		}
		dp := a.readableWebPath(dest)
		if info, err := os.Stat(dp); err != nil || !info.IsDir() {
			output = "Destination must be an existing directory under /var/www"
			break
		}
		count, failed := 0, 0
		for _, t := range r.PostForm["target"] {
			from := a.safeWebPath(t)
			to := filepath.Join(dp, filepath.Base(from))
			if !a.canRemoveWebPath(from) || !a.canMutateWebPath(to) || pathTaken(to) {
				failed++
				continue
			}
			if err := os.Rename(from, to); err == nil {
				count++
				a.audit("file.move", "success", from+" -> "+to)
			} else {
				failed++
			}
		}
		output = fmt.Sprintf("Moved %d item(s) into %s", count, dest)
		if failed > 0 {
			output += fmt.Sprintf(" · %d failed (blocked, or the name already exists there)", failed)
		}
	case "bulk-copy":
		_ = r.ParseForm()
		dest := strings.TrimSpace(r.FormValue("dest"))
		if dest == "" {
			output = "Destination required"
			break
		}
		dp := a.readableWebPath(dest)
		if info, err := os.Stat(dp); err != nil || !info.IsDir() {
			output = "Destination must be an existing directory under /var/www"
			break
		}
		count, failed := 0, 0
		for _, t := range r.PostForm["target"] {
			from := a.safeWebPath(t)
			if !a.canMutateWebPath(from) {
				failed++
				continue
			}
			to := filepath.Join(dp, filepath.Base(from))
			if !a.canMutateWebPath(to) {
				failed++
				continue
			}
			if err := copyAny(from, to); err == nil {
				count++
				a.audit("file.copy", "success", from+" -> "+to)
			} else {
				failed++
			}
		}
		output = fmt.Sprintf("Copied %d item(s) into %s", count, dest)
		if failed > 0 {
			output += fmt.Sprintf(" · %d failed (blocked, or the name already exists there)", failed)
		}
	case "move", "copy":
		from := a.safeWebPath(r.FormValue("target"))
		to := a.safeWebPath(r.FormValue("dest"))
		if !a.canMutateWebPath(from) || !a.canMutateWebPath(to) || blockedFileName(filepath.Base(to)) {
			output = "Cannot " + action + " this path"
			break
		}
		if pathTaken(to) {
			output = action + " failed: " + filepath.Base(to) + " already exists there"
			break
		}
		if err := mkdirOwned(filepath.Dir(to)); err != nil {
			output = "mkdir parent failed: " + fileError(err)
			break
		}
		if action == "move" {
			if err := os.Rename(from, to); err != nil {
				output = "move failed: " + fileError(err)
				break
			}
			output = "Moved " + filepath.Base(from)
			a.audit("file.move", "success", from+" -> "+to)
			break
		}
		if err := copyAny(from, to); err != nil {
			output = "copy failed: " + fileError(err)
			break
		}
		output = "Copied " + filepath.Base(from)
		a.audit("file.copy", "success", from+" -> "+to)
	}
	return output
}

func (a *App) fileUpload(w http.ResponseWriter, r *http.Request) {
	basePath := r.FormValue("path")
	full := a.readableWebPath(basePath)
	log.Printf("upload: start path=%q content-length=%d ua=%q", basePath, r.ContentLength, r.Header.Get("User-Agent"))
	if err := r.ParseMultipartForm(512 << 20); err != nil {
		log.Printf("upload: parse failed path=%q err=%v", basePath, err)
		http.Redirect(w, r, "/files?path="+url.QueryEscape(basePath)+"&output="+queryEscape("upload parse failed: "+err.Error()), http.StatusSeeOther)
		return
	}
	if r.MultipartForm == nil {
		log.Printf("upload: no multipart form path=%q", basePath)
		http.Redirect(w, r, "/files?path="+url.QueryEscape(basePath)+"&output="+queryEscape("upload received no form data"), http.StatusSeeOther)
		return
	}
	files := r.MultipartForm.File["upload"]
	output := ""
	if err := asFileOwner(a.safeWebPath(basePath), func() { output = a.saveUploads(files, full) }); err != nil {
		output = "Failed: " + err.Error()
	}
	http.Redirect(w, r, "/files?path="+url.QueryEscape(basePath)+"&output="+queryEscape(output), http.StatusSeeOther)
}

func (a *App) saveUploads(files []*multipart.FileHeader, full string) (output string) {
	log.Printf("upload: received %d file part(s) for %q", len(files), full)
	saved, dirs := 0, 0
	skipped := 0
	refused := false
	for _, fh := range files {
		// With <input webkitdirectory>, browsers send the file's full path
		// relative to the picked folder, e.g. "site/css/app.css", in the
		// multipart part's Content-Disposition filename parameter.
		//
		// Go's mime/multipart, however, runs filepath.Base() on the filename
		// it exposes as fh.Filename, so any directory tree is stripped before
		// our handler sees it. Parse the raw Content-Disposition header
		// ourselves to recover the original path. Falls back to fh.Filename
		// for clients that don't include a directory.
		raw := fh.Filename
		if cd := fh.Header.Get("Content-Disposition"); cd != "" {
			if _, params, err := mime.ParseMediaType(cd); err == nil {
				if name := params["filename"]; name != "" {
					raw = name
				}
			}
		}
		raw = strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
		raw = strings.TrimPrefix(raw, "/")
		if raw == "" {
			skipped++
			continue
		}
		segments := strings.Split(raw, "/")
		cleaned := make([]string, 0, len(segments))
		blocked := false
		for _, seg := range segments {
			s := safeName(seg)
			if s == "" || s == "." || s == ".." || blockedFileName(s) {
				blocked = true
				break
			}
			cleaned = append(cleaned, s)
		}
		if blocked || len(cleaned) == 0 {
			skipped++
			continue
		}
		rel := filepath.Join(cleaned...)
		target := filepath.Join(full, rel)
		if !a.canMutateWebPath(target) {
			skipped++
			continue
		}
		if len(cleaned) > 1 {
			if err := mkdirOwned(filepath.Dir(target)); err != nil {
				refused = refused || errors.Is(err, os.ErrPermission)
				skipped++
				continue
			}
			dirs++
		}
		var src multipart.File
		var err error
		asPanel(func() { src, err = fh.Open() }) // large uploads wait in a file of the panel
		if err != nil {
			skipped++
			continue
		}
		existed := pathTaken(target)
		dst, err := os.Create(target)
		if err == nil && !existed {
			ownerOf(filepath.Dir(target))(target)
		}
		if err != nil {
			refused = refused || errors.Is(err, os.ErrPermission)
			_ = src.Close()
			skipped++
			continue
		}
		_, copyErr := io.Copy(dst, src)
		_ = src.Close()
		if err := dst.Close(); copyErr == nil {
			copyErr = err
		}
		if copyErr == nil {
			saved++
			a.audit("file.upload", "success", target)
		} else {
			skipped++
		}
	}
	switch {
	case saved == 0 && skipped == 0:
		output = "No files in upload"
	case saved == 0:
		output = "No files uploaded (blocked, empty, or write failed)"
	default:
		output = fmt.Sprintf("Uploaded %d file(s)", saved)
		if dirs > 0 {
			output += " across nested folders"
		}
		if skipped > 0 {
			output += fmt.Sprintf(" · %d skipped", skipped)
		}
	}
	if refused {
		output += ". Some places do not belong to the website: " + strings.TrimPrefix(fileError(os.ErrPermission), "it does not belong to the website. ")
	}
	return output
}

func pathTaken(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// copyAny copies a file or folder to a new name. It never writes over something
// that exists: copying a file onto itself would empty it.
func copyAny(src, dst string) error {
	if pathTaken(dst) {
		return fmt.Errorf("%s already exists there", filepath.Base(dst))
	}
	if strings.HasPrefix(dst+string(os.PathSeparator), src+string(os.PathSeparator)) {
		return fmt.Errorf("a folder cannot be copied into itself")
	}
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	return copyEntry(src, dst, info)
}

func copyEntry(src, dst string, info os.FileInfo) error {
	own := ownerOf(filepath.Dir(dst))
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if err := os.Symlink(target, dst); err != nil {
			return err
		}
	case info.IsDir():
		if err := os.Mkdir(dst, info.Mode().Perm()); err != nil {
			return err
		}
		own(dst)
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			child, err := entry.Info()
			if err != nil {
				return err
			}
			if err := copyEntry(filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name()), child); err != nil {
				return err
			}
		}
		return nil
	case info.Mode().IsRegular():
		in, err := openRegular(src, info)
		if err != nil {
			return err
		}
		defer in.Close()
		if err := writeStream(dst, in, info.Mode().Perm()); err != nil {
			return err
		}
	default:
		return nil // pipes and sockets are not data
	}
	own(dst)
	return nil
}

func writeStream(dst string, in io.Reader, mode os.FileMode) error {
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if e := out.Close(); err == nil {
		err = e
	}
	return err
}

// makePathWritable hands ownership of a file or directory tree to www-data and
// sets a g+w-friendly mode so PHP-FPM (which runs as www-data) can write into
// it. This is the standard "config/, assets/, uploads/, storage/" treatment
// most PHP apps need before their installer wizard will let you continue.
//
// Files end up at 664 (owner+group rw, world r). Directories at 775 (owner+
// group rwx, world rx) so PHP can create new files inside. The site's other
// owner (likely the panel's root) still has full access.
func (a *App) makePathWritable(path string) (err error) {
	asPanel(func() { err = a.fixModes(path, "775", "664") })
	return err
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	return writeStream(dst, in, 0644)
}

// queryEscape escapes an arbitrary string so it is safe to drop into a
// "?output=" query parameter. The previous homebrew Replacer left "%" and
// other special characters un-escaped, which broke browser-side URL parsing
// (and made some XHR redirects look like "network error"). net/url does the
// right thing for every byte.
//
// Long messages, such as an installer's log, are shortened in the middle: Nginx
// refuses addresses over 8 KB.
func queryEscape(s string) string {
	if len(s) > 2400 {
		s = strings.ToValidUTF8(s[:800], "") + "\n[...]\n" + strings.ToValidUTF8(s[len(s)-1500:], "")
	}
	return url.QueryEscape(s)
}
