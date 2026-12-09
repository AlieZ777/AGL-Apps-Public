#!/bin/sh
# BetterMEB daemon entrypoint: attach the console into the HMI JVM, report ready,
# then keep the injection alive if the HMI restarts.
set -eu
: "${PLUGIN_DIR:?}"
: "${PLUGIN_TMP_DIR:?}"
LOAD="$PLUGIN_DIR/hmi/load.sh"
mkdir -p "$PLUGIN_TMP_DIR"
rm -f "$PLUGIN_TMP_DIR/ready" "$PLUGIN_TMP_DIR/cleanup.status"

attach() {
    sh "$LOAD" install 2>&1 | tail -n 1 || true
}

registered() {
    out=$(sh "$LOAD" status 2>&1 | tail -n 1 || true)
    case "$out" in
        *"owned=true grid=true"*) return 0 ;;
    esac
    return 1
}

i=0
reply=''
while [ "$i" -lt 60 ]; do
    reply=$(attach)
    case "$reply" in
        *MENU_REGISTERED*) break ;;
    esac
    i=$((i + 1))
    sleep 5
done
case "$reply" in
    *MENU_REGISTERED*) ;;
    *) echo "attach failed: $reply" >&2; exit 1 ;;
esac
printf '%s\n' "$reply" > "$PLUGIN_TMP_DIR/ready"

while :; do
    sleep 30
    if ! registered; then
        attach >/dev/null 2>&1 || true
    fi
done
