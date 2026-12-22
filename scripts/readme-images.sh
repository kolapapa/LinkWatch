#!/bin/bash
set -euo pipefail

cd "$(dirname "$0")/.."
source_dir=${1:?Provide the directory from LINKWATCH_THEME_DIR}
output_dir=${2:-build/readme-review}
mkdir -p "$output_dir"

while read -r source target; do
  image="$source_dir/$source.png"
  if [[ "$target" == menu && ! -e "$image" ]]; then
    echo '未采集原生快捷面板，保留现有菜单截图。' >&2
    continue
  fi
  if [[ ! -s "$image" ]]; then
    echo "缺少截图 $image" >&2
    exit 1
  fi
  size=$(magick identify -format '%wx%h' "$image")
  if [[ "$target" == menu ]]; then
    expected=696x984
    width=696
  else
    expected=2160x1444
    width=1620
  fi
  if [[ "$size" != "$expected" ]]; then
    echo "${image} 的尺寸为 ${size}，预期 ${expected}" >&2
    exit 1
  fi
  if [[ $(magick "$image" -alpha off -gravity North -crop '100%x5%+0+0' +repage -colorspace Gray -format '%[fx:mean<0.45]' info:) != 1 ]]; then
    echo "$image 的顶栏过亮，请检查是否使用了极夜绿" >&2
    exit 1
  fi
  magick "$image" -resize "${width}x" -strip -quality 92 "$output_dir/$target.webp"
done <<'IMAGES'
aurora overview
aurora-cockpit cockpit
aurora-map tailscale
aurora-regions derp-world
critical critical
aurora-exam evidence
aurora-events replay
aurora-week week
aurora-usage usage
aurora-services services
aurora-tray menu
strategy strategy
IMAGES
printf '请检查 %s 中的截图与隐私信息，再将审核通过的图片放入 docs/images/。\n' "$output_dir"
