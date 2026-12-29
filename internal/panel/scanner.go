package panel

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// ScanFinding is a single suspicious result in a site scan.
type ScanFinding struct {
	Path     string `json:"path"`     // path relative to site docroot
	AbsPath  string `json:"abs"`      // absolute path on disk
	Rule     string `json:"rule"`     // short rule name
	Detail   string `json:"detail"`   // human description
	Severity string `json:"severity"` // critical | high | medium | low
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
	Match    string `json:"match"` // small snippet from the file (max 120 chars)
}

// ScanReport is what we persist on disk and render on the Security tab.
type ScanReport struct {
	Domain   string        `json:"domain"`
	Root     string        `json:"root"`
	When     string        `json:"when"`
	Scanned  int           `json:"scanned"`
	Findings []ScanFinding `json:"findings"`
	Took     string        `json:"took"`
	Critical int           `json:"critical"`
	High     int           `json:"high"`
	Medium   int           `json:"medium"`
	Low      int           `json:"low"`
	More     int           `json:"more,omitempty"`   // findings that are only counted
	Cut      bool          `json:"cut,omitempty"`    // the time was up before the end
	Failed   string        `json:"failed,omitempty"` // nothing could be read
}

// One website must not fill the memory of the panel, nor keep the others waiting.
const scanKeep = 500

var scanTime = 5 * time.Minute

var errScanBusy = errors.New("another website is being scanned now. Try again in a few minutes")

type scanRule struct {
	name     string
	severity string
	detail   string
	re       *regexp.Regexp
}

// rules are intentionally a curated, lightweight set. Goal is high-signal hits,
// not a full antivirus database. Mirrors what maldet/CXS commonly flag.
var scanRules = []scanRule{
	{"webshell.signature", "critical", "Known webshell name (c99/r57/WSO/FilesMan/b374k/alfa/indoxploit)",
		regexp.MustCompile(`(?i)\b(c99shell|r57shell|WSO\s*\d*\s*shell|FilesMan|b374k|alfa[-_]?(team|shell)|indoxploit|mini[-_]?shell)\b`)},
	{"eval.encoded", "critical", "eval() of decoded payload",
		regexp.MustCompile(`(?i)eval\s*\(\s*(base64_decode|gzinflate|gzuncompress|str_rot13|hex2bin)`)},
	{"input.callback", "critical", "User input invoked as a function (RCE pattern)",
		regexp.MustCompile(`\$_(GET|POST|REQUEST|COOKIE|SERVER)\s*\[[^\]]+\]\s*\(`)},
	{"assert.input", "critical", "assert() with user input (RCE)",
		regexp.MustCompile(`(?i)assert\s*\(\s*\$_(GET|POST|REQUEST|COOKIE)`)},
	{"preg.e_modifier", "high", "preg_replace with /e modifier (deprecated RCE vector)",
		regexp.MustCompile(`(?i)preg_replace\s*\(\s*["'](?:/(?:[^/\n]|\\/)*/|#[^#\n]*#|~[^~\n]*~|@[^@\n]*@|![^!\n]*!|\|[^|\n]*\|)[a-z]*e[a-z]*["']`)},
	{"create_function", "high", "create_function() — commonly used to hide eval",
		regexp.MustCompile(`(?i)\bcreate_function\s*\(`)},
	{"long.b64", "medium", "Long base64-looking string assigned to a variable (~200+ chars)",
		regexp.MustCompile(`['"][A-Za-z0-9+/]{200,}={0,2}['"]`)},
	{"shell.exec", "medium", "Shell command execution (exec/system/shell_exec/passthru/popen/proc_open)",
		regexp.MustCompile(`(?i)\b(exec|system|shell_exec|passthru|popen|proc_open)\s*\(`)},
	{"obfuscated.chr", "medium", "Many chained chr() calls — common obfuscation",
		regexp.MustCompile(`(chr\(\d+\)\s*\.\s*){8,}`)},
	{"iframe.hidden", "medium", "Hidden iframe (frequent SEO/redirect malware payload)",
		regexp.MustCompile(`(?i)<iframe[^>]*(display\s*:\s*none|width\s*=\s*["']?0|height\s*=\s*["']?0)`)},
	{"htaccess.handler", "medium", ".htaccess re-maps a non-PHP extension to PHP handler",
		regexp.MustCompile(`(?i)AddHandler\s+application/x-httpd-php\s+\.(jpg|png|gif|txt|ico|css|js)`)},
	{"php.in.uploads", "high", "PHP file living under an uploads/cache directory",
		nil /* matched by path, not content */},
}

