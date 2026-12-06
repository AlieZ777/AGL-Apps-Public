#!/bin/sh
set -eu
umask 077
: "${PLUGIN_DIR:?PLUGIN_DIR is required}"
TMP="${PLUGIN_TMP_DIR:-/tmp/carlife-fullscreen}"
mkdir -p "$TMP"
LOADER="$PLUGIN_DIR/payload/attach-loader.jar"
AGENT="$PLUGIN_DIR/payload/carlife-agent.jar"
. "$PLUGIN_DIR/lifecycle.sh"
rm -f "$TMP/ready"
if [ -f "$TMP/session" ]; then
  read -r pid start < "$TMP/session"
  case "$pid:$start" in *[!0-9:]*|:*) exit 1 ;; esac
  if [ "$(hmi_identity "$pid" || true)" = "$start" ]; then
    attach_to "$pid" "$start" restore "$TMP/restore.status" || {
      printf 'FAILED: agent restore not confirmed\n' > "$TMP/cleanup.status"
      exit 1
    }
  fi
fi
rm -f "$TMP/session" "$TMP/agent.status" "$TMP/restore.status"
printf 'CLEAN\n' > "$TMP/cleanup.status"
