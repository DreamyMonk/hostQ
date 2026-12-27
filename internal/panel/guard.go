package panel

import (
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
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
	if err == nil && string(old) == text || !system.FileExists(filepath.Dir(path)) {
		return nil
	}
	had := err == nil
	if err := system.WriteFileAtomic(path, []byte(text), 0644); err != nil {
		return err
	}
	if err := testAndReloadNginx(); err != nil {
		if had {
			_ = system.WriteFileAtomic(path, old, 0644)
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
			folders = siteuser.OpenFolders
		}
		start := `(?:/wp-content/(?:` + folders + `)/`
		if filepath.Base(m.Root) == "public" { // Laravel
			start += `|^/storage/`
		}
		rules += "    location ~* \"" + start + `).*\.(?:php[0-9]?|phtml|phar)(?:/|$)" { deny all; }` + "\n"
	}
	if !web.FreeLogins && system.FileExists(loginLimitPath) && !strings.Contains(extra, "limit_req_status") {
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
