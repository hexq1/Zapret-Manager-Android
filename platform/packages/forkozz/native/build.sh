#!/usr/bin/env bash
# Use local source checkouts. Build products stay outside the package sources.
set -euo pipefail
: "${NDK_ROOT:?Android NDK required}"
build_uci=$(realpath "$(dirname "$0")/../../build-uci.sh")
D=$(realpath -m "$1")
src=$(realpath "$2")
out=$D/native
mkdir -p "$out"/{bin,lib,licenses}
cp "$(dirname "$0")/sort.h" "$out/"
cc="$NDK_ROOT/toolchains/llvm/prebuilt/linux-x86_64/bin/aarch64-linux-android30-clang"
u=$src/uci
c=$src/ucode
pin() {
    test "$(git -C "$1" rev-parse HEAD)" = "$2"
    git -C "$1" diff --quiet HEAD
}
pin "$u" 74f6277aabffc943d026f406df57c22595134c42
pin "$c" c26214c683b6b1ff3d2b1ec1a37a4796b456d7db
pin "$src/json-c" 41a55cfcedb54d9c1874f2f0eb07b504091d7e37
pin "$src/jq" 4467af7068b1bcd7f882defff6e7ea674c5357f4
cmake -G Ninja -S "$src/json-c" -B "$D/json-build" \
    -DCMAKE_TOOLCHAIN_FILE="$NDK_ROOT/build/cmake/android.toolchain.cmake" \
    -DANDROID_ABI=arm64-v8a -DANDROID_PLATFORM=android-30 -DCMAKE_INSTALL_PREFIX="$D/json-dist" \
    -DBUILD_SHARED_LIBS=OFF -DBUILD_TESTING=OFF -DCMAKE_BUILD_TYPE=Release -DCMAKE_POLICY_VERSION_MINIMUM=3.5
cmake --build "$D/json-build" --target install
mkdir -p "$D/jq-build"
git -C "$src/jq" archive HEAD | tar xf - -C "$D/jq-build"
(cd "$D/jq-build" && autoreconf -fi && CC="$cc" CFLAGS='-Os -fPIE' LDFLAGS='-pie' ./configure \
    --host=aarch64-linux-android --disable-shared --without-oniguruma --disable-docs && make -j4)
cp "$D/jq-build/jq" "$out/bin/"
cp "$src/jq/COPYING" "$out/licenses/jq"
cp "$src/json-c/COPYING" "$out/licenses/json-c"
cp "$c/LICENSE" "$out/licenses/ucode"
flags=(-Os -D_GNU_SOURCE= -fPIC -I"$D/json-dist/include" -I"$out" -I"$u" -I"$c/include" -DHAVE_JSON_UINT64 -DHAVE_ARRAY_EXT -DHAVE_PARSE_END '-DLIB_SEARCH_PATH="./lib/*.so"')
touch "$out"/uci_config.h
cd "$c"
"$cc" "${flags[@]}" -shared -Wl,-soname,libucode.so -include "$out/sort.h" -o "$out/lib/libucode.so" lexer.c lib.c vm.c chunk.c vallist.c compiler.c source.c types.c program.c platform.c "$D/json-dist/lib/libjson-c.a" -lm -ldl
flags+=(-L"$out/lib" -lucode -lm -ldl)
"$cc" "${flags[@]}" -o "$out/bin/ucode" main.c
"$cc" "${flags[@]}" -shared -o "$out/lib/fs.so" lib/fs.c
cd "$u"
"$cc" "${flags[@]}" -shared -DHAVE_UCI_CONF2DIR -o "$out/lib/uci.so" "$c/lib/uci.c" libuci.c file.c delta.c util.c
bash "$build_uci" "$out" "$u"
