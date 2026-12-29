#!/bin/bash
# hostQ MariaDB helper: installs or upgrades to the MariaDB LTS series below,
# from MariaDB's own apt repository.
#
#   hostq-mariadb.sh install          fresh servers only; called by install.sh
#   hostq-mariadb.sh upgrade [--yes]  existing servers; run as: sudo hostq upgrade-mariadb
#
# "install" never changes the version of a database server that already exists.
# "upgrade" only ever runs when an operator asks for it: it takes a full,
# verified dump first, because a major MariaDB upgrade cannot be undone in place.

set -euo pipefail

SERIES="${HOSTQ_MARIADB_SERIES:-12.3}"
KEY_URL="https://mariadb.org/mariadb_release_signing_key.pgp"
KEY_FPR="177F4010FE56CA3336300305F1656F24C74CD1D8"
KEYRING="/etc/apt/keyrings/hostq-mariadb.gpg"
SOURCE="/etc/apt/sources.list.d/hostq-mariadb.sources"
BACKUP_DIR="/var/backups/hostq/mariadb"
DATA_DIR="/var/lib/mysql"
# The *-compat packages keep the classic mysql / mysqldump command names, which
# phpMyAdmin's packaging, WP-CLI and most admin scripts still call.
PACKAGES=(mariadb-server mariadb-client mariadb-server-compat mariadb-client-compat)

export DEBIAN_FRONTEND=noninteractive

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

say()  { echo "[mariadb] $*"; }
fail() { echo "[mariadb] ERROR: $*" >&2; exit 1; }

[[ "$SERIES" =~ ^[0-9]+\.[0-9]+$ ]] || fail "invalid MariaDB series: $SERIES"

client_bin() { command -v mariadb || command -v mysql || true; }
dump_bin()   { command -v mariadb-dump || command -v mysqldump || true; }
sql()        { "$(client_bin)" -N -B -e "$1"; }

# True when a real (not just removed-but-configured) package matching $1 exists.
pkg_installed() {
  dpkg-query -W -f='${Package} ${db:Status-Status}\n' "$1" 2>/dev/null | grep ' installed$' >/dev/null
}

on_dnf() { [[ -x /usr/bin/dnf && ! -e /etc/debian_version ]]; }

# Rocky Linux and AlmaLinux. MariaDB answers on every address there, unless told not to.
install_dnf() {
  local base key fpr tmp repo=/etc/yum.repos.d/hostq-mariadb.repo
  if rpm -qa --qf '%{NAME}\n' | grep -iE '^(mariadb|mysql)[0-9.]*-server$' >/dev/null; then
    say "a database server is already installed; leaving its version alone"
    return 0
  fi
  [[ ! -d "$DATA_DIR/mysql" ]] || fail "$DATA_DIR holds data from an earlier database server. Move it away first, so it is not converted by accident."
  base="https://rpm.mariadb.org/${SERIES}/rhel/\$releasever_major/\$basearch"
  key=/etc/pki/rpm-gpg/hostq-mariadb
  tmp="$(mktemp -d)"
  fpr=""
  if curl -fsSL --retry 2 -m 60 -o "$tmp/key" "$KEY_URL"; then
    fpr="$(GNUPGHOME="$tmp" gpg --batch --show-keys --with-colons "$tmp/key" 2>/dev/null | awk -F: '$1=="pub"{n++} $1=="fpr"&&!f{f=$10} END{print n":"f}')"
  fi
  if [[ "$fpr" == "1:$KEY_FPR" ]]; then
    install -m 0644 "$tmp/key" "$key"
    printf '# hostQ managed - MariaDB %s LTS\n[hostq-mariadb]\nname=MariaDB %s\nbaseurl=%s\ngpgkey=file://%s\ngpgcheck=1\nenabled=1\nmodule_hotfixes=1\n' "$SERIES" "$SERIES" "$base" "$key" > "$repo"
    if dnf -y -q install MariaDB-server MariaDB-client; then
      say "installed from the MariaDB ${SERIES} LTS repository"
    else
      say "install from the MariaDB repository failed; using the OS package instead"
      rm -f "$repo"
    fi
  else
    say "the MariaDB signing key could not be checked; using the OS package instead"
  fi
  rm -rf "$tmp"
  rpm -q MariaDB-server >/dev/null 2>&1 || dnf -y -q install mariadb-server mariadb
  printf '# hostQ: the database is only for this server\n[mysqld]\nbind-address = 127.0.0.1\n' > /etc/my.cnf.d/hostq-local.cnf
}

drop_repo() {
  rm -f "$SOURCE" "$KEYRING"
  apt-get update -qq >/dev/null 2>&1 || true
}

