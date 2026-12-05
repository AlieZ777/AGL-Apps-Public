#!/bin/sh
# SPDX-License-Identifier: GPL-3.0-only
# Manual QEMU exercise only. This script is NOT a BetterMEB daemon entrypoint.
set -eu
umask 077
if [ "$#" -ne 6 ] || [ "$1" != --manual ]; then
    echo 'Usage: guest-demo.sh --manual JVM_PID START_TICKS RUNTIME_DIR install|status|remove --qemu-only' >&2
    exit 2
fi
if [ -n "${PLUGIN_ID:-}" ] || [ -n "${PLUGIN_GENERATION:-}" ]; then
    echo 'Use a managed lifecycle implementation under BetterMEB; this example is manual only.' >&2
    exit 2
fi
pid=$2
start_ticks=$3
root=$4
action=$5
# The sixth shell argument is a required acknowledgement of the manual scope.
if [ "$6" != --qemu-only ]; then
    echo 'The manual learning example requires --qemu-only.' >&2
    exit 2
fi
case "$pid" in ''|*[!0-9]*|0) exit 2;; esac
case "$start_ticks" in ''|*[!0-9]*) exit 2;; esac
case "$root" in /*) ;; *) exit 2;; esac
case "$root" in *[!a-zA-Z0-9_./-]*) echo 'Use a runtime path without spaces or Properties escapes.' >&2; exit 2;; esac
case "$action" in install|status|remove) ;; *) exit 2;; esac
root=$(cd "$root" && pwd -P)
runtime=$root/session
mkdir -p "$runtime"
chmod 700 "$runtime"
# Serialize manual requests, including creation of the session owner token.
exec 9>"$runtime/manual.lock"
flock -n 9 || { echo 'Another manual request is active.' >&2; exit 1; }
token_file=$runtime/owner.token
if [ ! -f "$token_file" ]; then
    [ "$action" = install ] || { echo 'No owner token: retain the original runtime directory.' >&2; exit 1; }
    tr -d '-' < /proc/sys/kernel/random/uuid > "$token_file"
fi
IFS= read -r token < "$token_file"
IFS= read -r launcher < "$root/launcher.classname"
case "$token" in ''|*[!a-f0-9]*) exit 2;; esac
[ "${#token}" -eq 32 ] || exit 2
case "$launcher" in bench.hmidemo.r*.Launcher) ;; *) exit 2;; esac
case "$launcher" in *[!a-zA-Z0-9_.]*) exit 2;; esac
request=$(mktemp "$runtime/request.XXXXXXXX")
cat > "$request" <<REQUEST
mode=manual
action=$action
session.token=$token
root=$root
runtime=$runtime
target.pid=$pid
target.start=$start_ticks
REQUEST
java=/lge/hmi/jvm/bin/java
"$java" -Djava.library.path=/lge/hmi/jvm/lib/aarch64 \
    -cp "/lge/hmi/jvm/lib/tools.jar:$root/hmi/agent.jar" "$launcher" \
    --manual "$pid" "$start_ticks" "$root/hmi/agent.jar" "$action" "$request"
# Replies contain the private owner token. Inspect them locally; do not publish them.
echo "Reply saved at $request.reply"
