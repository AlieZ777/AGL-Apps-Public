#!/bin/sh
# Shared runtime discovery; no firmware number or fixed JVM installation path.
hmi_identity() {
  [ -r "/proc/$1/stat" ] || return 1
  # Fields after the last ')' start at field 3; starttime is field 22.
  sed 's/.*) //' "/proc/$1/stat" | awk '{print $20}'
}

hmi_pid() {
  found=""
  for cmdline in /proc/[0-9]*/cmdline; do
    [ -r "$cmdline" ] || continue
    command=$(tr '\000' ' ' < "$cmdline" 2>/dev/null) || continue
    case " $command " in
      *" de.vw.mib.MIBMain "*|*" -Dde.vw.mib.installation"*)
        candidate=${cmdline#/proc/}
        candidate=${candidate%/cmdline}
        executable=$(readlink "/proc/$candidate/exe" 2>/dev/null) || continue
        case "$executable" in */java) ;; *) continue ;; esac
        [ -z "$found" ] || return 1
        found=$candidate
        ;;
    esac
  done
  [ -n "$found" ] || return 1
  printf '%s\n' "$found"
}

attach_to() {
  target=$1
  expected=$2
  action=$3
  status=$4
  [ "$(hmi_identity "$target")" = "$expected" ] || return 1
  java=$(readlink "/proc/$target/exe") || return 1
  java_root=${java%/bin/java}
  tools="$java_root/lib/tools.jar"
  [ -f "$tools" ] || tools="$java_root/../lib/tools.jar"
  [ -x "$java" ] && [ -f "$tools" ] || return 1
  [ -f "$LOADER" ] && [ -f "$AGENT" ] || return 1
  rm -f "$status"
  "$java" -cp "$tools:$LOADER" carlife.loader.AttachLoader \
    --pid "$target" --agent "$AGENT" --options "action=$action;status=$status" || return 1
  case "$action" in
    monitor) grep -qx 'monitor=started' "$status" ;;
    restore) grep -qx 'restored=true' "$status" ;;
  esac
}
