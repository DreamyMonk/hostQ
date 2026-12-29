#!/bin/bash
# hostQ updater. Runs only when someone asks for it: from the console, or with
# the Update button in the panel. Usage:
#   sudo hostq-update            # update to the latest GitHub release
#   sudo hostq-update v0.21.0    # update to a specific release
#   --yes skips the question (the panel has already asked it).
#   --unsigned installs a release without checking who made it (console only).
#
# The new version is complete before anything is replaced. If it does not start,
# the previous version is put back. Progress goes to update/state.json in the
# data directory, which locks the panel while an update is running.

set -euo pipefail
umask 022 # see install.sh

REPO="${HOSTQ_REPO:-DreamyMonk/hostQ}"
PANEL_DIR="${PANEL_DIR:-/opt/hostq}"
STATE_DIR="${HOSTQ_DATA_DIR:-/etc/hostq}/update"
BIN="/usr/local/bin/hostq-panel"
# systemd starts this without HOME, and Go needs one for its caches.
export HOME="${HOME:-/root}"

# Releases are signed on the computer of the person who makes them. The key that
# signs is not on GitHub, so nobody who gets into the GitHub account can make a
# version that servers accept. This is the other half, which only checks. It is
# the one of the installed version: a download cannot bring its own.
SIGNER="ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKei/9rv+6nWSdU/ZhNsqB448drGg8lo1oc1gq5PH4J3"

TAG=""
ASSUME_YES=false
UNSIGNED=false
SIGNED=false
FROM=""
STEP=0
WHY="The update did not start."
STARTED="$(date +%s)"
BACKUP=""
WORK=""
SWAPPED=false

# write_state <running|done|failed> <message>. Every value is either a fixed
# text from this script or has been checked against a pattern.
write_state() {
  local finished=0
  [[ "$1" == running ]] || finished="$(date +%s)"
  printf '{"state":"%s","step":%d,"from":"%s","target":"%s","started":%d,"finished":%d,"message":"%s","backup":"%s"}\n' \
    "$1" "$STEP" "$FROM" "$TAG" "$STARTED" "$finished" "$2" "$BACKUP" > "$STATE_DIR/state.json.tmp"
  mv -f "$STATE_DIR/state.json.tmp" "$STATE_DIR/state.json"
}

# step <number> <what it does> <what to say if it fails>
step() {
  STEP="$1"; WHY="$3"
  echo "[$1/5] $2"
  write_state running "$2"
}

on_exit() {
  local code=$?
  trap - EXIT
  set +e
  if [[ $code -ne 0 ]]; then
    if [[ "$SWAPPED" == true ]]; then
      echo "Putting the previous version back."
      mv -f "$BIN.prev" "$BIN"
      systemctl restart hostq-panel
      healthy || WHY="$WHY The previous version was put back but does not answer either. Check: journalctl -u hostq-panel"
    fi
    echo "Update failed: $WHY" >&2
    write_state failed "$WHY"
  fi
  [[ -z "$WORK" ]] || rm -rf "$WORK"
  exit "$code"
}

# early_exit reports a problem found before the update began. Without the state,
# the panel would keep waiting for an update that is already over.
early_exit() {
  echo "$1" >&2
  if [[ "$ASSUME_YES" == true ]]; then
    mkdir -p "$STATE_DIR"
    write_state failed "$1"
  fi
  exit 1
}

