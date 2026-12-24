#!/usr/bin/env bash
# Build the Mac App Store edition of OpenPaste as a sandboxed test app. It has its own bundle identifier and application group, so it never
# opens the data of an installed OpenPaste.
#
# Usage: scripts/spike-sandbox-macos.sh <output directory>
set -euo pipefail
OUT="$(mkdir -p "${1:?usage: scripts/spike-sandbox-macos.sh <output directory>}" && cd "$1" && pwd)"
cd "$(dirname "${BASH_SOURCE[0]}")/.."

ID="com.deepen.opspike"
APP="$OUT/OpenPaste Sandbox.app"
IDENTITY="${OPENPASTE_SIGN_IDENTITY:-$(security find-identity -v -p codesigning |
  awk '/Developer ID Application|Apple Development/ {print $2; exit}')}"
[[ -n "$IDENTITY" ]] || { echo "error: no code signing certificate found" >&2; exit 1; }

rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
CGO_ENABLED=0 go build -tags "e2e appstore" -o "$APP/Contents/MacOS/OpenPasteSandbox" ./cmd/openpaste
cat > "$APP/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleExecutable</key><string>OpenPasteSandbox</string>
  <key>CFBundleIdentifier</key><string>${ID}</string>
  <key>CFBundleName</key><string>OpenPaste Sandbox</string>
  <key>CFBundleDisplayName</key><string>OpenPaste Sandbox</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>0.0.1</string>
  <key>CFBundleVersion</key><string>1</string>
  <key>LSMinimumSystemVersion</key><string>14.0</string>
  <key>LSUIElement</key><true/>
  <key>LSMultipleInstancesProhibited</key><true/>
  <key>NSHighResolutionCapable</key><true/>
</dict></plist>
EOF
./scripts/build-shortcuts-macos.sh "$APP" >/dev/null || echo "warning: built without the actions for the Shortcuts app" >&2
[[ ! -d "$APP/Contents/Frameworks" ]] ||
  find "$APP/Contents/Frameworks" -name '*.dylib' -exec codesign --force --timestamp=none --sign "$IDENTITY" {} +
ENTITLEMENTS="$(mktemp /tmp/openpaste-sandbox.XXXXXX)"
trap 'rm -f "$ENTITLEMENTS"' EXIT
sed "s/com\.deepen\.openpaste/${ID}/" packaging/macos/AppStore.entitlements >"$ENTITLEMENTS"
codesign --force --timestamp=none --identifier "$ID" \
  --entitlements "$ENTITLEMENTS" --sign "$IDENTITY" "$APP"
codesign --verify --deep --strict "$APP"
echo "$APP"
