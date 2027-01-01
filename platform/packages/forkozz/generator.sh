#!/system/bin/sh
set -e
. resources/sing_box_config_manager.sh
case "$1" in
group)
    tags=$(cat)
    config='{"outbounds":[]}'
    default=$(printf '%s' "$tags" | jq -er '.[0]')
    if [ "$(printf '%s' "$tags" | jq length)" -gt 1 ]; then
        default="$2-urltest-out"
        config=$(sing_box_cm_add_urltest_outbound "$config" "$default" "$tags" "$3" "$4" "$5" "" true)
        tags=$(printf '%s' "$tags" | jq -c --arg name "$default" '[$name]+.')
    fi
    sing_box_cm_add_selector_outbound "$config" "$2-out" "$tags" "$default" true
    ;;
dns)
    config=$(sing_box_cm_configure_dns '{}' primary ipv4_only '')
    config=$(sing_box_cm_add_udp_dns_server "$config" bootstrap "$2" 53 '' '')
    mode=$3
    detour=$4
    shift 4
    count=0
    server_tags=""
    while [ "$#" -gt 0 ]; do
        tag="dns$count"
        [ "$count" != 0 ] || tag=primary
        case "$1" in
            udp) config=$(sing_box_cm_add_udp_dns_server "$config" "$tag" "$2" "$3" '' "$detour") ;;
            dot) config=$(sing_box_cm_add_tls_dns_server "$config" "$tag" "$2" "$3" "$5" "$detour") ;;
            doh) config=$(sing_box_cm_add_https_dns_server "$config" "$tag" "$2" "$3" "$4" '' "$5" "$detour") ;;
            *) exit 2 ;;
        esac
        server_tags="$server_tags $tag"
        count=$((count+1))
        shift 5
    done
    timeout=2s
    SB_DNS_POOL_RESPONSE_PREFIX=response
    index=0
    last_tag=$tag
    # DNS_POOL
    printf '%s\n' "$config"
    ;;
*) exit 2 ;;
esac
