#!/bin/sh
# Own an immutable helper cache while the original HMI JVM is alive.
set -eu
umask 077
base=$(CDPATH= cd -- "$(dirname "$0")" && pwd -P)
cache=/tmp/nsport-native-studio-1
[ ! -L "$cache" ] || exit 2
mkdir -p "$cache"; chmod 700 "$cache"
exec 8>"$cache/manager.lock"; flock -n 8 || { echo 'Native operation already active'; exit 1; }
record=$cache/active
read_root(){
  id=$(cat "$record"); case "$id" in ''|*[!a-f0-9]*) return 1;; esac
  [ "${#id}" = 64 ] || return 1
  root=$cache/$id; [ -d "$root" ] && [ ! -L "$root" ]
}
stop_owned(){
  [ -f "$record" ] || return 0
  read_root || return 1
  /bin/sh "$root/preview.sh" stop || return 1
  rm -f "$record"
}
case "${1:-}" in
 start)
   [ "${2:-}" = PARKED ] && [ "${PLUGIN_ID:-}" = nsport-studio ] || exit 2
   stop_owned || exit 1
   (cd "$base/native" && sha256sum -c SHA256SUMS) || exit 1
   id=$(sha256sum "$base/native/SHA256SUMS" | awk '{print $1}'); root=$cache/$id
   if [ ! -d "$root" ]; then
     stage=$(mktemp -d "$cache/.copy.XXXXXXXX"); cp -R "$base/native/." "$stage/"
     (cd "$stage" && sha256sum -c SHA256SUMS) || { rm -rf "$stage"; exit 1; }
     mv "$stage" "$root"
   fi
   (cd "$root" && sha256sum -c SHA256SUMS) || exit 1
   printf '%s\n' "$id" > "$record.new"; mv "$record.new" "$record"
   /bin/sh "$root/preview.sh" start PARKED
   ;;
 stop) stop_owned;;
 status) if [ -f "$record" ]; then read_root; /bin/sh "$root/preview.sh" status; else echo 'No native session'; fi;;
 *) echo 'Usage: native-control.sh start PARKED | status | stop'; exit 2;;
esac
