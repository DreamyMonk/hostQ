#!/usr/bin/env bash
# Fetches the Go version that builds this release of hostQ into a folder, and
# prints where its programs are. The Go of the system can be years old, and what
# it builds keeps the known holes of that time.
#
#   bash scripts/hostq-go.sh FOLDER
#
# Nothing is installed: whoever calls this deletes the folder after building. The
# checksums are part of the signed release, so a changed file is never used.
# For a new version take them from https://go.dev/dl/?mode=json
set -euo pipefail

VERSION="1.27.5"
SUM_amd64="174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91"
SUM_arm64="6646f0fca41f88090aef3ebbfc2b93a80b33c329f16f8a140302809eea0ebbdb"

DIR="${1:?Which folder?}"
case "$(uname -m)" in
  x86_64) ARCH=amd64 ;;
  aarch64 | arm64) ARCH=arm64 ;;
  *) echo "There is no Go $VERSION for this processor." >&2; exit 1 ;;
esac
SUM="SUM_$ARCH"

# Unpacked it needs about 300 MB, and building about as much again.
FREE="$(df -Pm "$DIR" | awk 'NR == 2 {print $4}')"
[[ "$FREE" -ge 1000 ]] || { echo "Go $VERSION needs 1 GB of free disk space, and there are $FREE MB." >&2; exit 1; }

FILE="$DIR/go.tar.gz"
curl -fsSL --proto '=https' --proto-redir '=https' --retry 2 -m 600 -o "$FILE" "https://go.dev/dl/go$VERSION.linux-$ARCH.tar.gz" \
  || { echo "Go $VERSION could not be downloaded." >&2; exit 1; }
if ! echo "${!SUM}  $FILE" | sha256sum --check --strict --status; then
  rm -f "$FILE"
  echo "The downloaded Go $VERSION is not the expected file, so it was deleted." >&2
  exit 1
fi
tar -xzf "$FILE" -C "$DIR" --no-same-owner
rm -f "$FILE"
"$DIR/go/bin/go" version >&2
echo "$DIR/go/bin"
