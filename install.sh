#!/bin/bash
# hostQ - VPS setup script
# Target: Ubuntu 22.04/24.04/26.04 LTS, Debian 12/13, Rocky Linux 10 or AlmaLinux 10,
# run as root.
#
# Options (environment variables):
#   HOSTQ_ASSUME_YES=true    do not ask for confirmation
#   HOSTQ_WITH_APACHE=true   also install Apache as a private backend behind Nginx
#   PANEL_PUBLIC_PORT=8090   direct panel port
#   HOSTQ_SWAP_MB=2048       size of the swap file; 0 for none
#   HOSTQ_PANEL_BINARY=FILE  use this finished program instead of building one
#   HOSTQ_TUNE=true          size PHP, MariaDB and Nginx for the memory of a new server

set -euo pipefail
# A hardened server can give new files of root to root alone. MariaDB and PHP could
# then not read their settings, and would start without them. Files that hold a
# secret get their own permissions.
umask 022

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

log() { echo -e "${GREEN}[ok]${NC} $1"; }
warn() { echo -e "${YELLOW}[warn]${NC} $1"; }
error() { echo -e "${RED}[error]${NC} $1"; exit 1; }
header() { echo -e "\n${BLUE}=== $1 ===${NC}"; }

if [[ $EUID -ne 0 ]]; then error "Run as root: sudo bash install.sh"; fi
# A small Debian has no sudo; the commands shown below then go without it.
SUDO="sudo "; command -v sudo >/dev/null 2>&1 || SUDO=""
if [[ -n "${HOSTQ_PANEL_BINARY:-}" ]]; then
  HOSTQ_PANEL_BINARY="$(realpath -e "$HOSTQ_PANEL_BINARY")" || error "HOSTQ_PANEL_BINARY is not a file"
fi

header "hostQ VPS Setup"
echo "This script installs a lightweight hosting control panel:"
echo "  - hostQ panel as a systemd service"
echo "  - hostQ direct setup access on port 8090, encrypted"
echo "  - Nginx for the websites on ports 80 and 443"
echo "  - MariaDB 12.3 LTS"
echo "  - PHP 8.2, 8.3, 8.4, 8.5 FPM where available"
echo "  - Certbot, WP-CLI, Pure-FTPd, phpMyAdmin"
echo "  - PHP OPcache enabled by default; Redis optional from Services"
if [[ "${HOSTQ_SWAP_MB:-2048}" != "0" ]]; then
  echo "  - ${HOSTQ_SWAP_MB:-2048} MB of swap, unless the server already has some"
fi
if [[ "${HOSTQ_WITH_APACHE:-false}" == "true" ]]; then
  echo "  - Apache as a private .htaccess backend behind Nginx"
fi
echo ""
if [[ "${HOSTQ_ASSUME_YES:-false}" != "true" ]]; then
  read -r -p "Continue? [y/N] " confirm
  [[ "$confirm" =~ ^[Yy]$ ]] || exit 0
fi

export DEBIAN_FRONTEND=noninteractive

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
RHEL=false
WEB_USER=www-data
if (. /etc/os-release; [[ " ${ID:-} ${ID_LIKE:-} " == *" rhel "* ]]); then # Rocky Linux and AlmaLinux
  RHEL=true
  WEB_USER=nginx
  bash "$HERE/scripts/hostq-rhel.sh" check # before anything is changed
fi

apt-get() { # waits while Ubuntu's own automatic updates run, instead of failing
  local try out
  if [[ "${1:-}" != update ]]; then
    command apt-get -o DPkg::Lock::Timeout=600 "$@"
    return
  fi
  for try in {1..40}; do
    if out="$(command apt-get "$@" 2>&1)"; then return 0; fi
    [[ "$out" == *"Could not get lock"* ]] || break
    [[ "$try" != 1 ]] || echo "Another program is updating the system. Waiting for it..." >&2
    sleep 15
  done
  printf '%s\n' "$out" >&2
  return 1
}

