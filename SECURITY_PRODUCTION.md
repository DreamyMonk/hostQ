# hostQ Production Hardening

hostQ runs as one native service behind Nginx. **Security setup** in the panel checks
the main points of this page on your server and shows which ones are left.

## Supported Base OS

- Ubuntu 22.04, 24.04 or 26.04 LTS
- Debian 12 or 13
- Rocky Linux 10 or AlmaLinux 10, with SELinux on
- 1 GB RAM / 1 vCPU minimum for small sites

## Network

- Allow only your SSH port, `80/tcp` and `443/tcp`. FTP is installed but turned off, because it sends passwords unencrypted. Use SFTP instead.
- hostQ listens on `PANEL_PUBLIC_PORT`; the default is `8090`. That port speaks HTTPS from the first start, with a certificate the server makes itself (`/etc/hostq/panel-cert.crt`). Plain HTTP from other machines is redirected to HTTPS.
- Check that you reached your own server by comparing the certificate's fingerprint with `sudo hostq fingerprint`.
- Give the panel a hostname with a Let's Encrypt certificate on **Account & Access**, then close or restrict `8090`.
- Under that hostname, Nginx passes the panel's traffic to `127.0.0.1:8090`. Only connections from the server itself, such as this one or an SSH tunnel, may use plain HTTP there.
- Open the panel by its own hostname or the server's IP address, never by the name of a website. Browsers send cookies to every port of a name, so a website would get your session. hostQ refuses to work there, and Nginx keeps the panel's cookie away from the websites. Websites made by older releases get that rule with **Refresh all websites**, or `sudo hostq rebuild`.
- Use Cloudflare SSL mode **Full** or **Full strict** after origin SSL is installed.

## Accounts And Sessions

- `install.sh` generates the first admin username/password over SSH.
- Credentials are stored in `/etc/hostq/admin.json` with a bcrypt password hash.
- The panel uses signed, HTTP-only, same-site cookies. The signing key is random per server and stored in `/etc/hostq/session.key`. Delete that file and restart `hostq-panel` to sign everyone out.
- **Releases before v0.15.0 signed cookies with a public default key, which let anyone forge an admin login.** Update any older server right away.
- Change the generated password after first login. Changing it signs out every other session.
- After 10 wrong passwords, an address has to wait 15 minutes. Failed logins are in the activity log with their address. If you put a proxy of your own in front of the panel, everybody who comes through it shares these 10 tries: hostQ believes only its own Nginx about who a visitor is.
- Turn on **Two-step login** on Account & Access. If the phone is lost, `sudo hostq 2fa-off` turns it off. Customers turn it on themselves, and you can turn it off on **Customers** when one lost the phone.
- Limit who can open the admin panel with **Account > Admin IP allowlist** where you can. It covers every administrator page.
- The panel accepts forms only from its own pages. A website on the same domain or server cannot send one in your name.
- Signing out ends that session on the server too. To end every session, change the password.

## Websites On One Server

- Site programs (WP-CLI, Composer, Artisan) run as the user of the website, never as root.
- phpMyAdmin opens through the panel, after sign-in, and never receives the panel's session cookie. Neither the server's bare address nor the websites serve it. Websites made by older releases lose their public `/phpmyadmin` with **Refresh all websites**, or `sudo hostq rebuild`.
- Every new website has its own user. Websites made before v0.20.0 share `www-data`: a hacked one can read the files of the others that share it, including their database passwords. Separate all of them with the button on **Websites & Domains**. For WordPress websites that you update from hostQ, also turn on **Web server > Lock code**. Put customers who must not be able to affect each other on separate servers.
- The part of hostQ that talks to the internet runs as `hostq-web`, without root rights. The part that does the work is root. Whoever has the admin password controls the server.

## Web Server And Database

- Nginx is the only public web server. Apache is optional and listens on `127.0.0.1:8080` only.
- Installers before v0.15.0 pulled in Apache as a Certbot dependency, where it could take port 80 after a reboot. `sudo hostq doctor` moves it behind Nginx.
- New installs use MariaDB 12.3 LTS. Existing servers change version only through `sudo hostq upgrade-mariadb`.
- Run `sudo hostq security` regularly, and `sudo hostq security-update` to install Nginx, PHP and OpenSSL fixes.

## Files And Secrets

- File manager paths are locked under `/var/www`.
- Links inside a website cannot lead the file manager, backups or scans out of `/var/www`. The file manager works with the website's own file rights, so it cannot change files that belong to root. **Make writable** or **Reset file permissions** gives them to the website.
- Nginx refuses hidden files such as `.env` and `.git`. Websites made by older releases get this rule with **Refresh all websites** on the Websites page, or `sudo hostq rebuild`.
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
sudo hostq-update v0.21.0
```

## Validation

Before publishing a release:

```bash
go test ./...
go build .
```
