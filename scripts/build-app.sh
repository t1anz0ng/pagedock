#!/bin/bash
# Builds dist/PageDock.app. Needs Go and Xcode (or its Command Line Tools).
set -euo pipefail
cd "$(dirname "$0")/.."
app=dist/PageDock.app
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Helpers" "$app/Contents/Resources"

swift build --package-path app -c release
cp "$(swift build --package-path app -c release --show-bin-path)/PageDock" "$app/Contents/MacOS/PageDock"
(cd daemon && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "../$app/Contents/Helpers/pagedock" ./cmd/pagedock)
cp scripts/Info.plist "$app/Contents/Info.plist"

icons=$(mktemp -d)/AppIcon.iconset
mkdir "$icons"
for size in 16 32 128 256 512; do
  sips -z $size $size assets/icon.png --out "$icons/icon_${size}x${size}.png" >/dev/null
  sips -z $((size * 2)) $((size * 2)) assets/icon.png --out "$icons/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$icons" -o "$app/Contents/Resources/AppIcon.icns"

# Signed for this Mac only. Sharing the app with others needs a Developer ID and notarization.
codesign --force --sign "${SIGN_IDENTITY:--}" "$app/Contents/Helpers/pagedock"
codesign --force --sign "${SIGN_IDENTITY:--}" "$app"
echo "Built $app"