# First, because installing and building can already need the extra memory.
header "Checking swap"
if bash "$(dirname "${BASH_SOURCE[0]}")/scripts/hostq-swap.sh" "${HOSTQ_SWAP_MB:-2048}"; then
  log "Swap checked"
else
  warn "Continuing without swap. Try again later with: ${SUDO}hostq add-swap"
fi

header "Updating system"
if [[ "$RHEL" == true ]]; then
  bash "$HERE/scripts/hostq-rhel.sh" base
else
apt-get update -qq
apt-get upgrade -y -qq
apt-get install -y -qq ca-certificates curl gnupg lsb-release unzip rsync git openssl cron ufw
fi

log "System updated"

# Since Debian 13, /tmp is in memory. A hosting server needs that memory for the
# websites, and big uploads or sorting in the database would not fit in it.
if [[ ! -f /etc/hostq/admin.json && "$(findmnt -no FSTYPE /tmp 2>/dev/null)" == tmpfs ]] \
   && ! grep -qE '^[^#]+[[:space:]]/tmp[[:space:]]' /etc/fstab \
   && [[ ! -e /etc/systemd/system/tmp.mount ]] && systemctl mask tmp.mount >/dev/null 2>&1; then
  log "/tmp will be on the disk instead of in memory after the next restart"
fi

if [[ -z "${HOSTQ_PANEL_BINARY:-}" ]]; then
  header "Installing build toolchain"
  if ! command -v go >/dev/null 2>&1; then
    if [[ "$RHEL" == true ]]; then dnf -y -q install golang; else apt-get install -y -qq golang-go; fi
  fi
  log "Native build toolchain ready"
fi

header "Installing Nginx"
if [[ "$RHEL" == true ]]; then bash "$HERE/scripts/hostq-rhel.sh" nginx; else apt-get install -y -qq nginx; fi
systemctl enable nginx
systemctl start nginx
log "Nginx $(nginx -v 2>&1 | sed 's#nginx version: ##') installed"

header "Installing MariaDB"
# 12.3 LTS from MariaDB's own repository, or the OS package where that has no
# build. An existing database server keeps its version (see the script).
bash "$(dirname "${BASH_SOURCE[0]}")/scripts/hostq-mariadb.sh" install
systemctl enable mariadb
systemctl start mariadb
MYSQL_CLI="$(command -v mariadb || command -v mysql)"
log "MariaDB $("$MYSQL_CLI" -N -B -e 'SELECT VERSION()' 2>/dev/null || echo '(version unknown)') ready"

header "Installing supported PHP versions"
if [[ "$RHEL" == true ]]; then
  bash "$HERE/scripts/hostq-rhel.sh" php
else
# PHP 8.2-8.5 side by side come from their maintainer's own repository. Where that
# has nothing for this system, the PHP that the system ships is used.
bash "$(dirname "${BASH_SOURCE[0]}")/scripts/hostq-php-source.sh" setup \
  || warn "The repository with every PHP version can't be used; using what the OS ships"
for VER in 8.2 8.3 8.4 8.5; do
  # On a server that already runs, a version that was switched off stays off.
  PHP_OFF=false
  [[ "$(systemctl is-enabled "php${VER}-fpm" 2>/dev/null || true)" != "disabled" ]] || PHP_OFF=true
  if apt-get install -y -qq \
    php${VER} php${VER}-fpm php${VER}-cli php${VER}-common \
    php${VER}-mysql php${VER}-curl php${VER}-gd php${VER}-mbstring \
    php${VER}-xml php${VER}-zip php${VER}-bcmath php${VER}-intl >/dev/null 2>&1; then
    if [[ "$PHP_OFF" == false ]]; then
      systemctl enable --now "php${VER}-fpm" >/dev/null 2>&1 || true
    fi
    log "PHP ${VER} installed"
  else
    warn "PHP ${VER} not available for this distro/repository"
  fi
