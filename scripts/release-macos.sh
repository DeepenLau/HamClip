#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

# shellcheck source=scripts/macos-app-group.sh
source "${ROOT_DIR}/scripts/macos-app-group.sh"

export GOTOOLCHAIN="${OPENPASTE_GOTOOLCHAIN:-go1.27.4}"
export CGO_ENABLED=0

usage() {
  cat <<'EOF'
Usage: scripts/release-macos.sh [options]

Builds a zero-CGO macOS Universal Binary (arm64 + x86_64), assembles OpenPaste.app,
optionally signs & notarizes with Developer ID credentials from APPLE_SECRETS_DIR,
packages both a DMG installer and a MyGo .tar.gz update archive, computes
SHA256SUMS.txt, and emits MyGo update manifests.

Options:
  --version <semver>            Release version (default: mygo.json version or 0.1.0)
  --out-dir <dir>               Output directory (default: dist/macos)
  --app-store                   Only build the unsigned OpenPaste.app of the Mac App Store edition
                                (used by scripts/release-mac-app-store.sh)
  --build-number <n>            CFBundleVersion (default: the version)
  --unsigned                    Skip Developer ID codesign and notarization (local dry-run)
  --sign                        Codesign OpenPaste.app and DMG (default mode)
  --notarize                    Codesign, submit to notarytool --wait, staple, and spctl --assess
  --release-base-url <url>      Base download URL for update manifests
  --update-feed <url>           MyGo update feed URL embedded via -ldflags (or OPENPASTE_UPDATE_FEED)
  --update-public-key <base64>  Ed25519 public key embedded via -ldflags (or OPENPASTE_UPDATE_PUBLIC_KEY)
  --notes <markdown>            Release notes string for update manifests
  --notes-file <path>           Path to Markdown release notes file
  --update-key-file <path>      Ed25519 private key file (or set OPENPASTE_UPDATE_SIGNING_KEY)
  -h, --help                    Show this help

Credentials (never committed; loaded only for --sign / --notarize):
  APPLE_SECRETS_DIR (default: $HOME/workspace/home/secrets/apple)
  DEVELOPER_ID_APP, APPLE_NOTARY_KEY_PATH, APPLE_NOTARY_KEY_ID, APPLE_NOTARY_ISSUER_ID
EOF
}

default_version() {
  python3 - "$ROOT_DIR/mygo.json" <<'PY'
import json, sys
try:
    with open(sys.argv[1], encoding="utf-8") as f:
        v = str(json.load(f).get("version", "")).strip()
        print(v or "0.1.0")
except Exception:
    print("0.1.0")
PY
}

VERSION=""
OUT_DIR="dist/macos"
MODE="sign"
RELEASE_BASE_URL=""
UPDATE_FEED="${OPENPASTE_UPDATE_FEED:-}"
UPDATE_PUBLIC_KEY="${OPENPASTE_UPDATE_PUBLIC_KEY:-}"
NOTES=""
NOTES_FILE=""
UPDATE_KEY_FILE=""
BUILD_NUMBER=""
TAGS="mygo_noinspector"
STORE_PLIST=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --version)
      VERSION="${2:?--version requires a value}"
      shift 2
      ;;
    --out-dir)
      OUT_DIR="${2:?--out-dir requires a value}"
      shift 2
      ;;
    --app-store)
      MODE="app-store"
      TAGS+=" appstore"
      shift
      ;;
    --build-number)
      BUILD_NUMBER="${2:?--build-number requires a value}"
      shift 2
      ;;
    --unsigned)
      MODE="unsigned"
      shift
      ;;
    --sign)
      MODE="sign"
      shift
      ;;
    --notarize)
      MODE="notarize"
      shift
      ;;
    --release-base-url)
      RELEASE_BASE_URL="${2:?--release-base-url requires a value}"
      shift 2
      ;;
    --update-feed)
      UPDATE_FEED="${2:?--update-feed requires a value}"
      shift 2
      ;;
    --update-public-key)
      UPDATE_PUBLIC_KEY="${2:?--update-public-key requires a value}"
      shift 2
      ;;
    --notes)
      NOTES="${2:?--notes requires a value}"
      shift 2
      ;;
    --notes-file)
      NOTES_FILE="${2:?--notes-file requires a value}"
      shift 2
      ;;
    --update-key-file)
      UPDATE_KEY_FILE="${2:?--update-key-file requires a value}"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "error: unknown argument: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

