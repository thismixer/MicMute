#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
out=${1:-build}
name=MicMute-arch-x86_64
dir="$out/$name"
mkdir -p "$dir"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -buildvcs=false -trimpath -ldflags="-s -w" -o "$dir/micmute" .
cp packaging/arch/install.sh packaging/arch/io.micmute.MicMute.desktop packaging/gnome/extension.js packaging/gnome/metadata.json packaging/micmute.svg README.md LICENSE "$dir/"
chmod 755 "$dir/install.sh" "$dir/micmute"
COPYFILE_DISABLE=1 tar -czf "$out/$name.tar.gz" -C "$out" "$name"
