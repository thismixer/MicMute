#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
out=${1:-build}
for arch in amd64 arm64; do
case $arch in
 amd64) machine=x86_64 ;;
 arm64) machine=aarch64 ;;
esac
name=MicMute-linux-$machine
dir="$out/$name"
mkdir -p "$dir"
CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -buildvcs=false -trimpath -ldflags="-s -w" -o "$dir/micmute" .
cp packaging/arch/install.sh packaging/arch/io.micmute.MicMute.desktop packaging/gnome/extension.js packaging/gnome/metadata.json packaging/micmute.svg README.md LICENSE THIRD_PARTY_NOTICES "$dir/"
printf "%s\n" "$machine" > "$dir/arch"
chmod 755 "$dir/install.sh" "$dir/micmute"
COPYFILE_DISABLE=1 tar -czf "$out/$name.tar.gz" -C "$out" "$name"
done
