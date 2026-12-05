#!/bin/sh
set -eu
: "${PLUGIN_DIR:?}"
exec "$PLUGIN_DIR/bin/daynight-manager" cleanup
