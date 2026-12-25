# Panel summon and dismiss

Panel summon and dismiss opens HamClip's frameless bottom glass panel on the display containing the mouse pointer without stealing frontmost application activation, renders its native UI content, and hides cleanly when the user presses `Escape`.

## Sub-features

- `panel-summon-nonactivating` opens the bottom panel while keeping the previously active application frontmost on macOS.
- `panel-bottom-geometry` positions the panel across the bottom of the cursor's active display within the configured height bounds.
- `panel-ui-render` draws the HamClip title, shortcut hint, and content area in the GPU-backed `mygo/ui` surface.
- `panel-escape-dismiss` hides the panel on `Escape` without quitting the background app.

## How to get to it (user POV)

- Press the global shortcut `⇧⌘V` on macOS (`Ctrl+Shift+V` on Windows).
- Click the HamClip tray icon and choose `Show HamClip`.
- Relaunch HamClip while it is already running in the background (`OnSecondInstance`).
- Press `Escape` or click outside the panel to hide it.

## Driving it with control-hamclip

Preconditions:

- HamClip was started with `control-hamclip launch --run-id <run-id>`.
- `control-hamclip doctor --run-id <run-id>` reports `"ok": true` and `windows[0].visible == false`.

- **Summon without stealing focus.** Trigger the real second-instance show path. Run `.cursor/skills/verify-hamclip/scripts/control-hamclip summon --run-id <run-id> | tee /tmp/hamclip-verify-artifacts/<run-id>/summon.json`. Output shows `"visible": true`, `"preservedFrontmostApp": true`, and `window.focused == true` with `window.bounds.height` between `260` and 65% of the display work area.
- **Wait for frame settle.** Run `.cursor/skills/verify-hamclip/scripts/control-hamclip idle --run-id <run-id>`. Command exits `0`.
- **Capture accessibility tree and screenshot.** Run `.cursor/skills/verify-hamclip/scripts/control-hamclip tree --run-id <run-id> --out panel-open.tree.json` and `.cursor/skills/verify-hamclip/scripts/control-hamclip capture --run-id <run-id> --out panel-open.png`. The tree JSON contains text nodes labeled `HamClip` and the platform shortcut hint (`⇧⌘V` on macOS), and `panel-open.png` renders the live bottom panel.
- **Dismiss with Escape.** Send a real `Escape` key event. Run `.cursor/skills/verify-hamclip/scripts/control-hamclip key --run-id <run-id> --key Escape`, then `.cursor/skills/verify-hamclip/scripts/control-hamclip windows --run-id <run-id> | tee /tmp/hamclip-verify-artifacts/<run-id>/after-escape.json`. Output shows `windows[0].visible == false` while the app process remains alive.
- **Clean up.** Run `.cursor/skills/verify-hamclip/scripts/control-hamclip cleanup --run-id <run-id>`. Output confirms `"stillAlive": false` and lists `summon.json`, `panel-open.tree.json`, `panel-open.png`, and `after-escape.json` in `preservedArtifacts`.

## Gotchas

- `capture` on macOS returns a blank or stale frame if the screen is locked or if called while `visible == false`. Always run `summon` and `idle` before `capture`.
- Global shortcut triggering (`⇧⌘V`) is not injected by `MYGO_AUTOMATION` because it lives at the OS Carbon/Win32 level outside the window. Report global-shortcut manual entry as separate from the `OnSecondInstance` summon path when writing proof summaries.
- `Escape` hides the panel via `OnClose` prevention (`domain.ActionPreventCloseAndHide`); if `windows` returns empty or the process exits after `Escape`, that is a regression in the close-prevention reducer.
