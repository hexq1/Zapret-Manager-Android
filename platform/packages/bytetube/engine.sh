#!/system/bin/sh
set -f
umask 077
MODDIR=$(pwd -P) || exit 1
STATE="$ZM_DATA/run"
LOG="$ZM_DATA"
PROCESS_LOG_SILENT=1
. "$MODDIR/lib/process.sh" || exit 1
. "$MODDIR/lib/root-compat.sh" || exit 1
root_compat_detect && [ -x "$BB" ] || exit 1
log(){ :; }
. "$MODDIR/resources/original.sh" || exit 1
case "$1" in
    test_list)
        . "$MODDIR/resources/lists.sh" || exit 1
        DOMS_DEFAULT="$MODDIR/resources/test-domains.txt"
        USER_DIR="$ZM_DATA/lists"
        TEST_DIR="$USER_DIR"
        # This build has no background test worker. A running explicit proxy
        # never reads test domains. The platform serializes list mutations.
        is_running(){ return 1; }
        awk(){ "$BB" awk "$@"; }
        case "$2" in
            get) cmd_list get domains "" ;;
            info)
                if list_is_custom domains; then custom=true; else custom=false; fi
                count=$(count_lines "$(list_file domains)")
                printf '{"custom":%s,"count":%s}\n' "$custom" "$count"
                ;;
            set)
                mkdir -p "$USER_DIR" || exit 1
                trap 'rm -f "$TEST_DIR/list.$$" "$TEST_DIR/bad.$$"' EXIT
                cmd_list set domains "$(cat)" ;;
            reset) cmd_list reset domains "" ;;
            *) exit 2 ;;
        esac
        ;;
    start)
        mkdir -p "$STATE" || exit 1
        case "$2" in p[1-6]) ;; *) exit 2 ;; esac
        opts=$(byedpi_opts_clean "$(cat "$MODDIR/resources/$2")")
        [ -n "$opts" ] || exit 1
        # Exact argument splitting from the original service, without eval.
        process_start byetube byedpi -i 127.0.0.1 -p 1088 $opts
        ;;
    status) process_running byetube byedpi || exit 3 ;;
    stop) process_stop byetube byedpi ;;
    *) exit 2 ;;
esac
