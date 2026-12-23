# Paste, Collections, filters, and settings

Covers keyboard workflows (`Backspace` delete + `CmdOrCtrl+Z` undo, `CmdOrCtrl+C` copy with `org.openpaste.internal` loop prevention), Collection creation and persistence across Clear History, multi-dimensional filtering, `zh-Hans`/`en` localization, and skippable first-run onboarding.

## Sub-features

- `workflow-delete-undo` soft-deletes the focused card on `Backspace`/`Delete` and restores it on `CmdOrCtrl+Z`.
- `workflow-copy-no-loopback` writes the selected card back to the system clipboard with `org.openpaste.internal`, hides the panel, and records zero duplicate rows.
- `pinboard-create-filter-zh` creates a Collection via `new-pinboard-btn` modal, toggles multi-dimensional filters (`filter-toggle`), and renders `zh-Hans` labels.
- `onboarding-skip-persist` opens the first-run onboarding window when launched with `--with-onboarding` and persists `onboarding_completed: true` on `onboarding-skip`.

## How to get to it (user POV)

- Open the panel with `⇧⌘V` (`Ctrl+Shift+V`), navigate with `←`/`→`, press `Backspace` / `⌘Z` / `⌘C`, click `+` to create a Collection, click `Filter` to refine by kind/date/source app, or open `Settings…` from the tray or `…` menu.
- Launch with a fresh data directory to view the first-run onboarding window (3 steps on macOS, 2 steps on Windows).

## Driving it with control-openpaste

Preconditions:

- No other OpenPaste instance holds the single-instance lock.
- For panel workflows, launch with `.cursor/skills/verify-openpaste/scripts/control-openpaste launch --run-id <run-id>` (seeds `onboarding_completed: true` in isolated `OPENPASTE_DATA_DIR`). For first-run onboarding, pass `--with-onboarding`.

- **Delete and undo.** Copy 3 items, run `summon`, send `key --key Backspace`, assert top item is soft-deleted in `clip_items`, then send `key --key CmdOrCtrl+Z` and assert all 3 items are active again.
- **Copy without loopback.** Move selection with `key --key Right`, send `key --key CmdOrCtrl+C`, assert `windows` shows `visible: false`, `pbpaste` matches the selected card, and SQLite row count/order did not change.
- **Create Collection and open filter bar.** Press `act --key new-pinboard-btn --action press`, enter a name via `act --key modal-pinboard-input --action setValue --text "常用片段"`, press `act --key modal-confirm --action press`, and press `act --key filter-toggle --action press`. Verify the Collection row in SQLite and capture `panel.png` + `panel.tree.json`.
- **Onboarding skip persistence.** Launch with `--with-onboarding`, find the visible onboarding window ID via `windows`, capture a screenshot, press `act --window <id> --key onboarding-skip --action press`, and verify `settings.json` contains `"onboarding_completed": true`.
- **Clean up.** Run `.cursor/skills/verify-openpaste/scripts/control-openpaste cleanup --run-id <run-id>`.

## Gotchas

- MyGo `plugins/automation` expects chord modifiers in `key` (e.g. `CmdOrCtrl+Z`, `CmdOrCtrl+C`), not in `mods` (which is for pointer/wheel events).
- Always inspect captured PNGs visually; transparent card surfaces over vibrancy can cause subpixel text haloing if alpha < 1.0.
