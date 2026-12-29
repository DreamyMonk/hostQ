# hostQ technical guide

Two steps: install, then harden. For a guide without Linux knowledge, see the
[simple guide](GUIDE-SIMPLE.md).

> This is a beta, and a part of it runs as root. Read [SECURITY.md](../SECURITY.md) first and
> use a fresh server: Ubuntu 22.04, 24.04 or 26.04 LTS, Debian 12 or 13,
> or Rocky Linux 10 or AlmaLinux 10.

## Step 1: Install

As root:

```bash
curl -fsSL https://dreamymonk.github.io/hostQ/install.sh | bash
```

The script downloads the latest release, checks its signature, and starts the installer.
The program comes finished, so nothing is built on the server. To read the script first:

```bash
curl -fsSL https://dreamymonk.github.io/hostQ/install.sh -o hostq-install.sh
less hostq-install.sh
bash hostq-install.sh
```

Or build hostQ on the server, from source that you can read and change:

```bash
apt-get update && apt-get install -y git    # Rocky Linux and AlmaLinux: dnf install -y git
git clone --depth 1 https://github.com/DreamyMonk/hostQ.git /opt/hostq
cd /opt/hostq && bash install.sh
```

Put these in front of the last `bash` to change what it does, for example
`curl … | HOSTQ_WITH_APACHE=true bash`:

| Variable | Default | Effect |
|---|---|---|
| `HOSTQ_WITH_APACHE` | `false` | Also install Apache behind Nginx, for `.htaccess` |
| `HOSTQ_ASSUME_YES` | `false` | Skip the confirmation (scripts, cloud-init) |
| `PANEL_PUBLIC_PORT` | `8090` | Port for direct panel access |
| `HOSTQ_VERSION` | latest | Install this release, such as `v0.27.0` (not with `install.sh` itself) |
| `HOSTQ_SWAP_MB` | `2048` | Size of the swap file in MB; `0` for none |

What it installs:

| Component | Version |
|---|---|
| Nginx | From your OS, with its security patches |
| MariaDB | 12.3 LTS from MariaDB's own repository |
| PHP-FPM | 8.2, 8.3, 8.4 and 8.5, where available |
| Tools | Certbot, phpMyAdmin, WP-CLI, rclone, and Pure-FTPd (installed but turned off). SFTP logins use OpenSSH |
| Swap | 2 GB in `/hostq.swap`, unless the server already has swap |

It turns on the firewall and opens 80, 443, 8090 and the ports SSH listens on. Before you
close your session, check with `sudo ufw status`, or on Rocky Linux and AlmaLinux with
`sudo firewall-cmd --list-all`.

The admin login is printed once, at the end. Open `https://your-server-ip:8090`
and compare the certificate's SHA-256 fingerprint with the one that this prints:

```bash
sudo hostq fingerprint
```

## Step 2: Harden and check

**Security setup** (`/security-setup`) shows which of these steps are done on this
server, and which websites are left. It only reads.

1. **Account & Access**: change the password, then turn on **Two-step login**.
2. **Account & Access > Panel address**: give the panel a hostname with a Let's
   Encrypt certificate, and sign in there. Then close the setup port:

   ```bash
   sudo ufw delete allow 8090/tcp
   ```

3. **Account & Access > Admin IP allowlist**: add your address if it does not
   change, then turn the list on.
4. New websites have their own Linux user and PHP-FPM pool. If **Websites &
   Domains** shows websites that still share `www-data`, make a backup and press
   **Separate them**: a shared website can read most files of the others.
   Then turn on **Web server > Lock code** for WordPress websites that you update
   from hostQ, and press **Block** under **Starting other programs** for websites
   from an older hostQ.
5. **Backup Storage**: add a destination outside the server, then choose it on
   each website's **Backups** page.
6. Check the result:

   ```bash
   sudo hostq validate
   sudo hostq status
   sudo hostq security
   ```

## Reference

| What | Where |
|---|---|
| Panel settings, login, site records | `/etc/hostq/` |
| Websites | `/var/www/<domain>/htdocs` |
| Backups | `/var/backups/hostq/` |
| Source | `/opt/hostq` |
| Memory and tuning | `sudo hostq tune --check`, see [Performance and memory](PERFORMANCE.md) |
| Service and log | `systemctl status hostq-panel`, `journalctl -u hostq-panel` |

Locked out:

```bash
sudo hostq reset-password   # new password
sudo hostq 2fa-off          # lost phone
sudo hostq allowlist-off    # wrong address in the allowlist
```

**Updating.** Open **Updates** in the panel and press the button, or run
`sudo hostq-update`. Both install published releases only, and only when you ask.

After an update from v0.20.2 or older, open **Websites & Domains** and press
**Refresh all websites**. That gives your websites the new speed and protection.

**Repairs.** **Server Doctor** repairs crashed services by itself. Choose **Ask first**
if you want to press the button yourself, or **Off** if another tool does this.

All commands are listed in the [README](../README.md#commands). The production
checklist is in [SECURITY_PRODUCTION.md](../SECURITY_PRODUCTION.md).