done
update-alternatives --set php /usr/bin/php8.4 >/dev/null 2>&1 || true

header "Configuring PHP OPcache"
for VER in 8.2 8.3 8.4 8.5; do
  CONF="/etc/php/${VER}/mods-available/opcache.ini"
  if [[ -f "$CONF" ]]; then
    # Newer PHP has OPcache built in, and loading it again only logs warnings.
    # Without the priority, phpenmod adds a second link and PHP loads it twice.
    echo "; priority=10" > "$CONF"
    if ! "php${VER}" -n -m 2>/dev/null | grep -i '^Zend OPcache$' >/dev/null; then
      echo "zend_extension=opcache.so" >> "$CONF"
    fi
    rm -f "/etc/php/${VER}/"*/conf.d/20-opcache.ini # made by older versions of this script
    cat >> "$CONF" <<'EOF'
opcache.enable=1
opcache.enable_cli=0
opcache.memory_consumption=96
opcache.interned_strings_buffer=12
opcache.max_accelerated_files=20000
opcache.validate_timestamps=1
opcache.revalidate_freq=2
opcache.save_comments=1
EOF
    phpenmod -v "$VER" opcache >/dev/null 2>&1 || true
    systemctl try-restart "php${VER}-fpm" >/dev/null 2>&1 || true
  fi
done
log "PHP OPcache configured"
fi

header "Configuring optional Nginx FastCGI cache"
mkdir -p /var/cache/nginx/hostq-fastcgi
chmod 0755 /var/cache/nginx # an earlier installation could have made it for root alone
chown -R "$WEB_USER:$WEB_USER" /var/cache/nginx/hostq-fastcgi >/dev/null 2>&1 || true
cat > /etc/nginx/conf.d/hostq-fastcgi-cache.conf <<'EOF'
fastcgi_cache_path /var/cache/nginx/hostq-fastcgi levels=1:2 keys_zone=HOSTQ_FASTCGI:64m inactive=60m max_size=512m use_temp_path=off;
fastcgi_cache_key "$scheme$request_method$host$request_uri";
EOF
nginx -t >/dev/null 2>&1 && systemctl reload nginx || true
log "Nginx FastCGI cache zone ready"

header "Installing hosting tools"
if [[ "$RHEL" == true ]]; then
  bash "$HERE/scripts/hostq-rhel.sh" tools
else
# Not python3-certbot-apache: it depends on the full apache2 server, which then
# competes with Nginx for port 80 on every boot.
apt-get install -y -qq certbot python3-certbot-nginx pure-ftpd pure-ftpd-common rclone
# FTP stays off until the administrator turns it on, on the "SFTP & FTP" page of a
# website. SFTP needs nothing of this. A server that already uses it keeps it.
if ! ufw status 2>/dev/null | grep -q '^21/tcp .*ALLOW'; then
  systemctl disable pure-ftpd >/dev/null 2>&1 || true
  systemctl stop pure-ftpd >/dev/null 2>&1 || true # "disable --now" does not stop this one
fi
fi

# WP-CLI is installed only if it matches the checksum its makers publish.
WP_CLI_URL="https://raw.githubusercontent.com/wp-cli/builds/gh-pages/phar/wp-cli.phar"
WP_CLI_TMP="$(mktemp)"
WP_CLI_OK=false
for try in 1 2 3 4 5; do # GitHub sometimes refuses one of the two for a moment
  [[ "$try" == 1 ]] || sleep $((try * 3))
  curl -fsSL --retry 2 -m 300 -o "$WP_CLI_TMP" "$WP_CLI_URL" || continue
  WP_CLI_SUM="$(curl -fsSL --retry 2 -m 60 "${WP_CLI_URL}.sha512" | awk '{print $1}' | head -n1 || true)"
  if [[ "$WP_CLI_SUM" =~ ^[0-9a-f]{128}$ ]] && echo "${WP_CLI_SUM}  ${WP_CLI_TMP}" | sha512sum -c --status; then
    install -m 0755 "$WP_CLI_TMP" /usr/local/bin/wp
    WP_CLI_OK=true
    break
  fi
