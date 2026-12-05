#!/bin/sh
set -eu
umask 077
: "${PLUGIN_DIR:?}" "${PLUGIN_TMP_DIR:?}"
mkdir -p "$PLUGIN_TMP_DIR"
rm -f "$PLUGIN_TMP_DIR/ready"
if /bin/sh "$PLUGIN_DIR/native-control.sh" stop; then
 printf 'CLEAN\n' > "$PLUGIN_TMP_DIR/cleanup.status.tmp"
 mv -f "$PLUGIN_TMP_DIR/cleanup.status.tmp" "$PLUGIN_TMP_DIR/cleanup.status"
else
 printf 'FAILED: retained native session\n' > "$PLUGIN_TMP_DIR/cleanup.status.tmp"
 mv -f "$PLUGIN_TMP_DIR/cleanup.status.tmp" "$PLUGIN_TMP_DIR/cleanup.status"
 exit 1
fi