if [[ ( -n "$UPDATE_FEED" && -z "$UPDATE_PUBLIC_KEY" ) || ( -z "$UPDATE_FEED" && -n "$UPDATE_PUBLIC_KEY" ) ]]; then
  echo "error: --update-feed (OPENPASTE_UPDATE_FEED) and --update-public-key (OPENPASTE_UPDATE_PUBLIC_KEY) must both be set together" >&2
  exit 1
fi

if [[ "$MODE" == "app-store" ]]; then
  if [[ -n "$UPDATE_FEED" ]]; then
    echo "error: the Mac App Store edition must not update itself; drop --update-feed" >&2
    exit 1
  fi
  STORE_PLIST="
  <key>LSApplicationCategoryType</key>
  <string>public.app-category.productivity</string>
  <key>LSMultipleInstancesProhibited</key>
  <true/>
  <key>ITSAppUsesNonExemptEncryption</key>
  <false/>"
fi

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "error: release-macos.sh must run on macOS (detected $(uname -s))" >&2
  exit 1
fi

if [[ -z "$VERSION" ]]; then
  VERSION="$(default_version)"
fi
if [[ -z "$RELEASE_BASE_URL" ]]; then
  RELEASE_BASE_URL="https://github.com/DeepenLau/OpenPaste/releases/download/v${VERSION}"
fi
RELEASE_BASE_URL="${RELEASE_BASE_URL%/}"

APPLE_SECRETS_DIR="${APPLE_SECRETS_DIR:-$HOME/workspace/home/secrets/apple}"

