#!/bin/sh
set -eu
cd "$(dirname "$0")"
app="${BUILD_DIR:-build}/LinkWatch.app"
mkdir -p assets build/Icon.iconset "$app/Contents/MacOS" "$app/Contents/Resources"
go run ./tools/icon
iconutil -c icns build/Icon.iconset -o "$app/Contents/Resources/Icon.icns"
cp Info.plist "$app/Contents/Info.plist"
go build -trimpath -ldflags='-s -w' -o "$app/Contents/MacOS/LinkWatch" .
licenses="$app/Contents/Resources/Licenses"
mkdir -p "$licenses"
cp "$(go env GOROOT)/LICENSE" "$licenses/Go.txt"
go list -deps -f '{{if and .Module (not .Module.Main)}}{{.Module.Path}} {{.Module.Dir}}{{end}}' . > "$app/Contents/modules.tmp"
sort -u "$app/Contents/modules.tmp" | while read -r module dir; do
  [ -n "$module" ] || continue
  cp "$dir/LICENSE" "$licenses/$(printf '%s' "$module" | tr / _).txt"
done
rm "$app/Contents/modules.tmp"
codesign --force --sign - "$app"
codesign --verify --deep --strict "$app"
printf '%s\n' "$(cd "$app" && pwd)"
