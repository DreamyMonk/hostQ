#!/usr/bin/env bash
# Installs hostQ on a new server. As root:
#
#   curl -fsSL https://dreamymonk.github.io/hostQ/install.sh | bash
#
# It downloads the latest release, checks that it was signed by the makers of
# hostQ, and starts the installer of that release. Nothing else is contacted, and
# nothing is reported to anybody.
#
#   HOSTQ_VERSION=v0.26.0    install this release instead of the latest
#   HOSTQ_ASSUME_YES=true    do not ask
#   The other settings of the installer work too:
#   https://github.com/DreamyMonk/hostQ/blob/main/docs/GUIDE-TECHNICAL.md
#
# This file is scripts/get.sh of https://github.com/DreamyMonk/hostQ.

[ -n "${BASH_VERSION:-}" ] || { echo "Please use bash: curl ... | bash" >&2; exit 1; }
set -euo pipefail

REPO="${HOSTQ_REPO:-DreamyMonk/hostQ}"
# The same key as in hostq-update.sh, which checks every update.
SIGNER="ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKei/9rv+6nWSdU/ZhNsqB448drGg8lo1oc1gq5PH4J3"
TAG="${HOSTQ_VERSION:-}"
WORK=""

stop() { echo "hostQ was not installed: $1" >&2; exit 1; }

# signed_by_us <archive> <folder>: is this the release $TAG, as it was signed?
# RELEASE lists every file with its checksum, RELEASE.sig signs that list.
signed_by_us() {
  local archive="$1" src="$2"
  # Only plain files and folders: a link could lead out of the folder.
  # No "grep -q" here: it stops tar halfway, and pipefail would hide the finding.
  [[ "$(tar -tvzf "$archive" | cut -c1 | LC_ALL=C sort -u | tr -d '\n')" =~ ^-?d?$ ]] || { echo "It holds something other than files."; return 1; }
  mkdir -p "$src" && tar -xzf "$archive" -C "$src" --strip-components=1 --no-same-owner || return 1
  [[ -f "$src/RELEASE" && -f "$src/RELEASE.sig" ]] || { echo "It has no signature."; return 1; }
  printf 'hostq-release namespaces="hostq-release" %s\n' "$SIGNER" > "$WORK/signers"
  ssh-keygen -Y verify -f "$WORK/signers" -I hostq-release -n hostq-release -s "$src/RELEASE.sig" < "$src/RELEASE" >/dev/null 2>&1 \
    || { echo "The signature is wrong."; return 1; }
  [[ "$(head -n 1 "$src/RELEASE")" == "hostQ $TAG" ]] || { echo "The signature belongs to another version."; return 1; }
  (cd "$src" && tail -n +2 RELEASE | sha256sum --check --strict --quiet) || { echo "Files were changed."; return 1; }
  # Nothing may be there that the list does not name.
  if ! diff <(cd "$src" && find . ! -type d ! -path ./RELEASE ! -path ./RELEASE.sig | sed 's|^\./||' | LC_ALL=C sort) \
            <(tail -n +2 "$src/RELEASE" | cut -c67- | LC_ALL=C sort) >/dev/null; then echo "It holds files that are not signed."; return 1; fi
}

main() {
  local system need="" ready="" code=0
  [[ $EUID -eq 0 ]] || stop "run this as root, for example: curl ... | sudo bash"
  system="$(. /etc/os-release 2>/dev/null && echo "${ID:-} ${VERSION_ID:-}")" || true
  case "$system" in
    "ubuntu 22.04" | "ubuntu 24.04" | "ubuntu 26.04" | "debian 12" | "debian 13" | "rocky 10"* | "almalinux 10"*) ;;
    *) stop "it needs Ubuntu 22.04, 24.04 or 26.04, Debian 12 or 13, or Rocky Linux or AlmaLinux 10. This is ${system:-something else}." ;;
  esac
  ! systemctl is-active --quiet hostq-panel 2>/dev/null || stop "it already runs here. To update it: sudo hostq-update"
  # Everything comes through a pipe, so questions have to go to the screen itself.
  if [[ "${HOSTQ_ASSUME_YES:-false}" != true ]] && ! { : </dev/tty; } 2>/dev/null; then
    stop "nobody can answer the question here. Without questions: curl ... | HOSTQ_ASSUME_YES=true bash"
  fi

  command -v ssh-keygen >/dev/null || need="openssh-client"
  command -v diff >/dev/null || need="$need diffutils"
  command -v tar >/dev/null || need="$need tar"
  if [[ -n "$need" ]]; then
    # shellcheck disable=SC2086
    if [[ -x /usr/bin/dnf && ! -e /etc/debian_version ]]; then dnf -y -q install ${need/openssh-client/openssh} >/dev/null
    else apt-get -o DPkg::Lock::Timeout=600 update -qq && DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=600 install -y -qq $need >/dev/null; fi \
      || stop "these packages could not be installed: $need"
  fi

  if [[ -z "$TAG" ]]; then
    # GitHub sends this address on to the page of the latest release.
    TAG="$(curl -fsSLI --proto '=https' --proto-redir '=https' --retry 2 -m 60 -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest")" \
      || stop "GitHub does not answer. Check the server's internet connection."
    TAG="${TAG##*/}"
  fi
  [[ "$TAG" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || stop "this is not a version: $TAG"

  # On the disk: since Debian 13, /tmp is in memory.
  WORK="$(mktemp -d /var/tmp/hostq-install.XXXXXX)"
  trap 'rm -rf "$WORK"' EXIT
  echo "Downloading hostQ $TAG"
  curl -fsSL --proto '=https' --proto-redir '=https' --retry 2 -m 300 -o "$WORK/src.tar.gz" "https://codeload.github.com/$REPO/tar.gz/refs/tags/$TAG" \
    || stop "$TAG could not be downloaded from GitHub."
  signed_by_us "$WORK/src.tar.gz" "$WORK/src" || stop "$TAG is not signed by the makers of hostQ, or it was changed. Please report this on GitHub."
  echo "Signature: valid"
  if [[ -f "$WORK/src/scripts/hostq-binary.sh" ]]; then
    ready="$(HOSTQ_REPO="$REPO" bash "$WORK/src/scripts/hostq-binary.sh" "$TAG" "$WORK")" || code=$?
    [[ "$code" -ne 2 ]] || stop "the program of $TAG is not the one that was signed. Try again, and please report it on GitHub if this stays."
  fi
  [[ -n "$ready" ]] || echo "hostQ will be built on this server, which takes a few minutes longer."

  cd "$WORK/src"
  if [[ "${HOSTQ_ASSUME_YES:-false}" == true ]]; then
    HOSTQ_PANEL_BINARY="$ready" bash install.sh </dev/null
  else
    HOSTQ_PANEL_BINARY="$ready" bash install.sh </dev/tty
  fi
}

# At the very end, so that a half downloaded script does nothing.
main
