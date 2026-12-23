# Clip preview and in-place edit

Pressing `Space` on the focused card opens a macOS-style popover directly above that card, with an arrow pointing at it: a header carrying a close button, the clip's kind label and an `Edit` button, the full content in the body, and a `N characters · N words · N lines` footer. The user edits the text in place and saves it over the original clip, which keeps its position, custom title, source app and Collection membership.

## Sub-features

- `preview-space-open` opens the popover above the focused card on `Space`, and closes it on a second `Space` or on `Escape`.
- `preview-step-siblings` moves the preview to the previous or next card on `←` / `→` without closing it.
- `preview-edit-save` enters edit mode on `CmdOrCtrl+E` or the `preview-edit` button, saves on `CmdOrCtrl+Enter` or `preview-save`, and rewrites `clip_items` plus the FTS5 index in place.
- `preview-escape-discards` drops the draft on `Escape` or `preview-cancel` and returns to read-only preview.
- `preview-outside-click-saves` saves a changed, non-blank draft when the popover is dismissed by any route other than an explicit discard (outside click, panel hide, summon, window close).
- `preview-image-rotate` turns an image with `preview-rotate-left` / `preview-rotate-right`; saving stores a PNG in place of the original.
- `preview-file-readonly` previews files as full paths, with no `Edit` button.
- `preview-space-types-in-search` leaves `Space` as a literal space character while the search field has focus.

## How to get to it (user POV)

- Open the panel, move focus with `←` / `→`, then press `Space` on the focused card.
- Right-click any card and choose `Preview` (`预览`), or `Edit` (`编辑`) to land in edit mode. `CmdOrCtrl+E` on the focused card does the same.
- In the popover: press `CmdOrCtrl+E` or click `Edit` (`编辑`) to edit, `CmdOrCtrl+Enter` or `Save` to save, `Escape` or `Cancel` to discard, `Return` to paste the clip, `Space` / `Escape` / the close button to dismiss.

## Driving it with control-openpaste

Preconditions:

- OpenPaste was started with `.cursor/skills/verify-openpaste/scripts/control-openpaste launch --run-id <run-id>`.
- At least three clips were copied so `←` / `→` have somewhere to go, and `control-openpaste doctor --run-id <run-id>` reports `"ok": true`.

- **Open the preview above the focused card.** Run `summon`, then `key --run-id <run-id> --key Space`, then `idle`. `windows --run-id <run-id>` now lists a second visible window; `capture --run-id <run-id> --out preview-open.png` shows the popover above the focused card with its arrow on that card, and `tree --run-id <run-id> --out preview-open.tree.json` contains `preview-close`, `preview-edit` and a footer text node matching `characters` / `个字符`.
- **Step to the neighbouring clip.** Send `key --run-id <run-id> --key Right`, run `idle`, and capture again. The popover body now shows the next card's text and the arrow points at that card; the panel's focused card moved with it.
- **Edit and save.** Send `key --run-id <run-id> --key CmdOrCtrl+E`, then `act --run-id <run-id> --key preview-editor --action setValue --text "Edited by verification run"`, then `key --run-id <run-id> --key CmdOrCtrl+Enter`. Query SQLite: the row keeps its `id`, `created_at`, `updated_at`, `custom_title` and `pinboard_items` membership, `plain_text` is the new text, and `SELECT item_id FROM clip_items_fts WHERE clip_items_fts MATCH 'verification'` returns that id while a match on a word only in the old text returns nothing.
- **Discard with Escape.** Re-enter edit mode, `setValue` some other text, send `key --run-id <run-id> --key Escape`, and assert `plain_text` in SQLite is unchanged and the popover is back in read-only preview (the `preview-edit` button is present again).
- **Outside click saves.** Re-enter edit mode, `setValue` a new text, then dismiss the popover by clicking the panel (`act` on a card) instead of pressing `Escape`. Assert `plain_text` in SQLite is the new text and the panel still has keyboard focus (`key --key Right` still moves the selection).
- **Space still types in search.** Send `key --run-id <run-id> --key CmdOrCtrl+F`, then `input --run-id <run-id> --text "a b"`, and assert the search field value contains the space and that `windows` lists no preview window.
- **Clean up.** Run `.cursor/skills/verify-openpaste/scripts/control-openpaste cleanup --run-id <run-id>`.

## Gotchas

- The popover is an `NSPopover` flyout, not a child of the panel's accessibility tree: `tree` must target the preview window id from `windows`, not the panel's.
- Never make the popover refuse `popoverShouldClose:`. AppKit then stops closing it on outside clicks for good, which is why every non-`Escape` exit saves the draft instead of prompting.
- The panel's `OnBlur` hides it unless a modal is active. If the preview is dismissed by clicking another app, the panel must hide too; a visible, unfocused panel left behind after the popover closes is a regression in the focus handoff.
- The preview window inherits the panel's `SetContentProtection`, including when `Show during screen sharing` is toggled while the popover is open. Verify it is excluded from screen capture in the same run as the panel.
- Files have no `Edit` button by design; a `preview-edit` node in their tree is a regression.
