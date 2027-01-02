# How the code is organised

hostQ is one Go program without a build step for its pages. It runs as one service
behind Nginx.

```
main.go, version.go   the start of the program, and its version
internal/panel        the panel: every page, button and command
internal/ui           what people see: pages (HTML), styles, scripts and icons
internal/...          parts that know nothing about the panel
assets                files that hostQ puts on websites
scripts, install.sh   installing, updating, and tools for developers
infra                 Terraform and Ansible, to set up servers
docs                  guides, and this file
```

`scripts/get.sh` is what people run on a new server; it is published as
`install.sh` on the website of the demo. It starts the `install.sh` of the release.
`BINARIES`, `RELEASE` and `RELEASE.sig` are made by `scripts/sign-release.sh`.

`main.go`, `version.go`, `install.sh` and the names in `scripts/` have to stay where
they are: installed panels look for them when they update.

## Where do I look?

| I want to change | Go to |
|---|---|
| A page or its text | `internal/ui/templates/` |
| Colours, spacing, icons | `internal/ui/static/panel.css`, `internal/ui/icons.go` |
| The menu | `internal/panel/nav.go` |
| How a page opens without loading everything again | `internal/ui/static/go.js` |
| Which address leads to which function | `internal/panel/routes.go` |
| A command such as `hostq rebuild` | `internal/panel/commands.go` |
| The Nginx settings of a website | `internal/panel/sites.go` |
| What the server needs before hostQ runs | `install.sh` |

A page usually has two halves: the function in `internal/panel` that collects what it
shows, and the template with the same subject in `internal/ui/templates`. The folder
names there follow the menu: `sites` (the list), `site` (one website), `server`,
`customer`, and `parts` for what several pages share.

## The packages

None of them may use `internal/panel`. Go refuses to build it otherwise.

| Package | What it does |
|---|---|
| `system` | Small tools for files and commands. Everything else builds on it |
| `distro` | What differs between Linux systems: names of services, users and folders. Nothing else writes them down |
| `siteuser` | File work with the rights of a website. **All work inside a website goes through this**, because hostQ is root and a website can swap a folder for a link at any moment |
| `nginxrules` | Checks the Nginx rules that customers write |
| `web` | Compression, the visitor's real address, and the limit of sign-in attempts |
| `totp` | The codes of two-step login |
| `certs` | Reads what Certbot says, and explains it |
| `cloudflare` | Talks to Cloudflare |
| `remote` | The places for backups outside the server |
| `oldserver` | Reads websites from another server, for a move. It never changes anything there |
| `phpmyadmin` | Passes requests on to phpMyAdmin |
| `stack` | Known security holes in versions of Nginx and PHP |
| `tuner` | Calculates the memory for PHP, MariaDB, Nginx and Redis |
| `ui` | Pages, styles, scripts and icons |

## internal/panel

This is still by far the largest package. Its functions share the settings, the list
of websites and the lock that keeps two changes apart (`App` in `types.go`), so cutting
it up by subject would only spread that over many places. A part becomes a package of
its own when it can work without `App`.

| Subject | Files |
|---|---|
| Start, commands, addresses | `run.go`, `commands.go`, `routes.go`, `version.go`, `types.go`, `front*.go`, `watchdog.go`, `lock_*.go`, `prio_*.go` |
| Signing in | `auth.go`, `sessionkey.go`, `account.go`, `adminallow.go`, `twostep.go`, `ownaddress.go`, `paneltls.go`, `secretnote.go` |
| Pages in general | `pages.go`, `nav.go`, `jobs.go`, `cache.go`, `activity.go`, `audit.go`, `welcome.go`, `slides.go` |
| Websites | `sites.go`, `blanksite.go`, `visitorpages.go`, `sitemeta.go`, `sitenames.go`, `aliases.go`, `apache.go`, `apacherocky.go`, `siteapache.go`, `webrules.go`, `ssl.go`, `certrequest.go`, `sitetrash.go`, `pagestore.go`, `sitelogs.go`, `analytics.go`, `sitetools.go`, `sitecare.go`, `sitepicture.go` |
| The type of a website (WordPress, PHP, static, Node.js, Python) and which pages it has | `sitetypes.go`, `nav.go` |
| One file with the settings of all websites, and back | `settingsfile.go`; it uses the checks of `movingcopy.go` |
| Code from a Git repository (the page Git) | `gitdeploy.go`; Git and all commands run as the user of the website, the deploy key stays with root |
| Websites that are an app in Node.js or Python | `siteapps.go` (the service, its port, Nginx), `apptab.go` (the page App settings), `appruntimes.go` (installing Node.js and Python) |
| Files of websites | `files.go`, `sitefiles.go`, `fileusers.go` |
| Moving websites from another server | `moving.go`, `movingcopy.go`, `movingpage.go` |
| Taking hostQ off a server | `uninstall.go` |
| Keeping websites apart and safe | `separate.go`, `separatenew.go`, `guard.go`, `codelock.go`, `attackfilter.go`, `attackwave.go`, `attackspage.go`, `modsecurity.go`, `wafapache.go` |
| Speed | `smartcache.go`, `cachehint.go`, `wpspeed.go`, `cachefill.go`, `adverts.go`, `staticzip.go`, `webp.go`, `redis.go`, `siteredis.go`, `keystore.go`, `tuneapply.go`, `tuner_ui.go`, `phplimits.go`, `swap.go` |
| Nginx settings without accidents | `nginxsafe.go`, `configstore.go`, `deploylog.go`, `maintenance.go` |
| PHP, WordPress, Laravel | `php.go`, `phpdefault.go`, `phpservice.go`, `uploadlimit.go`, `phpext.go`, `phppolicy.go`, `phpextrocky.go`, `phpini.go`, `wordpress.go`, `sitewp.go`, `wpcron.go`, `malfix.go`, `laravel.go` |
| WordPress: safe updates and test copies | `wpupdate.go`, `testcopy.go`, `copytree.go`, `ownlook.go` (how hostQ gets into a closed website) |
| Databases | `databases.go`, `sitedb.go`, `dblink.go`, `creds.go`, `mariadb.go`, `pma.go`, `pmauser.go` |
| Backups, scheduled tasks | `backups.go`, `sitebackup.go`, `backupkeep.go`, `backupstorage.go`, `offsite.go`, `rclone.go`, `cron.go` |
| Customers | `customers.go`, `managers.go`, `customertools.go`, `customersite.go`, `limits.go` |
| Cloudflare | `cloudflare.go`, `cloudflaredns.go`, `realip.go`, `tunnel.go` (websites without open ports) |
| Doctors and alerts | `sitedoctor.go`, `serverdoctor.go`, `alerts.go`, `crashes.go`, `diagnostics.go` |
| Security of the server | `stackcheck.go`, `secupdates.go`, `security.go`, `scanner.go`, `fail2ban.go`, `ufw.go`, `firewalld.go` |
| The server | `services.go`, `packages.go`, `serverinfo.go`, `stats*.go`, `metrics.go`, `logcap.go` |
| Updating hostQ | `panelupdate.go` |

`structure_test.go` fails when a file is missing here.

## Tests

Tests are next to the code. `go test ./...` runs them on any computer. A few need
Linux and are skipped elsewhere.

`scripts/demo` records the pages of a running panel as plain files. Recording before and
after a large change shows whether any page became different.
