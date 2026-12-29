#!/bin/bash
# Prepares Rocky Linux 10 and AlmaLinux 10 for hostQ. install.sh calls it. What
# differs from Debian and Ubuntu is done here, so that everything after it is the same.
#
#   hostq-rhel.sh check   can hostQ run here? Changes nothing
#   hostq-rhel.sh base    repositories and tools
#   hostq-rhel.sh selinux rules for the folders of hostQ; part of base
#   hostq-rhel.sh nginx   Nginx, with the folders that hostQ uses
#   hostq-rhel.sh php     PHP 8.2 to 8.5 from Remi's repository
#   hostq-rhel.sh tools   Certbot, rclone and phpMyAdmin
#   hostq-rhel.sh firewall PANEL-PORT SSH-PORT...

set -euo pipefail

REMI="https://rpms.remirepo.net/enterprise"
REMI_FPR="CF1DF0057CE85DFF5B2F2A37C2FD3B2C2A0948E4"

say()  { echo "[rhel] $*"; }
fail() { echo "[rhel] ERROR: $*" >&2; exit 1; }
get()  { dnf -y -q install "$@"; }

cmd_check() {
  local version
  version="$(. /etc/os-release && echo "${VERSION_ID%%.*}")"
  [[ "$version" == 10 ]] || fail "hostQ needs version 10 of this system, and this is ${version:-unknown}"
}

selinux_on() { [[ "$(getenforce 2>/dev/null || echo Disabled)" != Disabled ]]; }

# SELinux allows Nginx and PHP only what it knows. This adds the folders of hostQ, and
# what websites need: connections (updates, payments, the database) and mail. It stays
# on, and everything else stays forbidden. MariaDB from its makers would run without
# the protection of a database, and websites could not reach it. (Its folder /usr/sbin
# is called /usr/bin here.)
cmd_selinux() {
  if ! selinux_on; then say "SELinux is off, so it needs no rules"; return 0; fi
  get policycoreutils-python-utils
  semanage import <<'RULES'
fcontext -a -f a -t httpd_sys_rw_content_t '/var/www(/.*)?'
fcontext -a -f a -t httpd_sys_rw_content_t '/var/lib/hostq-cache(/.*)?'
fcontext -a -f a -t httpd_sys_rw_content_t '/var/lib/hostq-pma(/.*)?'
fcontext -a -f a -t httpd_sys_content_t '/var/lib/hostq-acme(/.*)?'
fcontext -a -f a -t httpd_var_run_t '/var/lib/php/sessions(/.*)?'
fcontext -a -f a -t httpd_var_run_t '/run/php(/.*)?'
fcontext -a -f a -t httpd_var_run_t '/run/hostq-apache-[^/]+(/.*)?'
fcontext -a -f a -t redis_var_run_t '/var/lib/hostq-redis(/.*)?'
fcontext -a -f f -t mysqld_exec_t '/usr/bin/mariadbd'
fcontext -a -f f -t ftpd_exec_t '/usr/bin/pure-ftpd'
boolean -m --on httpd_can_network_connect
boolean -m --on httpd_can_sendmail
boolean -m --on httpd_setrlimit
RULES
  # FTP may change websites, and nothing else on the server.
  local rules; rules="$(mktemp -d)"
  cat > "$rules/hostq-ftp.cil" <<'CIL'
(allow ftpd_t httpd_sys_rw_content_t (dir (getattr search open read lock ioctl write add_name remove_name create rename reparent rmdir setattr)))
(allow ftpd_t httpd_sys_rw_content_t (file (getattr open read lock ioctl map write append create rename unlink link setattr)))
(allow ftpd_t httpd_sys_rw_content_t (lnk_file (getattr read unlink rename)))
CIL
  semodule -i "$rules/hostq-ftp.cil" || say "the SELinux rules for FTP were not accepted, so FTP may not work"
  rm -rf "$rules"
  mkdir -p /var/www
  restorecon -R /var/www
  local f; for f in /usr/sbin/mariadbd /usr/sbin/pure-ftpd; do [[ ! -e "$f" ]] || restorecon "$f"; done
  say "SELinux knows the folders of hostQ and stays on"
}

cmd_base() {
  dnf -y -q upgrade
  get epel-release dnf-plugins-core
  dnf config-manager --set-enabled crb
  get ca-certificates curl gnupg2 unzip rsync git tar openssl cronie logrotate acl procps-ng iproute \
    openssh-clients policycoreutils
  systemctl enable --now crond >/dev/null 2>&1 || true
  cmd_selinux
}

