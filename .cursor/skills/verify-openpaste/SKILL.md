---
name: verify-openpaste
description: "Drive and verify the OpenPaste desktop clipboard manager (macOS and Windows, Go + MyGo native UI) end to end via MYGO_AUTOMATION, macOS LaunchServices checks, and zero-CGO build/test gates. Use whenever proving an OpenPaste UI, panel, tray, shortcut, or storage change works."
disable-model-invocation: true
---

# Verify OpenPaste

Use this skill to prove OpenPaste behavior on the real built desktop binary instead of trusting unit tests or build logs alone. OpenPaste is a pure-Go (`CGO_ENABLED=0`) desktop clipboard manager built with `github.com/egoist/mygo` (`package ui` Metal/Direct3D 11 GPU renderer) targeting macOS 14+ and Windows 10/11.

Read [`features/README.md`](features/README.md) first, then follow the matching feature file for the behavior you are proving.

## Launch

OpenPaste enforces a desktop-wide single-instance lock (`mygo.App.RequestSingleInstanceLock()`) and registers the global shortcut `CmdOrCtrl+Shift+V`. Two instances cannot run side by side in the same desktop session. Never drive a user's running instance; if `launch` exits early because another instance holds the lock, stop and report the conflict instead of killing unknown processes.

Start an isolated verification build (`-tags e2e`, which links `github.com/egoist/mygo/plugins/automation` without touching release builds) with the bundled helper:

```sh
CTRL=".cursor/skills/verify-openpaste/scripts/control-openpaste"
"$CTRL" launch --run-id verify-m0
```

- Uses `CGO_ENABLED=0` and `GOTOOLCHAIN=go1.27.4` (override with `OPENPASTE_GOTOOLCHAIN`).
- Builds into `/tmp/openpaste-verify-runs/<run-id>/openpaste-e2e` and binds `MYGO_AUTOMATION=/tmp/openpaste-verify-<run-id>.sock`.
- Waits until the automation Unix domain socket answers `windows` with the pre-created OpenPaste panel. Ready means the Go app initialized, registered the tray and global shortcut, and created its hidden non-activating panel (`visible: false`).
- Proof artifacts go to `/tmp/openpaste-verify-artifacts/<run-id>/` (override with `--artifacts-dir`), separate from `/tmp/openpaste-verify-runs/<run-id>/` so cleanup never deletes proof files.

## Doctor

Run this read-only check before driving any feature and whenever behavior looks unexpected:

```sh
"$CTRL" doctor --run-id verify-m0
```

Confirm all of the following in the JSON output (`"ok": true`, exit code `0`):

- `alive: true` and `sockExists: true` for the PID owned by this run.
- `revMatches: true` (`gitRevBuilt` equals `gitRevCurrent`).
- On macOS: `macosPolicy.noDockIcon: true` (`activationPolicy: "accessory"` and `lsappinfo` reports `type="UIElement"`).
- `windows` lists the `OpenPaste` `content` window.
- `rssMB` is reported (budget `<= 150 MB`).

## Drive

Drive the live app through `control-openpaste`, which speaks MyGo's newline-delimited JSON automation protocol over `MYGO_AUTOMATION`. Prefer element `key` and accessibility `role`/`label` from `tree` over pixel coordinates.

Core commands:

```sh
# Summon the hidden bottom panel via the real OnSecondInstance user path
# and assert frontmost app focus is preserved on macOS
"$CTRL" summon --run-id verify-m0

# Wait for pending frames to settle
"$CTRL" idle --run-id verify-m0

# Inspect the assistive-technology element tree (and optionally save to artifactsDir)
"$CTRL" tree --run-id verify-m0 --out panel-open.tree.json

# Send real key input through MyGo's input pipeline (e.g. Escape to dismiss)
"$CTRL" key --run-id verify-m0 --key Escape

# Invoke an accessible element action by stable key (e.g. press, focus, setValue)
"$CTRL" act --run-id verify-m0 --key search-input --action setValue --text "query"

# Send composite pointer/text/key events as a JSON array
"$CTRL" input --run-id verify-m0 --events-json '[{"type":"text","text":"hello"},{"type":"key","key":"Return"}]'

# Query current window visibility and bounds
"$CTRL" windows --run-id verify-m0
```

Zero-CGO unit test and cross-compile verification commands (always run from repo root):

```sh
GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go test -count=1 -v ./...
GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go vet ./...
GOTOOLCHAIN=go1.27.4 GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./...
```

## Evidence

Capture both the user action and the resulting observable state, not only a final screenshot:

- **Panel and UI journeys:** save a PNG screenshot (`capture`) and an accessibility tree dump (`tree --out`) into `/tmp/openpaste-verify-artifacts/<run-id>/`, plus the `summon` JSON proving `visible: true` and `preservedFrontmostApp: true`, and the post-dismiss `windows` JSON proving `visible: false`.
- **Background/tray journeys:** save the `doctor` JSON proving `activationPolicy: "accessory"`, `type="UIElement"`, `visible: false` at launch, and RSS memory.
- **Persistence and clipboard journeys (M1+):** verify side effects directly (SQLite rows via a read-only query, blob files on disk, or system clipboard contents) alongside UI visibility.
- **Build and cross-compile journeys:** record the exact command, stdout, stderr, and exit code.
- **Proof discipline:** drive real user paths (`OnSecondInstance`, `key`, `act`, `input`, real clipboard writes), never internal setters. If a feature in `features/` depends on an unimplemented milestone, report the unmet precondition and fail honestly instead of weakening the check.

```sh
"$CTRL" capture --run-id verify-m0 --out panel-open.png
```

## Cleanup

Always tear down the instance you launched, including after a failed run:

```sh
"$CTRL" cleanup --run-id verify-m0
```

- Sends `SIGTERM` (then `SIGKILL` after 3 s if needed) **only** to the PID stored in `/tmp/openpaste-verify-runs/<run-id>.json`. Never kill by process name (`pkill`/`killall`).
- Deletes the temporary binary, automation Unix socket, log file, and run state JSON under `/tmp/openpaste-verify-runs/`.
- Preserves `/tmp/openpaste-verify-artifacts/<run-id>/` and prints `preservedArtifacts` so you can confirm proof files survived teardown.

## Helpers

- [`.cursor/skills/verify-openpaste/scripts/control-openpaste`](scripts/control-openpaste): executable Python 3 CLI (stdlib only) wrapping `go build -tags e2e`, `MYGO_AUTOMATION` JSON-RPC (`windows`, `tree`, `act`, `input`, `idle`, `capture`), macOS `lsappinfo`/`NSRunningApplication`/`osascript` checks, and PID-scoped cleanup. Run `control-openpaste --help` to see all subcommands and flags.
