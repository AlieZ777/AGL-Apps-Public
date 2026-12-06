#!/bin/sh
# 兜底清理：尽力让 agent 恢复原布局，然后清掉就绪与状态文件
set -eu
umask 077
: "${PLUGIN_DIR:?PLUGIN_DIR is required}"

TMP="${PLUGIN_TMP_DIR:-/tmp/carlife-fullscreen}"
LOADER="$PLUGIN_DIR/payload/attach-loader.jar"
AGENT="$PLUGIN_DIR/payload/carlife-agent.jar"
JAVA=/lge/hmi/jvm/bin/java
TOOLS=/lge/hmi/jvm/lib/tools.jar

pid=$(ps -eo pid,args 2>/dev/null | grep "Dde.vw.mib.installation" | grep -v grep | awk '{print $1}' | head -1)
if [ -n "$pid" ] && [ -f "$LOADER" ] && [ -f "$AGENT" ]; then
  "$JAVA" -cp "$TOOLS:$LOADER" carlife.loader.AttachLoader \
    --pid "$pid" --agent "$AGENT" --options "action=restore;status=$TMP/restore.status" >/dev/null 2>&1 || true
fi

rm -f "$TMP/ready" "$TMP/agent.status" "$TMP/restore.status" 2>/dev/null || true
pkill -f "carlife-fullscreen" 2>/dev/null || true
exit 0
