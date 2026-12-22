# hostQ Production Hardening

hostQ runs as one native service behind Nginx.

## Supported Base OS

- Ubuntu 22.04, 24.04 or 26.04 LTS
- Debian 12
- 1 GB RAM / 1 vCPU minimum for small sites

## Network

- Allow only `22/tcp`, `80/tcp`, `443/tcp`, and FTP ports you intentionally use.
- hostQ listens on `PANEL_PUBLIC_PORT`; the default is `8090`.
- Close or restrict `8090` after HTTPS/domain access is working.
- Nginx should proxy panel traffic to `127.0.0.1:8090`.
- Use Cloudflare SSL mode **Full** or **Full strict** after origin SSL is installed.

## Accounts And Sessions

- `install.sh` generates the first admin username/password over SSH.
- Credentials are stored in `/etc/hostq/admin.json` with a bcrypt password hash.
- The panel uses signed, HTTP-only, same-site cookies. The signing key is random per server and stored in `/etc/hostq/session.key`. Delete that file and restart `hostq-panel` to sign everyone out.
- **Releases before v0.15.0 signed cookies with a public default key, which let anyone forge an admin login.** Update any older server right away.
- Change the generated password after first login.

## Web Server And Database

- Nginx is the only public web server. Apache is optional and listens on `127.0.0.1:8080` only.
- Installers before v0.15.0 pulled in Apache as a Certbot dependency, where it could take port 80 after a reboot. `sudo hostq doctor` moves it behind Nginx.
- New installs use MariaDB 12.3 LTS. Existing servers change version only through `sudo hostq upgrade-mariadb`.
- Run `sudo hostq security` regularly, and `sudo hostq security-update` to install Nginx, PHP and OpenSSL fixes.

## Files And Secrets

- File manager paths are locked under `/var/www`.
- `.env`, private keys, PEM/P12/PFX files, and common SSH key names are blocked by default.
- Deletes are permanent and require a browser confirmation prompt.

## Services

- The panel controls only a narrow service allowlist.
- No generic shell endpoint is exposed by the panel.
- Cron Manager writes only `/etc/cron.d/hostq-user-jobs`; review commands before adding them because cron runs without an interactive shell prompt.

## Backups And Updates

- Site backups are written under `/var/backups/hostq/sites/<domain>`.
- Automatic backups are controlled per site and run from `/etc/cron.d/hostq-backups`.
- Restore supports full site, files only, or database only; archive paths are validated before extraction.
- hostQ never updates itself. The **Updates** page and `hostq-update` do the same thing: download the GitHub tag tarball, create a backup, build the panel, restart `hostq-panel`, and put the previous version back if the new one does not start.

```bash
sudo hostq-update
sudo hostq-update v0.15.5
```

## Validation

Before publishing a release:

```bash
go test ./...
go build .
```
