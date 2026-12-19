#!/bin/sh
set -eu
cd "$(dirname "$0")"
app="${BUILD_DIR:-build}/LinkWatch.app"
mkdir -p assets build/Icon.iconset "$app/Contents/MacOS" "$app/Contents/Resources"
go run ./tools/icon
iconutil -c icns build/Icon.iconset -o "$app/Contents/Resources/Icon.icns"
cp Info.plist "$app/Contents/Info.plist"
id=$(plutil -extract CFBundleIdentifier raw Info.plist)
version=$(plutil -extract CFBundleShortVersionString raw Info.plist)
key=$(tr -d '[:space:]' < assets/update.pub)
mygo=github.com/egoist/mygo
flags="-s -w -X $mygo.production=1 -X $mygo.packageIdentifier=$id -X $mygo.packageName=LinkWatch -X $mygo.packageVersion=$version"
if [ "$(go env GOARCH)" = arm64 ]; then
  feed=https://github.com/kolapapa/LinkWatch/releases/latest/download/update-darwin-arm64.json
  flags="$flags -X $mygo.packageUpdateFeed=$feed -X $mygo.packageUpdateKey=$key"
fi
go build -tags mygo_updates -trimpath -ldflags="$flags" -o "$app/Contents/MacOS/LinkWatch" .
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
printf '%s\n' "$(cd "$app" && pwd)"