done
if [[ "$WP_CLI_OK" != true ]]; then
  warn "WP-CLI was not installed, because it could not be downloaded and checked. WordPress tools will not work until you run the installer again."
fi
rm -f "$WP_CLI_TMP"

if [[ "$RHEL" != true ]]; then # there it came with the tools
# phpMyAdmin: pre-seed debconf so the install is fully non-interactive. The
# debian package otherwise prompts for which web server to configure (nginx is
# not in its list) and for dbconfig-common credentials, which is why
# `apt-get install -y phpmyadmin` was silently failing.
header "Installing phpMyAdmin"
PMA_DB_PASS="$(openssl rand -base64 24 | tr -d '/+=' | cut -c1-24)"
apt-get install -y -qq debconf-utils >/dev/null 2>&1 || true
debconf-set-selections <<DEBCONF
phpmyadmin phpmyadmin/dbconfig-install boolean true
phpmyadmin phpmyadmin/app-password-confirm password ${PMA_DB_PASS}
phpmyadmin phpmyadmin/mysql/admin-pass password ${PMA_DB_PASS}
phpmyadmin phpmyadmin/mysql/app-pass password ${PMA_DB_PASS}
phpmyadmin phpmyadmin/password-confirm password ${PMA_DB_PASS}
phpmyadmin phpmyadmin/setup-password password ${PMA_DB_PASS}
phpmyadmin phpmyadmin/reconfigure-webserver multiselect
phpmyadmin phpmyadmin/mysql/admin-user string root
DEBCONF
if DEBIAN_FRONTEND=noninteractive apt-get install -y -qq phpmyadmin; then
  log "phpMyAdmin package installed"
else
  warn "phpMyAdmin package install failed; you can rerun later with: sudo apt-get install -y phpmyadmin"
fi
fi

# The panel serves phpMyAdmin itself and gives it a Linux user of its own when it
# starts (pmauser.go). Older settings may still include this file.
mkdir -p /etc/nginx/snippets
cat > /etc/nginx/snippets/hostq-pma.conf <<'NGINX'
# hostQ: phpMyAdmin is only in the panel, at /phpmyadmin/ on the panel's address.
# The panel serves it itself. Nginx has nothing to do with it any more.
NGINX

# Default :80 vhost for a bare IP or any hostname that doesn't match a website.
# Without it, nginx answers those with one of the websites.
cat > /etc/nginx/sites-available/hostq-default <<'NGINX'
# hostQ default vhost: answers any unmatched host on :80 with a 404, so this
# cannot accidentally serve a site.
server {
    listen 80 default_server;
    listen [::]:80 default_server;
    server_name _;
    access_log /var/log/nginx/hostq-default.access.log combined;

    allow 127.0.0.1;
    allow ::1;
    deny all;
    include snippets/hostq-pma.conf;

    location / {
        return 404 "hostQ default vhost. Add a site or use a real domain.\n";
    }
}
NGINX
# Only one website can be the default. "00-" keeps this one first; the panel
# uses the same name.
rm -f /etc/nginx/sites-enabled/default /etc/nginx/sites-enabled/hostq-default
ln -sf /etc/nginx/sites-available/hostq-default /etc/nginx/sites-enabled/00-hostq-default
nginx -t >/dev/null 2>&1 && systemctl reload nginx || warn "Default vhost write triggered nginx -t errors; check 'sudo nginx -t' output"
log "Default Nginx vhost ready"

log "Certbot, WP-CLI, Pure-FTPd, and phpMyAdmin installed"

