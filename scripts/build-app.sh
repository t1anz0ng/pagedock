#!/bin/bash
# Builds dist/PageDock.app for this Mac. Needs Go and Xcode (or its Command Line Tools).
# With --package it builds for Apple silicon and Intel (needs Xcode), and also makes dist/PageDock.dmg.
set -euo pipefail
cd "$(dirname "$0")/.."
package=
archs=()
[ "${1:-}" = --package ] && package=1 && archs=(--arch arm64 --arch x86_64)
app=dist/PageDock.app
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Helpers" "$app/Contents/Resources"

swift build --package-path app -c release ${archs[@]+"${archs[@]}"}
cp "$(swift build --package-path app -c release ${archs[@]+"${archs[@]}"} --show-bin-path)/PageDock" "$app/Contents/MacOS/PageDock"
# Newer Swift versions note macOS 14 as the SDK, and then switches and other controls get their look from before macOS 26.
# 26.5 is what the published versions note, so the app looks the same wherever it is built.
vtool -set-build-version macos 14.0 26.5 -replace -output "$app/Contents/MacOS/PageDock" "$app/Contents/MacOS/PageDock" 2>/dev/null

helper() { (cd daemon && CGO_ENABLED=0 GOARCH=$1 go build -trimpath -ldflags "-s -w" -o "../$2" ./cmd/pagedock); }
if [ -n "$package" ]; then
  helper arm64 dist/pagedock-arm64
  helper amd64 dist/pagedock-amd64
  lipo -create dist/pagedock-arm64 dist/pagedock-amd64 -output "$app/Contents/Helpers/pagedock"
  rm dist/pagedock-arm64 dist/pagedock-amd64
else
  helper "$(go env GOARCH)" "$app/Contents/Helpers/pagedock"
fi
cp scripts/Info.plist "$app/Contents/Info.plist"
cp LICENSE "$app/Contents/Resources/LICENSE.txt"
scripts/licenses.sh > "$app/Contents/Resources/ThirdPartyLicenses.txt"

icons=$(mktemp -d)/AppIcon.iconset
mkdir "$icons"
for size in 16 32 128 256 512; do
  sips -z $size $size assets/icon.png --out "$icons/icon_${size}x${size}.png" >/dev/null
  sips -z $((size * 2)) $((size * 2)) assets/icon.png --out "$icons/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$icons" -o "$app/Contents/Resources/AppIcon.icns"

# Without SIGN_IDENTITY the signature only covers integrity, so macOS warns on other computers.
# Opening without a warning needs a Developer ID and notarization.
codesign --force --sign "${SIGN_IDENTITY:--}" "$app/Contents/Helpers/pagedock"
codesign --force --sign "${SIGN_IDENTITY:--}" "$app"
codesign --verify --deep --strict "$app"

if [ -n "$package" ]; then
  stage=$(mktemp -d)
  cp -R "$app" "$stage/"
  ln -s /Applications "$stage/Applications"
  # macOS can guess a size that is too small for the files, so give it room. The result is compressed.
  hdiutil create -ov -volname PageDock -srcfolder "$stage" -fs HFS+ -size $(($(du -sm "$stage" | cut -f1) * 2 + 50))m -format UDZO dist/PageDock.dmg
fi
echo "Built $app"
