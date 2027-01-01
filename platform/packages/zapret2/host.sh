#!/bin/sh
# Use a new disposable build directory as the sole argument.
set -eu
R=$(cd "$(dirname "$0")/../../.." && pwd)
mkdir "$1"
cd "$1"
work=$PWD
[ "$(git -C "$R/standalone/upstream/zapret2" rev-parse HEAD)" = 2a16f6066ec267cd254a0d89d60d591796a0c004 ]
archive="$R/standalone/build/zapret-arm64/libnetfilter_queue-1.0.5.tar.bz2"
echo "f9ff3c11305d6e03d81405957bdc11aea18e0d315c3e3f48da53a24ba251b9f5  $archive" | sha256sum -c -
tar xjf "$archive"
cd libnetfilter_queue-1.0.5
./configure --disable-shared --enable-static --prefix="$work/lib" >../configure.log 2>&1
make -C src -j3 >../make.log 2>&1
cd ..
cp -r "$R/standalone/upstream/zapret2/nfq2" host
cd host
make -B nfqws2 LUA_JIT=0 LUA_VER=5.5 CFLAGS="-std=gnu99 -O1 -I$work/libnetfilter_queue-1.0.5/include" LDFLAGS="-L$work/libnetfilter_queue-1.0.5/src/.libs" >../nfq.log 2>&1
file nfqws2
