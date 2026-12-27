#!/usr/bin/env bash
# Fetches the finished program of a release into a folder, and prints where it is:
#
#   bash scripts/hostq-binary.sh v0.26.0 FOLDER
#
# BINARIES has the checksums. It is part of the signed release, so only call this
# after the signature of the source was checked. It ends with 1 when there is no
# finished program for this server: hostQ is then built from the source. It ends
# with 2 when the file is not the signed one: then nothing may be installed.
set -euo pipefail

TAG="${1:?Which version?}"
DIR="${2:?Which folder?}"
LIST="$(dirname "$0")/../BINARIES"

case "$(uname -m)" in
  x86_64) NAME=hostq-panel-linux-amd64 ;;
  aarch64 | arm64) NAME=hostq-panel-linux-arm64 ;;
  *) echo "There is no finished program for this processor." >&2; exit 1 ;;
esac
[[ -f "$LIST" ]] || { echo "$TAG has no finished program." >&2; exit 1; }
SUM="$(awk -v name="$NAME" '$2 == name {print $1}' "$LIST")"
[[ "$SUM" =~ ^[0-9a-f]{64}$ ]] || { echo "$TAG has no finished program for this processor." >&2; exit 1; }

FILE="$DIR/$NAME"
curl -fsSL --proto '=https' --proto-redir '=https' --retry 2 -m 600 -o "$FILE" \
  "https://github.com/${HOSTQ_REPO:-DreamyMonk/hostQ}/releases/download/$TAG/$NAME" \
  || { rm -f "$FILE"; echo "The finished program could not be downloaded." >&2; exit 1; }
if ! echo "$SUM  $FILE" | sha256sum --check --strict --status; then
  rm -f "$FILE"
  echo "The downloaded program is not the signed one, so it was deleted." >&2
  exit 2
fi
chmod 0755 "$FILE"
echo "$FILE"
