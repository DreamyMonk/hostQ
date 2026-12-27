# Changelog

What changes for you in each version. Releases before v0.26.0 are described on
[GitHub](https://github.com/DreamyMonk/hostQ/releases).

## v0.26.0 (not released yet)

### Added

- **Install with one line.** The script fetches the latest release, checks its
  signature and starts the installer.
- **Finished programs** for Intel, AMD and ARM servers. An update takes seconds, and a
  new server needs no Go and no compiler.
- **`hostq uninstall`** removes the panel and leaves your websites online. With `--all`
  it deletes the websites, databases and backups too. It asks for a word first.

### Changed

- The README has a section [Security audit](README.md#security-audit): what the project
  checked itself, and what is still open.
- The checksums of the finished programs are part of what is signed. Install and update
  stop when a program is not the signed one.
- Everybody can build the same files from the source and compare them. GitHub does it
  for every release.
- The code is sorted into packages. [docs/STRUCTURE.md](docs/STRUCTURE.md) shows where
  things are.

### Fixed

- The steps for going back to an older version needed Go on the server. Now it is one
  command: `sudo hostq-update v0.25.0`.
- SECURITY.md still said that updates are not signed. They are since v0.21.0.

### Upgrade notes

- Nothing to do. The first update to this version is still built on your server, because
  your installed updater does not know the finished programs yet.
