<div align="center">

# HamClip

**Everything you copy, one shortcut away.**<br>
An open-source clipboard manager that keeps your history on your own computer.

[![TestFlight: macOS beta](https://img.shields.io/badge/TestFlight-macOS%20beta-0D96F6.svg)](https://testflight.apple.com/join/SgCCxzg9)
![Windows: coming soon](https://img.shields.io/badge/Windows-coming%20soon-lightgrey.svg)
[![License: GPLv3 / Commercial](https://img.shields.io/badge/license-GPLv3%20%2F%20Commercial-blue.svg)](LICENSE)

**English** · [简体中文](README.zh-CN.md)

[**Try the macOS beta**](https://testflight.apple.com/join/SgCCxzg9) · [Website](https://hamclip.deepen.dev) · [Features](#features) · [Shortcuts](#keyboard-shortcuts) · [Privacy](#privacy) · [Build from source](#build-from-source)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/panel-dark.png">
  <img alt="The HamClip panel: a row of cards with copied text, code, an image, a link and a color" src="docs/images/panel-light.png">
</picture>

</div>

Press `⇧⌘V` and what you copied appears as a row of cards at the bottom of the screen. Pick a card, and HamClip pastes it into the app you were using. That app keeps its focus the whole time.

> [!NOTE]
> **Open source and official distribution:** HamClip's core source code is public on GitHub under [GPLv3 with commercial dual licensing](LICENSE). You can audit the code and build an unrestricted copy from source at any time. Official prebuilt installers distributed on [hamclip.deepen.dev](https://hamclip.deepen.dev) and GitHub Releases are commercial builds with Developer ID signing, Apple notarization, built-in signed updates, a 7-day free trial, and a $9.9 one-time purchase (up to 3 personal macOS/Windows devices, 14-day refund via `support@deepen.dev`). The Mac App Store edition is sold separately through Apple StoreKit. Paid entitlements do not transfer between the website/GitHub Releases edition and the Mac App Store edition, though both macOS editions share your local clipboard history.

## Install

**macOS 14 or later.** The beta is free on TestFlight.

1. Install Apple's [TestFlight](https://apps.apple.com/app/testflight/id899247664) from the App Store.
2. Open the [HamClip beta](https://testflight.apple.com/join/SgCCxzg9) and choose **Install**.
3. Copy something, then press `⇧⌘V`.

The first time you choose a card, HamClip asks for permission to paste for you. Without it, choosing a card only copies it to the clipboard.

<details>
<summary>Where macOS keeps that permission</summary>

Open **System Settings**, then **Privacy & Security**. The name of the list depends on your version of macOS:

| macOS | List |
|---|---|
| 14 to 26 | **Accessibility** |
| 27 | **Device Control and Data Access** |
| 27.3 and later | **System & App Protection Override** |

To always copy without pasting, turn off **Paste Directly** in the HamClip settings.

</details>

**Windows 10 or 11.** Coming soon. The Windows version compiles, but nobody has tested it on a real machine yet. You can [build it from source](#build-from-source).

## Features

**Paste**

- **Paste directly.** Press `Return` for the selected card, or a number for one of the first nine. Keep the formatting or drop it.
- **Paste queue.** Line up several clips, then press the normal paste key once for each. You can reorder them or paste them all at once.

**Find**

- **Every kind of content.** History holds text, rich text, links, images, files and colors. It goes back a month by default, and you can keep it from one day to forever.
- **Full-text search.** It handles Chinese, Japanese and Korean, and filters by type, source app, date and collection.
- **Text in images.** Search finds an image by the words in it, and you can turn those words into a new clip.

**Organize**

- **Collections.** Keep the snippets you reuse. They stay when history is cleared or expires.
- **Locked collections.** Hide a collection until you unlock it with Touch ID, Windows Hello or your password.
- **Preview and edit.** Press `Space` to look at a clip, then edit its text or rotate an image.

**Fit in**

- **Works with other apps.** Drag cards out, send them through the macOS share menu, or use the actions in the Shortcuts app.
- **Looks at home.** Light and dark appearance, English and Simplified Chinese, and shortcuts you can change.

<div align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/settings-dark.png">
  <img alt="The settings window, with a live preview above the options" src="docs/images/settings-light.png" width="720">
</picture>
</div>

## Keyboard shortcuts

| Action | macOS | Windows |
|---|---|---|
| Show or hide the panel \* | `⇧⌘V` | `Ctrl+Shift+V` |
| Paste the selected card | `Return` | `Enter` |
| Paste as plain text \* | `⇧Return` | `Shift+Enter` |
| Paste one of the first nine cards \* | `⌘1` – `⌘9` | `Ctrl+1` – `Ctrl+9` |
| Open or close the paste queue \* | `⇧⌘C` | `Ctrl+Shift+C` |
| Search | `⌘F` | `Ctrl+F` |
| Preview | `Space` | `Space` |

<details>
<summary>All other shortcuts</summary>

| Action | macOS | Windows |
|---|---|---|
| Paste the next queued clip | `⌘V` | `Ctrl+V` |
| Paste the whole queue | `⌃⌥⌘V` | `Ctrl+Alt+Shift+V` |
| Copy without pasting | `⌘C` | `Ctrl+C` |
| Previous or next collection \* | `⌘←` / `⌘→` | `Ctrl+←` / `Ctrl+→` |
| Extend the selection | `⇧←` / `⇧→` | `Shift+←` / `Shift+→` |
| Edit | `⌘E` | `Ctrl+E` |
| Rename | `⌘R` | `Ctrl+R` |
| New text clip | `⌘N` | `Ctrl+N` |
| Open a link or file | `⌘O` | `Ctrl+O` |
| Lock collections now | `⇧⌘L` | `Ctrl+Shift+L` |
| Delete, undo | `Delete`, `⌘Z` | `Delete`, `Ctrl+Z` |

</details>

\* You can change these in Settings, and set one more that pauses recording.

## Privacy

- **Your history stays on your computer.** There is no account, no telemetry and no sync.
- **Network requests are minimal.** HamClip fetches titles and images for links you copy, and checks for updates; you can turn off each one. Official website and Windows commercial builds also make a one-time request when you activate or remove a license key, and then verify your license offline with zero daily network calls. Source builds and the Mac App Store edition make no license-server calls, and App Store or TestFlight builds leave updates to Apple.
- **Passwords are skipped.** HamClip does not record content that password managers mark as confidential or temporary. You can also exclude any app.
- **Screen sharing does not show the panel.** It stays out of screenshots and recordings too, unless you allow it.
- **Text recognition runs on your computer.** It uses what macOS and Windows have built in.

> [!IMPORTANT]
> The history is a SQLite database, and it is not encrypted. Locking a collection hides it from the panel, search and Shortcuts, but anyone who can read the database file can read its clips. Signed builds on macOS 15 and later keep the file where other apps cannot read it. Unsigned builds, macOS 14 and Windows do not have this protection.

## Build from source

You need [Go](https://go.dev/dl/) 1.27.3 or later. You do not need a C compiler.

**macOS**

```bash
git clone https://github.com/DeepenLau/HamClip.git
cd HamClip
./scripts/release-macos.sh --unsigned
open dist/macos
```

Drag `HamClip.app` to Applications and open it. macOS ties the paste permission to the app's signature, so you have to grant it again after each unsigned build. The actions for the Shortcuts app need a full Xcode installation. Without it, the script prints a warning and leaves them out.

**Windows**

```powershell
git clone https://github.com/DeepenLau/HamClip.git
cd HamClip
$env:CGO_ENABLED = "0"
go build -ldflags "-H=windowsgui" -o HamClip.exe ./cmd/hamclip
.\HamClip.exe
```

## Development

HamClip is written in pure Go without cgo. The interface is drawn on the GPU by [MyGo](https://github.com/egoist/mygo), and storage uses [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) with FTS5.

```bash
export CGO_ENABLED=0
go run ./cmd/hamclip   # run from source
go test ./...            # run the tests
go vet ./...
GOOS=windows go build -o /dev/null ./cmd/hamclip   # check the Windows build
```

Only one copy of HamClip can run at a time, so quit the installed one first. Set `HAMCLIP_DATA_DIR` to a scratch folder to keep your real history out of testing.

| Path | Contents |
|---|---|
| `cmd/hamclip` | Community entry point (runs unrestricted) |
| `pkg/hamclip` | Neutral extension facade (`Options` and hooks; zero-value defaults run unrestricted) |
| `internal/domain` | Core types and state logic, with no UI dependency |
| `internal/storage` | SQLite, search index and file storage, with no UI dependency |
| `internal/app` | Clipboard recording, pasting, link previews and settings |
| `internal/platform` | macOS and Windows system calls |
| `internal/ui` | Panel, settings, onboarding and translations |
| `packaging` | macOS entitlements and the Swift library for the Shortcuts actions |
| `scripts` | Release, local install and benchmark scripts |
| `website` | The website at hamclip.deepen.dev |

The [technical design](docs/tech-design-p0.md) is written in Chinese.

## Roadmap

- First stable macOS release
- Testing on real Windows hardware
- Optional sync between Macs through your own iCloud, off until you turn it on

An iOS app may follow later. The Windows version stays on one computer, without sync.

## Contributing

Bug reports and pull requests are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request. External pull requests require signing the Contributor License Agreement (CLA) in [CONTRIBUTING.md](CONTRIBUTING.md) before merge.

To report a security problem, use the [private report form](https://github.com/DeepenLau/HamClip/security/advisories/new) instead of an issue.

## License and trademarks

- Source code: [GNU GPLv3 + Commercial Dual License](LICENSE)
- Brand name and original artwork: [TRADEMARKS.md](TRADEMARKS.md)
