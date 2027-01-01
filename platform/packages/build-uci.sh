#!/usr/bin/env bash
# Build the standalone UCI CLI without the ucode plugin's link flags.
set -euo pipefail
: "${NDK_ROOT:?Android NDK required}"
out=$(realpath -m "$1")
u=$(realpath "$2")
test "$(git -C "$u" rev-parse HEAD)" = 74f6277aabffc943d026f406df57c22595134c42
git -C "$u" diff --quiet HEAD
mkdir -p "$out/bin"
touch "$out/uci_config.h"
cd "$u"
tools="$NDK_ROOT/toolchains/llvm/prebuilt/linux-x86_64/bin"
"$tools/aarch64-linux-android30-clang" -Os -D_GNU_SOURCE= -fPIE -pie -I"$out" -I"$u" \
    -o "$out/bin/uci" cli.c libuci.c file.c delta.c util.c
needed=$("$tools/llvm-readelf" -d "$out/bin/uci" | awk '/NEEDED/ {print $NF}')
for lib in $needed; do
    case "$lib" in
        '[libc.so]'|'[libm.so]'|'[libdl.so]') ;;
        *) echo "Unexpected dependency $lib" >&2; exit 1 ;;
    esac
done
