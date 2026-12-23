# OpenPaste verification map

This directory is the maintained source for verifying the user-facing behavior of OpenPaste. Read this index before driving the app, then follow the matching feature file as the recipe.

## Baseline preconditions

- No other OpenPaste instance is running on the desktop session (OpenPaste holds a single-instance lock).
- `GOTOOLCHAIN=go1.27.4` (or another Go `>= 1.27.3` toolchain) and `python3` are available.
- Launch an isolated `-tags e2e` build via `.cursor/skills/verify-openpaste/scripts/control-openpaste launch --run-id <run-id>`.
- Run `control-openpaste doctor --run-id <run-id>` and require `"ok": true`, matching git revision, and `noDockIcon: true` on macOS.
- Always run `control-openpaste cleanup --run-id <run-id>` after every run, including failed runs.

## Driving conventions

- Start every recipe from the baseline hidden menu-bar state unless its preconditions say otherwise.
- Prefer `control-openpaste` subcommands (`summon`, `tree`, `act`, `key`, `input`, `capture`) and stable accessibility `key`/`label` handles over pixel coordinates.
- Treat every command as literal and keep flags unchanged.
- Never kill processes by name; always clean up by `--run-id`.
- Never remove `/tmp/openpaste-verify-artifacts/<run-id>/` during cleanup.

## Proof and skip reporting

- Capture both the user action and the resulting state, not only the final screenshot.
- UI proof includes a PNG screenshot (`capture`) and an accessibility tree (`tree --out`) with `OpenPaste` identity visible.
- Background and focus proof includes `doctor` JSON and `summon` JSON (`preservedFrontmostApp: true`).
- Build proof includes exact command, stdout, stderr, and exit code.
- Report an unreachable or unimplemented entry point with the exact unmet precondition. Do not claim a feature passed through a shortcut or weaker assertion.

## Feature entry contract

Each feature file starts with an H1 title and one paragraph describing the user-visible behavior. It then uses exactly four H2 sections in this order.

1. `Sub-features` lists short IDs with one line for each behavior.
2. `How to get to it (user POV)` lists every user entry point.
3. `Driving it with control-openpaste` starts with `Preconditions:` and uses labeled bullets that pair each user action with an exact command and observable result.
4. `Gotchas` lists traps that can waste or invalidate a verification run.

## Features

- [Background tray residency](./background-tray.md) covers menu-bar-only startup without a Dock icon, single-instance locking, and clean shutdown.
- [Panel summon and dismiss](./panel-summon-dismiss.md) covers opening the bottom non-activating panel without stealing focus, rendering on the active display, and dismissing with `Escape`.
- [Cross-platform zero-CGO build](./cross-platform-build.md) covers pure-Go unit tests, static vetting, and macOS plus Windows `amd64` compilation without CGO.
- [Clipboard capture and privacy](./clipboard-capture-and-privacy.md) covers background clipboard recording, 6-kind card rendering, and ignoring confidential password-manager items.
- [Clip preview and in-place edit](./clip-preview-and-edit.md) covers the `Space` popover above the focused card, `←` / `→` stepping, `CmdOrCtrl+E` editing with save-on-exit, and read-only image and file previews.
- [Paste, Collections, filters, and settings](./paste-pinboards-and-settings.md) covers delete/undo, `CmdOrCtrl+C` copy with self-write loop prevention, Collection creation and Clear History survival, multi-dimensional filters, zh-Hans/en localization, and first-run onboarding persistence.
