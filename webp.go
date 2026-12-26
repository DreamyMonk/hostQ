package main

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Pictures are most of what a visitor downloads. hostQ makes smaller copies in
// the WebP format, and Nginx hands them to browsers that say they can show them.
// The website's own files are never touched: the copies are in a folder beside
// them, and turning this off deletes that folder.

const (
	webpFolder  = ".hostq-webp"
	webpMinutes = 10
)

var webpBusy int32

func (a *App) webpDir(domain string) string {
	return filepath.Join(siteFolder(a.cfg.WebRoot, domain), webpFolder)
}

// webpFits: the copies have to be in the website's folder, Apache has rules of its
// own, and a website with own rules for files keeps those.
func (a *App) webpFits(m SiteMeta) bool {
	own, _ := os.ReadFile(a.ownRulesPath(m.Domain))
	if ownStaticRe.MatchString(a.loadExtraNginx(m.Domain)) || ownStaticRe.MatchString(strings.ReplaceAll(string(own), `"`, "")) {
		return false
	}
	rel, err := filepath.Rel(siteFolder(a.cfg.WebRoot, m.Domain), m.Root)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && a.siteBackend(m.Domain) != "apache"
}

const webpPlainLocation = `    location ~* \.(?:jpe?g|png|gif|webp|avif|svg|ico|woff2?|ttf|otf|eot|mp4|webm|mp3)$ {`

// webpRules serve a copy only while the picture itself is there, so that a deleted
// picture is gone too. Cloudflare would keep one kind for all browsers, so
// its visitors get the picture itself. headers are those of the website, because
// a block with one of its own forgets them.
func webpRules(root, copies string, headers []string) string {
	more := ""
	for _, h := range headers {
		more += "        " + h + "\n"
	}
	return fmt.Sprintf(`    set $hostq_webp "";
    if ($http_accept ~* "image/webp") { set $hostq_webp .webp; }
    if ($http_cf_ray) { set $hostq_webp ""; }
    if (!-f $request_filename) { set $hostq_webp ""; }
    location ~* \.(?:jpe?g|png)$ {
        root %s;
        expires 7d;
        add_header Vary Accept;
%s        try_files $uri$hostq_webp @hostq_picture;
    }
    location @hostq_picture {
        root %s;
        expires 7d;
        add_header Vary Accept;
%s        try_files $uri /index.php?$query_string;
    }
`, copies, more, root, more)
}

