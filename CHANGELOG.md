# Changelog

What changes for you in each version. Releases before v0.26.0 are described on
[GitHub](https://github.com/DreamyMonk/hostQ/releases).

## Next version

### Added

- **Rocky Linux 10 and AlmaLinux 10.** SELinux stays on, and hostQ works with
  `firewalld` there.
- **Move websites here.** A new hostQ server fetches websites from an old one: files,
  databases, certificates, scheduled tasks and settings. You run one line on the old
  server, which is only read. Scheduled tasks wait until you say that the DNS is changed.

### Changed

- **Each website on Apache has an Apache of its own**, which works as the website's
  own user. Before, all of them shared one Apache, and a `.htaccess` file could reach
  the PHP of other websites. A website now needs its own user before it can switch to
  Apache. After the update, press **Refresh all websites** to move the ones you have.
- **Add website asks who manages it**: you, or one of your customers. One customer can
  manage several websites, and can be added before the first one.
- **A website keeps its own Linux user for good.** The button to share the common user
  again is gone.
- **Valkey instead of Redis on new servers**, where the system offers it: Ubuntu 24.04
  and 26.04, and Debian 13. Plugins for Redis work with it as they are. A server that
  has Redis keeps it.

### Fixed

- The shared Redis got no memory limit when a website had its own before.
- Server Doctor did not look at the PHP of websites that run on Apache. It now finds and
  repairs a lost connection there too.
- Pure-FTPd stays off after it is installed, until you turn on FTP. Before, it ran with
  its own settings, which accept passwords without encryption.
- `hostq uninstall --all` left FTP on, with its ports open.
- Apache or a PHP version can no longer be removed while a website runs on it.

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
