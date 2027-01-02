# Changelog

What changes for you in each version. Releases before v0.26.0 are described on
[GitHub](https://github.com/DreamyMonk/hostQ/releases).

## v0.29.0

### Added

- **Speed**, a new page for WordPress websites. **Check now** measures the front page
  without a cache and shows which plugins take time, how much data every page loads, and
  which caches are off. **Clean** makes a backup and deletes expired data and old versions
  of pages. Three switches, all off, leave out the emoji script, make the requests of the
  admin area less frequent, and keep only 10 versions of a page.
- **Safe WordPress updates.** hostQ updates WordPress, plugins and themes one after the
  other, and opens some pages of the website after each. If an update breaks one, its old
  version comes back and the others go on. **Update everything** makes a backup first. The
  page then lists what was updated and what was taken back. This is for customers too.
- **Test copy of a WordPress website.** One button makes a second website with the same
  files and data, behind a password. It sends no emails, runs no planned tasks and takes no
  online payments. What works there you put live: only the code, or everything with pages and
  settings. hostQ makes a backup first, tells you which orders, comments and users would be
  lost, and puts the website back if it does not work afterwards. Only for the administrator.
- **Cloudflare Tunnel**, for servers without open ports 80 and 443, for example behind NAT.
  One switch on the page **Firewall**, or `sudo hostq tunnel on`, gives Nginx a door for
  cloudflared. hostQ still sees the real visitors in logs, limits and blocks, and no website
  on the server can use that door to pretend to be somebody else. Off until you turn it on.
- **Git**, a new page for PHP, static, Node.js and Python websites. hostQ fetches the code
  from GitHub, GitLab or another Git server, installs its packages with Composer, npm or
  pip, and runs your own commands. It can look every two minutes for something new and put
  it online by itself. If a step fails or the website then shows an error, the version from
  before comes back. A private repository gets a key that can only read.
- **Export & import**, a new page for the administrator. It gives you the settings of all
  websites and customers in one file that you can read and compare. On another server,
  hostQ makes the websites again from it. hostQ puts no passwords or keys in the
  file, but scheduled tasks are in it as you wrote them. When your backups go to a storage,
  hostQ keeps the newest file there too, so a lost server can be built again from the
  storage alone. As commands: `hostq settings export`, `check` and `import`.

### Changed

- Restoring a backup on another server works without handwork. hostQ makes the database user
  that WordPress or Laravel signs in with, when this server does not have it, and takes its
  own starter page away. Before, WordPress showed "Error establishing a database connection".
- When an update of WordPress fails, hostQ shows the reason and no longer only "No plugins
  updated".

## v0.28.0

### Added

- **A hint when a website needs more PHP.** hostQ sees when a website keeps reaching its
  limit, or when the limits of all websites are more than the memory. **Performance** shows
  better limits, and one button uses them.
- **PHP limits at night**, off until you turn it on. Between 3 and 5 at night, hostQ
  changes only these limits, and only if a website needs it. The database is never touched.
- **Caching in the health list of a WordPress website.** It says when the cache plugin of
  hostQ is missing, when WordPress does not use its Redis, and when the page cache or smart
  clearing is off. A button repairs it or turns it on. The X closes a hint for good.
- **ModSecurity on Rocky Linux and AlmaLinux**, for websites that run on Apache. These
  systems have no package of it for Nginx. Like on Debian and Ubuntu, it is optional and
  off until you turn it on for a website.

### Fixed

- hostQ noticed a missing cache plugin only on the page **Caching**. An old or changed one
  is now replaced within an hour, not only when the panel starts.
- **Performance** counted only the PHP workers that websites share, not those of websites
  with a user of their own. The sum was too low on servers with many websites.

## v0.27.0

### Added

- **Rocky Linux 10 and AlmaLinux 10.** SELinux stays on, and hostQ works with
  `firewalld` there.
- **Move websites here.** A new hostQ server fetches websites from an old one, which has
  hostQ, **CloudPanel** or **ISPConfig**: files, databases, certificates, scheduled tasks and settings.
  You run one line on the old server, which is only read. Scheduled tasks wait until you
  say that the DNS is changed.
- **Node.js and Python apps.** Optional: nothing is installed until you turn on Node.js
  22, 24 or 26, or Python, on the page Services. A website can then be an app instead of
  PHP. It runs as the website's own user, with a limit for its memory, and starts again
  after a crash. Its page **App settings** installs its packages and shows what it wrote.
- **Websites without PHP.** A website can be of the type **Static files**. A server can
  do without PHP: remove every version on the page Services when nothing uses it.
- **ModSecurity.** Optional, on Debian and Ubuntu. It checks also what visitors send in
  forms. Each website chooses on its page Web server: off, only watch, or block. The page
  shows what was found, and you can allow it for one page at a time.

### Changed

- **A new look.** Calm open pages with few boxes, one blue, a short menu with groups that open and
  close, larger text and simpler buttons. Home starts with your websites.
- **Each website shows a small picture of its front page.** Your browser draws it from a
  copy that hostQ keeps on your server. No other service is asked.
- **One health list for each website**: HTTPS, backup, WordPress updates and malware, each
  with the button that solves it.
- **Pages open at once.** Only the part that changes is loaded, not the whole panel.
- **New pages for visitors** of a suspended website, of a new website without files, and of
  an address that has no website here. They say "Powered by hostQ" at the bottom.
- **Add website asks what kind of website it is**: WordPress, PHP, static files, Laravel,
  Node.js or Python. The menu and the pages of a website then show only what fits: no
  WordPress on a PHP website, and no PHP or caching on an app or on static files. hostQ
  sees by itself what the websites are that you have. To make a website something else,
  press **Change type** on its overview.
- **Each website on Apache has an Apache of its own**, which works as the website's
  own user. Before, all of them shared one Apache, and a `.htaccess` file could reach
  the PHP of other websites. A website now needs its own user before it can switch to
  Apache. After the update, press **Refresh all websites** to move the ones you have.
- **Add website asks who manages it**: you, or one of your customers. One customer can
  manage several websites, and can be added before the first one.
- **PHP finishes the pages it is making** before it reads new settings, for up to 5
  seconds. Before, adding a website or changing its PHP cut off open pages of every
  website, and their visitors saw error 502. Servers that you have get this with the
  update. A time that you set yourself in the PHP settings stays.
- **Temporary files of a website are in a folder of its own**, not in `/tmp`, where a big
  import could fill the space of all websites. Websites that you have get it the next
  time their settings are written, for example with **Refresh all websites**.
- **One website cannot take every database connection.** The Tuner allows more of them
  when there are more websites, and each website gets at most two thirds. Press **Tune**
  again to use it.
- **Uploads of up to 64 MB** on every website, also on those that you have. PHP alone
  allows 2 MB, which is less than many photos. A limit that you chose yourself stays, for
  the server or for one website.
- **Each website has its own page cache.** Before, all of them shared 512 MB, and a search
  engine reading one website could push out the pages of the others. Press **Refresh all
  websites** to use it on the ones you have.
- **A plugin cannot clear the compiled PHP of all websites any more.** Some do that after
  every change, and then every website was slow for a moment. Changed files still show
  within two seconds. This too comes with **Refresh all websites**.
- **Slow work no longer holds up other changes** in the panel: security updates, slow DNS,
  new certificates, deleting a large website, and resetting its file permissions.
- **Backups leave room for the websites.** One that would fill the disk stops, says why,
  and is tried again the next night. Before, it could write until the database stopped.
- **Backups on a busy server come in time.** The limit for the load fits the number of
  processors, unless you chose your own. The oldest backup comes first, and copies to
  another place wait until all backups are made.
- **A failed off-site copy is tried again** by itself.
- **Pressing "Back up now" often does not push out the days before.** From several backups
  of one day, the older ones go first.
- **The malware scan has limits**: five minutes, one website at a time, and a list of the
  500 most serious findings. The page says when something was left out.
- **A website keeps its own Linux user for good.** The button to share the common user
  again is gone.
- **Valkey instead of Redis on new servers**, where the system offers it: Ubuntu 24.04
  and 26.04, and Debian 13. Plugins for Redis work with it as they are. A server that
  has Redis keeps it.

### Fixed

- On a server that gives new files of root to root alone, MariaDB and PHP could not read
  the settings of hostQ, and started without them.
- A new Laravel or WordPress website could show error 500 with PHP 8.4 and 8.5, when
  somebody opened it in the second before it got its own PHP. PHP then called wrong
  functions, because of a [bug in PHP](https://github.com/php/php-src/issues/24661).
- The shared Redis got no memory limit when a website had its own before.
- Home said in red that services had stopped, although they were switched off because no
  website uses them, such as an older PHP. They are now shown as off on the page Services.
- Backup Storage showed the version of hostQ instead of the version of rclone.
- **Visitors of a suspended website could see another website of the server** when they came
  over HTTPS, and so could visitors of an address without a website. They now get a page
  that says so.
- On Rocky Linux and AlmaLinux, `sudo hostq` said "command not found". It works now. On a
  server without `sudo`, the panel and the installer show the commands without it.
- Server Doctor did not look at the PHP of websites that run on Apache. It now finds and
  repairs a lost connection there too.
- Pure-FTPd stays off after it is installed, until you turn on FTP. Before, it ran with
  its own settings, which accept passwords without encryption.
- `hostq uninstall --all` left FTP on, with its ports open.
- A service can no longer be removed on the page Services while a website uses it: Apache,
  a PHP version, MariaDB or Redis. Nginx cannot be removed there at all.
- One page that used too much memory could stop PHP for all websites for a moment, on a
  server that was never tuned.
- Old processes of Nginx could stay for days while a visitor kept a connection open. They
  now end after 15 minutes.
- A deleted website left its logs behind. A later website with the same name showed them.
- **Refresh all websites** let other users of the server read the Nginx settings until the
  next start of the panel.
- Rocky and Alma: fail2ban ran without protecting SSH. Press **Protect SSH** on the page
  Firewall. This also repairs it on Debian 12, where it could not start.
- Rocky and Alma: the visitor statistics showed only the current day, and after a large
  log was split, traffic could be counted twice.
- Rocky and Alma: SELinux stopped hostQ from splitting very large logs during the day.
- Alerts: a website that never had a backup, a full disk that is not the main one, and an
  installation that hangs are now noticed.
- A backup from an off-site storage could look complete before it was, and the next
  backup could remove it. The page now also says when a download failed.
- Removing an off-site storage left its websites with an error that never went away.
- The page Backups waited up to 45 seconds for an off-site storage that does not answer.
- Turning on the firewall could close SSH when only `ListenAddress` names its port.
- Backups left out scheduled events of the database.
- The visitor statistics of a busy website held up those of all others.
- The malware scan said "Clean" when it could not read any file.
- Every user of the server could read the log of the backup run.
- Rocky and Alma: Server Doctor can turn on the renewal of certificates again, a PHP
  version works after it was removed and installed again, and an extension that needs
  another one is no longer refused.

### Security

These close weaknesses between websites on the same server. We know of nobody who used them.

- Websites on Apache shared one Apache, and a `.htaccess` file could reach the PHP of other
  websites. Each has its own now, after **Refresh all websites**.
- Visitors of a suspended website, or of an address without a website, could get another
  website of the server over HTTPS.
- Every user of the server could read the log of the backup run, and for some time the Nginx
  settings after **Refresh all websites**.
- Pure-FTPd ran after its installation, before anybody turned on FTP, and accepted passwords
  without encryption.

### Upgrade notes

- Take a snapshot or backup first. hostQ never updates itself.
- Press **Update** as always. It takes seconds, because the program comes finished.
- Then press **Refresh all websites** on the page Websites. It gives the websites that you
  have their own Apache, page cache and temporary folder.
- Nothing optional is turned on: Node.js, Python and ModSecurity wait until you install them.
- Redis stays Redis on the servers that have it.
- Rocky Linux and AlmaLinux are for new servers. To change to them, install hostQ on a new
  server and use **Move websites here**.

## v0.26.0

### Added

- **Install with one line.** The script fetches the latest release, checks its
  signature and starts the installer.
- **Finished programs** for Intel, AMD and ARM servers. An update takes seconds, and a
  new server needs no Go and no compiler.
- **`hostq uninstall`** removes the panel and leaves your websites online. With `--all`
  it deletes the websites, databases and backups too. It asks for a word first.
- **A speed test**, `scripts/bench.sh`, that anybody can run on their own server.

### Changed

- The code is sorted into packages. [docs/STRUCTURE.md](docs/STRUCTURE.md) shows where
  things are.
- The README has a section [Security audit](README.md#security-audit): what the project
  checked itself, and what is still open.

### Fixed

- Going back to an older version needed Go on the server and five commands. Now it is
  one: `sudo hostq-update v0.25.0`.
- The installer could say that hostQ runs some seconds before the panel answered. Now it
  waits for it.
- SECURITY.md still said that updates are not signed. They are since v0.21.0.

### Security

No hole is known that this version closes. It makes these parts stricter:

- The checksums of the finished programs are part of what is signed. Install and update
  stop when a program is not the signed one.
- The first install checks the signature too, not only updates.
- Everybody can build the same files from the source and compare them. GitHub does it
  before each release.
- hostQ no longer puts a compiler on new servers.
- Clearing the stored pages of all websites changes the owner of one folder only, and
  never of what a link points to.

### Upgrade notes

- Press **Update** as always. This one update is still built on your server and takes a
  few minutes, because your installed updater does not know the finished programs yet.
- Nothing else to do. Websites do not need a refresh.
