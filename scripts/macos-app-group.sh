#!/usr/bin/env bash
# Shared by scripts/release-macos.sh and scripts/install-local-macos.sh.
#
# The app stores its data in the container of the application group below, so
# a build signed by another team gets an empty container and the user's
# history stays where the old build left it. Both scripts check for that right
# after signing.

HAMCLIP_ENTITLEMENTS="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/packaging/macos/HamClip.entitlements"

hamclip_app_group() {
  /usr/libexec/PlistBuddy -c 'Print :com.apple.security.application-groups:0' "$HAMCLIP_ENTITLEMENTS"
}

# Fails when the group is missing from the signature, or when the signature's
# team is not the group's prefix, which is what macOS compares before it opens
# the container.
hamclip_verify_app_group() {
  local app="$1" group team signed
  group="$(hamclip_app_group)"
  team="${group%%.*}"
  if ! codesign -d --entitlements - --xml "$app" 2>/dev/null | grep -q "$group"; then
    echo "error: ${app} carries no application group ${group}; its data would stay in the open folder." >&2
    return 1
  fi
  signed="$(codesign -d --verbose=4 "$app" 2>&1 | sed -n 's/^TeamIdentifier=//p')"
  if [[ "$signed" != "$team" ]]; then
    echo "error: ${app} is signed by team '${signed:-none}', but its data lives in the group container of team '${team}' (${group})." >&2
    echo "       Sign with a certificate of team ${team}, or update packaging/macos/HamClip.entitlements." >&2
    return 1
  fi
  echo "Application group ${group} matches the signing team ${team}"
}
