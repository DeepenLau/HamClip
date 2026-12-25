#!/usr/bin/env bash
# Redraw every icon picture from its source in packaging/icon. Run it after
# changing a source, and commit what it writes. It needs macOS with Xcode 26 or
# later; the release builds only read the results.
#
#   AppIcon.icon   the app icon, an Icon Composer document
#   tray-*.svg     the menu bar and taskbar icon, awake and asleep (paused)
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

SRC="packaging/icon"
WORK="$(mktemp -d /tmp/openpaste-icons.XXXXXX)"
trap 'rm -rf "$WORK"' EXIT

ICTOOL="$(xcode-select -p)/../Applications/Icon Composer.app/Contents/Executables/ictool"
[[ -x "$ICTOOL" ]] || { echo "error: Icon Composer not found; it comes with Xcode 26 or later" >&2; exit 1; }
"$ICTOOL" "$SRC/AppIcon.icon" --export-image --output-file "$WORK/icon.png" \
  --platform macOS --rendition Default --width 1024 --height 1024 --scale 1

cat >"$WORK/draw.swift" <<'SWIFT'
import AppKit
// draw <source> <size> <output>: an 8-bit sRGB PNG.
let args = CommandLine.arguments
let size = Int(args[2])!
let image = NSImage(contentsOfFile: args[1])!
let context = CGContext(data: nil, width: size, height: size, bitsPerComponent: 8, bytesPerRow: 0,
  space: CGColorSpace(name: CGColorSpace.sRGB)!, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
context.interpolationQuality = .high
NSGraphicsContext.current = NSGraphicsContext(cgContext: context, flipped: false)
image.draw(in: NSRect(x: 0, y: 0, width: size, height: size))
let png = NSBitmapImageRep(cgImage: context.makeImage()!).representation(using: .png, properties: [:])!
try! png.write(to: URL(fileURLWithPath: args[3]))
SWIFT
swiftc -o "$WORK/draw" "$WORK/draw.swift"

"$WORK/draw" "$WORK/icon.png" 1024 "$SRC/icon.png"
"$WORK/draw" "$WORK/icon.png" 256 website/img/icon.png
for name in mono mono-paused color color-paused; do
  "$WORK/draw" "$SRC/tray-$name.svg" 64 "internal/ui/assets/tray-$name.png"
done

# go build links the .syso files into OpenPaste.exe. Windows and mygo both look
# for the app icon under resource 1.
for size in 16 24 32 48 64 128 256; do
  "$WORK/draw" "$WORK/icon.png" "$size" "$WORK/$size.png"
done
cat >"$WORK/winres.json" <<'JSON'
{"RT_GROUP_ICON": {"#1": {"0000": ["16.png", "24.png", "32.png", "48.png", "64.png", "128.png", "256.png"]}}}
JSON
go run github.com/tc-hib/go-winres@v0.3.3 make --in "$WORK/winres.json" --arch amd64,arm64 --out cmd/openpaste/icon
