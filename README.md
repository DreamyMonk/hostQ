<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/logo-dark.svg">
  <img src="docs/logo.svg" alt="hostQ" width="360">
</picture>

A lightweight, single-binary Go panel for a VPS with 1 vCPU and 1 GB of RAM.
Manage websites, databases, HTTPS, PHP, files, WordPress and backups from the
browser, let **Server Doctor** keep the server running, and let **Site Doctor**
find and fix the usual WordPress and PHP problems.

<a href="https://dreamymonk.github.io/hostQ/">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/demo-dark.jpg">
    <img src="docs/images/demo-light.jpg" alt="The overview of a website in hostQ. Opens the demo">
  </picture>
</a>

**[Watch the demo on YouTube](https://youtu.be/JnZ47gNky7w)** (2:32, shows v0.20.1 with its older look)

> **Beta.** The part of hostQ that faces the internet does not run as root. Start on a fresh
> server and keep backups in another place. What is checked, and what is not, is under
> [Security audit](#security-audit).

**No telemetry.** hostQ sends nothing about you, your server or your websites to
anybody, and does not look for updates unless you ask it to. The details are in
[SECURITY.md](SECURITY.md).

**[Look around in the demo](https://dreamymonk.github.io/hostQ/)**: recorded pages of the real panel, as
administrator and as customer. Nothing to install, and nothing you press changes anything.

It does not do email hosting, billing, Docker or several servers. Email is left
out on purpose: a mail server needs more memory than a 1 GB server can spare, and daily care
so that other providers accept its messages. A mail service does that better.

**Current release:** `v0.28.0` (beta) · [Release notes](https://github.com/DreamyMonk/hostQ/releases)

- [Requirements](#requirements)
- [What it does](#what-it-does)
- [Screenshots](#screenshots)
- [Install](#install)
- [Apache with Nginx](#apache-with-nginx)
- [Node.js and Python apps](#nodejs-and-python-apps)
- [Code from a Git repository](#code-from-a-git-repository)
- [MariaDB](#mariadb)
- [Updating hostQ](#updating-hostq)
- [Security audit](#security-audit)
- [Security setup](#security-setup)
- [Security updates](#security-updates)
- [Firewall](#firewall)
- [Logs and graphs](#logs-and-graphs)
- [Customers](#customers)
- [Protection against hackers](#protection-against-hackers)
- [SFTP and FTP](#sftp-and-ftp)
- [Server Doctor](#server-doctor)
- [Alerts](#alerts)
- [Site Doctor](#site-doctor)
- [Cloudflare](#cloudflare)
- [Backups](#backups)
- [Moving websites to a new server](#moving-websites-to-a-new-server)
- [Benchmarks](#benchmarks)
- [Commands](#commands)
- [Troubleshooting](#troubleshooting)
- [Development](#development)
- [Licence](#licence)

## What it does

| Part | What you get |
|---|---|
| Websites | WordPress, Laravel or your own files, with free HTTPS, databases, PHP version, files, scheduled tasks and logs for each website |
| WordPress | Updates that go back by themselves when they break the website, and test copies that you can put live |
| Speed | A page cache for WordPress that clears only what changed, smaller pictures (WebP), and memory tuning for small servers |
| Apache | Optional, behind Nginx, for websites that need `.htaccess`. Each of them has its own |
| Moving | Fetches websites from another server with hostQ, CloudPanel or ISPConfig. The old server is only read |
| Node.js and Python | Optional, for websites that are an app |
| Git | Optional, for websites whose code is in a repository |
| ModSecurity | Optional, with a list of what it found and a button to allow it |
| Redis | For websites that need it, each with its own that no other website can open. Off until you turn it on |
| Protection | A Linux user for every website, no programs in uploads, limits on password guessing, and **Lock code** for WordPress |
| Attack filter | Refuses harmful requests, blocks addresses that keep trying, and checks new visitors when a website gets too many at once. Off until you turn it on |
| Security setup | Nine steps with what is already done on your server |
| Server Doctor | Repairs the server by itself, asks first, or is off: crashed services, a mistake in the settings of one website, a full disk. If the panel itself freezes, systemd starts it again after five minutes |
| Alerts | A message by Telegram or email when something needs you. Off until you set it up |
| Site Doctor | Finds the usual WordPress and PHP problems and offers a button for each fix |
| Customers | Logins for their own websites, with limits for disk space, traffic and number of websites |
| Backups | On a schedule, with copies to S3, Cloudflare R2, Google Drive or OneDrive. After a restore, hostQ names the files that were not in the backup |
| Settings in one file | Export all websites and customers, and make them again on another server |
| phpMyAdmin | Only inside the panel, with its own Linux user, and signed in with one click |
| Signed releases | The one-line install and updates accept only what was signed with a key that is not on GitHub |
| Cloudflare | DNS, HTTPS mode, page caching and Under Attack mode for each website |
| Access | Two-step login, SFTP logins for one website each, firewall and activity log |

## Screenshots

Click a picture to see it larger.

| WordPress | Backups |
|---|---|
| ![WordPress: plugins, themes, users and tools](docs/images/wordpress.jpg) | ![Backups: schedule, off-site copies and restore](docs/images/backups.jpg) |
| **Site Doctor** | **Backup Storage** |
| ![Site Doctor: sign in without a password, limits and repairs](docs/images/site-doctor.jpg) | ![Backup Storage: Amazon S3, Cloudflare R2, Google Drive and OneDrive](docs/images/backup-storage.jpg) |

## Requirements

A **fresh** VPS with root access, 1 vCPU, 1 GB RAM and 10 GB disk or more.

| Operating system | Status | PHP versions |
|---|---|---|
| **Ubuntu 26.04 LTS** | Supported, new in v0.15.1 | 8.2, 8.3, 8.4, 8.5 |
| **Ubuntu 24.04 LTS** | Supported, recommended | 8.2, 8.3, 8.4, 8.5 |
| **Ubuntu 22.04 LTS** | Supported | 8.2, 8.3, 8.4, 8.5 |
| **Debian 13** | Supported, new in v0.24.0 | 8.2, 8.3, 8.4, 8.5 |
| **Debian 12** | Supported | 8.2, 8.3, 8.4, 8.5 |
| **Rocky Linux 10** | Supported, new in v0.27.0, SELinux stays on | 8.2, 8.3, 8.4, 8.5 |
| **AlmaLinux 10** | Supported, new in v0.27.0, SELinux stays on | 8.2, 8.3, 8.4, 8.5 |

Other releases have not been tested.

## Install

Choose the guide that fits you. Both have two steps: install, then set up.

| Guide | For whom |
|---|---|
| **[Simple guide](docs/GUIDE-SIMPLE.md)** | You have never used a server before |
| **[Technical guide](docs/GUIDE-TECHNICAL.md)** | You know Linux and want the options and hardening steps |

In short, as root on a fresh server:

```bash
curl -fsSL https://dreamymonk.github.io/hostQ/install.sh | bash
```

This checks the signature of the current release, which is a beta, and installs it. The
[technical guide](docs/GUIDE-TECHNICAL.md#step-1-install) shows how to read the script
first, and how to build hostQ from its source.

## Apache with Nginx

Nginx always stays in front and handles ports 80 and 443, HTTPS and the panel.
Apache is optional. It answers only to Nginx, and serves only the sites you switch
to it.

```text
Visitor ──> Nginx :80/:443 ──┬──> PHP-FPM                              (default)
                             └──> Apache of this site ──> PHP-FPM      (.htaccess sites)
```

A site needs its own Linux user before it can switch to Apache. It then gets its own
Apache, which works as that user, so a `.htaccess` file there cannot reach the PHP or
the files of other sites. Each of them takes about 12 MB of memory.

Older versions of hostQ put all of them in one shared Apache on `127.0.0.1:8080`, which
can reach the PHP of every site. After the update, the page Websites shows a button:
**Refresh all websites** moves them to an Apache of their own. Sites without their own
user need **Separate websites** first.

Such an Apache can read every file of its site, also one that Nginx may not open
(mode `0600`). Keep private files outside the public folder.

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

**2. Switch a site.** Open the site, go to **Web server**, find **Web server
backend**, and click **Switch to Apache (.htaccess)**. If anything fails, hostQ
puts the site back on Nginx and shows the reason.

**3. Check it.**

```bash
sudo ss -ltnp | grep -E ':80 |:443 |:8080 |:488 '
```

Nginx should be on 80 and 443. Apache should only be on addresses that start with
`127.`: the shared one on port 8080, those of single sites on port 488.

To go back, use **Switch to Nginx (php-fpm)** in the same place.

### What changes in Apache mode

These Nginx features do not apply to a site while it runs through Apache:
FastCGI cache, custom Nginx rules, and per-site PHP overrides.

## Node.js and Python apps

Both are optional, and off until you turn them on under **Services**. A website then has
a page **App settings**, and **Add website** offers a small app to start with. To turn a website
that you have into an app, press **Change type** on its overview.

| | |
|---|---|
| Versions | Node.js 22, 24 and 26 side by side, and the Python of the system |
| Runs as | The website's own Linux user, as the service `hostq-app-<user>` |
| Visitors | Nginx passes every request on, also WebSockets, and keeps HTTPS |
| Memory | 256 MB to 1 GB at first, by the size of the server. You can change it |
| After a crash | It starts again by itself, also when the server restarts |

The app must listen on the port in the environment variable `PORT`, at `127.0.0.1`.
hostQ gives each app a port that no other website can use.

1. Upload the app to the folder of the website. Leave out `node_modules` and `.venv`.
2. On the page **App settings**, press **Install packages**. It uses `package.json` or
   `requirements.txt`, and can run `npm run build`.
3. Check the command, such as `npm start` or
   `gunicorn --bind 127.0.0.1:$PORT project.wsgi`, and save.

Good to know:

- On Rocky and AlmaLinux, Node.js comes from the system's packages and is updated with
  them. On Debian and Ubuntu it comes from nodejs.org, checked against the checksums
  there. **It does not update itself there**: press **Update** under Services.
- Page cache, WordPress tools and your own Nginx rules do not work with an app.
- Backups leave out `node_modules` and `.venv`. After restoring on another server, press
  **Install packages**.
- Customers can turn a website into an app only if you allow it under **Customers**.

### A server without PHP

A website that has only HTML and pictures can be of the type **Static files**: choose it
under **Add website**, or press **Change type** on the overview of the website. When no
website uses PHP any more, you can uninstall every version under **Services**.
phpMyAdmin, WordPress and Laravel need PHP.

## Code from a Git repository

Open the website, then **Git**. It is there for PHP, static, Node.js and Python websites, and
customers can use it too. WordPress has its own updates and does not have this page.

1. Enter the address of the repository. For a private one, turn on **It is private**, and add
   the key that hostQ shows to the repository as a deploy key without write access.
2. Press **Deploy now**. If the website has files already, hostQ makes a backup first.
3. Turn on **Deploy new versions by itself** if you like. hostQ then asks the repository
   every two minutes. It needs no webhook, so this also works behind NAT or a tunnel.

What happens in a deployment:

- Files of the repository are put into `htdocs`. Files that it does not have, such as uploads
  and `.env`, are never touched.
- hostQ installs what `composer.json`, `package.json` or `requirements.txt` lists, and builds
  a Node.js app that has a build step. Then it runs your own commands, for example
  `php artisan migrate --force`.
- If the code has a folder `public` with the front page, as Laravel does, visitors see only
  that folder. You can also choose the folder yourself, for example `dist`.
- hostQ opens some pages. If a step failed or a page that worked now shows an error, the
  version from before comes back. Changes that your commands made to the database stay.
- If somebody changed a file of the repository on the server, hostQ stops and shows which.

Everything runs as the user of the website. The Git folder is outside of the website, so
visitors cannot read the history of your code. The deploy key stays with root. Submodules and
Git LFS are not fetched.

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

From v0.26.0 on, a release brings the finished program for Intel, AMD and ARM servers, so
an update takes seconds. hostQ checks that it is the signed one, and stops if it is not.
For a release without one, your server builds it from the source first. If that fails,
nothing changes. If the new version does not start, the previous one is put back.

**Releases are signed.** From v0.21.0 on, the updater checks that a release was
signed by the makers of hostQ and that no file was changed or added. If not, it
installs nothing. The key that signs is not on GitHub, so somebody who breaks into
the GitHub account cannot send your server a false version. The first update to
v0.21.0 is still done by your old updater, which does not check this.

After an update, Home shows **What's new** once: a few slides about the release and
the steps that are left for you. Open it again under your name at the top right.

**From the console** (needed once to get from v0.15.2 or older to a version with
the button):

```bash
sudo hostq-update            # latest GitHub release
sudo hostq-update v0.21.0    # a specific release
```

It asks first and saves the old version to
`/var/backups/hostq/panel-<timestamp>.tar.gz`. Your sites, databases and login
live outside `/opt/hostq` and are not touched.

After updating from v0.15.0 or older, run this once. It refreshes the site
configs and turns on the per-site error logs:

```bash
sudo hostq-panel doctor && sudo hostq-panel rebuild
```

`rebuild` writes the Nginx file of every website again. **Changes that somebody
made in these files by hand are lost.** The old files stay in
`/etc/hostq/nginx-conf-backups`. Add your own rules in the panel instead, on the
**Web server** tab of the website: they are kept.

### Roll back

Name the version that you want back:

```bash
sudo hostq-update v0.25.0
```

Versions before v0.26.0 have no finished program, so your server builds them. That
takes a few minutes and 1 GB of free disk space.

### Uninstall

```bash
sudo hostq uninstall         # the panel goes, your websites stay online
sudo hostq uninstall --all   # deletes the websites, databases and backups too
```

Both show first what goes and what stays, and do nothing until you type a word.
Nginx, PHP and MariaDB stay installed. Copies of backups in other places stay too.

## Security audit

**Checked by the project itself.** An independent audit has not been done yet. If you want
to do one, or find a problem, please [report it privately](SECURITY.md#report-a-vulnerability).

| Checked | Result |
|---|---|
| Rights of the panel | The part that faces the internet is the user `hostq-web`, with almost no rights. The part that manages the server needs root. It listens only on a private socket and checks every sign-in itself |
| Files of websites | The file manager works with the rights of the website, not as root. A restore needs root: it checks every name first and does not follow links out of the website |
| PHP sessions | Websites with their own user cannot read the sessions of the others. Websites made before v0.20.0 share a user until you [separate them](#separate-websites) |
| Forms from other websites | Refused. The panel accepts changes only from its own pages |
| Signatures and codes | Compared in a way that gives nothing away through timing |
| Alerts | Go only to Telegram or to the mail server that you enter. There are no webhooks |
| Access tokens | hostQ has no public API and gives out no access tokens. Customers sign in, and see only their own websites |
| Releases | Signed with a key that is not on GitHub. Install and update stop when a file was changed |

Last checked on 27 December 2026, for v0.26.0. What is new in v0.27.0 and v0.28.0 was
reviewed and tested while it was built.

**For every change**, GitHub runs all tests, looks for known holes in the Go packages with
`govulncheck`, and installs hostQ on seven fresh systems.

[SECURITY.md](SECURITY.md) has the details and the known limits.

## Security setup

**Security setup** in the Admin view goes through the settings that protect the
server, one slide for each. It reads what is true on your server now, marks what is
done, and links to the right page or website. It changes nothing by itself.

| Step | Done when |
|---|---|
| Two-step login | It is on for the administrator |
| Your own panel address | The panel has a hostname with a certificate |
| Firewall | It is on: UFW, or firewalld on Rocky Linux and AlmaLinux |
| Security fixes | No important fix for Nginx, PHP or OpenSSL is missing |
| Newest protection | Every website uses the settings of this hostQ |
| Separate websites | Every website has its own Linux user |
| Backups in another place | Every website has a destination outside the server, and the last copy worked |
| Lock code (optional) | Every WordPress website is locked |
| Only from your address (optional) | The allowlist for administrators is on |

## Security updates

**Security Updates** in the panel compares your Nginx, PHP and OpenSSL versions
with known fixes and flags risky settings. Nothing is installed until you click
**Apply**, or run:

```bash
sudo hostq security          # check only
sudo hostq security-update   # install the fixes and harden settings
```

The old source of the PHP packages for Ubuntu, `ppa:ondrej/php`, was shut down on
20 November 2026. If your server still uses it, **Apply** changes it to the
maintainer's new one, `packages.sury.org`. New PHP versions are not added.

See [SECURITY_PRODUCTION.md](SECURITY_PRODUCTION.md) for the production checklist.

## Firewall

Open **Firewall** in the panel to turn the firewall (UFW, or firewalld on Rocky Linux and AlmaLinux) on or off, open a port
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

One customer can manage one website or several. **Add website** always asks who manages
the new one: you, or one of your customers. You can change it later under **Customers >
Edit**. The websites of one customer still have a Linux user each, so a hacked one
cannot reach the others.

| Every customer can | With **website tools** they can also | No customer can |
|---|---|---|
| See status, visitors, usage and logs | Manage files, only inside their own websites | See other websites or the server |
| Install HTTPS, turn page caching on or off, clear the cache | Manage the databases of their websites | Work with root rights |
| Make a backup | Install and manage WordPress; install Laravel on an empty website | Delete backups, or restore a database |
| Change their own password, and use two-step login | Choose the PHP version, settings and extensions that you offer, and add scheduled tasks | Suspend or delete a website |
| | Add domain names and extend the HTTPS certificate | Use the unchecked Nginx or PHP boxes |
| | Set redirects, security headers, blocked visitors and checked Nginx rules | |
| | Run Site Doctor and the malware scan | |
| | Download their backups and restore the files in them | |

Website tools give each of the customer's websites [its own user](#separate-websites).

If something is not installed or not allowed, the page says "Ask your administrator
to enable it".

- **Nginx rules.** hostQ reads what the customer writes and accepts only commands
  that stay inside the website, such as `rewrite`, `location` and `try_files`. Nginx
  then tests the result. If it fails, the old rules stay.
- **Switch to Apache.** Customers may do this only if you tick **May switch
  websites to Apache** and Apache is installed. Each website then runs its own
  Apache, as its own user.

You can set limits for each customer:

| Limit | What happens |
|---|---|
| Disk for each website | hostQ refuses uploads, copies and installs that do not fit. What a website writes by itself is noticed at the next hourly count. Databases and backups are not counted. |
| Traffic for each website and month | At the limit the website goes offline until next month, or until you activate it. It is counted from the web server's logs. |
| Added websites | How many websites the customer may add. |

### Website view and Admin view

The switch at the top right changes between the two. **Website** shows one
website: files, databases, WordPress, PHP, scheduled tasks, backups, statistics.
**Admin** shows the server and all websites. The list next to **Search** jumps to
another website. Customers only have the website view. It opens with the first website they got.
Those who may add websites have an **Add website** button in the header.

### PHP for your customers

**PHP** in the admin view decides which versions customers may choose and which
one new websites get. Each extension is on for every website, up to each website,
or off. Only websites with their own user can choose for themselves.

### Separate websites

Every new website gets its own Linux user and its own PHP workers, which only run
while somebody visits. A hacked website can then not read the files, passwords,
logs or PHP sessions of the others. This costs no measurable speed.

Websites made by an older hostQ share the user `www-data`. **Websites & Domains**
shows how many there are and a button that separates all of them; **Web server >
Give it its own user** does it for one. Make a backup first. Separate all of them:
one that is still shared can read most files of the others. There is no way back to the
shared user.

### Protection against hackers

These are on the **Web server** page of each website. None of them made a measurable
difference to its speed.

| Protection | New websites | Websites from before |
|---|---|---|
| **Block programs in uploads**: a PHP file among the pictures does not run | On | On after **Refresh all websites** |
| **Slow down password guessing**: WordPress accepts ten logins at once from one address, then one every ten seconds | On | On after **Refresh all websites** |
| **Starting other programs**: the website's PHP cannot run commands on the server | Blocked | Allowed until you press **Block** |
| **Lock code**: the website can read its code but not change it (WordPress only) | Off | Off |

**Lock code** lets the website write only to its uploads and stored pages. Update plugins
and themes in hostQ or over SFTP meanwhile; inside WordPress that is switched off.
hostQ starts the automatic updates of WordPress twice a day. A plugin that saves files in
another folder of its own cannot do that while the code is locked: unlock it if
something stops working.

### Attack filter

Off until you turn it on: **Attacks > Turn on for all websites**, or for one website on its
**Web server** page. It has three parts:

- **Harmful requests** that only attackers send are refused, such as `/.env` or database
  commands in an address. Who opens far too many pages is slowed down.
- **Blocking**: after ten such requests in ten minutes, an address is blocked for an hour,
  and for a day if it goes on. Your own address, Cloudflare, Google and Bing are never
  blocked. To know Google and Bing, hostQ asks the name service (DNS) for the name of an
  address before it blocks it, and checks that the name leads back to the same address. Nothing else leaves your server.
- **Too many visitors at once**: when a website cannot keep up, new visitors see a check
  for about a second, which needs JavaScript and cookies. Stored pages stay open to
  everybody, and payment services and apps get in with a limit. It ends by itself after ten
  calm minutes. Websites that run on Apache do not have this part.

The page **Attacks** shows all websites together, and lets you unblock an address.

It is a basic protection. It does not see what is sent in forms, an attack program that
works like a browser can pass the check, and an attack that fills the line of your server
has to be stopped by Cloudflare or your hosting company.

**What none of this can do:** a website has to read its own database, so somebody who takes
it over can read that data too. Blocking programs is one more hurdle, not a wall. Keep
WordPress and its plugins up to date, use strong passwords, and keep backups outside
the server.

### ModSecurity

An optional extra, which you install under **Services**. The attack filter looks only at
addresses. ModSecurity also checks what visitors send in forms, against the rules of OWASP.

Rocky Linux and AlmaLinux 10 have no package of it for Nginx, but one for Apache. There it
works for websites that you switch to Apache, on the page **Web server**. They cannot use
the page cache. The attack filter works for all websites.

It is off for every website until you turn it on, on the page **Web server** of the website:

1. **Only watch** blocks nothing and lists what the rules find.
2. Use the website as always for some days: save pages, send forms, place an order. Press
   **Allow this** for what was you. It then counts for that page only.
3. **Block** refuses what is left with error 403.

Do not skip the first step. In our tests, the rules took saving a page in Elementor, custom
CSS and an ordinary message in a contact form for attacks.

It needs about 20 to 40 MB of memory for the whole server, or about 40 MB for each website
on Rocky and Alma, and 1 to 3 milliseconds for each page. Pictures, styles and scripts are not checked, and neither is what is in uploads above
1 MB. hostQ keeps the page and the kind of rule for 30 days, not what the visitor typed. It
does not replace updates of WordPress and its plugins.

## SFTP and FTP

Open a website and choose **SFTP & FTP** to make a login for FileZilla, WinSCP or
Cyberduck. hostQ makes the password and shows it once. A website can have five.

- **SFTP** works at once, on the port of SSH. A login reaches the files of its one
  website only. It gets no command line and no tunnel, and it cannot see the
  names of the other websites.
- **FTP** is off. The administrator can turn it on for a camera or an old program
  that cannot use SFTP. It refuses connections without encryption (TLS).
- The website needs its own user first (see [Separate websites](#separate-websites)).
- A login stops while the website is suspended, and when the customer who made it
  loses the website or its tools. Deleting the website deletes its logins.

hostQ writes one file for SSH, `/etc/ssh/sshd_config.d/90-hostq-sftp.conf`. It
applies only to the group `hostq-sftp`, and hostQ puts everything back if the SSH
settings of `root` would change. The first login also sets `/var/www` to mode
0711, so that only root can list it.

## Server Doctor

**Server Doctor** looks after the server itself: Nginx, PHP, the database, Redis,
the disk, certificates and the clock. You choose how much it may do:

| Mode | What happens |
|---|---|
| Automatic | It looks every minute and repairs by itself. This is the setting after installing |
| Ask first | It looks every minute and shows what is wrong. Nothing is repaired until you press **Repair** |
| Off | It does not look |

It lets Nginx start again within seconds after a crash, starts other services that
crashed, restarts a web server that has not answered for
three minutes, connects websites with PHP again, puts back missing system folders,
clears package leftovers when the disk is 95% full, and turns the renewal of
certificates on. If a mistake in the settings of one website keeps Nginx from
starting, it puts back the last good settings of that website and keeps yours in
`/etc/hostq/broken-settings`.

It never touches the files and databases of websites, the firewall, old log files,
or a service that somebody stopped on purpose. After three failed attempts it
waits an hour. Every repair is listed on the page and in the audit log. It cannot repair
broken hardware or a server that is too small. It sends nothing anywhere, unless you set up [alerts](#alerts).

## Alerts

**Alerts** writes to you by Telegram or email when something needs a person. It is
off until you set it up.

It writes when

- a service has stopped or does not answer, and could not be repaired
- the disk is almost full, or the memory ran out
- a backup failed, was not copied off the server, or was not made for days
- a certificate was not renewed
- a problem was repaired, or is gone

A problem is told after about two minutes, and then once a day until it is gone.
There are at most 6 messages in an hour. Problems with services need **Server
Doctor** in the mode Automatic or Ask first.

**Telegram** is the easier way. Make a bot with `@BotFather`, paste its token, and
press **Start** in the bot. **Email** goes through a mail account of yours, always
over an encrypted connection (port 587, 465 or 2525). Many hosting companies block
the first two ports.

A message holds the name of the server, names of websites and what is wrong. The
password and the token stay in `/etc/hostq/alerts.json`, which only root can read.

If the whole server is off, it cannot write. For that, use a service that opens
your website from outside.

## Site Doctor

Open a site and choose **Site Doctor > Check this website**. It looks for a site
that does not answer, redirect loops, database errors, PHP errors, plugins that
crash, a stuck maintenance page, wrong addresses, broken permalinks, small upload
limits, wrong file owners and a full disk. It explains what it found and offers a
button for each fix. Checking changes nothing, and no fix runs without you.

## WordPress: safe updates and test copies

**Updates.** hostQ updates WordPress, plugins and themes one after the other. Before and
after each, it opens the front page, up to four pages that the front page links to, and the
page for signing in. If one of them fails now, the old version comes back and the next update
goes on. **Update everything** also makes a backup first.

hostQ cannot see everything: it does not fill in forms or pay for an order. Only files go
back, and the database stays, because otherwise orders of the last minutes would be gone. Look at
a shop yourself after a large update, or try it in a test copy first.

**Test copy.** Under **WordPress, Test copy**, one button makes a second website with the
same files and data, for example `staging.example.com`. Add a DNS record for that name. If it
leads to your server already, hostQ also installs HTTPS. The copy

- has its own Linux user and database, and asks every visitor for a password,
- sends no emails, runs no planned tasks, and is closed for search engines,
- takes no online payments in WooCommerce. Bank transfer, cheque and cash on delivery are
  left for test orders.

| Put it live | What changes on the live website |
|---|---|
| Only the code | WordPress, plugins and themes become those of the copy, and new pictures are added. Pages, orders, settings and all other files stay |
| Everything | The database too, and the files that you changed in the copy. hostQ first tells you which orders, comments, users and pages would be lost, and refuses when new ones come meanwhile. It cannot count what plugins keep for themselves, such as form entries and bookings. Planned tasks stay those of the live website, so that nobody gets a bill twice |

Both make a backup first. Visitors see a short note about maintenance until hostQ has looked at
the website. If it does not work, hostQ restores the backup before it opens the website again.

Settings for the server stay on each side: `wp-config.php`, and `.htaccess` and `.user.ini`
at the top of the website. WordPress networks with several websites cannot be copied yet, and neither can a WordPress that
shares its database with another website.

## Cloudflare

Optional. Open a website and choose **Cloudflare**. Paste an API token that is
limited to that domain; the page links to Cloudflare's form for it. hostQ never
asks for the Global API Key. The token stays on the server in a file that only
root can read, and is not shown again.

| What | How it works |
|---|---|
| Clear cache | One button clears Nginx, WordPress and Cloudflare together |
| SSL mode | Warns when it is Off or Flexible, the usual cause of redirect loops, and switches to Full (strict) if this server has a valid certificate |
| Under Attack mode | A button. It turns itself off after one hour. hostQ never turns it on by itself |
| Keep pages at Cloudflare | Off until you turn it on. WordPress on Nginx with the page cache only. Signed-in visitors, baskets, checkout and addresses with a query are left out |
| DNS | A, AAAA, CNAME, MX and TXT records, and **Point the domain here**, which shows every change first and leaves mail alone |

The SSL mode and Under Attack mode count for the whole domain at Cloudflare, also
for its other websites. Customers with website tools can connect their own token. If you
connected a subdomain for them, they can change only that part.

### Cloudflare Tunnel

For a server without open ports 80 and 443, for example a small VPS behind NAT. You need
cloudflared on the server itself (not in Docker) and a domain at Cloudflare.

1. Turn it on under **Firewall, Cloudflare Tunnel**, or with `sudo hostq tunnel on`.
2. In your tunnel, give every website the service `unix+tls:/run/nginx-tunnel/web.sock`, and
   turn on **No TLS Verify**. In the form of Cloudflare the type is **UNIX+TLS**.
3. Install HTTPS for the website in hostQ as usual.

The address is a socket and not a port. Only root and cloudflared can open it, so hostQ can
believe what comes through it: logs, limits and blocked addresses are about the real visitor.
With a port on 127.0.0.1, every website on the server could pretend to be another visitor.
The address of the panel, if it has one, can go through the tunnel too.

hostQ contacts Cloudflare only for websites that somebody connected. It also
tells Nginx to take the visitor's address from Cloudflare's servers, so logs and
blocked addresses are about the visitor. That part needs no token.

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

### Settings in one file

**Export & import** in the Admin view gives you one file with the settings of all websites
and customers: domains, PHP versions, apps, caches, web server rules, Git repositories,
scheduled tasks and backup plans. You can read it, keep it in Git and compare it with an
older one. It has no passwords, keys or certificates. Scheduled tasks and commands are in it
as you wrote them, so look whether one of them has a password.

When backups go to a storage, hostQ keeps the newest file there too, as
`hostq-settings-<name of the server>.json`.

To build a lost server again:

1. Install hostQ on the new server, and on the page **Services** what your websites need.
2. Add your storage on the page **Backup Storage**, with the same name as before.
3. Open **Export & import** and choose the file. hostQ first shows what it would do. It makes
   only websites that are not there yet, and never changes one that is.
4. Restore each website on its page **Backups**. For every website, hostQ lists what is left
   to do, such as the passwords of an app.

`sudo hostq settings export file.json`, `check file.json` and `import file.json` do the same
in a terminal.

## Moving websites to a new server

Install hostQ on the new server, open **Websites → Move websites here** and type the
address of the old one. This is new in v0.27.0. The old server can stay
on hostQ v0.26, or have CloudPanel 2 or ISPConfig 3.2 or newer.

1. Run the line that the page shows on the old server, as root. It lets the new server
   sign in there with a key made for this move, for 7 days or until you end it.
2. Choose the websites. Their files, databases, certificates, other names, PHP settings,
   scheduled tasks and web rules are copied. hostQ then compares the front page on both
   servers.
3. Look at the copy, copy again if there were new orders or comments, and change the DNS.
4. Press **DNS is changed**. Only now do the scheduled tasks start on the new server.

hostQ changes no website and no database on the old server. **End the move** takes the
key away there.

Not moved: customers, SFTP and FTP logins, email, DNS zones, backups and their schedules, and scheduled
tasks that run as root. A website whose name is already on the new server is not
overwritten. If a database name is taken there, the copy gets a new one, and hostQ
writes it into the settings of WordPress and Laravel. For other apps it tells you what
to type.

For all panels: hostQ has PHP 8.2 to 8.5. A website with an older one gets the oldest that
is installed on the new server, so test it well. `www.shop.com` is called `shop.com` in
hostQ, and answers for both names.

From **CloudPanel** come the websites with PHP, WordPress, static files, Node.js and
Python. A few things to know:

- CloudPanel does not know how an app starts. hostQ makes a guess, and you check it on the
  page App settings of the website. The app has to listen on the port in `PORT`.
- Not copied: reverse proxy websites, rules that you added to a Vhost, a password in front
  of a website, and the rule for Cloudflare only. hostQ tells you which website had one.

From **ISPConfig** come the websites, also those of a subdomain with its own folder, with
the folders `web` and `private`. Their place stays `/var/www/shop.com/web`. A few things to
know:

- **Email and DNS zones stay on the old server**, because hostQ has neither. Keep that
  server as long as it has mailboxes, and change only the A and AAAA records.
- hostQ uses Nginx, which does not read `.htaccess`. If a website has rules of its own in
  it, install Apache on the page Services before you copy, and the website gets Apache.
- Not copied: directives that you added in ISPConfig, redirects, folders with a password,
  and `cgi-bin`. hostQ tells you which website had directives, redirects or such a folder.

## Benchmarks

Measured on 24 and 25 December 2026 on a small cloud server: 1 shared vCPU, 1 GB of RAM,
Ubuntu 24.04, PHP 8.4 and MariaDB 12.3. WordPress had its standard theme and 30 posts.

| What visitors ask for | Pages per second | Half were faster than |
|---|---|---|
| WordPress, page cache on, 50 at once | 5,720 | 8 ms |
| WordPress, page cache on, 200 at once | 6,090 | 29 ms |
| WordPress, page cache off, 1 at a time | 8.0 | 116 ms |
| WordPress, page cache off, 10 at once | 7.4 | 1.3 s |
| Five WordPress websites, page cache off, 10 at once * | 7.1 | 1.4 s |
| Laravel start page, 5 at once * | 64 | 74 ms |

| Memory | |
|---|---|
| Free at rest, of 961 MB | about 470 MB |
| hostQ itself (v0.23.0, measured on 26 December) | about 32 MB |
| Lowest free memory in these tests | 268 MB |

No request in this table failed, and nothing ran out of memory. The load came from
another server over HTTPS with gzip; in the lines with * it came from the same server
without HTTPS. Plugins and shops make pages slower. How to repeat it:
[Performance and memory](docs/PERFORMANCE.md#measure-it).

**[Compared with CloudPanel, HestiaCP and CyberPanel](docs/COMPARISON.md):** hostQ is
fastest when PHP makes the page and keeps the most memory free under load. CyberPanel is
fastest at stored pages, and HestiaCP needs the least memory at rest. All four
servers were of the same kind, in Bangalore, India.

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
| `sudo hostq tune` | Size PHP, MariaDB, Nginx and Redis for this server's memory. `--check` only shows the plan, `--undo` goes back, `--night on` lets hostQ change the PHP limits of busy websites at night. [More](docs/PERFORMANCE.md) |
| `sudo hostq tunnel [on, off]` | Turn the door for a Cloudflare Tunnel on or off. Without a word it shows what to enter at Cloudflare |
| `sudo hostq settings export [file]` | All settings of the websites [in one file](#settings-in-one-file). `check` shows what a file would do, `import` makes the websites |
| `sudo hostq add-swap [MB]` | Create a swap file (2048 MB) if the server has none. The panel has a button for this too, on Home and Monitoring |
| `sudo hostq upgrade-mariadb` | Move to MariaDB 12.3 LTS |
| `sudo hostq reset-password` | Print a new panel password if you forgot it |
| `sudo hostq 2fa-off` | Turn off two-step login if you lost your phone |
| `sudo hostq fingerprint` | Print the fingerprint of the setup certificate |
| `sudo hostq allowlist-off` | Turn off the admin IP allowlist if it locks you out |
| `sudo hostq update-rclone` | Replace an rclone that is too old for Cloudflare R2 (Ubuntu 22.04) |
| `sudo hostq pma-repair` | Fix phpMyAdmin storage and login errors |
| `sudo hostq-update [version]` | Update hostQ |
| `sudo hostq uninstall [--all]` | [Remove hostQ](#uninstall), or everything with `--all` |
| `hostq version` | Show the installed version |

## Troubleshooting

For a problem with one website, start with its **Site Doctor**. For a problem with
the whole server, open **Server Doctor**. For a problem with
the panel, **Send a report** makes a report without private data that you can
paste into a [GitHub issue](https://github.com/DreamyMonk/hostQ/issues). It also
lists crashes. They are kept only on your server, and hostQ never sends them.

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
**Domains & HTTPS** page with the DNS record set to *DNS only*. Then turn the proxy back on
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

See [CONTRIBUTING.md](CONTRIBUTING.md) before you send a change. GitHub runs these for every change, and installs hostQ on fresh systems, one of each version in the table above
(`.github/workflows/test.yml`).

[docs/STRUCTURE.md](docs/STRUCTURE.md) shows how the code is organised, and which file does
what.

To provision servers with Terraform and Ansible, see [infra/README.md](infra/README.md).

To release, push a `vX.Y.Z` tag **and** publish a GitHub release for it.
For a release, raise `panelVersion` in `version.go` and the version in this file, run
`scripts/sign-release.sh`, and commit what it made. After the tag is pushed, GitHub
builds the programs again, compares them with the signed checksums, and puts them into
a draft release for you to publish.
If the release has something to show, change the slides in `internal/panel/slides.go`
and raise `newsFor` in `internal/panel/welcome.go`.
`hostq-update` follows the latest release, not the latest tag.

## Licence

hostQ is free software under the [GNU Affero General Public License v3.0](LICENSE).
You may use, change and share it. If you offer a changed version to others over a
network, you must offer them its source code too. There is no warranty.

The interface icons are from [Lucide](https://lucide.dev) (ISC licence).
