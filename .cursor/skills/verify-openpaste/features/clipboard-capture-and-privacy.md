# Clipboard capture and privacy

Clipboard capture and privacy automatically records newly copied text, rich text, links, images, files, and colors into local SQLite history while skipping confidential password-manager items (`org.nspasteboard.ConcealedType` on macOS, `ExcludeClipboardContentFromMonitorProcessing` on Windows), transient markers, and ignored applications.

## Sub-features

- `capture-text-record` records a newly copied UTF-8 string into local storage and shows it as the leftmost card.
- `capture-concealed-skip` ignores items marked with `org.nspasteboard.ConcealedType` without storing them in SQLite or showing them in the panel.
- `capture-dedupe-bump` moves an already-stored identical item to the front instead of creating a duplicate row.

## How to get to it (user POV)

- Copy any text, link, image, file, or color in another application (`⌘C` / `Ctrl+C`) while OpenPaste runs in the menu bar.
- Copy a password from a password manager that writes `org.nspasteboard.ConcealedType`.
- Summon OpenPaste with `⇧⌘V` (`Ctrl+Shift+V`) to verify the captured card or confirm the secret was skipped.

## Driving it with control-openpaste

Preconditions:

- Milestones M1 (`internal/storage` SQLite + FTS5) and M2 (`internal/app/clipboard_service.go` capture pipeline) are implemented in the checkout. At M0 this precondition is unmet and this journey must report failure rather than pass.
- OpenPaste is running via `control-openpaste launch --run-id <run-id>` against an isolated disposable data directory, and `doctor` reports `"ok": true`.
- Save the host clipboard before mutating it and restore it in cleanup.

- **Copy normal UTF-8 text.** Write a unique marker string via `printf 'openpaste-verify-中文-%s' "$RUN_ID" | pbcopy`, wait `0.6s`, then summon the panel with `.cursor/skills/verify-openpaste/scripts/control-openpaste summon --run-id <run-id>` and dump the tree with `.cursor/skills/verify-openpaste/scripts/control-openpaste tree --run-id <run-id> --out capture-normal.tree.json`. The new marker appears as the first card and exists as 1 row in `clip_items`.
- **Copy confidential item.** Write an external `NSPasteboardItem` carrying both `.string` (`"secret-should-not-capture"`) and `org.nspasteboard.ConcealedType` via `swift -e`, wait `0.7s`, and dump the tree with `.cursor/skills/verify-openpaste/scripts/control-openpaste tree --run-id <run-id> --out capture-concealed.tree.json`. Neither the UI tree nor `clip_items` contains `"secret-should-not-capture"`.
- **Capture visual proof.** Run `.cursor/skills/verify-openpaste/scripts/control-openpaste capture --run-id <run-id> --out capture-strip.png`. The screenshot shows the normal text card and no secret item.
- **Clean up.** Restore the original clipboard and run `.cursor/skills/verify-openpaste/scripts/control-openpaste cleanup --run-id <run-id>`.

## Gotchas

- Never weaken this journey to pass before M1 and M2 land; report the unmet M1/M2 precondition explicitly.
- Testing `ConcealedType` from inside OpenPaste itself hits MyGo's own `currentMacClipboard()` fast path; always write the concealed test item from an external process (`swift -e` on macOS) to exercise the real password-manager boundary.
- Always back up and restore the user's clipboard (`pbpaste` / `pbcopy`) when running clipboard mutation tests on a developer machine.
