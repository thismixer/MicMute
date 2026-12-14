#!/usr/bin/env bash
# Two virtual sources on a private server. Do not use the host's default input.
set -euo pipefail
export XDG_RUNTIME_DIR="$PWD/build/pulse-run" XDG_CONFIG_HOME="$PWD/build/pulse-config"
mkdir -p -m700 "$XDG_RUNTIME_DIR" "$XDG_CONFIG_HOME"
export PULSE_SERVER="unix:$XDG_RUNTIME_DIR/test.sock"
export LC_ALL=C
pulseaudio --daemonize=no --exit-idle-time=-1 -n \
    -L "module-native-protocol-unix socket=$XDG_RUNTIME_DIR/test.sock" \
    -L "module-null-source source_name=Laptop" -L "module-null-source source_name=USB" \
    -L "module-null-sink sink_name=Speakers" &
server=$!
trap 'kill "$server" 2>/dev/null || true' EXIT
for n in {1..50}; do
    if pactl list short sources 2>/dev/null | grep -qw USB; then break; fi
    sleep .1
done
pactl set-default-source Laptop
pactl set-source-mute Laptop 1
pactl set-source-mute USB 0
build/micmute devices --json | jq -e '(.inputs | length) == 2 and .id=="Laptop"'
build/micmute device USB
build/micmute mute
pactl get-source-mute USB | grep -x 'Mute: yes'
build/micmute toggle
pactl get-source-mute USB | grep -x 'Mute: no'
pactl get-source-mute Laptop | grep -x 'Mute: yes'
build/micmute device default
build/micmute status --json | jq -e '.muted and .id=="Laptop"'
