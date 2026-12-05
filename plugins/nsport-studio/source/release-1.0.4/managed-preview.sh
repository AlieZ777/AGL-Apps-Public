#!/bin/sh
# SPDX-License-Identifier: GPL-3.0-only
# Managed H48 native session; exact backend process and HMI identities.
set -eu
umask 077
root=$(CDPATH= cd -- "$(dirname "$0")" && pwd -P)
case "$root" in *[!a-zA-Z0-9_./-]*) echo 'Use a simple absolute path.' >&2; exit 2;; esac
[ "$#" -ge 1 ] || { echo 'Usage: preview.sh start PARKED | status | stop'; exit 2; }
action=$1
case "$action" in start) [ "$#" = 2 ] && [ "$2" = PARKED ] || { echo 'Park, select P, engage parking brake and stop sound first.'; exit 2; };; status|stop) [ "$#" = 1 ] || exit 2;; *) exit 2;; esac
export PATH="$root:$PATH"
for x in flock timeout sha256sum awk tr; do command -v "$x" >/dev/null || { echo "Missing $x; no attach attempted"; exit 2; }; done
(cd "$root" && sha256sum -c SHA256SUMS) || exit 2
runtime=$root/session
[ ! -L "$runtime" ] || exit 2
mkdir -p "$runtime"; chmod 700 "$runtime"
exec 9>"$runtime/lock"; flock -n 9 || { echo 'Another preview operation active'; exit 1; }
record=$runtime/identity
start_ticks(){ awk '{sub(/^.*\) /, ""); print $20}' "/proc/$1/stat"; }
boot=$(cat /proc/sys/kernel/random/boot_id)
if [ "$action" = start ]; then
 [ ! -e "$record" ] || { echo 'Previous session retained; use stop first.'; exit 1; }
 pid=; count=0
 for f in /proc/[0-9]*/cmdline; do
   if tr '\000' '\n' < "$f" 2>/dev/null | grep -qx 'de.vw.mib.MIBMain'; then pid=${f#/proc/}; pid=${pid%/cmdline}; count=$((count+1)); fi
 done
 [ "$count" = 1 ] || { echo "Expected one HMI, found $count"; exit 1; }
 ticks=$(start_ticks "$pid")
 euid=$(awk '$1=="Uid:" {print $3}' "/proc/$pid/status")
 [ "$(id -u)" = "$euid" ] || { echo "HMI effective UID differs; no attach attempted"; exit 1; }
 backend_pid=${NSPORT_BACKEND_PID:-}; backend_ticks=${NSPORT_BACKEND_START:-}
 case "$backend_pid" in ''|*[!0-9]*) echo 'Managed backend missing'; exit 1;; esac
 case "$backend_ticks" in ''|*[!0-9]*) exit 1;; esac
 [ "$(start_ticks "$backend_pid")" = "$backend_ticks" ] || exit 1
 token=$(tr -d '-' < /proc/sys/kernel/random/uuid)
 # Persist exact process identity and owner before loadAgent.
 printf '%s\n%s\n%s\n%s\n%s\n%s\n' "$boot" "$pid" "$ticks" "$token" "$backend_pid" "$backend_ticks" > "$record.new"
 mv "$record.new" "$record"
 verb=install
else
 [ -f "$record" ] || { echo 'No retained preview session'; exit 0; }
 { IFS= read -r oldboot; IFS= read -r pid; IFS= read -r ticks; IFS= read -r token; IFS= read -r backend_pid; IFS= read -r backend_ticks; } < "$record"
 case "$pid" in ''|*[!0-9]*) exit 2;; esac
 if [ "$oldboot" != "$boot" ] || [ ! -d "/proc/$pid" ]; then
    echo 'Original JVM no longer exists; no attach attempted'; [ "$action" != stop ] || rm "$record"; exit 0
 fi
 now=$(start_ticks "$pid") || exit 1
 if [ "$now" != "$ticks" ]; then echo 'Original PID replaced; no attach attempted'; [ "$action" != stop ] || rm "$record"; exit 0; fi
 verb=$action; [ "$action" != stop ] || verb=remove
fi
case "$ticks" in ''|*[!0-9]*) exit 2;; esac
case "$token" in ''|*[!a-f0-9]*) exit 2;; esac
[ "${#token}" = 32 ] || exit 2
launcher=$(cat "$root/launcher.classname")
call_agent(){
  req=$(mktemp "$runtime/request.XXXXXXXX")
  printf 'mode=manual\naction=%s\nsession.token=%s\nroot=%s\nruntime=%s\ntarget.pid=%s\ntarget.start=%s\nbackend.pid=%s\nbackend.start=%s\n' "$1" "$token" "$root" "$runtime" "$pid" "$ticks" "$backend_pid" "$backend_ticks" > "$req"
  attempt_log="$req.log"
  rc=0
  timeout 45 /lge/hmi/jvm/bin/java -Djava.library.path=/lge/hmi/jvm/lib/aarch64 -cp "/lge/hmi/jvm/lib/tools.jar:$root/hmi/agent.jar" "$launcher" --manual "$pid" "$ticks" "$root/hmi/agent.jar" "$1" "$req" > "$attempt_log" 2>&1 || rc=$?
  cat "$attempt_log"
  if [ "$rc" != 0 ]; then [ ! -f "$req.reply" ] || grep -E '^(error|last.error|installed|menu|page|ok)=' "$req.reply" || :; return 1; fi
  # Do not print the private token. The launcher verifies response identity.
  grep -E '^(installed|menu|page|last.error|ok)=' "$req.reply" || return 1
  if [ "$1" = remove ]; then grep -qx 'installed=false' "$req.reply" || return 1; fi
  if [ "$1" = install ]; then grep -qx 'menu=registered' "$req.reply" || return 1; fi
}
if call_agent "$verb"; then
 [ "$action" != stop ] || rm "$record"
else
 if [ "$action" = start ]; then
   if [ -f "${attempt_log:-/nonexistent}" ] && ! grep -q '^HMI_ATTACH_ATTEMPT$' "$attempt_log"; then
     echo 'Launcher stopped before attach; clearing unused session.'; rm "$record"
   else
     echo 'Install not confirmed; attempting owned cleanup.' >&2
     if call_agent remove; then rm "$record"; else echo 'Cleanup not confirmed. Retain directory; use stop.' >&2; fi
   fi
 fi
 exit 1
fi
