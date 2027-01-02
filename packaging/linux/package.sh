#!/bin/sh
set -eu

archive="$1"
id=io.github.danielradosa.dolphin
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT

mkdir -p "$root/bin" "$root/share/applications" "$root/share/icons/hicolor/scalable/apps"
go build -trimpath -ldflags "-s -w" -o "$root/bin/dolphin-browser" .
cp "packaging/linux/$id.desktop" "$root/share/applications/"
cp assets/icon.svg "$root/share/icons/hicolor/scalable/apps/$id.svg"
tar -czf "$archive" -C "$root" bin share
