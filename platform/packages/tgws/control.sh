#!/system/bin/sh
umask 077
set -f
MODDIR=$(pwd -P) || exit 1
case "$ZM_DATA" in /*) ;; *) exit 1 ;; esac
STATE="$ZM_DATA/run"
CONFIG="$ZM_DATA/config"
LOG="$ZM_DATA"
PROCESS_LOG_SILENT=1
. "$MODDIR/lib/process.sh" || exit 1
. "$MODDIR/lib/root-compat.sh" || exit 1
root_compat_detect && [ -x "$BB" ] || exit 1
. "$MODDIR/lib/tgws.sh" || exit 1
log(){ :; }
# Both TCP ports are reserved and released by the package manager.
resource_claim(){
    case "$1:$2" in
        tcp:tgws_mtproto) echo 1443 ;;
        tcp:tgws_socks) echo 1080 ;;
        *) return 1 ;;
    esac
}
resource_release_owner(){ :; }
resource_valid_number(){
    case "$1" in ''|*[!0-9]*) return 1 ;; esac
    [ "$1" -ge "$2" ] && [ "$1" -le "$3" ]
}
lan_stop(){
    process_stop tgws_lan tg-lan || return 1
    rm -f "$STATE/tgws.lan"
}
lan_error(){ printf '{"error":"%s"}\n' "$1"; exit 0; }
lan_status(){
    local active=""
    if process_running tgws_lan tg-lan; then
        read -r active < "$STATE/tgws.lan" || lan_error "Не удалось получить адрес"
    fi
    bin/tg-lan list "$active" || lan_error "Не удалось получить список сетей"
}
capture_stop(){
    process_stop tgws_worker tg-worker || return 1
    bin/tg-worker recover
}
capture_start(){
    process_running tgws tg-ws-proxy || return 1
    capture_stop || return 1
    process_start tgws_worker tg-worker run || return 1
    local tries=0
    while [ "$tries" -lt 20 ]; do
        if bin/tg-worker ready >/dev/null 2>&1; then return 0; fi
        process_running tgws_worker tg-worker || break
        tries=$((tries+1)); sleep 0.1
    done
    capture_stop
    return 1
}
case "$1" in
    capture_start) capture_start ;;
    capture_stop) capture_stop ;;
    start)
        capture_stop && lan_stop && tgws_start both || exit 1
        if [ "$ZM_MODE" != manual ]; then
            if ! capture_start; then tgws_stop; echo 'Не удалось включить перехват. Выберите приложения и проверьте диагностику.' >&2; exit 1; fi
        fi
        ;;
    stop) capture_stop && lan_stop && tgws_stop ;;
    status)
        process_running tgws tg-ws-proxy || exit 3
        if [ "$ZM_MODE" != manual ] && ! bin/tg-worker ready >/dev/null 2>&1; then
            # Quiesce a failed capture before reporting stopped. The manager's
            # existing desired-state tick may restart it after this cleanup.
            capture_stop && lan_stop && tgws_stop || exit 1
            exit 3
        fi
        ;;
    rpc)
        case "$2" in
            apps|apps_save|apps_clear|apps_add) bin/tg-lan apps "$2"; exit ;;
            lan) lan_status; exit ;;
            lan_off) lan_stop || lan_error "Не удалось закрыть доступ"; lan_status; exit ;;
            lan_on)
                pid=$(process_pid tgws tg-ws-proxy) || lan_error "Сначала запустите прокси"
                token=$(bin/tg-lan select) || lan_error "Выберите доступный адрес Wi-Fi"
                if process_running tgws_lan tg-lan; then lan_error "Сначала закройте текущий доступ"; fi
                printf '%s\n' "$token" > "$STATE/tgws.lan" || lan_error "Не удалось записать адрес"
                if ! process_start tgws_lan tg-lan serve "$token" "$pid"; then
                    lan_stop
                    lan_error "Проверьте адрес, доступность порта и владельца прокси"
                fi
                lan_status; exit ;;
            links) ;;
            *) exit 2 ;;
        esac
        if ! process_running tgws tg-ws-proxy; then
            echo '{"running":false}'
            exit 0
        fi
        # The Rust core prints tab-separated inbound, label, URI. Never
        # write the unfiltered data to logs, disk, argv or status.
        tgws_links 2>/dev/null | "$BB" awk -F '\t' '
        $3 ~ /^tg:\/\/proxy[?]server=127[.]0[.]0[.]1&port=1443&secret=[0-9a-f]+$/ {mt=$3}
        $3 == "socks5://127.0.0.1:1080" {so=$3}
        END {
          if (!mt || !so) {print "{\"error\":\"Не удалось получить ссылки от ядра\"}";exit}
          printf "{\"running\":true,\"mt\":\"%s\",\"socks\":\"%s\"}\n",mt,so
        }'
        ;;
    *) exit 2 ;;
esac
