#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."

plutil -lint Info.plist
version=$(plutil -extract CFBundleShortVersionString raw Info.plist)
if [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ || ${1:-v$version} != "v$version" ]]; then
  echo "Expected tag v$version from Info.plist, got ${1:-no tag}" >&2
  exit 1
fi

# Keep the running build/LinkWatch.app untouched while packaging.
mkdir -p build dist
stage=$(mktemp -d "$PWD/build/package.XXXXXX")
trap 'rm -rf "$stage"' EXIT
BUILD_DIR="$stage" ./build.sh
app="$stage/LinkWatch.app"
arch=$(go env GOARCH)
case "$arch" in
  arm64) cpu=arm64 ;;
  amd64) cpu=x86_64 ;;
  *) echo "Unsupported macOS architecture: $arch" >&2; exit 1 ;;
esac
lipo "$app/Contents/MacOS/LinkWatch" -verify_arch "$cpu"
base="LinkWatch-$version-macos-$arch"
archive="$base.zip"
ditto -c -k --keepParent --norsrc "$app" "$stage/$archive"
unzip -tq "$stage/$archive"
ditto -x -k "$stage/$archive" "$stage/verify"
codesign --verify --deep --strict "$stage/verify/LinkWatch.app"
ln -s /Applications "$stage/verify/Applications"
hdiutil create -quiet -volname LinkWatch -srcfolder "$stage/verify" -format UDZO -fs HFS+ "$stage/$base.dmg"
hdiutil verify -quiet "$stage/$base.dmg"
COPYFILE_DISABLE=1 tar -czf "$stage/$base.tar.gz" -C "$stage/verify" LinkWatch.app
mkdir "$stage/update"
tar -xzf "$stage/$base.tar.gz" -C "$stage/update"
codesign --verify --deep --strict "$stage/update/LinkWatch.app"
mv "$stage/$archive" "$stage/$base.dmg" "$stage/$base.tar.gz" dist/
cd dist
shasum -a 256 "$base.dmg" "$archive" "$base.tar.gz" > "$base.sha256"
shasum -a 256 -c "$base.sha256"
