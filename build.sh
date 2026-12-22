#!/bin/sh
set -eu
cd "$(dirname "$0")"
name='LinkWatch Preview'
id=$(plutil -extract CFBundleIdentifier raw Info.plist)
version=$(plutil -extract CFBundleShortVersionString raw Info.plist)
case "${1:-}" in
  '')
    output="$HOME/Applications"
    id="$id.preview"
    ;;
  --release)
    name=LinkWatch
    output="${BUILD_DIR:-build/release.noindex}"
    ;;
  *) echo 'Usage: ./build.sh [--release]' >&2; exit 2 ;;
esac
mkdir -p assets "$output"
target="$output/$name.app"
if [ -L "$target" ] || { [ -e "$target" ] && [ "$(plutil -extract CFBundleIdentifier raw "$target/Contents/Info.plist")" != "$id" ]; }; then
  echo "Refusing to replace $target" >&2
  exit 1
fi
work=$(mktemp -d "$output/.linkwatch.XXXXXX")
stage="$work/build.noindex"
trap 'if [ ! -d "$stage/previous.app" ]; then rm -rf "$work"; fi' EXIT
app="$stage/$name.app"
mkdir -p "$stage/Icon.iconset" "$app/Contents/MacOS" "$app/Contents/Resources"
go run ./tools/icon "$name" "$stage/Icon.iconset"
iconutil -c icns "$stage/Icon.iconset" -o "$app/Contents/Resources/Icon.icns"
plist="$app/Contents/Info.plist"
cp Info.plist "$plist"
if [ "$name" != LinkWatch ]; then
  for field in CFBundleName CFBundleDisplayName CFBundleExecutable; do
    plutil -replace "$field" -string "$name" "$plist"
  done
  plutil -replace CFBundleIdentifier -string "$id" "$plist"
fi
mygo=github.com/egoist/mygo
flags="-s -w -X 'main.appName=$name' -X $mygo.production=1 -X $mygo.packageIdentifier=$id -X '$mygo.packageName=$name' -X $mygo.packageVersion=$version"
if [ "$name" = LinkWatch ] && [ "$(go env GOARCH)" = arm64 ]; then
  key=$(tr -d '[:space:]' < assets/update.pub)
  feed=https://github.com/kolapapa/LinkWatch/releases/latest/download/update-darwin-arm64.json
  flags="$flags -X $mygo.packageUpdateFeed=$feed -X $mygo.packageUpdateKey=$key"
fi
go build -tags mygo_updates -trimpath -ldflags="$flags" -o "$app/Contents/MacOS/$name" .
licenses="$app/Contents/Resources/Licenses"
mkdir -p "$licenses"
install -m 0644 "$(go env GOROOT)/LICENSE" "$licenses/Go.txt"
go list -tags mygo_updates -deps -f '{{if and .Module (not .Module.Main)}}{{.Module.Path}} {{.Module.Dir}}{{end}}' . > "$app/Contents/modules.tmp"
sort -u "$app/Contents/modules.tmp" | while read -r module dir; do
  [ -n "$module" ] || continue
  install -m 0644 "$dir/LICENSE" "$licenses/$(printf '%s' "$module" | tr / _).txt"
done
rm "$app/Contents/modules.tmp"
codesign --force --sign - "$app"
codesign --verify --deep --strict "$app"
if [ -d "$target" ]; then mv "$target" "$stage/previous.app"; fi
if ! ditto "$app" "$target" || ! codesign --verify --deep --strict "$target"; then
  if [ -e "$target" ]; then mv "$target" "$stage/incomplete.app"; fi
  if [ -d "$stage/previous.app" ]; then mv "$stage/previous.app" "$target"; fi
  exit 1
fi
rm -rf "$stage/previous.app"
if [ "$name" != LinkWatch ]; then
  mdimport -i "$target" || echo 'Spotlight import pending' >&2
fi
printf '%s\n' "$(cd "$target" && pwd)"
