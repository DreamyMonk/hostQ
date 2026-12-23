#!/bin/bash
# Creates a swap file, so that a server that runs short of memory slows down
# instead of having MariaDB, PHP or a hostQ build killed.
#
#   hostq-swap.sh [size in MB]     default 2048; 0 does nothing
#
# Called by install.sh and by `sudo hostq add-swap`. A server that already has
# swap is left as it is. If any step fails, everything is undone.

set -euo pipefail

SIZE_MB="${1:-2048}"
FILE="/hostq.swap"
FSTAB="/etc/fstab"
SWAPS="/proc/swaps"
RESERVE_MB=1024 # keep this much disk space free

if [[ ! "$SIZE_MB" =~ ^[0-9]{1,6}$ ]]; then
  echo "The swap size must be a number of MB, such as 2048." >&2
  exit 1
fi
SIZE_MB=$((10#$SIZE_MB))
if [[ $SIZE_MB -eq 0 ]]; then
  echo "Swap skipped, as asked."
  exit 0
fi
if [[ $EUID -ne 0 ]]; then
  echo "Run as root: sudo hostq add-swap" >&2
  exit 1
fi
if [[ "$(wc -l < "$SWAPS")" -gt 1 ]]; then
  echo "This server already has swap. Nothing was changed."
  exit 0
fi
if systemd-detect-virt --container --quiet 2>/dev/null; then
  echo "This is a container, so its host decides about swap. Nothing was changed."
  exit 0
fi

# A file left over from before is written anew, so its space counts as free.
old_mb=0
[[ ! -f "$FILE" ]] || old_mb="$(du -m "$FILE" | cut -f1)"
free_mb="$(df -Pm "$(dirname "$FILE")" | awk 'NR==2 {print $4}')"
# On a small disk, 1 GB of swap is still far better than none.
if ((SIZE_MB > 1024 && free_mb + old_mb < SIZE_MB + RESERVE_MB && free_mb + old_mb >= 1024 + RESERVE_MB)); then
  echo "Only ${free_mb} MB of disk space is free, so the swap file gets 1024 MB."
  SIZE_MB=1024
fi
if ((free_mb + old_mb < SIZE_MB + RESERVE_MB)); then
  echo "Not enough disk space for ${SIZE_MB} MB of swap: ${free_mb} MB is free and ${RESERVE_MB} MB must stay free. Nothing was changed." >&2
  exit 1
fi

undo() {
  local code=$?
  trap - EXIT
  if [[ $code -ne 0 ]]; then
    [[ ! -s "$ERRORS" ]] || cat "$ERRORS" >&2
    swapoff "$FILE" 2>/dev/null || true
    rm -f "$FILE"
    echo "The swap file could not be created. Nothing was changed." >&2
  fi
  rm -f "$ERRORS"
  exit "$code"
}
ERRORS="$(mktemp)"
trap undo EXIT

rm -f "$FILE"
# Swap can hold passwords from memory, so only root may read it.
umask 077
fallocate -l "${SIZE_MB}M" "$FILE" 2>"$ERRORS" || dd if=/dev/zero of="$FILE" bs=1M count="$SIZE_MB" status=none
chmod 0600 "$FILE"
mkswap "$FILE" >/dev/null
# Some filesystems refuse a file made with fallocate; a written-out one works.
if ! swapon "$FILE" 2>"$ERRORS"; then
  rm -f "$FILE"
  dd if=/dev/zero of="$FILE" bs=1M count="$SIZE_MB" status=none
  chmod 0600 "$FILE"
  mkswap "$FILE" >/dev/null
  swapon "$FILE"
fi

# Turn it on at every start. nofail: a missing file must never stop the boot.
if ! grep -qE "^[[:space:]]*${FILE}[[:space:]]" "$FSTAB"; then
  # The leading newline guards against a last line without one.
  [[ -z "$(tail -c1 "$FSTAB")" ]] || echo >> "$FSTAB"
  echo "$FILE none swap sw,nofail 0 0" >> "$FSTAB"
fi
echo "Created ${SIZE_MB} MB of swap in $FILE. It stays on after a restart."
