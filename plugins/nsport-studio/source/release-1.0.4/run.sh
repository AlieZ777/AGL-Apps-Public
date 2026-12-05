#!/bin/sh
set -eu
umask 077
: "${PLUGIN_DIR:?}" "${PLUGIN_TMP_DIR:?}"
export PLUGIN_CONFIG="${PLUGIN_CONFIG:-$PLUGIN_DIR/config.json}"
exec "$PLUGIN_DIR/manager"
