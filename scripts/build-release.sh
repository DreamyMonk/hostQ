#!/usr/bin/env bash
# Builds the finished programs of a release from what is committed:
#
#   bash scripts/build-release.sh v0.27.0 FOLDER
#
# The same source gives the same files, byte for byte, on every computer. So
# anybody can check that the files of a release were made from its source:
# compare them with BINARIES. scripts/sign-release.sh uses this too.
set -euo pipefail
cd "$(dirname "$0")/.."
TAG="${1:?Which version?}"
OUT="$(mkdir -p "${2:?Which folder?}" && cd "$2" && pwd)"

# One Go version for everybody. Go gets it by itself, and checks it.
VERSION="$(sed -n 's/^VERSION="\([0-9.]*\)"$/\1/p' scripts/hostq-go.sh)"
export GOTOOLCHAIN="${HOSTQ_BUILD_GO:-go$VERSION}"
export CGO_ENABLED=0 GOOS=linux GOAMD64=v1 GOARM64=v8.0 GOFLAGS= GOEXPERIMENT= GOWORK=off

# Not from the folder: it can have other changes, and Windows changes line ends.
SRC="$(mktemp -d)"
trap 'rm -rf "$SRC"' EXIT
git -c core.autocrlf=false -c core.eol=lf archive HEAD | tar -xf - -C "$SRC"
cd "$SRC"
for arch in amd64 arm64; do
  GOARCH="$arch" go build -trimpath -buildvcs=false -ldflags="-s -w -X main.panelVersion=$TAG" -o "hostq-panel-linux-$arch" .
  mv "hostq-panel-linux-$arch" "$OUT/"
done
go version