// extensions that get content-scanned
var scanContentExts = map[string]bool{
	".php": true, ".phtml": true, ".phar": true,
	".html": true, ".htm": true,
	".js":  true,
	".inc": true,
}

// excluded directory bases (we still scan WP plugin/theme code; only skip large noise)
var scanSkipDirs = map[string]bool{
	"node_modules": true,
	".git":         true,
	".svn":         true,
	"cache":        false, // intentional — cache directories are a favorite hiding spot
}

// PHP is read completely up to scanMaxBytes: malware is often added at the end.
// Pages and scripts cannot run on the server, so their beginning is enough.
const (
	scanMaxBytes  int64 = 5 * 1024 * 1024
	scanPageBytes int64 = 256 * 1024
)

var scanCodeExts = map[string]bool{".php": true, ".phtml": true, ".phar": true, ".inc": true, ".htaccess": true}

var scanMu sync.Mutex

// runSiteScan checks the files of a website. One scan at a time, and visitors
// go first.
func (a *App) runSiteScan(site Site) (report ScanReport, err error) {
	if !scanMu.TryLock() {
		return report, errScanBusy
	}
	defer scanMu.Unlock()
	if a.ownUser(site.Domain) {
		siteuser.Relock(site.Root) // or folders that somebody hid in the uploads stay closed
		// With the website's own rights: it could swap a folder for a link while
		// the scan runs, and its customer reads the report.
		if err := siteuser.AsFileOwner(site.Root, func() {
			goLast() // not gently: it would start another thread, with root's rights
			report = a.scanSite(site)
		}); err != nil {
			log.Printf("scan of %s: %v", site.Domain, err)
			report = ScanReport{Domain: site.Domain, Root: site.Root, When: time.Now().Format(time.RFC3339)}
		}
	} else {
		gently(func() { report = a.scanSite(site) })
	}
	if report.Scanned == 0 && !report.Cut {
		report.Failed = "No page or script could be read in " + site.Root + "."
	}
	return report, a.saveScanReport(report)
}

func (a *App) scanSite(site Site) ScanReport {
	start := time.Now()
	report := ScanReport{
		Domain: site.Domain,
		Root:   site.Root,
		When:   start.Format(time.RFC3339),
	}
	if site.Root == "" {
		return report
	}
	root := site.Root
	if real, err := a.realPath(root); err == nil {
		root = real // Walk does not follow a link, not even the first one
	}
	add := func(f ScanFinding) {
		report.count(f.Severity, 1)
		report.Findings = append(report.Findings, f)
		if len(report.Findings) >= 2*scanKeep {
			report.shorten()
		}
	}
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if time.Since(start) > scanTime {
			report.Cut = true
			return errScanTime
		}
		if err != nil || info == nil {
			return nil
		}
		if info.IsDir() {
			if scanSkipDirs[info.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil // links lead elsewhere, and opening a pipe waits forever
		}
		ext := strings.ToLower(filepath.Ext(info.Name()))
		// .htaccess has no extension on the dot side; check name
		name := strings.ToLower(info.Name())
		if name == ".htaccess" {
			ext = ".htaccess"
		}
		// Path-based rule: PHP file under uploads/cache/runtime is suspicious
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		lowerRel := "/" + strings.ToLower(rel)
		if ext == ".php" || ext == ".phtml" || ext == ".phar" {
			for _, marker := range []string{"/uploads/", "/cache/", "/tmp/", "/runtime/"} {
				if strings.Contains(lowerRel, marker) {
					add(ScanFinding{
						Path: rel, AbsPath: path, Rule: "php.in.uploads", Severity: "high",
						Detail: "PHP file located under " + strings.Trim(marker, "/") + " — usually a dropper",
						Size:   info.Size(), Modified: info.ModTime().Format("2006-01-02 15:04"),
					})
					break
				}
			}
		}
		if ext != ".htaccess" && !scanContentExts[ext] {
			return nil
		}
		limit := scanPageBytes
		if scanCodeExts[ext] {
			limit = scanMaxBytes
			if info.Size() > limit {
				add(ScanFinding{
					Path: rel, AbsPath: path, Rule: "too.large", Severity: "medium",
					Detail: "Only the first 5 MB of this file were checked. Code files are rarely this large.",
					Size:   info.Size(), Modified: info.ModTime().Format("2006-01-02 15:04"),
				})
			}
		}
		data, err := readFirstBytes(path, info, limit)
		if err != nil {
			return nil
		}
		report.Scanned++
		for _, rule := range scanRules {
			if rule.re == nil {
				continue
			}
			if loc := rule.re.FindIndex(data); loc != nil {
				add(ScanFinding{
					Path: rel, AbsPath: path, Rule: rule.name, Severity: rule.severity,
					Detail: rule.detail, Size: info.Size(),
					Modified: info.ModTime().Format("2006-01-02 15:04"),
					Match:    snippet(data, loc[0], loc[1]),
				})
			}
		}
		return nil
	})
	report.shorten()
	report.Took = time.Since(start).Round(time.Millisecond).String()
	return report
}

