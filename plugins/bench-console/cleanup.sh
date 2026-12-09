#!/bin/sh
# BetterMEB cleanup entrypoint: remove the grid entry and the open page.
set -eu
: "${PLUGIN_DIR:?}"
: "${PLUGIN_TMP_DIR:?}"
LOAD="$PLUGIN_DIR/hmi/load.sh"
mkdir -p "$PLUGIN_TMP_DIR"

status='CLEAN'
out=$(sh "$LOAD" cleanup 2>&1 | tail -n 1 || true)
case "$out" in
    *CLEAN*) ;;
    *) status="FAILED: $out" ;;
esac

rm -f "$PLUGIN_TMP_DIR/ready" /tmp/bench-console.log
printf '%s\n' "$status" > "$PLUGIN_TMP_DIR/cleanup.status"
[ "$status" = "CLEAN" ]
