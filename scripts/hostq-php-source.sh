#!/bin/bash
# hostQ PHP source helper. PHP 8.2-8.5 side by side come from Ondrej Sury, who
# maintains PHP for Debian. The packages used to be in the Launchpad PPA
# ondrej/php; that one was frozen on 20 Nov 2026 and gets no more fixes. Its
# maintainer publishes them at packages.sury.org now.
#
#   hostq-php-source.sh setup    new servers; called by install.sh
#   hostq-php-source.sh switch   only replaces the frozen PPA, if it is in use;
#                                part of: sudo hostq security-update
#
# It changes where packages come from and installs no PHP itself. When anything
# fails, the server is left with the sources that it had.

set -euo pipefail

BASE="https://packages.sury.org"
KEY_FPR="15058500A0235D97F5D10063B188E2B695BD4743"
KEYRING="/usr/share/keyrings/debsuryorg-archive-keyring.gpg"
LISTS="${HOSTQ_APT_LISTS:-/etc/apt/sources.list.d}"
SOURCE="$LISTS/php.sources"

export DEBIAN_FRONTEND=noninteractive

say() { echo "[php source] $*"; }

# The files that still use the frozen PPA.
old_files() {
  { grep -lE '^[[:space:]]*(deb|URIs:)[[:space:]].*ondrej/php/ubuntu' "$LISTS"/*.list "$LISTS"/*.sources 2>/dev/null || true; } | sort -u
}

refresh() { # waits while Ubuntu's own automatic updates run
  local try out
  for try in {1..20}; do
    if out="$(apt-get update -qq 2>&1)"; then return 0; fi
    [[ "$out" == *"Could not get lock"* ]] || break
    [[ "$try" != 1 ]] || say "another program is updating the system, waiting for it..."
    sleep 15
  done
  printf '%s\n' "$out" >&2
  return 1
}

offers_php() { apt-cache policy php8.4-fpm 2>/dev/null | grep -F "$BASE/php" >/dev/null; }

MODE="${1:-}"
[[ "$MODE" == setup || "$MODE" == switch ]] || { echo "usage: hostq-php-source.sh setup|switch" >&2; exit 2; }

OLD="$(old_files)"
if [[ "$MODE" == switch && -z "$OLD" ]]; then exit 0; fi

CODENAME="$(. /etc/os-release && echo "${VERSION_CODENAME:-}")"
ARCH="$(dpkg --print-architecture)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

if [[ -z "$CODENAME" ]] \
   || ! curl -fsSL --retry 2 -m 60 -o "$TMP/Release" "$BASE/php/dists/$CODENAME/InRelease" \
   || ! grep -E '^Architectures:' "$TMP/Release" | grep -w "$ARCH" >/dev/null; then
  say "$BASE has no PHP packages for ${CODENAME:-this system} ($ARCH), or did not answer"
  exit 1
fi

# The key comes in a package. Nothing in it is installed before the key is the
# expected one.
if ! curl -fsSL --retry 2 -m 60 -o "$TMP/key.deb" "$BASE/debsuryorg-archive-keyring.deb" \
   || ! dpkg-deb -x "$TMP/key.deb" "$TMP/key"; then
  say "could not download the signing key"
  exit 1
fi
FPR="$(GNUPGHOME="$TMP" gpg --batch --show-keys --with-colons "$TMP/key$KEYRING" 2>/dev/null | awk -F: '$1=="pub"{n++} $1=="fpr"&&!f{f=$10} END{print n":"f}')"
if [[ "$FPR" != "1:$KEY_FPR" ]]; then
  say "the signing key is not the expected one; not using this source"
  exit 1
fi
dpkg -i "$TMP/key.deb" >/dev/null

[[ ! -f "$SOURCE" ]] || cp -p "$SOURCE" "$TMP/before"
put_back() {
  if [[ -f "$TMP/before" ]]; then cp -p "$TMP/before" "$SOURCE"; else rm -f "$SOURCE"; fi
  while IFS= read -r f; do [[ -z "$f" ]] || mv "$f.disabled" "$f"; done <<<"$OLD"
  refresh >/dev/null 2>&1 || true
}

cat > "$SOURCE" <<EOF
Types: deb
URIs: $BASE/php/
Suites: $CODENAME
Components: main
Signed-By: $KEYRING
EOF
chmod 0644 "$SOURCE"
while IFS= read -r f; do [[ -z "$f" ]] || mv "$f" "$f.disabled"; done <<<"$OLD"

# Another broken source must not undo this one, so what counts is the result.
refresh || true
if ! offers_php; then
  put_back
  say "$BASE did not offer PHP for this server; the earlier sources are back"
  exit 1
fi
say "PHP now comes from $BASE"
