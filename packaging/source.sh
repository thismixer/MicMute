#!/usr/bin/env bash
# Produce the release tarball and AUR repository from the same commit.
set -euo pipefail
cd "$(dirname "$0")/.."
version=$(awk -F'"' '/^const version = /{print $2}' main.go)
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
git diff --quiet HEAD -- || { echo "Commit changes before packaging." >&2; exit 1; }
mkdir -p build/release build/aur
file="MicMute-$version.tar.gz"
# Include pinned modules in the release so makepkg can build offline.
stage=$(mktemp -d "$PWD/build/source.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT
git archive HEAD | tar -xf - -C "$stage"
(cd "$stage" && go mod vendor)
python3 - "$stage" "build/release/$file" "MicMute-$version" "$(git show -s --format=%ct HEAD)" <<'PYTHON'
import gzip, pathlib, sys, tarfile
base, dest, prefix, stamp = sys.argv[1:]
def metadata(entry):
    entry.uid = entry.gid = 0
    entry.uname = entry.gname = "root"
    entry.mtime = int(stamp)
    entry.mode = 0o755 if entry.isdir() or entry.mode & 0o111 else 0o644
    return entry
with open(dest, "wb") as out, gzip.GzipFile(filename="", mode="wb", fileobj=out, mtime=0) as zipped:
    with tarfile.open(fileobj=zipped, mode="w|") as archive:
        archive.add(pathlib.Path(base), arcname=prefix, filter=metadata)
PYTHON
sha=$(shasum -a 256 "build/release/$file" | awk '{print $1}')
sed -e "s/@VERSION@/$version/g" -e "s/@SHA256@/$sha/g" packaging/aur/PKGBUILD.in > build/aur/PKGBUILD
cp LICENSE build/aur/LICENSE
cd build/aur
if command -v makepkg >/dev/null && [[ $(id -u) != 0 ]]; then
    makepkg --printsrcinfo > .SRCINFO
else
    # macOS preview. Regenerate on Arch with makepkg before submission.
    source ./PKGBUILD
    emit() {
        local key=$1 value
        shift
        for value in "$@"; do printf '\t%s = %s\n' "$key" "$value"; done
    }
    {
        printf 'pkgbase = %s\n' "$pkgname"
        emit pkgdesc "$pkgdesc"
        emit pkgver "$pkgver"
        emit pkgrel "$pkgrel"
        emit url "$url"
        emit arch "${arch[@]}"
        emit license "${license[@]}"
        emit makedepends "${makedepends[@]}"
        emit depends "${depends[@]}"
        emit optdepends "${optdepends[@]}"
        emit source "${source[@]}"
        emit sha256sums "${sha256sums[@]}"
        printf '\npkgname = %s\n' "$pkgname"
    } > .SRCINFO
fi
