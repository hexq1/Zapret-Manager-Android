#!/bin/sh
set -eu
MODDIR="$1"
CONFIG="$2"
STATE="$2"
dpi_profile_config_root(){ printf '%s\n' "$CONFIG"; }
. "$MODDIR/lib/strategy2.sh"
strategy2_render "$3"
