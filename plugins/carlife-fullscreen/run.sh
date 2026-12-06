#!/bin/sh
# BetterMEB 插件入口：把 CarLife 全屏 agent 注入 HMI 的 Java 进程
# 进入 CarLife 自动全屏、退出自动恢复；HMI 重启后自动重新注入
set -eu
umask 077
: "${PLUGIN_DIR:?PLUGIN_DIR is required}"

export PATH=/usr/sbin:/usr/bin:/sbin:/bin
TMP="${PLUGIN_TMP_DIR:-/tmp/carlife-fullscreen}"
mkdir -p "$TMP"
READY="$TMP/ready"
STATUS="$TMP/agent.status"
rm -f "$READY"

LOADER="$PLUGIN_DIR/payload/attach-loader.jar"
AGENT="$PLUGIN_DIR/payload/carlife-agent.jar"
JAVA=/lge/hmi/jvm/bin/java
TOOLS=/lge/hmi/jvm/lib/tools.jar

hmi_pid() {
  ps -eo pid,args 2>/dev/null | grep "Dde.vw.mib.installation" | grep -v grep | awk '{print $1}' | head -1
}

attach() {
  # $1 = apply|monitor|restore
  pid=$(hmi_pid)
  [ -n "$pid" ] || return 1
  "$JAVA" -cp "$TOOLS:$LOADER" carlife.loader.AttachLoader \
    --pid "$pid" --agent "$AGENT" --options "action=$1;status=$STATUS" >/dev/null 2>&1
}

child=""
cleanup() {
  rm -f "$READY"
  [ -n "$child" ] && kill "$child" 2>/dev/null || true
}
trap cleanup EXIT INT TERM

# 后台守护：确保 agent 常驻（HMI 重启/换进程后重新注入）
(
  last_pid=""
  while true; do
    pid=$(hmi_pid)
    if [ -n "$pid" ]; then
      if [ "$pid" != "$last_pid" ]; then
        attach monitor
        if grep -q "monitor=started" "$STATUS" 2>/dev/null; then
          last_pid="$pid"
        fi
      fi
    fi
    sleep 15
  done
) &
child=$!

# 等首次注入成功再回执就绪
i=0
while [ $i -lt 20 ]; do
  if grep -q "monitor=started" "$STATUS" 2>/dev/null; then
    sleep 2
    printf 'ok\n' > "$READY"
    break
  fi
  i=$((i+1))
  sleep 2
done

if [ ! -f "$READY" ]; then
  echo "carlife fullscreen agent not ready (HMI not running?)" >&2
  exit 1
fi

wait "$child"
