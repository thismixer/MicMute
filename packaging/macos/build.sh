#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
out=${1:-build}
app="$out/MicMute.app/Contents"
tmp="$out/mac-build"
mkdir -p "$tmp" "$app/MacOS" "$app/Resources"
cp packaging/macos/Info.plist "$app/Info.plist"
cp LICENSE "$app/Resources/LICENSE"
clang -fobjc-arc -framework AppKit packaging/macos/icon.m -o "$tmp/icon"
"$tmp/icon" packaging/micmute.svg "$app/Resources/MicMute.icns"
export CGO_ENABLED=1
export CGO_CFLAGS="-O2 -mmacosx-version-min=12.0"
export CGO_LDFLAGS="-mmacosx-version-min=12.0"
for arch in arm64 amd64; do
 GOARCH="$arch" go build -buildvcs=false -trimpath -ldflags="-s -w" -o "$tmp/$arch" .
done
lipo -create "$tmp/arm64" "$tmp/amd64" -output "$app/MacOS/micmute"
codesign --force --sign - "$out/MicMute.app"
codesign --verify --strict "$out/MicMute.app"