var errScanTime = errors.New("the time for this scan is up")

func (r *ScanReport) count(severity string, by int) {
	switch severity {
	case "critical":
		r.Critical += by
	case "high":
		r.High += by
	case "medium":
		r.Medium += by
	default:
		r.Low += by
	}
}

// shorten keeps the worst findings, critical ones first, and counts the others.
func (r *ScanReport) shorten() {
	order := map[string]int{"critical": 0, "high": 1, "medium": 2, "low": 3}
	sort.SliceStable(r.Findings, func(i, j int) bool {
		x, y := r.Findings[i], r.Findings[j]
		if order[x.Severity] != order[y.Severity] {
			return order[x.Severity] < order[y.Severity]
		}
		return x.Path < y.Path
	})
	if n := len(r.Findings) - scanKeep; n > 0 {
		r.More += n
		r.Findings = append([]ScanFinding{}, r.Findings[:scanKeep]...)
	}
}

// words is the result in one line.
func (r ScanReport) words() string {
	said := "nothing suspicious in " + itoa(r.Scanned) + " files."
	if n := len(r.Findings) + r.More; n > 0 {
		said = itoa(n) + " findings in " + itoa(r.Scanned) + " files."
	}
	if r.Cut {
		return "Scan stopped after " + scanTime.String() + ", before the end. Until then: " + said
	}
	return "Scan finished: " + said
}

func readFirstBytes(path string, info os.FileInfo, n int64) ([]byte, error) {
	f, err := openRegular(path, info)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := bytes.Buffer{}
	_, err = io.CopyN(&buf, f, n)
	if err != nil && err != io.EOF {
		return nil, err
	}
	return buf.Bytes(), nil
}

func snippet(data []byte, start, end int) string {
	pad := 30
	a := start - pad
	if a < 0 {
		a = 0
	}
	b := end + pad
	if b > len(data) {
		b = len(data)
	}
	s := string(data[a:b])
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", " ")
	}
	if len(s) > 160 {
		s = s[:160] + "…"
	}
	return strings.TrimSpace(s)
}

func (a *App) scanReportPath(domain string) string {
	return filepath.Join(a.cfg.DataDir, "scans", domain+".json")
}

func (a *App) saveScanReport(report ScanReport) error {
	dir := filepath.Join(a.cfg.DataDir, "scans")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(report, "", "  ")
	return os.WriteFile(a.scanReportPath(report.Domain), data, 0600)
}

func (a *App) loadScanReport(domain string) (*ScanReport, error) {
	data, err := os.ReadFile(a.scanReportPath(domain))
	if err != nil {
		return nil, err
	}
	var r ScanReport
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

var quarantineDir = "/var/backups/hostq/quarantine"

func (a *App) quarantinePath(domain string) string {
	return filepath.Join(quarantineDir, domain)
}

// quarantineFile moves a file into a per-domain quarantine directory, preserving
// the original relative path. Returns the new path.
func (a *App) quarantineFile(domain, abs string) (string, error) {
	site, ok := a.findSite(domain)
	if !ok {
		return "", fmt.Errorf("unknown domain")
	}
	if !a.canMutateWebPath(abs) {
		return "", fmt.Errorf("path is not mutable")
	}
	rel, err := filepath.Rel(site.Root, abs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("path escapes site root")
	}
	stamp := time.Now().Format("20060102-150405")
	dst := filepath.Join(a.quarantinePath(domain), stamp, rel)
	if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
		return "", err
	}
	// Read and removed with the website's own rights: it could swap a folder
	// for a link meanwhile. The copy belongs to root.
	var src *os.File
	if e := siteuser.AsFileOwner(abs, func() {
		var info os.FileInfo
		if info, err = os.Lstat(abs); err == nil {
			src, err = openRegular(abs, info)
		}
	}); e != nil {
		err = e
	}
	if err != nil {
		return "", err
	}
	err = system.WriteStream(dst, src, 0600)
	src.Close()
	if err == nil {
		if e := siteuser.AsFileOwner(abs, func() { err = os.Remove(abs) }); e != nil {
			err = e
		}
	}
	if err != nil {
		_ = os.Remove(dst)
		return "", err
	}
	return dst, nil
}
