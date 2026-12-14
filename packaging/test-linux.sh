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
 -f) printf '[{"name":"VirtualTestMic","description":"Test","mute":%s},{"name":"USB","description":"USB Test","mute":%s}]\n' "$(cat "$XDG_RUNTIME_DIR/muted")" "$(cat "$XDG_RUNTIME_DIR/usb")";;
 set-source-mute|get-source-mute)
   case "$2" in
     VirtualTestMic) state="$XDG_RUNTIME_DIR/muted";;
     USB) state="$XDG_RUNTIME_DIR/usb";;
     *) exit 1;;
   esac
   if [ "$1" = get-source-mute ]; then
     if grep -qx true "$state"; then echo 'Mute: yes'; else echo 'Mute: no'; fi
   else
     case "$3" in
       0) echo false > "$state";;
       1) echo true > "$state";;
     esac
   fi;;
 subscribe) exec sleep 120;;
 *) exit 1;;
esac
PULSE
chmod +x build/pactl
echo true > "$XDG_RUNTIME_DIR/muted"
echo false > "$XDG_RUNTIME_DIR/usb"
micmute bind hold Mouse4
micmute bind toggle Backquote
if micmute ptt down; then exit 1; fi
micmute autostart status --json | jq -e '.autostart == false'
micmute autostart on --json | jq -e '.autostart'
test -f "$XDG_CONFIG_HOME/autostart/io.micmute.MicMute.desktop"
micmute background &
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
await_state '.online and .muted and .autostart and .backend == "x11"'
micmute autostart off --json | jq -e '.autostart == false'
test ! -f "$XDG_CONFIG_HOME/autostart/io.micmute.MicMute.desktop"
await_state '.online and .muted and (.autostart | not)'
sleep .5
get_tooltip(){
 gdbus call --session --dest "org.kde.StatusNotifierItem-$pid-1" --object-path /StatusNotifierItem \
  --method org.freedesktop.DBus.Properties.Get org.kde.StatusNotifierItem ToolTip
}
get_tooltip | grep 'выключен'
micmute devices --json | jq -e '.inputs | length == 2'
micmute device USB
await_state '.id=="USB" and .muted'
xdotool mousedown 8
await_state '.id=="USB" and .holding and (.muted | not)'
grep -qx true "$XDG_RUNTIME_DIR/muted"
grep -qx false "$XDG_RUNTIME_DIR/usb"
xdotool mouseup 8
await_state '.muted and (.holding | not)'
micmute doctor --json | jq -e '.shortcutPresses==1'
micmute device default
await_state '.id=="VirtualTestMic" and .muted'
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
window=$(timeout 20 xdotool search --sync --onlyvisible --name 'MicMute .+' | head -1)
# The title comes from the same JS render that paints the status in WebKit.
python3 - "$window" <<'PYTHON'
import subprocess as sp, sys, time
def expect(label, command=None):
    start=time.monotonic()
    if command:
        sp.run(command,check=True)
    while time.monotonic()-start < (3 if command else 20):
        title=sp.check_output(["xdotool","getwindowname",sys.argv[1]]).decode().strip()
        if title=="MicMute — "+label:
            print("Window:", label, round((time.monotonic()-start)*1000), "ms",flush=True)
            return
        time.sleep(.01)
    raise RuntimeError(f"Expected {label!r}, got {title!r}")
expect("Выключен")
expect("Можно говорить",["xdotool","mousedown","8"])
expect("Выключен",["xdotool","mouseup","8"])
expect("Включён",["micmute","toggle"])
expect("Выключен",["micmute","mute"])
PYTHON
kill "$client"
micmute ptt down
kill -TERM "$pid"
wait "$pid"
trap - EXIT
grep -qx true "$XDG_RUNTIME_DIR/muted"
