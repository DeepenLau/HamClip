# Panel summon and dismiss

Panel summon and dismiss opens OpenPaste's frameless bottom glass panel on the display containing the mouse pointer without stealing frontmost application activation, renders its native UI content, and hides cleanly when the user presses `Escape`.

## Sub-features

- `panel-summon-nonactivating` opens the bottom panel while keeping the previously active application frontmost on macOS.
- `panel-bottom-geometry` positions the panel across the bottom of the cursor's active display within the configured height bounds.
- `panel-ui-render` draws the OpenPaste title, shortcut hint, and content area in the GPU-backed `mygo/ui` surface.
- `panel-escape-dismiss` hides the panel on `Escape` without quitting the background app.

## How to get to it (user POV)

- Press the global shortcut `⇧⌘V` on macOS (`Ctrl+Shift+V` on Windows).
- Click the OpenPaste tray icon and choose `Show OpenPaste`.
- Relaunch OpenPaste while it is already running in the background (`OnSecondInstance`).
- Press `Escape` or click outside the panel to hide it.

## Driving it with control-openpaste

Preconditions:

- OpenPaste was started with `control-openpaste launch --run-id <run-id>`.
- `control-openpaste doctor --run-id <run-id>` reports `"ok": true` and `windows[0].visible == false`.

- **Summon without stealing focus.** Trigger the real second-instance show path. Run `.cursor/skills/verify-openpaste/scripts/control-openpaste summon --run-id <run-id> | tee /tmp/openpaste-verify-artifacts/<run-id>/summon.json`. Output shows `"visible": true`, `"preservedFrontmostApp": true`, and `window.focused == true` with `window.bounds.height` between `260` and 65% of the display work area.
- **Wait for frame settle.** Run `.cursor/skills/verify-openpaste/scripts/control-openpaste idle --run-id <run-id>`. Command exits `0`.
- **Capture accessibility tree and screenshot.** Run `.cursor/skills/verify-openpaste/scripts/control-openpaste tree --run-id <run-id> --out panel-open.tree.json` and `.cursor/skills/verify-openpaste/scripts/control-openpaste capture --run-id <run-id> --out panel-open.png`. The tree JSON contains text nodes labeled `OpenPaste` and the platform shortcut hint (`⇧⌘V` on macOS), and `panel-open.png` renders the live bottom panel.
- **Dismiss with Escape.** Send a real `Escape` key event. Run `.cursor/skills/verify-openpaste/scripts/control-openpaste key --run-id <run-id> --key Escape`, then `.cursor/skills/verify-openpaste/scripts/control-openpaste windows --run-id <run-id> | tee /tmp/openpaste-verify-artifacts/<run-id>/after-escape.json`. Output shows `windows[0].visible == false` while the app process remains alive.
- **Clean up.** Run `.cursor/skills/verify-openpaste/scripts/control-openpaste cleanup --run-id <run-id>`. Output confirms `"stillAlive": false` and lists `summon.json`, `panel-open.tree.json`, `panel-open.png`, and `after-escape.json` in `preservedArtifacts`.

## Gotchas

- `capture` on macOS returns a blank or stale frame if the screen is locked or if called while `visible == false`. Always run `summon` and `idle` before `capture`.
- Global shortcut triggering (`⇧⌘V`) is not injected by `MYGO_AUTOMATION` because it lives at the OS Carbon/Win32 level outside the window. Report global-shortcut manual entry as separate from the `OnSecondInstance` summon path when writing proof summaries.
- `Escape` hides the panel via `OnClose` prevention (`domain.ActionPreventCloseAndHide`); if `windows` returns empty or the process exits after `Escape`, that is a regression in the close-prevention reducer.
