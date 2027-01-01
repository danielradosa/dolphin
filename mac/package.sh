#!/bin/bash
set -euo pipefail

version="$1"
archive="$2"
identity="${SIGN_IDENTITY:--}"
export MACOSX_DEPLOYMENT_TARGET="${MACOSX_DEPLOYMENT_TARGET:-13.0}"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
app="$work/dmg/Dolphin.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp assets/Dolphin.icns "$app/Contents/Resources/"

for arch in arm64 amd64; do
  CGO_ENABLED=1 GOARCH=$arch go build -trimpath -o "$work/dolphin-$arch" .
done
lipo -create -output "$app/Contents/MacOS/dolphin" "$work/dolphin-arm64" "$work/dolphin-amd64"

cat > "$app/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>Dolphin</string>
  <key>CFBundleIdentifier</key><string>io.github.danielradosa.dolphin</string>
  <key>CFBundleExecutable</key><string>dolphin</string>
  <key>CFBundleIconFile</key><string>Dolphin</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$version</string>
  <key>CFBundleVersion</key><string>$version</string>
  <key>LSMinimumSystemVersion</key><string>$MACOSX_DEPLOYMENT_TARGET</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSCameraUsageDescription</key><string>A website wants to use the camera.</string>
  <key>NSMicrophoneUsageDescription</key><string>A website wants to use the microphone.</string>
  <key>NSAppTransportSecurity</key>
  <dict><key>NSAllowsArbitraryLoadsInWebContent</key><true/></dict>
</dict>
</plist>
EOF
plutil -lint "$app/Contents/Info.plist"

timestamp=--timestamp
if [ "$identity" = - ]; then
  timestamp=--timestamp=none
fi
codesign --force --options runtime --entitlements mac/entitlements.plist "$timestamp" --sign "$identity" "$app"
codesign --verify --strict --verbose=2 "$app"

ln -s /Applications "$work/dmg/Applications"
rm -f "$archive"
hdiutil create -quiet -volname Dolphin -srcfolder "$work/dmg" -format UDZO "$archive"
if [ "$identity" != - ]; then
  codesign "$timestamp" --sign "$identity" "$archive"
fi