# Nginx reads the websites from sites-enabled, as on Debian. Its own default website
# has to go: it answers on port 80 for every unknown name, phpMyAdmin included.
nginx_conf() { # reads nginx.conf, writes the new one
  awk '
    !main && /^events[ \t]*\{/ { print "include /etc/nginx/modules-enabled/*.conf;"; print ""; main = 1 }
    /^http[ \t]*\{/ { http = 1 }
    http && !depth && /^[ \t]*server[ \t]*\{/ { depth = 1; next }
    depth { depth += gsub(/\{/, "{") - gsub(/\}/, "}"); next }
    http && /^\}/ { print "    include /etc/nginx/sites-enabled/*;"; http = 0 }
    { print }'
}

cmd_nginx() {
  local conf=/etc/nginx/nginx.conf new
  get nginx
  mkdir -p /etc/nginx/{sites-available,sites-enabled,modules-enabled,snippets} /var/cache/nginx
  if ! grep -q 'sites-enabled/' "$conf"; then
    new="$(mktemp)"
    nginx_conf < "$conf" > "$new"
    cp -p "$conf" "$conf.hostq-orig"
    cat "$new" > "$conf"
    rm -f "$new"
    if ! nginx -t >/dev/null 2>&1; then
      cat "$conf.hostq-orig" > "$conf"
      fail "Nginx did not accept the new nginx.conf, so the old one is back"
    fi
  fi
  [[ -f /etc/nginx/snippets/fastcgi-php.conf ]] || cat > /etc/nginx/snippets/fastcgi-php.conf <<'CONF'
# hostQ: how Nginx hands a page to PHP.
fastcgi_split_path_info ^(.+?\.php)(/.*)$;
try_files $fastcgi_script_name =404; # only files that exist
set $path_info $fastcgi_path_info;   # try_files empties the other one
fastcgi_param PATH_INFO $path_info;
fastcgi_index index.php;
include fastcgi.conf;
CONF
}

add_remi() {
  local tmp fpr
  [[ ! -f /etc/yum.repos.d/remi-safe.repo ]] || return 0
  tmp="$(mktemp -d)"
  # dnf does not check the signature of a package that it gets from an address.
  if ! curl -fsSL --retry 2 -m 60 -o "$tmp/remi.rpm" "$REMI/remi-release-10.rpm" \
     || ! curl -fsSL --retry 2 -m 60 -o "$tmp/key" "https://rpms.remirepo.net/RPM-GPG-KEY-remi2024"; then
    rm -rf "$tmp"; say "$REMI did not answer"; return 1
  fi
  fpr="$(GNUPGHOME="$tmp" gpg --batch --show-keys --with-colons "$tmp/key" 2>/dev/null | awk -F: '$1=="pub"{n++} $1=="fpr"&&!f{f=$10} END{print n":"f}')"
  if [[ "$fpr" != "1:$REMI_FPR" ]]; then
    rm -rf "$tmp"; say "the signing key of the PHP packages is not the expected one"; return 1
  fi
  rpm --import "$tmp/key"
  if ! rpm -K "$tmp/remi.rpm" | grep -q 'digests signatures OK$'; then
    rm -rf "$tmp"; say "the PHP repository's package has no valid signature"; return 1
  fi
  get "$tmp/remi.rpm" && rm -rf "$tmp"
}

cmd_php() {
  local v n part names pool off found=""
  add_remi || fail "PHP can't be installed"
  # The same places as on Debian. Only root may put a socket next to those of PHP,
  # and no website can list the sessions of another one.
  cat > /etc/tmpfiles.d/00-hostq-php.conf <<'CONF'
# hostQ: the packages give this folder to www-data. A website with that user could
# then put its own socket in the place of another one's.
d /run/php 0755 root root - -
CONF
  echo 'd /var/lib/php/sessions 1733 root root 2d -' > /etc/tmpfiles.d/hostq-php-sessions.conf
  mkdir -p /var/lib/php
  systemd-tmpfiles --create /etc/tmpfiles.d/00-hostq-php.conf /etc/tmpfiles.d/hostq-php-sessions.conf

  for v in 8.2 8.3 8.4 8.5; do
    n="${v/./}"; names=("php$n")
    for part in fpm cli common process mysqlnd gd mbstring xml bcmath intl pecl-zip; do names+=("php$n-php-$part"); done
    [[ "$v" == 8.5 ]] || names+=("php$n-php-opcache") # built in since 8.5
    # A version that was switched off on a server that already runs stays off.
    off=false
    if [[ -f "/etc/opt/remi/php$n/php.ini" && "$(systemctl is-enabled "php$n-php-fpm" 2>/dev/null || true)" == disabled ]]; then off=true; fi
    if ! get "${names[@]}" >/dev/null; then say "PHP $v is not available"; continue; fi
    printf '; hostQ: the same place on every system\nsession.save_path = "/var/lib/php/sessions"\n' > "/etc/opt/remi/php$n/php.d/90-hostq-sessions.ini"
    pool="/etc/opt/remi/php$n/php-fpm.d/www.conf"
    # The user of Nginx, and a socket with the name that hostQ expects.
    sed -i -E \
      -e 's/^(user|group) = apache$/\1 = nginx/' \
      -e "s#^listen = /var/opt/.*#listen = /run/php/php$v-fpm.sock\nlisten.owner = nginx\nlisten.group = nginx\nlisten.mode = 0660#" \
      -e 's/^listen\.acl_users/;&/' \
      -e 's#^php_value\[session\.save_path\].*#;&#' "$pool"
    chgrp nginx "/var/opt/remi/php$n/lib/php/"{session,wsdlcache,opcache} 2>/dev/null || true
    if ! "/opt/remi/php$n/root/usr/sbin/php-fpm" -t >/dev/null 2>&1; then say "PHP $v does not accept its settings"; continue; fi
    if [[ "$off" == false ]]; then systemctl enable "php$n-php-fpm" >/dev/null 2>&1 && systemctl restart "php$n-php-fpm"; fi
    say "PHP $v installed"
    found="$found $v"
  done
  [[ -n "$found" ]] || fail "no PHP version could be installed"
  php_only_when_asked
  # "php" is the version for WordPress' tool and scheduled tasks.
  if [[ -x /usr/bin/php84 && ! -e /usr/local/bin/php ]]; then ln -s /usr/bin/php84 /usr/local/bin/php; fi
}

cmd_tools() {
  get certbot python3-certbot-nginx rclone fail2ban-server || return 1
  systemctl enable --now certbot-renew.timer >/dev/null 2>&1 || true
  # The panel gives phpMyAdmin its PHP, its user and its secret. The files for the web
  # servers would show it to everybody.
  get phpMyAdmin || { say "phpMyAdmin could not be installed"; return 0; }
  rm -f /etc/nginx/default.d/phpMyAdmin.conf /etc/httpd/conf.d/phpMyAdmin.conf
  php_only_when_asked
}

# The packages let Nginx and Apache start every PHP. A version that was switched off
# would come back, and so would the one of the system, which hostQ does not use.
php_only_when_asked() {
  local server f
  for server in nginx httpd; do
    for f in "/usr/lib/systemd/system/$server.service.d/"php*fpm.conf "/etc/systemd/system/$server.service.d/"php*fpm.conf; do
      [[ -e "$f" ]] || continue
      mkdir -p "/etc/systemd/system/$server.service.d"
      ln -sfn /dev/null "/etc/systemd/system/$server.service.d/${f##*/}"
    done
  done
  systemctl daemon-reload
  if [[ "$(systemctl is-enabled php-fpm 2>/dev/null || true)" == disabled ]]; then systemctl stop php-fpm >/dev/null 2>&1 || true; fi
}

# The rules are stored first and used afterwards, so SSH is never closed in between.
cmd_firewall() { # port of the panel, or "-" when it is not public; ports of SSH
  local panel="$1" port tool=firewall-offline-cmd; shift
  get firewalld
  if firewall-cmd --state >/dev/null 2>&1; then tool="firewall-cmd --permanent"; fi
  for port in "${@:-22}"; do
    [[ "$port" == 22 ]] || $tool --add-port="$port/tcp" >/dev/null
  done
  $tool --add-service=ssh --add-service=http --add-service=https >/dev/null 2>&1
  # A service with a name, so that it can be found and closed again.
  if [[ "$panel" != - ]]; then
    printf '<?xml version="1.0" encoding="utf-8"?>\n<service>\n  <short>hostQ</short>\n  <description>The hostQ control panel</description>\n  <port protocol="tcp" port="%s"/>\n</service>\n' "$panel" > /etc/firewalld/services/hostq.xml
    [[ "$tool" == firewall-offline-cmd ]] || firewall-cmd --reload >/dev/null
    $tool --add-service=hostq >/dev/null 2>&1
  fi
  systemctl enable --now firewalld >/dev/null 2>&1 || true
  firewall-cmd --reload >/dev/null 2>&1 || true
  if [[ "$(firewall-cmd --state 2>&1)" != running ]] || ! firewall-cmd --query-service=ssh >/dev/null 2>&1; then
    systemctl disable --now firewalld >/dev/null 2>&1 || true
    return 1
  fi
}

case "${1:-}" in
  check|base|selinux|nginx|php|tools|firewall) [[ $EUID -eq 0 ]] || fail "run as root"; "cmd_$1" "${@:2}" ;;
  *) echo "usage: hostq-rhel.sh check|base|selinux|nginx|php|tools|firewall" >&2; exit 2 ;;
esac
