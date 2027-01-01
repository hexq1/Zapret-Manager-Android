#!/system/bin/sh
DIR=${0%/*}
enabled() { [ ! -e "$DIR/disable" ] && [ ! -e "$DIR/remove" ] && [ -x "$DIR/bin/zm-platform" ]; }
while enabled && [ "$(getprop sys.boot_completed)" != 1 ]; do sleep 5; done
op=boot
[ "$1" != resume ] || op=tick
while enabled; do
  printf '{"Op":"%s"}\n' "$op" | "$DIR/bin/zm-platform" >/dev/null
  op=tick
  sleep 60
done