header "Setting up hostQ panel"
PANEL_DIR="/opt/hostq"
# Running the installer again must not undo a panel that was moved to another
# address, or closed to the outside.
OLD_ADDR="$(sed -n 's/^HOSTQ_ADDR=//p' "$PANEL_DIR/.env.local" 2>/dev/null | tail -n1 || true)"
if [[ -n "${PANEL_PUBLIC_PORT:-}" && -n "$OLD_ADDR" ]]; then
  OLD_ADDR="${OLD_ADDR%:*}:${PANEL_PUBLIC_PORT}"
fi
PANEL_ADDR="${HOSTQ_ADDR:-${OLD_ADDR:-0.0.0.0:${PANEL_PUBLIC_PORT:-8090}}}"
PANEL_PUBLIC_PORT="${PANEL_ADDR##*:}"
PANEL_IS_PUBLIC=true
case "$PANEL_ADDR" in 127.*|localhost:*|"[::1]:"*) PANEL_IS_PUBLIC=false ;; esac
mkdir -p "$PANEL_DIR" /etc/hostq
chmod 700 /etc/hostq

if [[ -f "./go.mod" ]]; then
  SOURCE_DIR="$(pwd)"
  if [[ "$SOURCE_DIR" != "$PANEL_DIR" ]]; then
    if [[ "$RHEL" == true ]]; then # SELinux does not let rsync write here when a service starts it
      find "$PANEL_DIR" -mindepth 1 -maxdepth 1 ! -name .env.local -exec rm -rf {} +
      tar -c --exclude=./.env.local . | tar -x --no-same-owner -C "$PANEL_DIR"
    else
      rsync -a --delete --exclude .env.local ./ "$PANEL_DIR/"
    fi
    log "Copied hostQ files to $PANEL_DIR"
  else
    log "Using hostQ files already in $PANEL_DIR"
  fi
else
  warn "Run this script from the hostQ directory"
fi

if [[ ! -f "$PANEL_DIR/.env.local" && -f "$PANEL_DIR/.env.example" ]]; then
  cp "$PANEL_DIR/.env.example" "$PANEL_DIR/.env.local"
  warn "Created .env.local"
fi
touch "$PANEL_DIR/.env.local"
chmod 600 "$PANEL_DIR/.env.local" # it can hold the key that signs logins
# Older installers wrote this; nothing reads it.
sed -i '/^HOSTQ_ALLOW_INSECURE_HTTP=/d' "$PANEL_DIR/.env.local"
grep -q '^HOSTQ_ADDR=' "$PANEL_DIR/.env.local" \
  && sed -i "s/^HOSTQ_ADDR=.*/HOSTQ_ADDR=${PANEL_ADDR}/" "$PANEL_DIR/.env.local" \
  || echo "HOSTQ_ADDR=${PANEL_ADDR}" >> "$PANEL_DIR/.env.local"

install -m 0750 -o root -g root "$PANEL_DIR/scripts/hostq-update.sh" /usr/local/bin/hostq-update

cd "$PANEL_DIR"
if [[ -n "${HOSTQ_PANEL_BINARY:-}" ]]; then
  # In two steps, because a program that runs cannot be written to.
  install -m 0755 -o root -g root "$HOSTQ_PANEL_BINARY" /usr/local/bin/hostq-panel.new
  mv -f /usr/local/bin/hostq-panel.new /usr/local/bin/hostq-panel
  log "Installed the finished program, $(/usr/local/bin/hostq-panel version)"
