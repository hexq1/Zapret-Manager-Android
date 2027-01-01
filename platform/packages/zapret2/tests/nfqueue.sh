# A private directory stands in for process, kernel, firewall and resource state.
# No commands to spawn a daemon or apply a firewall transaction exist here.
STATE=$PWD
echo(){
    case "$FAIL:$1" in
        "ready:Zapret2 engine ready"|"started:Zapret2 started") return 1 ;;
    esac
    command echo "$@"
}
BB=fixture
fixture(){ case "$1" in sed|mktemp) command "$@" ;; *) return 1 ;; esac; }
dpi_engine_guard(){ [ ! -e other ] && [ ! -e running ]; }
zapret2_prepare(){ [ -s zapret2.args ]; }
cat(){
    [ "$FAIL:$1" != "read-queue:$STATE/zapret2.queue" ] || return 1
    command cat "$@"
}
resource_claim(){
    [ "$1:$2" = queue:zapret2 ] && [ ! -e occupied ] && [ ! -e owner ] || return 1
    echo zapret2 > owner || return 1
    if [ "$FAIL" = wrong-queue ]; then echo 23103; else echo 23102; fi
}
resource_release_owner(){
    [ "$1" = zapret2 ] && [ "$FAIL" != release ] || return 1
    rm -f owner
}
resource_valid_value(){ [ "$1:$2" = queue:23102 ]; }
resource_valid_number(){ [ "$1" -ge "$2" ] && [ "$1" -le "$3" ]; }
process_start(){
    [ "$FAIL" != wrong-queue ] || touch unexpected
    [ "$1:$2:$4" = zapret2:nfqws2:--qnum=23102 ] && [ "$FAIL" != process ] || return 1
    echo simulated > running
    case "$FAIL" in register|register-stop) ;; *) echo "23102 99 0" > registered ;; esac
}
process_stop(){
    [ "$1:$2" = zapret2:nfqws2 ] || return 1
    case "$FAIL" in stop|register-stop) return 1 ;; esac
    rm -f running registered
}
strategy_ports(){ sed -n "s/^--filter-$1=//p" | tr '-' ':'; }
dpi_traffic_policy_snapshot(){ printf 'only\n0\n10001\n' > "$1"; }
firewall_chain_status(){
    if [ -e "foreign$1" ]; then echo foreign
    elif [ -e "chain$1" ]; then echo owned
    else echo absent; fi
}
firewall_chain_create_atomic(){
    [ "$2:$3" = mangle:ZM_PKG_Z2 ] && [ ! -e "foreign$1" ] && touch "chain$1"
}
firewall_owner_token(){ echo test; }
firewall_transaction_apply(){
    [ "$FAIL" != "prepare$1" ] && cp "$3" "chain$1"
}
firewall_chain_attach(){
    [ "$FAIL:$1" != "partial:6" ] || return 1
    [ "$2:$3:$4" = mangle:OUTPUT:ZM_PKG_Z2 ] && [ -s registered ] &&
        [ -s "chain$1" ] && [ "$FAIL" != "attach$1" ] && touch "hook$1"
}
firewall_chain_detach(){
    [ "$FAIL:$1" != "partial:4" ] || return 1
    [ "$FAIL" != "detach$1" ] && rm -f "hook$1"
}
firewall_chain_remove_atomic(){ rm -f "chain$1"; }
