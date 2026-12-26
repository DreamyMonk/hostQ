package panel

import (
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Protections against the usual ways into a website. They cost no measurable
// time, because each is one more rule for Nginx or one more line for PHP.

// ---- Password guessing -------------------------------------------------------

var loginLimitPath = "/etc/nginx/conf.d/hostq-login-limit.conf"

// A key that is empty is not counted, so only sent logins are. The WordPress app
// and Jetpack use xmlrpc.php much more often than people sign in.
const loginLimitConf = `# hostQ managed. Slows down password guessing, see guard.go.
map $request_method:$uri $hostq_login { default ""; "~*^POST:.*/wp-login\.php$" $binary_remote_addr; }
map $request_method:$uri $hostq_xmlrpc { default ""; "~*^POST:.*/xmlrpc\.php$" $binary_remote_addr; }
limit_req_zone $hostq_login zone=HOSTQ_LOGIN:2m rate=6r/m;
limit_req_zone $hostq_xmlrpc zone=HOSTQ_XMLRPC:2m rate=60r/m;
`

// loginRules allow ten logins at once and then one every ten seconds, for each
// address of a visitor.
const loginRules = `    limit_req zone=HOSTQ_LOGIN burst=9 nodelay;
    limit_req zone=HOSTQ_XMLRPC burst=30 nodelay;
    limit_req_status 429;
`

func ensureLoginLimit() {
	if err := ensureNginxPart(loginLimitPath, loginLimitConf); err != nil {
		log.Printf("limit for logins: %v", err)
	}
}

// ensureNginxPart writes a file of settings for all websites. If Nginx does not
// accept it, the old one comes back.
func ensureNginxPart(path, text string) error {
	old, err := os.ReadFile(path)
	if err == nil && string(old) == text || !fileExists(filepath.Dir(path)) {
		return nil
	}
	had := err == nil
	if err := writeFileAtomic(path, []byte(text), 0644); err != nil {
		return err
	}
	if err := testAndReloadNginx(); err != nil {
		if had {
			_ = writeFileAtomic(path, old, 0644)
		} else {
			_ = os.Remove(path)
		}
		return err
	}
	return nil
}

// ---- Programs in folders for uploads -------------------------------------------

// guardRules are the lines for the server block of a website.
func guardRules(m SiteMeta, web WebRules, extra string) string {
	rules := ""
	if !web.UploadPHP || m.Locked {
		folders := `uploads|files|blogs\.dir`
		if m.Locked { // everything that PHP may write to
			folders = openFolders
		}
		start := `(?:/wp-content/(?:` + folders + `)/`
		if filepath.Base(m.Root) == "public" { // Laravel
			start += `|^/storage/`
		}
		rules += "    location ~* \"" + start + `).*\.(?:php[0-9]?|phtml|phar)(?:/|$)" { deny all; }` + "\n"
	}
	if !web.FreeLogins && fileExists(loginLimitPath) && !strings.Contains(extra, "limit_req_status") {
		rules += loginRules
	}
	return rules
}

// guardApache keeps a file .htaccess in the folder for uploads from making
// programs out of pictures. Rules about who may open files still work there.
func guardApache(conf, wp string) string {
	if wp == "" || strings.ContainsAny(wp, "\"\r\n") {
		return conf
	}
	return strings.Replace(conf, "    <FilesMatch \\.php$>", `    <Directory "`+filepath.ToSlash(wp)+`/wp-content/uploads">
        AllowOverride AuthConfig Limit Indexes Nonfatal=Override
    </Directory>

    <FilesMatch \.php$>`, 1)
}

// ---- Starting other programs -----------------------------------------------------

// noProgramsLine is for the PHP pool of a website. Scheduled tasks, WP-CLI and
// mail() are not touched by it.
const noProgramsLine = "php_admin_value[disable_functions] = exec,shell_exec,system,passthru,proc_open,popen,pcntl_exec,dl\n"

// setPrograms decides whether the PHP of a website may start other programs. The
// caller holds the configuration lock.
func (a *App) setPrograms(site Site, blocked bool) error {
	m, ok := a.siteMetaOf(site.Domain)
	if !ok {
		return errors.New("the website was not found")
	}
	if m.User == "" {
		return errors.New("the website needs its own user first")
	}
	m.NoPrograms = blocked
	return a.applySite(m, a.hasCert(site.Domain), false)
}

// ---- The page --------------------------------------------------------------------

type GuardUse struct{ Own, WP, Locked, NoPrograms bool }

func (a *App) guardUse(site Site) GuardUse {
	m, _ := a.loadSiteMeta(site.Domain)
	_, wp := a.siteWP(site)
	return GuardUse{Own: m.User != "", WP: wp, Locked: m.Locked, NoPrograms: m.NoPrograms}
}

func (a *App) guardTool(r *http.Request, site Site, customer bool, action string) (res toolResult, err error) {
	a.withConfigLock(func() {
		a.cache.invalidate("sites")
		now, ok := a.findSite(site.Domain) // changed while this request waited
		if !ok || customer && !now.Enabled {
			err = errors.New("the website is not available")
			return
		}
		switch action {
		case "guard-lock":
			res.msg, err = "The code is locked. Update plugins and themes in hostQ; automatic updates go on.", a.setLock(now, true)
		case "guard-unlock":
			res.msg, err = "The code is unlocked. WordPress can change its files again.", a.setLock(now, false)
		case "guard-programs-off":
			res.msg, err = "This website can no longer start other programs.", a.setPrograms(now, true)
		case "guard-programs-on":
			res.msg, err = "This website can start other programs again.", a.setPrograms(now, false)
		default:
			err = errUnknownAction
		}
	})
	a.cache.invalidate("sites")
	if err != nil && customer {
		err = a.customerError(err)
	}
	return res, err
}

const guardTemplates = `
{{define "guardcard"}}{{$g := .Guard}}{{$d := .Site.Domain}}<div class="card"><h3>If somebody breaks in</h3>
  {{if not $g.Own}}<p class="muted">These two need a user of its own for the website. {{if .Customer}}Ask your administrator to turn that on.{{else}}Turn that on below.{{end}}</p>
  {{else}}<form method="post" action="/site-tool" data-busy="Working…" data-hint="Large websites take a minute."><input type="hidden" name="domain" value="{{$d}}">
  <p><b>Lock code</b> <span class="badge{{if $g.Locked}} ok{{end}}">{{if $g.Locked}}{{icon "check"}} on{{else}}off{{end}}</span><br>
    <span class="muted">The website can then only save uploads and stored pages. Somebody who breaks in through it cannot change WordPress, plugins or themes. Updates in hostQ, automatic updates and SFTP still work. Inside WordPress, plugins and themes cannot be installed or edited while it is on.</span></p>
  {{if not $g.WP}}<p class="muted">Only a website with WordPress can be locked.</p>
  {{else if $g.Locked}}<button class="btn" name="action" value="guard-unlock" data-confirm="Unlock the code of {{$d}}? WordPress can then change its own files again.">Unlock</button>
  {{else}}<button class="btn primary" name="action" value="guard-lock" data-confirm="Lock the code of {{$d}}? Programs that this website is running are stopped, and SFTP connections have to sign in again.">{{icon "lock"}} Lock code</button>{{end}}
  <hr class="sep"><p><b>Starting other programs</b> <span class="badge{{if $g.NoPrograms}} ok{{end}}">{{if $g.NoPrograms}}{{icon "check"}} blocked{{else}}allowed{{end}}</span><br>
    <span class="muted">Hackers use this to go further. Few websites need it, for example some plugins for backups, videos or PDF files. Scheduled tasks and mail are not affected.</span></p>
  {{if $g.NoPrograms}}<button class="btn" name="action" value="guard-programs-on">Allow</button>{{else}}<button class="btn primary" name="action" value="guard-programs-off">Block</button>{{end}}</form>{{end}}</div>{{end}}
`
