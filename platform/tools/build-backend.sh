#!/bin/sh
# Android's configured DNS is exposed through Bionic, not resolv.conf.
set -eu
[ "$#" -eq 1 ] || { echo "Usage: build-backend.sh OUTPUT" >&2; exit 2; }
output=$(realpath -m "$1")
if [ -z "${CC:-}" ]; then
    : "${NDK_ROOT:?Set NDK_ROOT to the Android NDK, or CC to its ARM64 API 30 compiler}"
    CC="$NDK_ROOT/toolchains/llvm/prebuilt/linux-x86_64/bin/aarch64-linux-android30-clang"
fi
command -v "$CC" >/dev/null || { echo "Android compiler unavailable" >&2; exit 2; }
export CC
cd "$(dirname "$0")/../core"
GOOS=android GOARCH=arm64 CGO_ENABLED=1 go build -trimpath -buildvcs=false -ldflags '-s -w' -o "$output" .