// The script runs as the website's own user. It skips what could look different
// afterwards: other colour profiles, print colours and animations.
const webpScript = `
error_reporting(0);
[$_, $root, $out, $seconds] = $argv; $end = time() + (int)$seconds; umask(022);
if (!function_exists('imagewebp')) { echo "nogd"; exit; }
if (!is_dir($out) && !mkdir($out, 0755)) { echo "nodir"; exit; }
$walk = function ($dir) { return new RecursiveIteratorIterator(new RecursiveCallbackFilterIterator(
	new RecursiveDirectoryIterator($dir, FilesystemIterator::SKIP_DOTS),
	function ($f) { return !$f->isLink() && $f->getFilename()[0] !== '.' && $f->getFilename() !== 'node_modules'; }), RecursiveIteratorIterator::CHILD_FIRST, RecursiveIteratorIterator::CATCH_GET_CHILD); };
foreach ($walk($out) as $f) { // copies of pictures that are gone
	$p = $f->getPathname();
	if ($f->isDir()) { @rmdir($p); continue; }
	if (!is_file($root . substr($p, strlen($out), -5))) unlink($p);
}
$n = $before = $after = $left = 0;
foreach ($walk($root) as $f) {
	if (!$f->isFile() || !preg_match('/\.(jpe?g|png)$/i', $f->getFilename()) || $f->getSize() < 4096) continue;
	$src = $f->getPathname(); $dst = $out . substr($src, strlen($root)) . '.webp'; $none = substr($dst, 0, -5) . '.none';
	$m = $f->getMTime(); $size = $f->getSize();
	if (is_file($dst) && filemtime($dst) === $m) { $n++; $before += $size; $after += filesize($dst); continue; }
	if (is_file($none) && filemtime($none) === $m) continue;
	if (is_file($dst)) unlink($dst); // the picture was changed
	if (time() >= $end) { $left++; continue; }
	if (!is_dir(dirname($dst)) && !mkdir(dirname($dst), 0755, true)) continue;
	touch($none, $m); // a picture that ends this program is not tried again
	$i = getimagesize($src, $app); $head = file_get_contents($src, false, null, 0, 262144);
	$icc = strpos($head, 'ICC_PROFILE') !== false || strpos($head, 'iCCP') !== false;
	if (!$i || $i[0] * $i[1] > 13000000 || $i[0] > 16000 || $i[1] > 16000 || ($i['channels'] ?? 3) === 4 || strpos($head, 'acTL') !== false || ($icc && stripos($head, 'sRGB') === false)) continue;
	$png = $i[2] === IMAGETYPE_PNG;
	if (!$png && $i[2] !== IMAGETYPE_JPEG) continue;
	$im = $png ? imagecreatefrompng($src) : imagecreatefromjpeg($src);
	if (!$im) continue;
	if ($png) { imagepalettetotruecolor($im); imagealphablending($im, false); imagesavealpha($im, true); }
	elseif (function_exists('exif_read_data')) {
		$o = (int)(exif_read_data($src)['Orientation'] ?? 1);
		if ($o > 8 || $o === 2 || $o === 4 || $o === 5 || $o === 7) { imagedestroy($im); continue; }
		if ($turn = [3 => 180, 6 => 270, 8 => 90][$o] ?? 0) $im = imagerotate($im, $turn, 0);
	} elseif (strpos($head, "Exif\0\0") !== false) { imagedestroy($im); continue; } // it may lie on its side
	$tmp = $dst . '.tmp';
	$ok = imagewebp($im, $tmp, $png ? IMG_WEBP_LOSSLESS : 82); imagedestroy($im); clearstatcache();
	if ($ok && filesize($tmp) > 0 && filesize($tmp) < $size * 0.9) {
		touch($tmp, $m); chmod($tmp, 0644); rename($tmp, $dst); unlink($none); $n++; $before += $size; $after += filesize($dst);
	} else { @unlink($tmp); }
}
echo "ok $n $before $after $left";
`

// WebPUse is what the copies of one website bring.
type WebPUse struct {
	On, Fits      bool
	Files, Left   int
	Before, After string
	Saved         int // percent
}

func parseWebP(out string) (u WebPUse, err error) {
	switch {
	case strings.HasPrefix(out, "nogd"):
		return u, errors.New("the picture tools of PHP are missing. Install php-gd")
	case strings.HasPrefix(out, "nodir"):
		return u, errors.New("the folder for the copies could not be made")
	}
	var before, after int64
	if _, err = fmt.Sscanf(out, "ok %d %d %d %d", &u.Files, &before, &after, &u.Left); err != nil {
		return u, errors.New("making smaller pictures did not finish")
	}
	u.Before, u.After = humanSize(before), humanSize(after)
	if before > 0 {
		u.Saved = int(100 - after*100/before)
	}
	return u, nil
}

// makeWebP makes the copies that are missing, for some time at most.
func (a *App) makeWebP(m SiteMeta, limit time.Duration) (WebPUse, error) {
	php := "php" + m.PHPVersion
	// With the lowest priority, so that visitors always come first.
	cmd, cancel, ok := webCommand(limit+2*time.Minute, m.Root, "nice", "-n", "19", php, "-d", "memory_limit=256M", "-d", "opcache.enable_cli=0",
		"-r", webpScript, "--", m.Root, a.webpDir(m.Domain), strconv.Itoa(int(limit.Seconds())))
	defer cancel()
	if !ok {
		return WebPUse{}, errNoWebUser
	}
	out, err := siteOutput(cmd, false)
	u, perr := parseWebP(strings.TrimSpace(string(out)))
	if perr != nil && err != nil {
		perr = fmt.Errorf("%w: %v", perr, err)
	}
	if perr == nil {
		a.cache.set("webp:"+m.Domain, u, 24*time.Hour)
	}
	return u, perr
}

