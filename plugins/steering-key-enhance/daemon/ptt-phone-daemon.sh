#!/bin/sh
# steering-key-enhance: steering voice key (PTT) daemon, logic of v5 (2026-12-04).
# 1) During a call the key answers / hangs up and no speech assistant is woken
#    (native and projection are both set not ready).
# 2) Idle: CarLife/CarPlay in the foreground -> projection speech; native
#    screen -> native speech. This is done by switching the readiness priority
#    of the speech assistants.
# The daemon only reads local HMI REST endpoints and posts to them. It does not
# change any factory file.
D=${SWK_DATA_DIR:-/tmp/steering-key-enhance}
TMPD=${SWK_TMP_DIR:-/tmp/steering-key-enhance}
# 1 = switch the speech-assistant readiness (the manager restores it on stop),
# 0 = never touch the readiness
GATE=${SWK_VOICE_GATE:-1}
LOG="$D/logs/ptt-phone-daemon.log"
HB="$TMPD/hb.ptt-phone"
KEYS=http://[::1]:49611/input/keyStates/
BT=http://[::1]:49530/phone
PROJ=http://[::1]:49533/smartphoneintegration
SAC=http://[::1]:49670/speechactivationcontroller
mkdir -p "$D/logs" "$TMPD" 2>/dev/null
if [ -f "$LOG" ]; then
  sz=$(wc -c < "$LOG" 2>/dev/null | tr -d ' ')
  case "$sz" in ''|*[!0-9]*) sz=0 ;; esac
  if [ "$sz" -gt 1048576 ]; then mv -f "$LOG" "$LOG.old" 2>/dev/null; fi
fi
log() { echo "$(date +%s) $*" >> "$LOG"; }
log "==== START pid=$$ gate=$GATE ===="

unesc() { echo "$1" | sed 's/\\\//\//g'; }
states_of() { unesc "$1" | grep -o '"callState":"[^"]*"' | cut -d'"' -f4 | sort -u | tr '\n' ' '; }
call_uri() { unesc "$1" | grep -o "\"uri\":\"$2/calls/[^\"]*\"" | head -1 | cut -d'"' -f4; }
inst_uri() { unesc "$1" | grep -o '"callCarryingInstance":{[^}]*}' | grep -o '"uri":"[^"]*"' | head -1 | cut -d'"' -f4; }

decide() {
  st=$(states_of "$1")
  [ -z "$st" ] && return 1
  case " $st " in
    *" ringing "*|*" ringingMuted "*)
      echo "accept|$(call_uri "$1" "$2")|$(inst_uri "$1")"; return 0 ;;
    *" active "*|*" dialing "*|*" hold "*)
      echo "hangup|$(call_uri "$1" "$2")|$(inst_uri "$1")"; return 0 ;;
  esac
  return 1
}

post_action() {
  body="{\"operation\":\"$2\""
  [ -n "$3" ] && body="$body,\"call\":[\"$3\"]"
  [ -n "$4" ] && body="$body,\"callCarryingInstance\":\"$4\""
  body="$body}"
  code=$(curl -s -o "$TMPD/ptt-post.resp" -w '%{http_code}' --max-time 4 -X POST -H 'Content-Type: application/json' -d "$body" "$1/callStateTransitions/" 2>/dev/null)
  log "POST $1 op=$2 uri=$3 inst=$4 http=$code resp=$(head -c 160 "$TMPD/ptt-post.resp" 2>/dev/null)"
}

busy_of() { unesc "$1" | grep -o '"callState":"[^"]*"' | cut -d'"' -f4 | grep -Eq '^(ringing|ringingMuted|dialing|active|hold|resp_hold)$'; }

# ---------- speech assistant readiness ----------
asst_pairs() {
  curl -s --max-time 2 $SAC/speechAssistants/ 2>/dev/null | sed 's/},{/}\n{/g' | while read -r ln; do
    id=$(echo "$ln" | grep -o '"id":"[^"]*"' | head -1 | cut -d'"' -f4)
    ty=$(echo "$ln" | grep -o '"type":"[^"]*"' | head -1 | cut -d'"' -f4)
    [ -n "$id" ] && [ -n "$ty" ] && echo "$id:$ty"
  done
}
apply_ready() { # $1=native ready, $2=projection / bluetooth ready
  [ "$GATE" = 1 ] || return 0
  for pair in $(asst_pairs); do
    id=${pair%%:*}; ty=${pair##*:}
    case "$ty" in
      native) want=$1 ;;
      appconnect|bluetoothHFP) want=$2 ;;
      *) continue ;;
    esac
    [ "$(cat "$D/applied.$id" 2>/dev/null)" = "$want" ] && continue
    code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 2 -X POST -H 'Content-Type: application/json' -d "{\"isClientReady\":$want}" "$SAC/speechAssistants/$id" 2>/dev/null)
    log "GATE $ty isClientReady=$want http=$code id=$id"
    if [ "$code" = "200" ] || [ "$code" = "201" ]; then
      echo "$want" > "$D/applied.$id"
    fi
  done
}