# Adds the official repository. Returns 1, leaving nothing behind, when this
# OS release or CPU has no packages or the signing key does not match.
add_repo() {
  local os codename arch base tmp fpr
  os="$(. /etc/os-release && echo "${ID:-}")"
  codename="$(. /etc/os-release && echo "${VERSION_CODENAME:-}")"
  arch="$(dpkg --print-architecture)"
  if [[ "$os" != "ubuntu" && "$os" != "debian" ]] || [[ -z "$codename" ]]; then
    say "no MariaDB repository for this OS (${os:-unknown})"; return 1
  fi
  base="https://deb.mariadb.org/${SERIES}/${os}"
  tmp="$(mktemp -d)"

  if ! curl -fsSL --retry 2 -m 60 -o "$tmp/Release" "$base/dists/$codename/Release" \
     || ! grep -E '^Architectures:' "$tmp/Release" | grep -w "$arch" >/dev/null; then
    say "MariaDB ${SERIES} has no packages for ${os} ${codename} (${arch})"
    rm -rf "$tmp"; return 1
  fi
  if ! curl -fsSL --retry 2 -m 60 -o "$tmp/key" "$KEY_URL"; then
    say "could not download the MariaDB signing key"
    rm -rf "$tmp"; return 1
  fi
  fpr="$(GNUPGHOME="$tmp" gpg --batch --show-keys --with-colons "$tmp/key" 2>/dev/null | awk -F: '$1=="pub"{n++} $1=="fpr"&&!f{f=$10} END{print n":"f}')"
  if [[ "$fpr" != "1:$KEY_FPR" ]]; then
    say "MariaDB signing key fingerprint does not match; not using this repository"
    rm -rf "$tmp"; return 1
  fi

  install -d -m 0755 "$(dirname "$KEYRING")"
  if grep -q 'BEGIN PGP' "$tmp/key" 2>/dev/null; then
    GNUPGHOME="$tmp" gpg --batch --yes --dearmor -o "$tmp/key.bin" "$tmp/key"
  else
    cp "$tmp/key" "$tmp/key.bin"
  fi
  install -m 0644 "$tmp/key.bin" "$KEYRING"
  rm -rf "$tmp"

  cat > "$SOURCE" <<EOF
# hostQ managed - MariaDB ${SERIES} LTS
Types: deb
URIs: ${base}
Suites: ${codename}
Components: main
Architectures: ${arch}
Signed-By: ${KEYRING}
EOF
  apt-get update -qq || true
  if ! apt-cache madison mariadb-server | grep -E "[ :]${SERIES//./\\.}\." >/dev/null; then
    say "apt cannot see MariaDB ${SERIES} after adding the repository"
    drop_repo; return 1
  fi
}

wait_ready() {
  local i
  for i in $(seq 1 60); do
    if sql "SELECT 1" >/dev/null 2>&1; then return 0; fi
    sleep 1
  done
  return 1
}

cmd_install() {
  if on_dnf; then install_dnf; return; fi
  if pkg_installed 'mariadb-server*'; then
    say "MariaDB is already installed; leaving its version alone"
    say "to move to MariaDB ${SERIES} LTS later: sudo hostq upgrade-mariadb"
    return 0
  fi
  if pkg_installed 'mysql-server*'; then
    fail "Oracle MySQL is installed. hostQ needs MariaDB; move or remove MySQL first."
  fi
  if [[ -d "$DATA_DIR/mysql" ]]; then
    fail "$DATA_DIR holds data from an earlier database server. Move it away first, so it is not converted by accident."
  fi
  if add_repo; then
    if apt-get install -y -qq "${PACKAGES[@]}"; then
      say "installed from the MariaDB ${SERIES} LTS repository"
      return 0
    fi
    say "install from the MariaDB repository failed; using the OS package instead"
    drop_repo
  fi
  apt-get install -y -qq mariadb-server mariadb-client
  say "installed the MariaDB version that ships with this OS"
}

