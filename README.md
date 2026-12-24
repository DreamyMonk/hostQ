# hostQ

<!-- Screenshot or demo GIF goes here, for example: ![hostQ](docs/demo.gif) -->

A lightweight, single-binary Go panel for a VPS with 1 vCPU and 1 GB of RAM.
Manage websites, databases, HTTPS, PHP, files, WordPress and backups from the
browser, and let **Site Doctor** find and fix the usual WordPress and PHP
problems.

> **Beta.** hostQ runs as root and has not been audited by anyone outside the
> project. Try it on a fresh server first, keep backups somewhere else, and do
> not put anything on it yet that you cannot afford to lose.

**No telemetry.** hostQ sends nothing about you, your server or your websites to
anybody, and does not look for updates unless you ask it to. The details are in
[SECURITY.md](SECURITY.md).

It does not do email hosting, billing, Docker, Node.js apps or several servers.

**Current release:** `v0.16.0` · [Release notes](https://github.com/DreamyMonk/hostQ/releases)

- [Requirements](#requirements)
- [Install](#install)
- [Apache with Nginx](#apache-with-nginx)
- [MariaDB](#mariadb)
- [Updating hostQ](#updating-hostq)
- [Security updates](#security-updates)
- [Firewall](#firewall)
- [Logs and graphs](#logs-and-graphs)
- [Site Doctor](#site-doctor)
- [Backups](#backups)
- [Benchmarks](#benchmarks)
- [Commands](#commands)
- [Troubleshooting](#troubleshooting)
- [Development](#development)
- [Licence](#licence)

## Requirements

A **fresh** VPS with root access, 1 vCPU, 1 GB RAM and 10 GB disk or more.

| Operating system | Status | PHP versions |
|---|---|---|
| **Ubuntu 26.04 LTS** | Supported, new in v0.15.1 | 8.2, 8.3, 8.4, 8.5 |
| **Ubuntu 24.04 LTS** | Supported, recommended | 8.2, 8.3, 8.4, 8.5 |
| **Ubuntu 22.04 LTS** | Supported | 8.2, 8.3, 8.4, 8.5 |
| **Debian 12** | Supported | 8.2, 8.3, 8.4, 8.5 |

Other releases, including Debian 13, have not been tested.

## Install

Choose the guide that fits you. Both have two steps: install, then set up.

| Guide | For whom |
|---|---|
| **[Simple guide](docs/GUIDE-SIMPLE.md)** | You have never used a server before |
| **[Technical guide](docs/GUIDE-TECHNICAL.md)** | You know Linux and want the options and hardening steps |

In short, as root on a fresh server:

```bash
apt-get update && apt-get install -y git
git clone --branch beta --depth 1 https://github.com/DreamyMonk/hostQ.git /opt/hostq
cd /opt/hostq && bash install.sh
```

This installs the beta. For the last release, use `--branch v0.16.0`.

## Apache with Nginx

Nginx always stays in front and handles ports 80 and 443, HTTPS and the panel.
Apache is optional. It runs privately on `127.0.0.1:8080` and serves only the
sites you switch to it.

```text
Visitor ──> Nginx :80/:443 ──┬──> PHP-FPM                              (default)
                             └──> Apache 127.0.0.1:8080 ──> PHP-FPM    (.htaccess sites)
```

| Use Nginx only | Use Nginx + Apache |
|---|---|
| WordPress, Laravel, static sites, new projects | Apps that depend on `.htaccess` rules |
| Fastest, least memory | Easiest move from cPanel or shared hosting |

### Turn it on

**1. Install Apache.** Skip this if you installed with `HOSTQ_WITH_APACHE=true`.
Either open **Services** in the panel and install
**Apache (hybrid backend)**, or run:

```bash
sudo hostq install-apache
```

Do not use `apt install apache2` on its own: Apache would then claim port 80 and
compete with Nginx.

**2. Switch a site.** Open the site, go to **Advanced > Web server**, find **Web server
backend**, and click **Switch to Apache (.htaccess)**. If anything fails, hostQ
puts the site back on Nginx and shows the reason.

**3. Check it.**

```bash
sudo ss -ltnp | grep -E ':80 |:443 |:8080 '
```

Nginx should be on 80 and 443, and Apache on `127.0.0.1:8080` only.

To go back, use **Switch to Nginx (php-fpm)** in the same place.

### What changes in Apache mode

These Nginx features do not apply to a site while it runs through Apache:
FastCGI cache, custom Nginx rules, and per-site PHP overrides.

## MariaDB

New installs get **MariaDB 12.3**, the current long-term support series,
maintained until June 2029. If MariaDB has no build for your OS, the installer
uses the version your OS ships.

Fixes within 12.3 arrive with normal system updates:

```bash
sudo apt-get update && sudo apt-get upgrade
```

### Move an existing server to 12.3

Neither hostQ updates nor re-running the installer will change your database
version. When you are ready:

1. **Take a VPS snapshot** at your hosting provider. A major database upgrade
   cannot be undone in place, and a snapshot is the simplest way back.
2. Pick a quiet time. Sites that use a database go offline for a few minutes.
3. Run:

   ```bash
   sudo hostq upgrade-mariadb
   ```

It asks before it starts, then saves and checks a full dump in
`/var/backups/hostq/mariadb/`. It stops without changing anything if the dump is
incomplete, disk space is short, or apt would remove unrelated packages.

## Updating hostQ

hostQ **never updates itself**. You decide when.

**In the panel:** open **Updates** and press **Update to vX.Y.Z**. The panel is
locked and shows the progress until it is done. Your websites stay online.

Every published GitHub release above your version counts as one update, and the
newest includes all the others. Drafts, pre-releases and plain commits to `main`
do not count. The panel asks GitHub for the list only when you press **Check for
updates**. If you turn on **Tell me about new versions**, it also looks while
somebody uses the panel, at most every six hours. It never installs by itself.

The new version is built before anything is replaced. If the build fails, nothing
changes. If the new version does not start, the previous one is put back.

**From the console** (needed once to get from v0.15.2 or older to a version with
the button):

```bash
sudo hostq-update            # latest GitHub release
sudo hostq-update v0.16.0    # a specific release
```

It asks first and saves the old version to
`/var/backups/hostq/panel-<timestamp>.tar.gz`. Your sites, databases and login
live outside `/opt/hostq` and are not touched.

After updating from v0.15.0 or older, run this once. It refreshes the site
configs and turns on the per-site error logs:

```bash
sudo hostq doctor && sudo hostq rebuild
```

### Roll back

```bash
sudo systemctl stop hostq-panel
sudo mv /opt/hostq /opt/hostq.old && sudo mkdir /opt/hostq
sudo tar -xzf /var/backups/hostq/panel-<timestamp>.tar.gz -C /opt/hostq
cd /opt/hostq && sudo go build -trimpath -ldflags="-s -w" -o /usr/local/bin/hostq-panel .
sudo systemctl start hostq-panel
```

## Security updates

**Security Updates** in the panel compares your Nginx, PHP and OpenSSL versions
with known fixes and flags risky settings. Nothing is installed until you click
**Apply**, or run:

```bash
sudo hostq security          # check only
sudo hostq security-update   # install the fixes and harden settings
```

See [SECURITY_PRODUCTION.md](SECURITY_PRODUCTION.md) for the production checklist.

## Firewall

Open **Firewall** in the panel to turn the UFW firewall on or off, open a port
(for everyone or one IP address), block an IP address, or remove a rule. hostQ
refuses to remove the last rule for SSH, ports 80 and 443, or the panel port you
are using. The same page lists and unbans addresses blocked by Fail2ban.

If your hosting provider has its own firewall, open the port there too.

## Logs and graphs

- **Site > Logs** follows the access and error logs live, with a filter.
- **Site > Logs > Usage** graphs requests, traffic, failed requests and disk space.
- **Monitoring** graphs processor, memory, load and disk for the whole server, and
  lists its details: system, processor, addresses and software versions.

Graphs cover the last hour, 24 hours, 7 days or 30 days, and start recording
when the panel starts. Sites share PHP workers, so processor and memory use are
only measured for the whole server.

## Customers

Open **Customers** in the panel to give somebody a login for their own websites.
hostQ makes the password and shows it once. They sign in on the same page as you.

| A customer can | A customer cannot |
|---|---|
| See status, visitors, usage and logs | See other websites or anything about the server |
| Install HTTPS, turn page caching on or off, clear the cache | Open files, databases or WordPress tools |
| Make a backup, change their own password | Restore, download or delete backups, or delete a website |

Files, databases and WordPress stay with the administrator for now.

### Separate websites

All websites share the Linux user `www-data` at first, so a hacked one can read
the files of the others. **Advanced > Web server > Give it its own user** gives a
website its own user and its own PHP workers, which only run while somebody
visits. Separate every website that you want to protect. This is new in the
beta, so make a backup first. You can go back in the same place.

## Site Doctor

Open a site and choose **Site Doctor > Check this website**. It looks for a site
that does not answer, redirect loops, database errors, PHP errors, plugins that
crash, a stuck maintenance page, wrong addresses, broken permalinks, small upload
limits, wrong file owners and a full disk. It explains what it found and offers a
button for each fix. Checking changes nothing, and no fix runs without you.

## Backups

Each site can be backed up by hand or on a daily, weekly or monthly schedule,
and restored in full, files only, or database only. Backups are stored in
`/var/backups/hostq/sites/`.

To keep copies off the server, open **Backup Storage**, add a destination, then
choose it on the site's **Backups** tab.

A backup holds the site's files, including hidden ones such as `.env`, and all
databases that belong to it. If a database cannot be saved, the backup fails
instead of looking complete. A Laravel site is saved with the whole app, not
only its `public` folder.

| Destination | What you need |
|---|---|
| Amazon S3 (or Wasabi, Backblaze B2) | Access key, secret key, bucket |
| Cloudflare R2 | Account ID, R2 API token keys, bucket |
| Google Drive | Token from `rclone authorize "drive"` |
| OneDrive | Token from `rclone authorize "onedrive"` |

Run the `rclone authorize` command on your own computer, sign in, and paste the
token it prints into hostQ.

## Benchmarks

Not measured yet. The commands are in [Performance and memory](docs/PERFORMANCE.md),
so that you can repeat them on your own server. Planned for a fresh VPS with 1 vCPU and
1 GB of RAM:

| Measurement | Command | Result |
|---|---|---|
| Memory with the panel idle | `free -m` | to be measured |
| Memory with one WordPress site | `free -m` | to be measured |
| WordPress front page, page cache off | `k6 run --vus 20 --duration 60s front.js` | to be measured |
| WordPress front page, page cache on | `k6 run --vus 20 --duration 60s front.js` | to be measured |

```js
// front.js
import http from 'k6/http';
export default function () { http.get('https://your-test-site.example/'); }
```

## Commands

| Command | What it does |
|---|---|
| `hostq status` | Health of Nginx, PHP, SSL and sites |
| `hostq validate` | Test the configs without changing anything |
| `sudo hostq doctor` | Restore broken Nginx configs, free port 80, start Nginx |
| `sudo hostq repair` | Rebuild site configs, using backups where needed |
| `sudo hostq rebuild` | Regenerate every site config |
| `sudo hostq backup` | Save the current site configs |
| `sudo hostq restore [domain]` | Return to a saved site config |
| `hostq deploy-log` | Show recent config changes |
| `sudo hostq security` | Check Nginx, PHP and OpenSSL for known problems |
| `sudo hostq security-update` | Install those security fixes |
| `sudo hostq install-apache` | Add Apache behind Nginx |
| `sudo hostq tune` | Size PHP, MariaDB, Nginx and Redis for this server's memory. `--check` only shows the plan, `--undo` goes back. [More](docs/PERFORMANCE.md) |
| `sudo hostq add-swap [MB]` | Create a swap file (2048 MB) if the server has none. The panel has a button for this too, on Home and Monitoring |
| `sudo hostq upgrade-mariadb` | Move to MariaDB 12.3 LTS |
| `sudo hostq reset-password` | Print a new panel password if you forgot it |
| `sudo hostq 2fa-off` | Turn off two-step login if you lost your phone |
| `sudo hostq fingerprint` | Print the fingerprint of the setup certificate |
| `sudo hostq allowlist-off` | Turn off the admin IP allowlist if it locks you out |
| `sudo hostq pma-repair` | Fix phpMyAdmin storage and login errors |
| `sudo hostq-update [version]` | Update hostQ |
| `hostq version` | Show the installed version |

## Troubleshooting

For a problem with one website, start with its **Site Doctor**. For a problem with
the panel, **Help & Diagnostics** makes an anonymous report that you can paste
into a [GitHub issue](https://github.com/DreamyMonk/hostQ/issues).

**The panel or sites do not open**

```bash
sudo hostq doctor
sudo systemctl status hostq-panel --no-pager
sudo journalctl -u hostq-panel -n 50
```

**Something else is using port 80**

```bash
sudo ss -ltnp | grep ':80 '
```

If it is Apache, `sudo hostq doctor` moves it behind Nginx.

**phpMyAdmin says "configuration storage is not completely configured"**

```bash
sudo hostq pma-repair
```

**Cloudflare error 521 or a redirect loop.** Issue the certificate in the site's
**Domains & SSL** tab with the DNS record set to *DNS only*. Then turn the proxy back on
and set Cloudflare's SSL mode to **Full (strict)**.

## Development

```bash
export HOSTQ_ADDR=127.0.0.1:8090 HOSTQ_DATA_DIR=./.devdata \
       WEB_ROOT=./.devweb HOSTQ_NGINX_AVAILABLE=./.devnginx
go run . init-admin
go run .
```

Checks to run before every release:

```bash
go vet ./...
go test ./...
GOOS=linux go build .
```

The panel is one flat Go package, with files grouped by feature:

| Area | Files |
|---|---|
| Start-up, login | `main.go`, `auth.go`, `sessionkey.go`, `account.go`, `adminallow.go`, `loginlimit.go`, `twostep.go`, `origin.go`, `nonce.go`, `paneltls.go`, `secretnote.go`, `audit.go` |
| Customers | `customers.go`, `customers_ui.go` |
| Websites | `sites.go`, `blanksite.go`, `assets/blank-site.html`, `sitemeta.go`, `sitenames.go`, `aliases.go`, `apache.go`, `ssl.go`, `sslresult.go`, `files.go`, `sitefiles.go`, `siteuser_*.go`, `separate.go`, `sitecare.go`, `analytics.go` |
| Site Doctor | `sitedoctor.go`, `sitedoctor_ui.go` |
| Config safety | `nginxsafe.go`, `configstore.go`, `deploylog.go`, `maintenance.go`, `lock_*.go` |
| Databases | `databases.go`, `sitedb.go`, `dblink.go`, `creds.go`, `mariadb.go`, `pma.go` |
| PHP and apps | `php.go`, `phpdefault.go`, `phpext.go`, `phpini.go`, `wordpress.go`, `laravel.go`, `malfix.go` |
| Backups | `backups.go`, `sitebackup.go`, `offsite.go`, `backupstorage.go`, `cron.go` |
| Security | `stackcheck.go`, `secupdates.go`, `security.go`, `scanner.go`, `fail2ban.go`, `ufw.go` |
| Server | `services.go`, `packages.go`, `redis.go`, `serverinfo.go`, `stats*.go`, `metrics.go`, `sitelogs.go`, `diagnostics.go`, `diagnostics_ui.go` |
| Interface | `ui_style.go` (all styles and tool icons), `ui_templates.go`, `monitor_ui.go`, `feedback_ui.go`, `jobs.go`, `types.go`, `gzip.go`, `cache.go` |
| Swap | `swap.go` |
| Updates | `panelupdate.go`, `update_ui.go`, `version.go` |
| Scripts | `install.sh`, `scripts/hostq-update.sh`, `scripts/hostq-mariadb.sh`, `scripts/hostq-swap.sh` |

To provision servers with Terraform and Ansible, see [infra/README.md](infra/README.md).

To release, push a `vX.Y.Z` tag **and** publish a GitHub release for it.
For a release, raise `panelVersion` in `version.go` and the version in this file.
`hostq-update` follows the latest release, not the latest tag.

## Licence

hostQ is free software under the [GNU Affero General Public License v3.0](LICENSE).
You may use, change and share it. If you offer a changed version to others over a
network, you must offer them its source code too. There is no warranty.

The interface icons are from [Lucide](https://lucide.dev) (ISC licence).
