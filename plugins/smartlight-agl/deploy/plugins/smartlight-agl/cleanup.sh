#!/bin/sh
set -eu
umask 077

# The supervisor runs this after the monitor process group has stopped.
requests=data/requests
test ! -L "$requests"
if [ ! -e "$requests" ]; then
    exit 0
fi
test -d "$requests"
for state in "$requests"/carplay-*.json; do
    if [ ! -e "$state" ] && [ ! -L "$state" ]; then
        continue
    fi
    test -f "$state" && test ! -L "$state" || exit 1
    ./smartlight-agl --config config.json cleanup --state "$state" --timeout 2
    rm "$state"
done
lock="$requests/carplay-monitor.lock"
if [ -e "$lock" ] || [ -L "$lock" ]; then
    rmdir "$lock"
fi