else
# On the disk: since Debian 13, /tmp is in memory and too small for this.
BUILD_TMP="$(mktemp -d /var/tmp/hostq-build.XXXXXX)"
trap 'rm -rf "$BUILD_TMP"' EXIT
(
  export CGO_ENABLED=0
  if NEW_GO="$(bash scripts/hostq-go.sh "$BUILD_TMP")"; then
    export PATH="$NEW_GO:$PATH" GOTOOLCHAIN=local
    unset GOROOT
  else
    warn "Building with the Go of this system, which may be older"
  fi
  go mod download
  TMPDIR="$BUILD_TMP" go build -trimpath -ldflags="-s -w" -o /usr/local/bin/hostq-panel .
  log "Built /usr/local/bin/hostq-panel with $(go env GOVERSION)"
)
rm -rf "$BUILD_TMP"
fi
# `hostq` convenience alias so operators can run recovery commands like
# `hostq doctor` (detect + restore zero-byte nginx vhosts, validate, reload).
ln -sf /usr/local/bin/hostq-panel /usr/local/bin/hostq
# Security hardening: server_tokens off + PHP-FPM hardening ini
# (cgi.fix_pathinfo=0 etc.). Each file is kept only if nginx -t / php-fpm -t pass.
/usr/local/bin/hostq-panel harden || warn "hostq harden reported a problem; run '${SUDO}hostq security' to review"

# Ubuntu 22.04 has an rclone that is too old for backups to Cloudflare R2.
/usr/local/bin/hostq-panel update-rclone || warn "Backups to Cloudflare R2 may not work yet; retry with: ${SUDO}hostq update-rclone"

# Apache is optional and only ever a loopback backend. If another package pulled
# it in, this also moves it off port 80 so it cannot block Nginx.
if [[ "${HOSTQ_WITH_APACHE:-false}" == "true" ]] \
   || [[ "$RHEL" != true && "$(dpkg-query -W -f='${db:Status-Status}' apache2 2>/dev/null)" == "installed" ]] \
   || { [[ "$RHEL" == true ]] && rpm -q httpd >/dev/null 2>&1; }; then
  header "Configuring Apache behind Nginx"
  if /usr/local/bin/hostq-panel install-apache; then
    log "Apache backend ready on 127.0.0.1:8080"
  else
    warn "Apache setup did not finish; retry with: ${SUDO}hostq install-apache"
  fi
fi

NEW_SERVER=false
[[ -f /etc/hostq/admin.json ]] || NEW_SERVER=true
ADMIN_USER="admin"
ADMIN_PASS="$(openssl rand -base64 24 | tr -d '/+=' | cut -c1-20)"
if [[ ! -f /etc/hostq/admin.json ]]; then
  INIT_OUTPUT="$(HOSTQ_ADMIN_USER="$ADMIN_USER" HOSTQ_ADMIN_PASS="$ADMIN_PASS" /usr/local/bin/hostq-panel init-admin)"
  log "Generated hostQ admin credentials"
else
  INIT_OUTPUT="Existing admin account found; not regenerated."
  ADMIN_PASS=""
  warn "Existing /etc/hostq/admin.json found; admin credentials were not regenerated"
fi

cat > /etc/systemd/system/hostq-panel.service <<EOF
[Unit]
Description=hostQ hosting control panel
After=network.target nginx.service mariadb.service

[Service]
Type=simple
Environment=HOSTQ_ADDR=${PANEL_ADDR}
Environment=HOSTQ_DATA_DIR=/etc/hostq
Environment=WEB_ROOT=/var/www
EnvironmentFile=-${PANEL_DIR}/.env.local
ExecStart=/usr/local/bin/hostq-panel
Restart=always
RestartSec=3
User=root
WorkingDirectory=${PANEL_DIR}
NoNewPrivileges=false
NotifyAccess=main

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable hostq-panel
systemctl restart hostq-panel # also when an older version is running
log "hostQ service started"

touch /etc/cron.d/hostq-user-jobs
chmod 0644 /etc/cron.d/hostq-user-jobs
cat > /etc/cron.d/hostq-backups <<EOF
SHELL=/bin/bash
PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
17 * * * * root /usr/local/bin/hostq-panel run-backups >/var/log/hostq-backups.log 2>&1
EOF
chmod 0600 /etc/cron.d/hostq-backups
( umask 077; touch /var/log/hostq-backups.log ) && chmod 0600 /var/log/hostq-backups.log
CRON=cron; [[ "$RHEL" != true ]] || CRON=crond
systemctl enable --now "$CRON" >/dev/null 2>&1 || warn "cron does not run, so backups and scheduled tasks will not start: systemctl status $CRON"
log "Automatic backup runner installed"

