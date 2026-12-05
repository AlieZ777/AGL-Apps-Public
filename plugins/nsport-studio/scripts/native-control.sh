#!/bin/sh
# Select only the profile whose exact original HMI is on the running JVM boot classpath.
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
select_profile(){
  pid=; count=0
  for f in /proc/[0-9]*/cmdline; do
    if tr '\000' '\n' < "$f" 2>/dev/null | grep -qx 'de.vw.mib.MIBMain'; then
      pid=${f#/proc/}; pid=${pid%/cmdline}; count=$((count+1))
    fi
  done
  [ "$count" = 1 ] || { echo "Expected one HMI, found $count"; return 1; }
  selected=; matches=0
  tab=$(printf '\t')
  while IFS="$tab" read -r system jar hmi_digest osgi_digest; do
    case "$system" in 2961|2995|3001) :;; *) return 1;; esac
    # A merely present JAR is not evidence that this JVM uses it.
    tr '\000' '\n' < "/proc/$pid/cmdline" | sed -n 's/^-Xbootclasspath\/a://p' | tr ':' '\n' | grep -qx "/vw/hmi/jar/$jar" || continue
    hmi=/proc/$pid/root/vw/hmi/jar/$jar
    osgi=/proc/$pid/root/vw/hmi/lib/osgi.jar
    [ -r "$hmi" ] && [ -r "$osgi" ] || continue
    [ "$(sha256sum "$hmi" | awk '{print $1}')" = "$hmi_digest" ] || continue
    [ "$(sha256sum "$osgi" | awk '{print $1}')" = "$osgi_digest" ] || continue
    selected=$system; matches=$((matches+1))
  done < "$base/native/profiles.tsv"
  [ "$matches" = 1 ] || { echo 'Unsupported or ambiguous HMI profile; no attach attempted'; return 1; }
  profile=$base/native/$selected
  echo "NSPORT_NATIVE_PROFILE=$selected"
  if [ -n "${PLUGIN_TMP_DIR:-}" ]; then
    printf '%s\n' "$selected" > "$PLUGIN_TMP_DIR/native.profile.new"
    mv "$PLUGIN_TMP_DIR/native.profile.new" "$PLUGIN_TMP_DIR/native.profile"
  fi
}
case "${1:-}" in
 start)
   [ "${2:-}" = PARKED ] && [ "${PLUGIN_ID:-}" = nsport-studio ] || exit 2
   stop_owned || exit 1
   (cd "$base/native" && sha256sum -c SHA256SUMS) || exit 1
   select_profile || exit 1
   id=$(sha256sum "$profile/SHA256SUMS" | awk '{print $1}'); root=$cache/$id
   if [ ! -d "$root" ]; then
     stage=$(mktemp -d "$cache/.copy.XXXXXXXX"); cp -R "$profile/." "$stage/"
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