speech_states() {
  curl -s --max-time 2 $SAC/speechAssistantStates/ 2>/dev/null | sed 's/},{/}\n{/g' | while read -r ln; do
    n=$(echo "$ln" | grep -o '"name":"[^"]*"' | head -1 | cut -d'"' -f4)
    st=$(echo "$ln" | grep -o '"activationState":"[^"]*"' | head -1 | cut -d'"' -f4)
    [ -n "$n" ] && echo "$n=$st"
  done | tr '\n' ' '
}
cancel_active() {
  curl -s --max-time 2 $SAC/speechAssistantStates/ 2>/dev/null | sed 's/},{/}\n{/g' | while read -r ln; do
    id=$(echo "$ln" | grep -o '"id":"[^"]*"' | head -1 | cut -d'"' -f4)
    st=$(echo "$ln" | grep -o '"activationState":"[^"]*"' | head -1 | cut -d'"' -f4)
    nm=$(echo "$ln" | grep -o '"name":"[^"]*"' | head -1 | cut -d'"' -f4)
    case "$st" in
      active|pause|processing)
        code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 2 -X POST -H 'Content-Type: application/json' -d '{"activationState":"notActive"}' "$SAC/speechAssistantStates/$id" 2>/dev/null)
        log "CANCEL $nm was=$st http=$code" ;;
    esac
  done
}

projfront() { # is CarLife/CarPlay on the screen
  curl -s --max-time 2 $PROJ/smartphoneIntegrationSessions/ 2>/dev/null | grep -o '"screenOwner":"[^"]*"' | cut -d'"' -f4 | grep -qx 'phone'
}

trap 'log "DAEMON_STOP"; exit 0' TERM INT
prev=""; armed=1; last=0; streak=0; tick=0; slot=""; lastmode=""
apply_ready true true
log "INIT ready=all"
while true; do
  tick=$((tick+1))
  now=$(date +%s)
  KS=$(curl -s --max-time 2 $KEYS 2>/dev/null | tr '{}' '\n\n' | grep mflPttKeyState | grep -o '"advancedState":"[^"]*"' | head -1 | cut -d'"' -f4)
  [ -z "$KS" ] && KS=UNKNOWN
  if [ "$KS" = "noState" ]; then
    streak=$((streak+1))
    if [ $armed -eq 0 ] && [ $streak -ge 2 ]; then armed=1; log "REARMED"; fi
  else
    streak=0
  fi

  if [ $((tick % 2)) -eq 0 ]; then
    sp=$(speech_states)
    if [ "$sp" != "$slot" ]; then log "SPEECH now=[$sp]"; slot="$sp"; fi
  fi

  # about every 1.2s: follow "call in progress / CarLife in the foreground"
  if [ $((tick % 4)) -eq 0 ]; then
    pj0=$(curl -s --max-time 2 $PROJ/calls/ 2>/dev/null)
    bj0=$(curl -s --max-time 2 $BT/calls/ 2>/dev/null)
    if busy_of "$pj0" || busy_of "$bj0"; then
      mode="call"
      apply_ready false false
    elif projfront; then
      mode="proj"
      apply_ready false true
    else
      mode="native"
      apply_ready true true
    fi
    if [ "$mode" != "$lastmode" ]; then log "MODE -> $mode"; lastmode=$mode; fi
  fi

  if [ "$KS" = "pressedNormal" ] && [ "$prev" != "pressedNormal" ] && [ $armed -eq 1 ] && [ $((now-last)) -ge 2 ]; then
    armed=0; last=$now
    pj=$(curl -s --max-time 2 $PROJ/calls/ 2>/dev/null)
    bj=$(curl -s --max-time 2 $BT/calls/ 2>/dev/null)
    busy=0; { busy_of "$pj" || busy_of "$bj"; } && busy=1
    log "PTT proj=[$(states_of "$pj")] bt=[$(states_of "$bj")] busy=$busy mode=$lastmode"
    a=$(decide "$pj" "/smartphoneintegration"); base=$PROJ
    if [ -z "$a" ]; then a=$(decide "$bj" "/phone"); base=$BT; fi
    log "DECISION [$a]"
    if [ -n "$a" ]; then
      op=${a%%|*}; rest=${a#*|}; uri=${rest%%|*}; inst=${rest#*|}
      post_action "$base" "$op" "$uri" "$inst"
    fi
    if [ "$busy" = "1" ]; then ( sleep 0.25; cancel_active ) & fi
  fi
  [ "$KS" != "$prev" ] && log "KEY $prev -> $KS"
  prev=$KS
  echo "$tick" > "$HB" 2>/dev/null
  sleep 0.3
done