systemctl disable --now hostq >/dev/null 2>&1 || true

header "Configuring Nginx"
# The panel is never served over plain HTTP. When it starts, it makes the default
# website send visitors of the bare IP address to its own encrypted port.
rm -f /etc/nginx/sites-enabled/hostq /etc/nginx/sites-available/hostq /etc/nginx/sites-enabled/hostq-go
nginx -t
systemctl reload nginx
log "Nginx configured"

header "Firewall"
# SSH may use another port. The one this session came in on is the last to close.
SSH_PORTS="$( { sshd -T 2>/dev/null | awk '$1 == "port" {print $2}'; ss -Htlnp 2>/dev/null | sed -n 's/.*:\([0-9]\+\) .*"sshd".*/\1/p'; echo "${SSH_CONNECTION:-}" | awk '{print $4}'; } | grep -E '^[0-9]+$' | sort -un || true)"
FIREWALL_ON=false
if [[ "$RHEL" == true ]]; then
  PANEL_PORT=-
  [[ "$PANEL_IS_PUBLIC" != true ]] || PANEL_PORT="$PANEL_PUBLIC_PORT"
  # shellcheck disable=SC2086 # one word for each port
  if bash "$HERE/scripts/hostq-rhel.sh" firewall "$PANEL_PORT" ${SSH_PORTS:-22}; then FIREWALL_ON=true; fi
else
for port in ${SSH_PORTS:-22}; do
  ufw allow "$port/tcp" comment SSH >/dev/null 2>&1 || true
done
ufw allow 80/tcp comment HTTP >/dev/null 2>&1 || true
ufw allow 443/tcp comment HTTPS >/dev/null 2>&1 || true
if [[ "$PANEL_IS_PUBLIC" == true ]]; then
  ufw allow "${PANEL_PUBLIC_PORT}/tcp" comment hostQ >/dev/null 2>&1 || true
fi
# When the rules cannot be loaded, "block everything" can stay without the rules that
# open SSH, and nobody gets in any more. Then no firewall is better than this one.
if ! ufw --force enable >/dev/null 2>&1; then
  ufw disable >/dev/null 2>&1 || true
  for tool in iptables ip6tables; do "$tool" -P INPUT ACCEPT >/dev/null 2>&1 || true; done
fi
if LC_ALL=C ufw status 2>/dev/null | grep -q '^Status: active'; then FIREWALL_ON=true; fi
fi
if [[ "$FIREWALL_ON" == true ]]; then
  log "Firewall on: SSH, the websites$([[ "$PANEL_IS_PUBLIC" != true ]] || echo " and the panel") stay open"
else
  warn "The firewall could not be turned on. Look at the page Firewall of the panel"
fi

# A new server gets settings that fit its memory. One that already works keeps
# its own until somebody asks.
header "Memory and speed"
if [[ "$NEW_SERVER" == true && "${HOSTQ_TUNE:-true}" == "true" ]]; then
  /usr/local/bin/hostq-panel tune || warn "Some settings were not changed. Look at: ${SUDO}hostq tune --check"
else
  log "Settings kept. To size them for this server: ${SUDO}hostq tune --check"
fi

# The first start takes some seconds more, because the panel prepares phpMyAdmin and
# its own users. Nobody should be sent to an address that does not answer yet.
READY=false
ANSWERS_AT="${PANEL_ADDR/#0.0.0.0:/127.0.0.1:}"
ANSWERS_AT="${ANSWERS_AT/#:/127.0.0.1:}"
for _ in $(seq 90); do
  if curl -fsS -m 3 "http://$ANSWERS_AT/healthz" >/dev/null 2>&1; then READY=true; break; fi
  sleep 1
done

