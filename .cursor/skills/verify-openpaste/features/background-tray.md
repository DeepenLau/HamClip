# Background tray residency

Background tray residency keeps OpenPaste running quietly in the macOS menu bar (or Windows system tray) with no Dock icon, no app-switcher entry, and no popup window on initial launch.

## Sub-features

- `tray-silent-launch` launches OpenPaste without showing the bottom panel.
- `tray-no-dock-icon` runs as a macOS `UIElement` (`accessory` activation policy) with zero Dock icon.
- `tray-single-instance` prevents duplicate background processes from running simultaneously.
- `tray-clean-teardown` terminates cleanly without leaving stale sockets or orphan processes.

## How to get to it (user POV)

- Launch OpenPaste from Applications, Spotlight, Finder, or the Start menu.
- Inspect the macOS menu bar or Windows notification area for the OpenPaste hamster icon (eyes closed while recording is paused).
- Click the tray icon to open the menu (`Show OpenPaste`, `Open at Login`, `Quit`).

## Driving it with control-openpaste

Preconditions:

- No existing OpenPaste process holds the single-instance lock.
- Repo root is the folder that contains `go.mod`.

- **Launch silently.** Start the isolated e2e build. Run `.cursor/skills/verify-openpaste/scripts/control-openpaste launch --run-id <run-id>`. Command exits `0` and prints JSON with `pid`, `sockPath`, and `artifactsDir`.
- **Verify accessory residency and hidden panel.** Run `.cursor/skills/verify-openpaste/scripts/control-openpaste doctor --run-id <run-id> | tee /tmp/openpaste-verify-artifacts/<run-id>/doctor.json`. Output shows `"ok": true`, `"macosPolicy": {"activationPolicy": "accessory", "noDockIcon": true}`, and `windows[0].visible == false`.
- **Verify single-instance guard.** Launch a second copy of the built binary via `.cursor/skills/verify-openpaste/scripts/control-openpaste summon --run-id <run-id>`. The second process exits `0` (`"secondInstanceExitCode": 0`) instead of staying alive as a duplicate daemon, and the original `pid` remains the sole owner.
- **Clean up and verify proof survival.** Run `.cursor/skills/verify-openpaste/scripts/control-openpaste cleanup --run-id <run-id>`. Output shows `"stillAlive": false` and lists `doctor.json` in `preservedArtifacts`.

## Gotchas

- `plugins/automation` cannot click inside native macOS tray or Dock menus because AppKit runs those menus in a nested modal tracking loop. Verify tray menu labels via code inspection or manual check, and drive window summoning through `summon` (`OnSecondInstance`).
- If OpenPaste is already running from a manual session, `launch` exits immediately with code `0` on the child process because the single-instance lock hands off to the existing process. Close the existing session first instead of killing by name.
- Running a raw binary outside an `.app` bundle still gets `type="UIElement"` at runtime via `SetActivationPolicy(ActivationPolicyAccessory)`, while packaged `.app` bundles additionally set `LSUIElement: true` from `mygo.json` so macOS never flashes a Dock icon during startup.
