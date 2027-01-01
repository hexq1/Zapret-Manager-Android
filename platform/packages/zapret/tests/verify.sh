#!/bin/sh
set -eu
export ARTIFACTS="$(cd "$1" && pwd)"
here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
export HOST_ADAPTER="$tmp/control"
(cd "$here/../adapter" && go build -o "$HOST_ADAPTER" .)
cp -R "$here/../../../core" "$tmp/core"
cp "$here/lifecycle_test.go" "$tmp/core/"
(cd "$tmp/core" && go test -v -run '^TestZapretPackage$')
