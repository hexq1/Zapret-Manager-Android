#!/system/bin/sh
# NetShift dispatch restricted to the private, loopback-only controller.
set -e
[ "$1" = clash_api ] || exit 2
shift
action=$1
CLASH_URL=127.0.0.1:23163
TEST_URL=$(jq -er '[.outbounds[]|select(.type=="urltest")][0].url // "https://www.gstatic.com/generate_204"' "$ZM_FK_SBCONF")
auth_header="Authorization: Bearer $(jq -er .experimental.clash_api.secret "$ZM_FK_SBCONF")"
# CLASH_API
esac
