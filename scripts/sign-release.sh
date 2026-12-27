#!/bin/bash
# Signs a hostQ release. Run it in Git Bash on the computer that has the key:
#   scripts/sign-release.sh v0.21.0
#
# It builds the finished programs and writes their checksums to BINARIES. Then it
# lists every committed file with its checksum in RELEASE and signs that list with
# your key. Commit the three files, then set the tag. After any other change the
# signature is no longer right, so do this last. The key never leaves your
# computer: servers have only the public half, in scripts/hostq-update.sh.

set -euo pipefail
cd "$(dirname "$0")/.."
KEY="${HOSTQ_RELEASE_KEY:-$HOME/.hostq-release/key}"
TAG="${1:-}"

[[ "$TAG" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "Which version? For example: scripts/sign-release.sh v0.21.0" >&2; exit 1; }
grep -q "^var panelVersion = \"$TAG\"" version.go || { echo "version.go does not say $TAG." >&2; exit 1; }
[[ -f "$KEY" ]] || { echo "There is no key at $KEY." >&2; exit 1; }
[[ -z "$(git status --porcelain --untracked-files=no -- . ':!RELEASE' ':!RELEASE.sig' ':!BINARIES')" ]] || { echo "Commit your changes first." >&2; exit 1; }
PUBLIC="$(cut -d' ' -f1,2 "$KEY.pub")"
grep -qF "SIGNER=\"$PUBLIC\"" scripts/hostq-update.sh || { echo "Servers do not know this key: scripts/hostq-update.sh has another one." >&2; exit 1; }

echo "Building the programs. The first time, Go downloads the version that it needs."
BUILT="$(mktemp -d)"
trap 'rm -rf "$BUILT"' EXIT
bash scripts/build-release.sh "$TAG" "$BUILT"
(cd "$BUILT" && sha256sum hostq-panel-linux-*) | sed 's/ \*/  /' > BINARIES

# From what is committed, not from the folder: Windows changes the line ends.
{
  echo "hostQ $TAG"
  { git ls-files | grep -vxE 'RELEASE|RELEASE\.sig|BINARIES'; echo BINARIES; } | LC_ALL=C sort | while IFS= read -r file; do
    if [[ "$file" == BINARIES ]]; then sum="$(sha256sum < BINARIES)"; else sum="$(git cat-file blob "HEAD:$file" | sha256sum)"; fi
    printf '%s  %s\n' "${sum:0:64}" "$file"
  done
} > RELEASE
rm -f RELEASE.sig
# The one of Git Bash cannot ask for the password in every window. That of
# Windows can.
KEYGEN="${HOSTQ_KEYGEN:-/c/Windows/System32/OpenSSH/ssh-keygen.exe}"
command -v "$KEYGEN" >/dev/null || KEYGEN=ssh-keygen
"$KEYGEN" -Y sign -f "$KEY" -n hostq-release RELEASE
[[ -s RELEASE.sig ]] || { echo "Nothing was signed." >&2; exit 1; }
echo "Signed $(($(wc -l < RELEASE) - 1)) files for $TAG. Now commit BINARIES, RELEASE and RELEASE.sig."
