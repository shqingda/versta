#!/bin/sh
# Renders the Versta app icon: resources/icon.png (1024),
# design/icon/Versta.icns, and the menu bar template cmd/versta/tray_icon.png.
set -e
cd "$(dirname "$0")"
python3 layers.py
temp=$(mktemp -d)
set_dir=$temp/Versta.iconset
trap 'rm -r "$temp"' EXIT
mkdir -p "$set_dir"
render() { sips -s format png "$1" -z "$2" "$2" --out "$3" >/dev/null; }
render layers-icon-16.svg 16 "$set_dir/icon_16x16.png"
render layers-icon-32.svg 32 "$set_dir/icon_16x16@2x.png"
render layers-icon-32.svg 32 "$set_dir/icon_32x32.png"
render layers-icon.svg 64 "$set_dir/icon_32x32@2x.png"
for s in 128 256 512; do
	render layers-icon.svg $s "$set_dir/icon_${s}x${s}.png"
	render layers-icon.svg $((s * 2)) "$set_dir/icon_${s}x${s}@2x.png"
done
iconutil -c icns "$set_dir" -o Versta.icns
mkdir -p ../../resources
render layers-icon.svg 1024 ../../resources/icon.png
swift tray.swift ../../cmd/versta/tray_icon.png 36