// runWebP goes through the websites that have this on, one after the other. A
// nearly full disk gets no copies.
func (a *App) runWebP() {
	if !atomic.CompareAndSwapInt32(&webpBusy, 0, 1) {
		return
	}
	defer atomic.StoreInt32(&webpBusy, 0)
	for _, s := range a.listSites() {
		m, ok := a.loadSiteMeta(s.Domain)
		if !ok || !m.WebP || !s.Enabled || a.systemStats().DiskPercent > 90 {
			continue
		}
		if _, err := a.makeWebP(m, 4*time.Minute); err != nil {
			log.Printf("%s: smaller pictures: %v", s.Domain, err)
		}
	}
}

func (a *App) webpUse(domain string) WebPUse {
	m, _ := a.loadSiteMeta(domain)
	u := WebPUse{}
	if v, ok := a.cache.get("webp:" + domain); ok && m.WebP {
		u = v.(WebPUse)
	}
	u.On, u.Fits = m.WebP, a.webpFits(m)
	return u
}

// webpTool turns the smaller pictures on and off.
func (a *App) webpTool(r *http.Request, site Site, customer bool, action string) (res toolResult, err error) {
	on := action == "pic-on"
	if !on && action != "pic-off" {
		return res, errUnknownAction
	}
	a.withConfigLock(func() {
		m, ok := a.loadSiteMeta(site.Domain)
		if !ok || customer && !site.Enabled {
			err = errors.New("the website is not available")
			return
		}
		if on && !a.webpFits(m) {
			err = errors.New("this works only for websites that run on Nginx, are in their usual folder and have no Nginx rules of their own for files")
			return
		}
		m.WebP = on
		err = a.applySite(m, a.hasCert(site.Domain), false)
	})
	a.cache.invalidate("webp:" + site.Domain)
	if err != nil {
		return res, a.customerError(err)
	}
	if on {
		go a.runWebP()
		return toolResult{msg: "Smaller pictures are on. hostQ is making them now; until then visitors get the originals."}, nil
	}
	dir := a.webpDir(site.Domain)
	if err := asFileOwner(filepath.Dir(dir), func() { _ = os.RemoveAll(dir) }); err != nil {
		log.Printf("%s: %v", dir, err)
	}
	return toolResult{msg: "Smaller pictures are off, and the copies were deleted. Your originals were never changed."}, nil
}

const webpTemplates = `
{{define "webpcard"}}{{$u := .Use}}<div class="card"><h3>Smaller pictures (WebP) {{if $u.On}}<span class="badge ok">{{icon "check"}} on</span>{{else}}<span class="badge">off</span>{{end}}</h3>
  <p class="muted">Makes smaller copies of JPG and PNG pictures, so that pages load faster, above all on phones. Your originals stay as they are. New pictures follow within ten minutes.</p>
  {{if $u.On}}{{if $u.Files}}<p>{{$u.Files}} pictures: {{$u.Before}} became {{$u.After}}, {{$u.Saved}}% less.{{if $u.Left}} {{$u.Left}} more are waiting.{{end}}</p>{{else}}<p>The numbers appear after the next round, within ten minutes.</p>{{end}}{{end}}
  {{if .CF}}<p class="muted">Visitors who come through Cloudflare get the originals, because Cloudflare would mix up the two kinds.</p>{{end}}
  {{if $u.Fits}}<form method="post" action="/site-tool" data-busy="Working…"><input type="hidden" name="domain" value="{{.D}}">{{if $u.On}}<button class="btn" name="action" value="pic-off">Turn off</button>{{else}}<button class="btn primary" name="action" value="pic-on">{{icon "check"}} Turn on</button>{{end}}</form>
  {{else}}<p class="muted">This works only for websites that run on Nginx, are in their usual folder and have no Nginx rules of their own for files.</p>{{end}}</div>{{end}}
`
