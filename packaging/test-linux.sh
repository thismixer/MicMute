#!/usr/bin/env bash
# Run only under an isolated Xvfb and session bus on the Linux CI runner.
set -euo pipefail
export XDG_SESSION_TYPE=x11 XDG_CURRENT_DESKTOP=XFCE GDK_BACKEND=x11
export XDG_RUNTIME_DIR="$PWD/build/run" XDG_CONFIG_HOME="$PWD/build/settings"
export PATH="$PWD/build:$PATH"
mkdir -p -m700 "$XDG_RUNTIME_DIR" "$XDG_CONFIG_HOME"
cat > build/pactl <<'PULSE'
#!/bin/sh
case "$1" in
 get-default-source) echo "VirtualTestMic";;
 -f) printf '[{"name":"VirtualTestMic","description":"Test","mute":%s}]\n' "$(cat "$XDG_RUNTIME_DIR/muted")";;
 set-source-mute)
   case "$3" in
    0) echo false > "$XDG_RUNTIME_DIR/muted";;
    1) echo true > "$XDG_RUNTIME_DIR/muted";;
   esac;;
 subscribe) exec sleep 120;;
 *) exit 1;;
esac
PULSE
chmod +x build/pactl
echo true > "$XDG_RUNTIME_DIR/muted"
micmute bind hold Mouse4
micmute bind toggle Backquote
if micmute ptt down; then exit 1; fi
micmute daemon &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT
await_state(){
  for n in {1..50}; do
    if micmute status --json | jq -e "$1" >/dev/null; then return; fi
    sleep .1
  done
  micmute status --json
  exit 1
}
await_state '.online and .muted and .backend == "x11"'
sleep .5
get_tooltip(){
 gdbus call --session --dest "org.kde.StatusNotifierItem-$pid-1" --object-path /StatusNotifierItem \
  --method org.freedesktop.DBus.Properties.Get org.kde.StatusNotifierItem ToolTip
}
get_tooltip | grep 'выключен'
xdotool mousedown 8
await_state '.holding and (.muted | not)'
micmute waybar | jq -e '.class == "live"'
xdotool mouseup 8
await_state '.muted and (.holding | not)'
xdotool key grave
await_state '.muted | not'
sleep .3
get_tooltip | grep 'включён'
micmute ptt down
micmute ptt up
await_state '.muted'
micmute gui &
client=$!
timeout 20 xdotool search --sync --onlyvisible --name MicMute
kill "$client"
micmute ptt down
kill -TERM "$pid"
wait "$pid"
trap - EXIT
grep -qx true "$XDG_RUNTIME_DIR/muted"
