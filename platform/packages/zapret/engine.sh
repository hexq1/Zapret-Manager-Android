#!/system/bin/sh
# Zapret Manager Android. Reuse standalone's process identity and atomic firewall operations.
MODDIR=$(pwd -P) || exit 1
STATE="$ZM_DATA/run"
LOG="$ZM_DATA"
CONFIG="$STATE"
umask 077
. "$MODDIR/lib/root-compat.sh" || exit 1
root_compat_detect && [ -x "$BB" ] || { echo "Не найден BusyBox APatch"; exit 1; }
log() { printf '%s %s\n' "$(date '+%F %T')" "$*" >> "$LOG/events"; }
. "$MODDIR/lib/process.sh" || exit 1
. "$MODDIR/lib/firewall.sh" || exit 1
. "$MODDIR/lib/zapret.sh" || exit 1
dpi_profile_config_root() { echo "$STATE"; }
resource_valid_value() { [ "$1" = queue ] && [ "$2" = 23101 ]; }
resource_valid_number() { [ "$1" -ge "$2" ] && [ "$1" -le "$3" ]; }
resource_claim() {
    [ "$1" = queue ] && [ "$2" = zapret ] || return 1
    "$BB" awk '$1 == 23101 {exit 1}' /proc/net/netfilter/nfnetlink_queue || return 1
    echo 23101
}
resource_release_owner() { [ "$1" = zapret ]; }
# The Go adapter writes validated argv and port files with no shell evaluation.
zapret_prepare() { [ -s "$STATE/zapret.args" ]; }
strategy_ports() { cat "$STATE/$1"; }
check_live() {
    zapret_running || return 1
    "$BB" awk '$1==23101 {seen=1} END{exit !seen}' /proc/net/netfilter/nfnetlink_queue || return 1
    token=$(firewall_owner_token) || return 1
    for family in 4 6; do
        [ "$family" = 4 ] || [ -e /proc/net/if_inet6 ] || continue
        [ "$(firewall_chain_status "$family" mangle ZM_PKG_Z1)" = owned ] || return 1
        firewall_exec "$family" mangle -C OUTPUT -m comment --comment "$token" -j ZM_PKG_Z1 || return 1
    done
}
case "$1" in
    start)
        "$BB" pidof nfqws nfqws2 >/dev/null 2>&1 && { echo "Уже запущен другой экземпляр Zapret"; exit 1; }
        zapret_start && check_live && exit 0
        zapret_stop
        exit 1 ;;
    stop) zapret_stop ;;
    check) check_live ;;
    inspect)
        "$MODDIR/bin/nfqws" --version
        getenforce
        cat /proc/net/netfilter/nfnetlink_queue
        for family in 4 6; do firewall_exec "$family" mangle -nvxL ZM_PKG_Z1; done ;;
    *) exit 2 ;;
esac
