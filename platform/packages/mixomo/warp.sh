# The caller supplies one WireGuard profile on stdin. Keep the existing
# subscription intact. Publish a distinct Mihomo profile only on success.
warp_profile() (
    MIXOMO_WARP_CONF=$(mktemp "$STATE/.warp.XXXXXX") || exit 1
    tmp="$MIXOMO_WARP_CONF.yaml"
    trap 'rm -f "$MIXOMO_WARP_CONF" "$tmp" "$tmp.err"' EXIT
    head -c 65537 > "$MIXOMO_WARP_CONF" || exit 1
    [ "$(wc -c < "$MIXOMO_WARP_CONF")" -le 65536 ] || exit 1
    [ "$(grep -icE '^[[:space:]]*\[Peer\][[:space:]]*([;#].*)?$' "$MIXOMO_WARP_CONF")" = 1 ] || exit 1
    # WARP
    [ "$?" = 0 ] && [ -s "$tmp" ] && [ ! -s "$tmp.err" ] || exit 1
    chmod 600 "$tmp" && mv -f "$tmp" "$STATE/warp.yaml"
)
