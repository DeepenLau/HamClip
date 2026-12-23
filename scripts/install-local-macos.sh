#!/usr/bin/env bash
# Build OpenPaste and install it on this Mac with a stable signing identity.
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
BUILT="dist/macos/OpenPaste.app"
INSTALLED="/Applications/OpenPaste.app"

IDENTITY="${OPENPASTE_SIGN_IDENTITY:-$(security find-identity -v -p codesigning |
  awk '/Developer ID Application|Apple Development/ {print $2; exit}')}"
if [[ -z "$IDENTITY" ]]; then
  echo "error: no code signing certificate found; add one in Xcode > Settings > Accounts, or set OPENPASTE_SIGN_IDENTITY" >&2
  exit 1
fi

requirement() {
  codesign -d -r- "$1" 2>/dev/null | sed -n 's/^\(# \)\{0,1\}designated => //p'
}

./scripts/release-macos.sh --unsigned
codesign --force --deep --timestamp=none --identifier "$BUNDLE_ID" \
  --entitlements "$OPENPASTE_ENTITLEMENTS" --sign "$IDENTITY" "$BUILT"
codesign --verify --deep --strict "$BUILT"
openpaste_verify_app_group "$BUILT"

new_requirement="$(requirement "$BUILT")"
if [[ -z "$new_requirement" || "$new_requirement" == cdhash* ]]; then
  echo "error: signature is not stable across builds: ${new_requirement:-none}" >&2
  exit 1
fi
old_requirement=""
if [[ -d "$INSTALLED" ]]; then
  old_requirement="$(requirement "$INSTALLED")"
fi

if pkill -TERM -x OpenPaste; then
  for _ in {1..50}; do
    pgrep -x OpenPaste >/dev/null || break
    sleep 0.1
  done
  if pgrep -x OpenPaste >/dev/null; then
    echo "error: OpenPaste is still running; quit it and retry" >&2
    exit 1
  fi
fi

STAGED="$(mktemp -d /Applications/.openpaste-install.XXXXXX)"
trap 'rm -rf "$STAGED"' EXIT
ditto "$BUILT" "$STAGED/OpenPaste.app"
rm -rf "$INSTALLED"
mv "$STAGED/OpenPaste.app" "$INSTALLED"

if [[ -n "$old_requirement" && "$old_requirement" != "$new_requirement" ]]; then
  tccutil reset Accessibility "$BUNDLE_ID"
  echo "The signing identity changed: grant OpenPaste Accessibility access once more."
fi

open "$INSTALLED"
echo "Installed $INSTALLED"
