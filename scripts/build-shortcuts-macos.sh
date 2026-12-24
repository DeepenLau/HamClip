#!/usr/bin/env bash
# Build OpenPaste's Shortcuts actions into an app bundle.
#
# Usage: scripts/build-shortcuts-macos.sh <OpenPaste.app>
#
# Exits with 3 when this Mac has no full Xcode, whose tool writes the metadata
# that Shortcuts reads the actions from.
set -euo pipefail

APP="${1:?usage: scripts/build-shortcuts-macos.sh <OpenPaste.app>}"
SRC="$(cd "$(dirname "${BASH_SOURCE[0]}")/../packaging/macos/shortcuts" && pwd)"
MODULE="OpenPasteShortcuts"
MINIMUM="14.0"

if ! xcrun --find appintentsmetadataprocessor >/dev/null 2>&1; then
  echo "appintentsmetadataprocessor not found: install Xcode and select it with xcode-select" >&2
  exit 3
fi
SDK="$(xcrun --sdk macosx --show-sdk-path)"
TOOLCHAIN="$(cd "$(dirname "$(xcrun --find swiftc)")/../.." && pwd)"
XCODE_BUILD="$(xcodebuild -version | awk '/Build version/ {print $3}')"

WORK="$(mktemp -d /tmp/openpaste-shortcuts.XXXXXX)"
trap 'rm -rf "$WORK"' EXIT

cat >"$WORK/protocols.json" <<'EOF'
["AppIntent","EntityQuery","AppEntity","TransientEntity","AppEnum","AppShortcutProviding","AppShortcutsProvider","AnyResolverProviding","AppIntentsPackage","DynamicOptionsProvider"]
EOF
builds=()
for arch in arm64 x86_64; do
  xcrun swiftc -swift-version 6 -O -wmo -parse-as-library -emit-library -module-name "$MODULE" \
    -target "${arch}-apple-macos${MINIMUM}" -sdk "$SDK" \
    -Xfrontend -const-gather-protocols-file -Xfrontend "$WORK/protocols.json" \
    -emit-const-values-path "$WORK/${arch}.swiftconstvalues" \
    -Xlinker -install_name -Xlinker "@rpath/${MODULE}.dylib" \
    -o "$WORK/${arch}.dylib" "$SRC/${MODULE}.swift" &
  builds+=($!)
done
for build in "${builds[@]}"; do
  wait "$build"
done

mkdir -p "$APP/Contents/Frameworks" "$APP/Contents/Resources"
lipo -create -output "$APP/Contents/Frameworks/${MODULE}.dylib" "$WORK/arm64.dylib" "$WORK/x86_64.dylib"
cp -R "$SRC"/*.lproj "$APP/Contents/Resources/"

echo "$SRC/${MODULE}.swift" >"$WORK/sources.txt"
echo "$WORK/arm64.swiftconstvalues" >"$WORK/values.txt"
xcrun appintentsmetadataprocessor --output "$APP/Contents/Resources" --toolchain-dir "$TOOLCHAIN" \
  --module-name "$MODULE" --sdk-root "$SDK" --xcode-version "$XCODE_BUILD" \
  --platform-family macOS --deployment-target "$MINIMUM" --target-triple "arm64-apple-macos${MINIMUM}" \
  --source-file-list "$WORK/sources.txt" --swift-const-vals-list "$WORK/values.txt" --force
