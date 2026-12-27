#!/usr/bin/env bash
# Build the signed package that goes to App Store Connect.
#
# Usage: scripts/release-mac-app-store.sh --build-number <n> [--version <semver>] [--upload]
#
# Reads from APPLE_SECRETS_DIR (default: ~/workspace/home/secrets/apple), and
# never writes there:
#   AppleDistribution_<team>.cer / .key.pem          signs the app
#   MacInstallerDistribution_<team>.cer / .key.pem   signs the package
#   profiles/com.deepen.hamclip.provisionprofile   Mac App Store profile
#   apple.env                                        API key, for --upload only
#
# Builds count up by one, as in 1.0.0 (1), 1.0.0 (2). App Store Connect takes
# each number once, and on the Mac a new version carries on counting: 1.0.1
# does not start again at 1.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

BUNDLE_ID="com.deepen.hamclip"
ENTITLEMENTS="packaging/macos/AppStore.entitlements"
OUT="dist/mac-app-store"
SECRETS="${APPLE_SECRETS_DIR:-$HOME/workspace/home/secrets/apple}"
VERSION="$(python3 -c 'import json; print(json.load(open("mygo.json")).get("version") or "0.1.0")' 2>/dev/null || echo 0.1.0)"
BUILD_NUMBER=""
UPLOAD=0
ALLOW_COMMUNITY_UPLOAD=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --version) VERSION="${2:?--version requires a value}"; shift 2 ;;
    --build-number) BUILD_NUMBER="${2:?--build-number requires a value}"; shift 2 ;;
    --upload) UPLOAD=1; shift ;;
    --allow-community-upload) ALLOW_COMMUNITY_UPLOAD=1; shift ;;
    *) echo "error: unknown argument: $1" >&2; exit 1 ;;
  esac
done
if [[ "$UPLOAD" == 1 && "$ALLOW_COMMUNITY_UPLOAD" == 0 ]]; then
  echo "error: refusing to upload the unrestricted community build to App Store Connect; pass --allow-community-upload explicitly to override" >&2
  exit 1
fi
[[ "$BUILD_NUMBER" =~ ^[1-9][0-9]*$ ]] || { echo "error: --build-number needs a whole number, one more than the last upload" >&2; exit 1; }

GROUP="$(/usr/libexec/PlistBuddy -c 'Print :com.apple.security.application-groups:0' "$ENTITLEMENTS")"
TEAM="${GROUP%%.*}"
APP_CERT="$SECRETS/AppleDistribution_${TEAM}"
PKG_CERT="$SECRETS/MacInstallerDistribution_${TEAM}"
PROFILE="$SECRETS/profiles/${BUNDLE_ID}.provisionprofile"
missing=0
for file in "$APP_CERT.cer" "$APP_CERT.key.pem" "$PKG_CERT.cer" "$PKG_CERT.key.pem" "$PROFILE"; do
  [[ -f "$file" ]] || { echo "error: missing $file" >&2; missing=1; }
done
[[ "$missing" == 0 ]] || exit 1

WORK="$(mktemp -d /tmp/hamclip-store.XXXXXX)"
chmod 700 "$WORK"
KEYCHAIN="$WORK/signing.keychain-db"
SEARCH_LIST=()
while IFS= read -r line; do SEARCH_LIST+=("$line"); done < <(security list-keychains -d user | sed 's/^ *"//; s/"$//')
cleanup() {
  security list-keychains -d user -s "${SEARCH_LIST[@]}"
  security delete-keychain "$KEYCHAIN" 2>/dev/null || true
  rm -rf "$WORK"
}
trap cleanup EXIT

security cms -D -i "$PROFILE" >"$WORK/profile.plist"
allowed="$(/usr/libexec/PlistBuddy -c 'Print :Entitlements:com.apple.application-identifier' "$WORK/profile.plist")"
if [[ "$allowed" != "$TEAM.$BUNDLE_ID" ]]; then
  echo "error: the profile is for $allowed, not $TEAM.$BUNDLE_ID" >&2
  exit 1
fi

./scripts/release-macos.sh --app-store --version "$VERSION" --build-number "$BUILD_NUMBER" --out-dir "$OUT"
APP="$OUT/HamClip.app"
PKG="$OUT/HamClip-${VERSION}-${BUILD_NUMBER}.pkg"
rm -f "$PKG"

# The certificates go into a keychain that lives as long as this script.
PASSWORD="$(uuidgen)"
security create-keychain -p "$PASSWORD" "$KEYCHAIN"
security unlock-keychain -p "$PASSWORD" "$KEYCHAIN"
for cert in "$APP_CERT" "$PKG_CERT"; do
  openssl x509 -inform der -in "$cert.cer" -out "$WORK/cert.pem"
  P12_PASSWORD="$PASSWORD" /usr/bin/openssl pkcs12 -export -inkey "$cert.key.pem" -in "$WORK/cert.pem" \
    -out "$WORK/cert.p12" -passout env:P12_PASSWORD
  security import "$WORK/cert.p12" -k "$KEYCHAIN" -P "$PASSWORD" -T /usr/bin/codesign -T /usr/bin/productbuild >/dev/null
  rm -f "$WORK/cert.p12"
done
security set-key-partition-list -S apple-tool:,apple: -s -k "$PASSWORD" "$KEYCHAIN" >/dev/null
security list-keychains -d user -s "$KEYCHAIN" "${SEARCH_LIST[@]}"
identity() {
  security find-identity -v "$KEYCHAIN" | awk -v name="$1" 'index($0, name) {print $2; exit}'
}
SIGN_APP="$(identity "Apple Distribution")"
SIGN_PKG="$(identity "Mac Developer Installer")"
[[ -n "$SIGN_APP" && -n "$SIGN_PKG" ]] || { echo "error: a certificate is not valid for signing" >&2; exit 1; }

cp "$PROFILE" "$APP/Contents/embedded.provisionprofile"
xattr -cr "$APP"
# The secrets folder is private to its owner. Apple refuses an app with files
# that other users of the Mac cannot read.
chmod -R u+rwX,go+rX "$APP"
cp "$ENTITLEMENTS" "$WORK/app.entitlements"
/usr/libexec/PlistBuddy \
  -c "Add :com.apple.application-identifier string $TEAM.$BUNDLE_ID" \
  -c "Add :com.apple.developer.team-identifier string $TEAM" "$WORK/app.entitlements"
find "$APP/Contents/Frameworks" -name '*.dylib' -exec codesign --force --timestamp --keychain "$KEYCHAIN" --sign "$SIGN_APP" {} +
codesign --force --timestamp --options runtime --keychain "$KEYCHAIN" --identifier "$BUNDLE_ID" \
  --entitlements "$WORK/app.entitlements" --sign "$SIGN_APP" "$APP"
codesign --verify --deep --strict "$APP"
productbuild --component "$APP" /Applications --keychain "$KEYCHAIN" --sign "$SIGN_PKG" "$PKG"
pkgutil --check-signature "$PKG"
echo "Built $PKG (version $VERSION, build $BUILD_NUMBER)"

[[ "$UPLOAD" == 1 ]] || exit 0
set -a
# shellcheck source=/dev/null
source "$SECRETS/apple.env"
set +a
API_PRIVATE_KEYS_DIR="$(dirname "$APPLE_API_KEY_PATH")" \
  xcrun altool --upload-app --type macos --file "$PKG" --apiKey "$APPLE_API_KEY" --apiIssuer "$APPLE_API_ISSUER"
