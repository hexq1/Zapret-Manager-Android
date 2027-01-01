#!/system/bin/sh
set -f
umask 077
export LC_ALL=C
STATE=$PWD
MIHOMO_DIR=$STATE
MIHOMO_CONF=$STATE/config.yaml
MIXOMO_EXCL=$STATE/exclude
MIXOMO_HIDE=$STATE/hidden
MAGITRICKLE_CONF=$STATE/magitrickle.yaml
# LIBRARY
# SUBSCRIPTION
# WARP_PROFILE
case "$1" in
    all_status) if _mt_all_on; then echo on; else echo off; fi ;;
    warp) warp_profile ;;
    new)
        # BASE
        # HEV
        ;;
    subscription)
        IFS= read -r address || exit 1
        mixomo_subscription_set "$address"
        ;;
    filter) _mx_filter_apply ;;
    all_on|all_off)
        _mt_all_strip "$MAGITRICKLE_CONF" > stripped || exit 1
        if [ "$1" = all_on ]; then
            _mt_all_add stripped > "$MAGITRICKLE_CONF" || exit 1
        else
            mv stripped "$MAGITRICKLE_CONF" || exit 1
        fi
        ;;
    *) exit 2 ;;
esac