header "Setup complete"
[[ "$READY" == true ]] || warn "The panel does not answer yet. Look at: journalctl -u hostq-panel -n 50"
# The server's own address, without asking an outside service. Behind NAT (AWS,
# Google Cloud) that is a private one, which would not help.
SERVER_IP="$(ip -4 route get 1.1.1.1 2>/dev/null | sed -n 's/.* src \([0-9.]*\).*/\1/p' | head -n1 || true)"
case "$SERVER_IP" in ""|10.*|192.168.*|172.1[6-9].*|172.2[0-9].*|172.3[01].*|100.6[4-9].*|100.[7-9][0-9].*) SERVER_IP="your-server-ip" ;; esac
echo ""
if [[ "$PANEL_IS_PUBLIC" == true ]]; then
  echo -e "${GREEN}hostQ is running at: https://${SERVER_IP}:${PANEL_PUBLIC_PORT}${NC}"
  echo ""
  echo "Your browser will warn once, because the server made this certificate itself."
  echo "The connection is encrypted. To be sure that it is this server, compare the"
  echo "SHA-256 fingerprint in the browser's certificate details with this one:"
  echo "  $(HOSTQ_DATA_DIR=/etc/hostq /usr/local/bin/hostq-panel fingerprint || echo unavailable)"
  echo ""
  echo "Next, give the panel its own hostname with a free certificate on the"
  echo "Account & Access page, sign in there, and close the setup port:"
  if [[ "$RHEL" == true ]]; then
    echo "  ${SUDO}firewall-cmd --permanent --remove-service=hostq && ${SUDO}firewall-cmd --reload"
  else
    echo "  ${SUDO}ufw delete allow ${PANEL_PUBLIC_PORT}/tcp"
  fi
else
  echo -e "${GREEN}hostQ is running on ${PANEL_ADDR}. Open it at the domain you gave it.${NC}"
fi
if [[ -n "$ADMIN_PASS" ]]; then
  echo ""
  echo -e "${YELLOW}${INIT_OUTPUT}${NC}"
  echo ""
  echo "Save this password now. It is shown only once."
else
  echo "Use the existing admin account in /etc/hostq/admin.json."
fi
echo ""
echo "Useful commands:"
echo "  systemctl status hostq-panel --no-pager -l"
echo "  journalctl -u hostq-panel -f"
echo "  ${SUDO}hostq-update            # latest GitHub release (asks first)"
echo "  ${SUDO}hostq-update v0.21.0    # a specific release"
echo "  hostq status        # health snapshot (nginx, php-fpm, panel, ssl, sites)"
echo "  hostq validate      # nginx -t + php-fpm config test (read-only)"
echo "  ${SUDO}hostq doctor   # restore missing/zero-byte nginx configs, validate + reload"
echo "  ${SUDO}hostq repair   # regenerate every vhost from /etc/hostq/sites/*.json"
echo "  ${SUDO}hostq rebuild  # idempotent regenerate from metadata"
echo "  ${SUDO}hostq backup   # snapshot all vhosts into the revision history"
echo "  ${SUDO}hostq restore [domain] [#N]  # roll back to a saved good config"
echo "  hostq deploy-log    # tail the configuration deployment journal"
echo "  ${SUDO}hostq pma-repair  # fix phpMyAdmin control user + configuration storage"
echo "  hostq security         # nginx/PHP/OpenSSL CVE check + risky config scan (read-only)"
echo "  ${SUDO}hostq security-update  # upgrade nginx/PHP/OpenSSL from apt + harden (explicit, never automatic)"
echo "  ${SUDO}hostq install-apache   # optional .htaccess backend behind Nginx"
echo "  ${SUDO}hostq tune             # size PHP, MariaDB and Nginx for this server (--check, --undo)"
echo "  ${SUDO}hostq add-swap         # create 2 GB of swap if the server has none"
echo "  ${SUDO}hostq upgrade-mariadb  # move an older MariaDB to 12.3 LTS (backs up first)"
echo "  ${SUDO}mariadb-secure-installation"
