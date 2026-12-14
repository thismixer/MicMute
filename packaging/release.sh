#!/usr/bin/env bash
# Local packaging only. Does not publish or modify a tap or AUR checkout.
set -euo pipefail
cd "$(dirname "$0")/.."
[[ $(uname -s) == Darwin ]] || { echo "The universal app requires macOS." >&2; exit 1; }
command -v nfpm >/dev/null || { echo "Install nFPM with Arch Linux support first." >&2; exit 1; }
[[ -z $(git status --porcelain --untracked-files=normal) ]] || { echo "Commit changes first." >&2; exit 1; }
export VERSION
VERSION=$(awk -F'"' '/^const version = /{print $2}' main.go)
[[ $(/usr/libexec/PlistBuddy -c 'Print :CFBundleShortVersionString' packaging/macos/Info.plist) == "$VERSION" ]]
./packaging/source.sh
./packaging/macos/build.sh
./packaging/arch/build.sh
appzip=MicMute-macOS-universal.zip
pkg="micmute-$VERSION-1-x86_64.pkg.tar.zst"
mkdir -p build/homebrew/Casks
# Always write a new zip, so removed files cannot survive from an earlier build.
(cd build && COPYFILE_DISABLE=1 zip -q -r - MicMute.app > "release/$appzip")
assets=("MicMute-$VERSION.tar.gz" "$appzip")
export CPU MACHINE
for CPU in amd64 arm64; do
    case "$CPU" in
      amd64) MACHINE=x86_64 ;;
      arm64) MACHINE=aarch64 ;;
    esac
    archive="MicMute-linux-$MACHINE.tar.gz"
    cp "build/$archive" build/release/
    deb="micmute_${VERSION}-1_${CPU}.deb"
    rpm="micmute-$VERSION-1.$MACHINE.rpm"
    nfpm package --config packaging/arch/nfpm.yaml --packager deb --target "build/release/$deb"
    nfpm package --config packaging/arch/nfpm.yaml --packager rpm --target "build/release/$rpm"
    assets+=("$archive" "$deb" "$rpm")
    if [[ $CPU == amd64 ]]; then
        nfpm package --config packaging/arch/nfpm.yaml --packager archlinux --target "build/release/$pkg"
        assets+=("$pkg")
    fi
done
sha=$(shasum -a 256 "build/release/$appzip" | awk '{print $1}')
sed -e "s/@VERSION@/$VERSION/g" -e "s/@SHA256@/$sha/g" packaging/homebrew/micmute.rb.in > build/homebrew/Casks/micmute.rb
ruby -c build/homebrew/Casks/micmute.rb
(
    cd build/release
    shasum -a 256 "${assets[@]}" > SHA256SUMS
    shasum -a 256 -c SHA256SUMS
)
echo "v$VERSION ready in build/release, build/homebrew and build/aur."