load_apple_credentials() {
  # Optionally load non-committed env file from APPLE_SECRETS_DIR without overriding explicit env vars.
  local env_file
  for env_file in "$APPLE_SECRETS_DIR/notary.env" "$APPLE_SECRETS_DIR/.env"; do
    if [[ -f "$env_file" ]]; then
      while IFS='=' read -r raw_k raw_v; do
        [[ -z "$raw_k" || "$raw_k" =~ ^[[:space:]]*# ]] && continue
        local k v
        k="$(printf '%s' "$raw_k" | sed 's/^[[:space:]]*export[[:space:]]*//; s/[[:space:]]*$//')"
        v="$(printf '%s' "$raw_v" | sed 's/^[[:space:]]*//; s/[[:space:]]*$//; s/^"//; s/"$//; s/^'\''//; s/'\''$//')"
        if [[ -n "$k" && -z "${!k:-}" ]]; then
          export "$k=$v"
        fi
      done < "$env_file"
    fi
  done

  if [[ -z "${APPLE_NOTARY_KEY_PATH:-}" && -d "$APPLE_SECRETS_DIR" ]]; then
    local candidate
    candidate="$(find "$APPLE_SECRETS_DIR" -maxdepth 2 -type f -name 'AuthKey_*.p8' | head -n 1 || true)"
    if [[ -n "$candidate" ]]; then
      export APPLE_NOTARY_KEY_PATH="$candidate"
    fi
  fi

  local missing=()
  if [[ -z "${DEVELOPER_ID_APP:-}" ]]; then
    missing+=("DEVELOPER_ID_APP")
  fi
  if [[ "$MODE" == "notarize" ]]; then
    [[ -z "${APPLE_NOTARY_KEY_PATH:-}" ]] && missing+=("APPLE_NOTARY_KEY_PATH")
    [[ -z "${APPLE_NOTARY_KEY_ID:-}" ]] && missing+=("APPLE_NOTARY_KEY_ID")
    [[ -z "${APPLE_NOTARY_ISSUER_ID:-}" ]] && missing+=("APPLE_NOTARY_ISSUER_ID")
  fi

  if (( ${#missing[@]} > 0 )); then
    cat >&2 <<EOF
error: --${MODE} requested, but required Apple signing credentials are missing: ${missing[*]}

OpenPaste never stores credentials in git. Provide them via environment variables
or place them under APPLE_SECRETS_DIR (${APPLE_SECRETS_DIR}):
  DEVELOPER_ID_APP="Developer ID Application: Your Name (TEAMID)"
  APPLE_NOTARY_KEY_PATH="${APPLE_SECRETS_DIR}/AuthKey_XXXXXXXXXX.p8"
  APPLE_NOTARY_KEY_ID="XXXXXXXXXX"
  APPLE_NOTARY_ISSUER_ID="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"

For local verification without Apple credentials, re-run with --unsigned.
EOF
    exit 1
  fi

  if [[ "$MODE" == "notarize" && ! -f "$APPLE_NOTARY_KEY_PATH" ]]; then
    echo "error: APPLE_NOTARY_KEY_PATH does not exist: $APPLE_NOTARY_KEY_PATH" >&2
    exit 1
  fi
}

if [[ "$MODE" == "sign" || "$MODE" == "notarize" ]]; then
  load_apple_credentials
fi

WORK_DIR="$(mktemp -d /tmp/openpaste-macos-release.XXXXXX)"
cleanup() {
  rm -rf "$WORK_DIR"
}
trap cleanup EXIT

mkdir -p "$OUT_DIR"
OUT_DIR_ABS="$(cd "$OUT_DIR" && pwd)"

APP_DIR="${OUT_DIR_ABS}/OpenPaste.app"
DMG_NAME="OpenPaste-${VERSION}-darwin-universal.dmg"
DMG_PATH="${OUT_DIR_ABS}/${DMG_NAME}"
TAR_NAME="OpenPaste-${VERSION}-darwin-universal.tar.gz"
TAR_PATH="${OUT_DIR_ABS}/${TAR_NAME}"

rm -rf "$APP_DIR" "$DMG_PATH" "$TAR_PATH"
mkdir -p "${APP_DIR}/Contents/MacOS" "${APP_DIR}/Contents/Resources"

build_ldflags() {
  local arch="$1"
  # Without production=1 mygo treats the build as a development one, and its
  # updater stays off whatever the feed.
  local flags="-s -w -X 'github.com/egoist/mygo.production=1' -X 'github.com/egoist/mygo.packageVersion=${VERSION}' -X 'github.com/DeepenLau/OpenPaste/internal/ui.AppVersion=${VERSION}'"
  if [[ -n "$UPDATE_FEED" && -n "$UPDATE_PUBLIC_KEY" ]]; then
    local arch_feed="${UPDATE_FEED//\{arch\}/${arch}}"
    flags+=" -X 'github.com/egoist/mygo.packageUpdateFeed=${arch_feed}' -X 'github.com/egoist/mygo.packageUpdateKey=${UPDATE_PUBLIC_KEY}'"
  fi
  printf '%s' "$flags"
}

UPDATES_STATUS="disabled"
if [[ -n "$UPDATE_FEED" && -n "$UPDATE_PUBLIC_KEY" ]]; then
  UPDATES_STATUS="enabled"
fi

echo "[1/6] Building zero-CGO darwin/arm64 and darwin/amd64 binaries (version=${VERSION}, updates=${UPDATES_STATUS})"
GOOS=darwin GOARCH=arm64 go build -tags "$TAGS" -ldflags="$(build_ldflags arm64)" \
  -o "${WORK_DIR}/openpaste-arm64" ./cmd/openpaste
GOOS=darwin GOARCH=amd64 go build -tags "$TAGS" -ldflags="$(build_ldflags amd64)" \
  -o "${WORK_DIR}/openpaste-amd64" ./cmd/openpaste

echo "[2/6] Creating Universal Binary with lipo"
UNIVERSAL_BIN="${APP_DIR}/Contents/MacOS/OpenPaste"
lipo -create -output "$UNIVERSAL_BIN" "${WORK_DIR}/openpaste-arm64" "${WORK_DIR}/openpaste-amd64"
chmod 0755 "$UNIVERSAL_BIN"

LIPO_INFO="$(lipo -info "$UNIVERSAL_BIN")"
echo "lipo: ${LIPO_INFO}"
if [[ "$LIPO_INFO" != *"arm64"* || "$LIPO_INFO" != *"x86_64"* ]]; then
  echo "error: universal binary missing expected architectures (arm64 + x86_64): ${LIPO_INFO}" >&2
  exit 1
fi

echo "[3/6] Generating original OpenPaste.icns and Contents/Info.plist"
ICONSET_DIR="${WORK_DIR}/OpenPaste.iconset"
mkdir -p "$ICONSET_DIR"

python3 - "$ICONSET_DIR" <<'PY'
import math
import os
import struct
import sys
import zlib

iconset_dir = sys.argv[1]


def write_png(path: str, size: int) -> None:
    # Original OpenPaste clipboard-card squircle icon rendered with stdlib only.
    rows = []
    cx = (size - 1) / 2.0
    cy = (size - 1) / 2.0
    pad = size * 0.08
    half = size / 2.0 - pad
    radius = size * 0.22

    # Card stack geometry (normalized 0..1)
    def in_rrect(x, y, x0, y0, x1, y1, r):
        if x < x0 or x > x1 or y < y0 or y > y1:
            return False
        dx = max(x0 + r - x, 0.0, x - (x1 - r))
        dy = max(y0 + r - y, 0.0, y - (y1 - r))
        return (dx * dx + dy * dy) <= r * r

    for y in range(size):
        row = bytearray([0])  # filter type 0
        ny = y / float(size)
        for x in range(size):
            nx = x / float(size)
            # Outer squircle mask
            dx = max(abs(x - cx) - (half - radius), 0.0)
            dy = max(abs(y - cy) - (half - radius), 0.0)
            dist = math.hypot(dx, dy) - radius
            if dist > 0.75:
                row.extend((0, 0, 0, 0))
                continue
            alpha = 1.0 if dist <= -0.75 else max(0.0, min(1.0, (0.75 - dist) / 1.5))

            # Background diagonal gradient: deep slate-indigo -> ocean teal
            t = max(0.0, min(1.0, 0.55 * nx + 0.45 * ny))
            r = int(28 + (14 - 28) * t)
            g = int(46 + (165 - 46) * t)
            b = int(98 + (233 - 98) * t)

            # Back card (soft translucent white)
            if in_rrect(nx, ny, 0.22, 0.24, 0.68, 0.76, 0.07):
                r = int(r * 0.62 + 230 * 0.38)
                g = int(g * 0.62 + 242 * 0.38)
                b = int(b * 0.62 + 255 * 0.38)

            # Front card (crisp white)
            if in_rrect(nx, ny, 0.32, 0.28, 0.78, 0.80, 0.07):
                r, g, b = 248, 251, 255
                # Accent card header bar
                if ny < 0.41:
                    r, g, b = 16, 185, 129
                # Subtle content lines on front card
                elif (
                    (0.49 <= ny <= 0.54 and 0.40 <= nx <= 0.70)
                    or (0.59 <= ny <= 0.64 and 0.40 <= nx <= 0.64)
                    or (0.69 <= ny <= 0.74 and 0.40 <= nx <= 0.56)
                ):
                    r, g, b = 148, 163, 184

            # Clipboard clasp at top center
            if in_rrect(nx, ny, 0.43, 0.17, 0.67, 0.26, 0.03):
                r, g, b = 241, 245, 249

            row.extend((r, g, b, int(round(alpha * 255))))
        rows.append(bytes(row))

    raw = b"".join(rows)

    def chunk(tag: bytes, data: bytes) -> bytes:
        return (
            struct.pack(">I", len(data))
            + tag
            + data
            + struct.pack(">I", zlib.crc32(tag + data) & 0xFFFFFFFF)
        )

    ihdr = struct.pack(">IIBBBBB", size, size, 8, 6, 0, 0, 0)
    png = (
        b"\x89PNG\r\n\x1a\n"
        + chunk(b"IHDR", ihdr)
        + chunk(b"IDAT", zlib.compress(raw, 6))
        + chunk(b"IEND", b"")
    )
    with open(path, "wb") as f:
        f.write(png)


specs = [
    ("icon_16x16.png", 16),
    ("icon_16x16@2x.png", 32),
    ("icon_32x32.png", 32),
    ("icon_32x32@2x.png", 64),
    ("icon_128x128.png", 128),
    ("icon_128x128@2x.png", 256),
    ("icon_256x256.png", 256),
    ("icon_256x256@2x.png", 512),
    ("icon_512x512.png", 512),
    ("icon_512x512@2x.png", 1024),
]
for name, sz in specs:
    write_png(os.path.join(iconset_dir, name), sz)
PY

iconutil -c icns "$ICONSET_DIR" -o "${APP_DIR}/Contents/Resources/OpenPaste.icns"

cat > "${APP_DIR}/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key>
  <string>en</string>
  <key>CFBundleLocalizations</key>
  <array>
    <string>en</string>
    <string>zh-Hans</string>
  </array>
  <key>CFBundleDisplayName</key>
  <string>OpenPaste</string>
  <key>CFBundleExecutable</key>
  <string>OpenPaste</string>
  <key>CFBundleIconFile</key>
  <string>OpenPaste</string>
  <key>CFBundleIdentifier</key>
  <string>com.deepen.openpaste</string>
  <key>CFBundleInfoDictionaryVersion</key>
  <string>6.0</string>
  <key>CFBundleName</key>
  <string>OpenPaste</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>${VERSION}</string>
  <key>CFBundleVersion</key>
  <string>${BUILD_NUMBER:-$VERSION}</string>
  <key>LSMinimumSystemVersion</key>
  <string>14.0</string>
  <key>LSUIElement</key>
  <true/>${STORE_PLIST}
  <key>NSHighResolutionCapable</key>
  <true/>
</dict>
</plist>
EOF

plutil -lint "${APP_DIR}/Contents/Info.plist"

SHORTCUTS_STATUS=0
./scripts/build-shortcuts-macos.sh "$APP_DIR" || SHORTCUTS_STATUS=$?
if [[ "$SHORTCUTS_STATUS" == 3 && "$MODE" == "unsigned" ]]; then
  echo "warning: built without the actions for the Shortcuts app" >&2
elif [[ "$SHORTCUTS_STATUS" != 0 ]]; then
  echo "error: could not build the actions for the Shortcuts app" >&2
  exit 1
fi

if [[ "$MODE" == "app-store" ]]; then
  echo "Built ${APP_DIR} for the Mac App Store, not signed yet"
  exit 0
fi

if [[ "$MODE" == "sign" || "$MODE" == "notarize" ]]; then
  echo "[4/6] Codesigning OpenPaste.app with Developer ID Application"
  codesign --force --deep --options runtime --timestamp \
    --entitlements "$OPENPASTE_ENTITLEMENTS" --sign "$DEVELOPER_ID_APP" "$APP_DIR"
  codesign --verify --deep --strict --verbose=2 "$APP_DIR"
  openpaste_verify_app_group "$APP_DIR"
else
  echo "[4/6] Skipping Developer ID codesign (--unsigned)"
fi

echo "[5/6] Packaging ${DMG_NAME} and ${TAR_NAME}"
DMG_STAGE="${WORK_DIR}/dmg-stage"
mkdir -p "$DMG_STAGE"
cp -R "$APP_DIR" "${DMG_STAGE}/OpenPaste.app"
ln -s /Applications "${DMG_STAGE}/Applications"

hdiutil create -volname "OpenPaste" -srcfolder "$DMG_STAGE" -ov -format UDZO "$DMG_PATH"

if [[ "$MODE" == "sign" || "$MODE" == "notarize" ]]; then
  codesign --force --timestamp --sign "$DEVELOPER_ID_APP" "$DMG_PATH"
fi

if [[ "$MODE" == "notarize" ]]; then
  echo "Submitting DMG for Apple notarization..."
  xcrun notarytool submit "$DMG_PATH" \
    --key "$APPLE_NOTARY_KEY_PATH" \
    --key-id "$APPLE_NOTARY_KEY_ID" \
    --issuer "$APPLE_NOTARY_ISSUER_ID" \
    --wait
  xcrun stapler staple "$DMG_PATH"
  xcrun stapler validate "$DMG_PATH"
  xcrun stapler staple "$APP_DIR"
  xcrun stapler validate "$APP_DIR"
  spctl --assess --type open --context context:primary-signature --verbose=2 "$DMG_PATH"
  spctl --assess --type execute --verbose=2 "$APP_DIR"
fi

# Package MyGo updater archive (OpenPaste.app/ at archive root, free of macOS xattrs/AppleDouble entries).
COPYFILE_DISABLE=1 tar --no-xattrs --no-mac-metadata -czf "$TAR_PATH" -C "$OUT_DIR_ABS" OpenPaste.app

echo "[6/6] Computing SHA256SUMS.txt and emitting update manifests"
(
  cd "$OUT_DIR_ABS"
  shasum -a 256 "$DMG_NAME" "$TAR_NAME" > SHA256SUMS.txt
)

MANIFEST_ARGS=()
if [[ -n "$NOTES" ]]; then
  MANIFEST_ARGS+=(--notes "$NOTES")
fi
if [[ -n "$NOTES_FILE" ]]; then
  MANIFEST_ARGS+=(--notes-file "$NOTES_FILE")
fi
if [[ -n "$UPDATE_KEY_FILE" ]]; then
  MANIFEST_ARGS+=(--key-file "$UPDATE_KEY_FILE")
elif [[ "$MODE" == "unsigned" && -z "${OPENPASTE_UPDATE_SIGNING_KEY:-}" ]]; then
  MANIFEST_ARGS+=(--unsigned)
fi

DOWNLOAD_URL="${RELEASE_BASE_URL}/${TAR_NAME}"
for arch in arm64 amd64; do
  go run ./scripts/update_manifest.go \
    --version "$VERSION" \
    --file "$TAR_PATH" \
    --url "$DOWNLOAD_URL" \
    --out "${OUT_DIR_ABS}/update-darwin-${arch}.json" \
    "${MANIFEST_ARGS[@]}"
done

echo ""
echo "macOS release artifacts ready in ${OUT_DIR_ABS}:"
ls -lh "$OUT_DIR_ABS"
