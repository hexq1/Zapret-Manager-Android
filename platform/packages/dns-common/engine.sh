#!/system/bin/sh
set -f
umask 077
MODDIR=$(pwd -P) || exit 1
CONFIG="$ZM_DATA/config"
STATE="$ZM_DATA/run"
LOG="$ZM_DATA"
PROCESS_LOG_SILENT=1
. "$MODDIR/lib/process.sh" || exit 1
. "$MODDIR/lib/root-compat.sh" || exit 1
root_compat_detect && [ -x "$BB" ] || exit 1
log(){ :; }
. "$MODDIR/resources/config.sh" || exit 1
case "$1" in
    status) process_running dnscrypt dnscrypt-proxy || exit 3 ;;
    stop) process_stop dnscrypt dnscrypt-proxy ;;
    save)
        IFS= read -r stamp || exit 1
        dnscrypt_config_set "$stamp"
        ;;
    start)
        dnscrypt_init || exit 1
        conf="$CONFIG/dnscrypt/config.toml"
        [ -s "$conf" ] || exit 1
        "$MODDIR/bin/dnscrypt-proxy" -config "$conf" -check >/dev/null 2>&1 || exit 1
        process_start dnscrypt dnscrypt-proxy -config "$conf"
        ;;
    *) exit 2 ;;
esac