# healthy waits until the panel answers on its own address.
healthy() {
  local addr i
  addr="$(sed -n 's/^HOSTQ_ADDR=//p' "$PANEL_DIR/.env.local" 2>/dev/null | tail -n1)"
  addr="${addr:-${HOSTQ_ADDR:-127.0.0.1:8090}}"
  addr="${addr/#0.0.0.0:/127.0.0.1:}"
  addr="${addr/#:/127.0.0.1:}"
  for ((i = 0; i < 90; i++)); do
    if curl -fsS -m 3 "http://$addr/healthz" >/dev/null 2>&1; then return 0; fi
    sleep 1
  done
  return 1
}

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
  local arg confirm
  # The panel shows this file while it is locked.
  [[ -z "${HOSTQ_UPDATE_LOG:-}" ]] || exec >"$HOSTQ_UPDATE_LOG" 2>&1
  for arg in "$@"; do
    case "$arg" in
      --yes|-y) ASSUME_YES=true ;;
      --unsigned) UNSIGNED=true ;;
      *) TAG="$arg" ;;
    esac
  done

  if [[ $EUID -ne 0 ]]; then
    echo "Run as root: sudo hostq-update ${TAG}" >&2
    exit 1
  fi

  if [[ -z "$TAG" || "$TAG" == "latest" ]]; then
    # GitHub's /tags endpoint returns tags in lexicographic order, which means
    # v0.4.0 sorts above v0.14.11 ("4" > "1"). Use /releases/latest instead,
    # which honours the actual release publish order. Fall back to fetching
    # the full tag list and sorting semver-aware if no GitHub Release exists.
    TAG="$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" 2>/dev/null | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n1 || true)"
    if [[ -z "$TAG" ]]; then
      TAG="$(curl -fsSL "https://api.github.com/repos/${REPO}/tags?per_page=100" | sed -n 's/.*"name"[[:space:]]*:[[:space:]]*"\(v[0-9][^"]*\)".*/\1/p' | sort -V | tail -n1 || true)"
    fi
    if [[ -z "$TAG" ]]; then
      echo "Could not determine latest release tag from GitHub." >&2
      exit 1
    fi
    echo "Resolved latest tag: $TAG"
    RESOLVED=true
  fi

  if [[ ! "$TAG" =~ ^v[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9]+)?$ ]]; then
    echo "Invalid release tag: $TAG" >&2
    exit 1
  fi

  test -d "$PANEL_DIR" || early_exit "$PANEL_DIR is missing. Run install.sh again."

  FROM="$(sed -n 's/^var panelVersion = "\(v[0-9.]*\)"$/\1/p' "$PANEL_DIR/version.go" 2>/dev/null | head -n1 || true)"

  # Older releases have old holes. Going back needs the tag on the command line.
  if [[ "${RESOLVED:-false}" == true && -n "$FROM" && "$FROM" != "$TAG" && "$(printf '%s\n%s\n' "$FROM" "$TAG" | sort -V | tail -n1)" == "$FROM" ]]; then
    early_exit "GitHub names $TAG as the latest release, but $FROM is installed and newer. Nothing was changed."
  fi

  echo "hostQ updater"
  echo "Repository: $REPO"
  echo "Installed:  ${FROM:-older than v0.15.3}"
  echo "Target:     $TAG"
  echo ""
  if [[ "$ASSUME_YES" != true ]]; then
    read -r -p "Create backup and update hostQ to ${TAG}? [y/N] " confirm
    if [[ ! "$confirm" =~ ^[Yy]$ ]]; then
      echo "Update cancelled."
      exit 0
    fi
  fi

  mkdir -p "$STATE_DIR"
  chmod 0700 "$STATE_DIR"
  # The lock tells the panel that this process is really alive, so a killed
  # update can never leave the panel locked.
  exec 9>"$STATE_DIR/lock"
  if ! flock -w 10 9; then
    echo "Another hostQ update is already running." >&2 # it writes its own state
    exit 1
  fi
  trap on_exit EXIT
  trap 'WHY="The update was stopped before it finished."; exit 143' TERM INT HUP

  step 1 "Saving a backup" "The current version could not be backed up. Nothing was changed. Check that the disk is not full."
  WORK="$(mktemp -d /var/tmp/hostq-update.XXXXXX)"
  mkdir -p /var/backups/hostq "$WORK/src" "$WORK/tmp"
  BACKUP="/var/backups/hostq/panel-$(date +%s).tar.gz"
  # The backup holds .env.local, so only root may read it.
  (umask 077; tar -czf "$BACKUP" -C "$PANEL_DIR" .)

  step 2 "Downloading $TAG" "$TAG could not be downloaded from GitHub. Nothing was changed. Check the server's internet connection and try again."
  curl -fsSL --retry 2 -m 300 -o "$WORK/src.tar.gz" "https://codeload.github.com/${REPO}/tar.gz/refs/tags/${TAG}"
  if [[ -n "$SIGNER" && "$UNSIGNED" != true ]]; then
    WHY="$TAG is not signed by the makers of hostQ, or it was changed. Nothing was installed. Please report this on GitHub."
    command -v ssh-keygen >/dev/null || { WHY="The signature of $TAG could not be checked, because ssh-keygen is missing. Install it with: apt install openssh-client (Rocky Linux: dnf install openssh)"; false; }
    signed_by_us "$WORK/src.tar.gz" "$WORK/src"
    echo "Signature: valid"
    SIGNED=true
  else
    tar -xzf "$WORK/src.tar.gz" -C "$WORK/src" --strip-components=1
  fi
  test -f "$WORK/src/go.mod"

  step 3 "Preparing $TAG" "$TAG could not be built on this server. Nothing was changed. The log shows why; too little memory or disk space is the usual reason."
  # Releases since v0.26.0 have a finished program. Its checksum is part of what
  # was signed, so it counts only when the signature was checked.
  local ready="" code=0
  if [[ "$SIGNED" == true && -f "$WORK/src/scripts/hostq-binary.sh" ]]; then
    ready="$(HOSTQ_REPO="$REPO" bash "$WORK/src/scripts/hostq-binary.sh" "$TAG" "$WORK/tmp")" || code=$?
    [[ "$code" -ne 2 ]] || { WHY="The program of $TAG is not the one that was signed. Nothing was installed. Try again, and please report it on GitHub if this stays."; false; }
  fi
  if [[ -n "$ready" ]]; then
    mv "$ready" "$WORK/hostq-panel"
    echo "Using the finished program of this release."
  else (
    echo "Building it on this server."
    # systemd and sudo do not know where the installer put Go.
    export PATH="$PATH:/usr/local/go/bin" CGO_ENABLED=0
    cd "$WORK/src"
    export TMPDIR="$WORK/tmp"
    # Releases before v0.24.0 do not have this script.
    if [[ -f scripts/hostq-go.sh ]] && NEW_GO="$(bash scripts/hostq-go.sh "$WORK/tmp")"; then
      export PATH="$NEW_GO:$PATH" GOTOOLCHAIN=local
      unset GOROOT
    else
      echo "Building with the Go of this system, which may be older."
    fi
    go mod download
    # Visitors go first, and on a small server one package at a time saves memory.
    PARALLEL=()
    [[ "$(awk '/^MemTotal:/ {print int($2/1024)}' /proc/meminfo)" -ge 2800 ]] || PARALLEL=(-p 1)
    nice -n 19 go build "${PARALLEL[@]}" -trimpath -ldflags="-s -w -X main.panelVersion=${TAG}" -o "$WORK/hostq-panel" .
  ) 9>&-; fi

  step 4 "Restarting the panel" "$TAG did not start, so the previous version was put back."
  cp -p "$BIN" "$BIN.prev"
  install -m 0755 "$WORK/hostq-panel" "$BIN.new"
  SWAPPED=true
  mv -f "$BIN.new" "$BIN"
  systemctl restart hostq-panel
  healthy
  SWAPPED=false

  step 5 "Finishing" "$TAG is running, but its files could not be copied to $PANEL_DIR. Run the update again."
  if [[ -x /usr/bin/dnf && ! -e /etc/debian_version ]]; then # SELinux does not let rsync write here
    find "$PANEL_DIR" -mindepth 1 -maxdepth 1 ! -name .env.local -exec rm -rf {} +
    tar -c -C "$WORK/src" --exclude=./.env.local . | tar -x --no-same-owner -C "$PANEL_DIR"
  else
    rsync -a --delete --exclude .env.local "$WORK/src"/ "$PANEL_DIR"/
  fi
  install -m 0750 "$PANEL_DIR/scripts/hostq-update.sh" /usr/local/bin/hostq-update
  ln -sf "$BIN" /usr/local/bin/hostq
  systemctl reload nginx || true
  rm -f "$BIN.prev"
  # Keep the five newest copies of the panel.
  find /var/backups/hostq -maxdepth 1 -type f -name 'panel-*.tar.gz' -printf '%T@ %p\n' | sort -rn | tail -n +6 | cut -d' ' -f2- | xargs -r -d '\n' rm -f -- || true

  write_state done "hostQ was updated to $TAG."
  echo "Updated hostQ to ${TAG}."
  echo "Backup: ${BACKUP}"
}

main "$@"
exit 0
