#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
mkdir -p build/module/bin dist
cp module/* build/module/
(cd core && go test ./...)
sh tools/build-backend.sh build/module/bin/zm-platform
cd build/module
sha256sum bin/zm-platform service.sh > SHA256SUMS
sha256sum -c SHA256SUMS
zip -q -X -FS ../../dist/zm-platform-apatch.zip module.prop customize.sh service.sh SHA256SUMS bin/zm-platform
unzip -t ../../dist/zm-platform-apatch.zip