cmd_upgrade() {
  local yes="${1:-}" current series datadir need free stamp dump confirm before after removed
  [[ $EUID -eq 0 ]] || fail "run as root: sudo hostq upgrade-mariadb"
  [[ -n "$(client_bin)" && -n "$(dump_bin)" ]] || fail "MariaDB client tools not found"
  current="$(sql 'SELECT VERSION()')" || fail "cannot connect to the database as root; is MariaDB running?"
  [[ "$current" == *MariaDB* ]] || fail "this server runs MySQL ($current), not MariaDB"
  series="$(cut -d. -f1,2 <<<"$current")"
  if [[ "$series" == "$SERIES" ]]; then
    if on_dnf; then say "already on MariaDB $current. Patch releases arrive with: sudo dnf upgrade"
    else say "already on MariaDB $current. Patch releases arrive with: sudo apt-get update && sudo apt-get upgrade"; fi
    return 0
  fi
  ! on_dnf || fail "MariaDB $current stays: this command can change the version on Debian and Ubuntu only, for now"
  if [[ "$(printf '%s\n%s\n' "$series" "$SERIES" | sort -V | tail -n1)" != "$SERIES" ]]; then
    fail "MariaDB $current is newer than ${SERIES}; downgrades are not supported"
  fi

  echo ""
  echo "MariaDB upgrade: ${current}  ->  ${SERIES} LTS"
  echo "  - Every site that uses a database is offline for a few minutes."
  echo "  - All databases are dumped to ${BACKUP_DIR} first."
  echo "  - It cannot be undone in place. Take a VPS snapshot before you continue."
  echo ""
  if [[ "$yes" != "--yes" ]]; then
    read -r -p "Upgrade MariaDB now? [y/N] " confirm || confirm=""
    [[ "$confirm" =~ ^[Yy]$ ]] || { say "cancelled; nothing was changed"; return 0; }
  fi

  # 1. Dump everything, and refuse to go on unless the dump is complete.
  datadir="$(sql 'SELECT @@datadir')"
  install -d -m 0700 "$BACKUP_DIR"
  need="$(du -sk "$datadir" | awk '{print $1}')"
  free="$(df -Pk "$BACKUP_DIR" | awk 'NR==2{print $4}')"
  # 1 GiB on top of the data size leaves room for the new packages.
  (( free > need + 1048576 )) || fail "not enough free disk space for a safe backup (need about $((need / 1024 + 1024)) MB, have $((free / 1024)) MB)"
  stamp="$(date +%Y%m%d-%H%M%S)"
  dump="$BACKUP_DIR/before-${SERIES}-${stamp}.sql.gz"
  say "backing up all databases to $dump"
  ( umask 077
    "$(dump_bin)" --all-databases --single-transaction --quick --routines --events --triggers | gzip > "$dump"
  ) || { rm -f "$dump"; fail "backup failed; nothing was changed"; }
  if ! zcat "$dump" | tail -n 3 | grep 'Dump completed' >/dev/null; then
    rm -f "$dump"; fail "backup is incomplete; nothing was changed"
  fi
  tar -czf "$BACKUP_DIR/etc-mysql-${stamp}.tar.gz" -C /etc mysql
  chmod 600 "$BACKUP_DIR/etc-mysql-${stamp}.tar.gz"
  before="$(sql 'SHOW DATABASES' | sort)"

  # 2. Repository, then a dry run: stop if apt would remove anything else.
  add_repo || fail "MariaDB ${SERIES} is not available here; nothing was changed"
  if ! removed="$(apt-get -s install "${PACKAGES[@]}")"; then
    drop_repo; fail "apt cannot install MariaDB ${SERIES} on this server; nothing was changed"
  fi
  removed="$(awk '$1=="Remv"{print $2}' <<<"$removed" | grep -vE '^(mariadb-|libmariadb|galera-)' || true)"
  if [[ -n "$removed" ]]; then
    drop_repo; fail "apt would also remove: $(tr '\n' ' ' <<<"$removed")- nothing was changed"
  fi

  # 3. Full flush on shutdown, so the new version starts from clean data files.
  say "upgrading packages"
  sql "SET GLOBAL innodb_fast_shutdown=0" || true
  if ! apt-get install -y -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold "${PACKAGES[@]}"; then
    fail "package upgrade failed part-way. Your data is in $dump. Check: sudo journalctl -u mariadb -n 50"
  fi
  systemctl enable mariadb >/dev/null 2>&1 || true
  systemctl is-active --quiet mariadb || systemctl start mariadb || true
  wait_ready || fail "MariaDB did not come back up. Your data is in $dump. Check: sudo journalctl -u mariadb -n 50"
  mariadb-upgrade || fail "mariadb-upgrade reported a problem. Your data is in $dump"

  # 4. Check the result instead of assuming it.
  current="$(sql 'SELECT VERSION()')"
  [[ "$current" == "${SERIES}."* ]] || fail "server still reports $current. Your data is in $dump"
  after="$(sql 'SHOW DATABASES' | sort)"
  removed="$(comm -23 <(echo "$before") <(echo "$after"))"
  [[ -z "$removed" ]] || fail "databases missing after the upgrade: $(tr '\n' ' ' <<<"$removed")- restore from $dump"
  say "done: now running MariaDB $current"
  say "backup kept at $dump"
}

case "${1:-}" in
  install) cmd_install ;;
  upgrade) cmd_upgrade "${2:-}" ;;
  *) echo "usage: hostq-mariadb.sh install | upgrade [--yes]" >&2; exit 2 ;;
esac
