#!/usr/bin/env bash
# Build HamClip and install it on this Mac with a stable signing identity.
#
# macOS ties the Accessibility grant to the app's designated requirement. For
# an ad-hoc signature that is the hash of one build, so every update silently
# loses the grant while System Settings still shows it switched on. A
# certificate keeps the requirement the same across builds.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

# shellcheck source=scripts/macos-app-group.sh
source "./scripts/macos-app-group.sh"

BUNDLE_ID="com.deepen.openpaste"
BUILT="dist/macos/HamClip.app"
INSTALLED="/Applications/HamClip.app"
# The app's name before HamClip. It shares the bundle identifier and the data,
# so the two must not run side by side.
OLD_INSTALLED="/Applications/OpenPaste.app"

IDENTITY="${HAMCLIP_SIGN_IDENTITY:-$(security find-identity -v -p codesigning |
  awk '/Developer ID Application|Apple Development/ {print $2; exit}')}"
if [[ -z "$IDENTITY" ]]; then
  echo "error: no code signing certificate found; add one in Xcode > Settings > Accounts, or set HAMCLIP_SIGN_IDENTITY" >&2
  exit 1
fi

requirement() {
  codesign -d -r- "$1" 2>/dev/null | sed -n 's/^\(# \)\{0,1\}designated => //p'
}

./scripts/release-macos.sh --unsigned
codesign --force --deep --timestamp=none --identifier "$BUNDLE_ID" \
  --entitlements "$HAMCLIP_ENTITLEMENTS" --sign "$IDENTITY" "$BUILT"
codesign --verify --deep --strict "$BUILT"
hamclip_verify_app_group "$BUILT"

new_requirement="$(requirement "$BUILT")"
if [[ -z "$new_requirement" || "$new_requirement" == cdhash* ]]; then
  echo "error: signature is not stable across builds: ${new_requirement:-none}" >&2
  exit 1
fi
old_requirement=""
if [[ -d "$INSTALLED" ]]; then
  old_requirement="$(requirement "$INSTALLED")"
elif [[ -d "$OLD_INSTALLED" ]]; then
  old_requirement="$(requirement "$OLD_INSTALLED")"
fi

for name in HamClip OpenPaste; do
  pkill -TERM -x "$name" || continue
  for _ in {1..50}; do
    pgrep -x "$name" >/dev/null || break
    sleep 0.1
  done
  if pgrep -x "$name" >/dev/null; then
    echo "error: $name is still running; quit it and retry" >&2
    exit 1
  fi
done

STAGED="$(mktemp -d /Applications/.hamclip-install.XXXXXX)"
trap 'rm -rf "$STAGED"' EXIT
ditto "$BUILT" "$STAGED/HamClip.app"
rm -rf "$INSTALLED"
mv "$STAGED/HamClip.app" "$INSTALLED"

if [[ -n "$old_requirement" && "$old_requirement" != "$new_requirement" ]]; then
  tccutil reset Accessibility "$BUNDLE_ID"
  echo "The signing identity changed: grant HamClip Accessibility access once more."
fi

open "$INSTALLED"
echo "Installed $INSTALLED"
if [[ -d "$OLD_INSTALLED" ]]; then
  echo "Move $OLD_INSTALLED to the Trash: it is the same app under its old name."
fi
