#!/system/bin/sh
[ "$(getprop ro.build.version.sdk)" -ge 30 ] || abort "Android 11+ required"
[ "$(uname -m)" = aarch64 ] || abort "ARM64 required"
(cd "$MODPATH" && sha256sum -c SHA256SUMS) || abort "Invalid backend checksum"
set_perm "$MODPATH/bin/zm-platform" 0 0 0755
set_perm "$MODPATH/service.sh" 0 0 0755
ui_print "Zapret Manager Platform · API 1"
