#!/bin/sh
set -eu
umask 077
: "${PLUGIN_DIR:?PLUGIN_DIR is required}"
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
TMP="${PLUGIN_TMP_DIR:-/tmp/carlife-fullscreen}"
mkdir -p "$TMP"
LOADER="$PLUGIN_DIR/payload/attach-loader.jar"
AGENT="$PLUGIN_DIR/payload/carlife-agent.jar"
. "$PLUGIN_DIR/lifecycle.sh"
rm -f "$TMP/ready" "$TMP/agent.status"
child=""
last_pid=""
last_start=""
cleanup() {
  trap - EXIT INT TERM
  rm -f "$TMP/ready"
  [ -z "$child" ] || kill "$child" 2>/dev/null || true
  if [ -n "$last_pid" ]; then
    if attach_to "$last_pid" "$last_start" restore "$TMP/restore.status"; then
      rm -f "$TMP/session"
    fi
  fi
}
trap cleanup EXIT
trap 'exit 0' INT TERM
while :; do
  pid=$(hmi_pid) || pid=""
  start=""
  [ -z "$pid" ] || start=$(hmi_identity "$pid") || start=""
  if [ -n "$pid" ] && [ -n "$start" ]; then
    if [ "$pid:$start" != "$last_pid:$last_start" ]; then
      rm -f "$TMP/ready" "$TMP/agent.status"
      if attach_to "$pid" "$start" monitor "$TMP/agent.status"; then
        last_pid=$pid
        last_start=$start
        printf '%s %s\n' "$pid" "$start" > "$TMP/session"
        printf 'READY\n' > "$TMP/ready"
      elif grep -q '^error=' "$TMP/agent.status" 2>/dev/null; then
        cat "$TMP/agent.status" >&2
        exit 1
      fi
    elif grep -q '^error=' "$TMP/agent.status" 2>/dev/null; then
      cat "$TMP/agent.status" >&2
      exit 1
    fi
  else
    rm -f "$TMP/ready"
    last_pid=""
    last_start=""
  fi
  sleep 2 &
  child=$!
  wait "$child" || true
  child=""
done
