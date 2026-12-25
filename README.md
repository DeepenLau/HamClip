<div align="center">

# OpenPaste

**An open-source clipboard manager for macOS and Windows. Everything you copy, one shortcut away, stored on your own computer.**

[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Go 1.27+](https://img.shields.io/badge/go-1.27%2B-00ADD8.svg)](go.mod)
![Platforms: macOS 14+ and Windows 10/11](https://img.shields.io/badge/platform-macOS%2014%2B%20%7C%20Windows%2010%2F11-lightgrey.svg)

[Website](https://openpaste.deepen.dev) · [Features](#features) · [Install](#install) · [Shortcuts](#keyboard-shortcuts) · [Privacy](#privacy) · [Development](#development) · [Contributing](#contributing)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/panel-dark.png">
  <img alt="The OpenPaste panel: a row of cards with copied text, code, an image, a link and a color" src="docs/images/panel-light.png">
</picture>

</div>

OpenPaste records what you copy and shows it as a strip of cards at the bottom of the screen. Pick a card and it is pasted into the app you were using, which keeps its focus the whole time.

> [!NOTE]
> OpenPaste is in active development. The macOS version is in beta and free to try on [TestFlight](https://testflight.apple.com/join/7NVwzHEY). The Windows version is coming soon: it compiles, but has not been tested on a real machine.

## Features

- **History for every kind of content**: text, rich text, links, images, files and colors, kept for a month by default or for as long as you choose.
- **Direct paste**: press `Return` to paste into the current app, with or without formatting, or paste any of the first nine cards by number.
- **Paste queue**: line up several clips, then press the normal paste key once for each. Reorder them, or paste them all at once.
- **Fast search**: full-text search that handles Chinese, Japanese and Korean, with filters for type, source app, date and collection.
- **Text in images**: search finds images by the text in them, and you can turn that text into a new clip.
- **Collections**: keep snippets you reuse in named collections. They stay when history is cleared or expires.
- **Locked collections**: hide a collection from the history and search until you unlock it with Touch ID, Windows Hello or your macOS password.
- **Preview and edit**: press `Space` to look at a clip, edit its text or rotate an image.
- **Drag, rename and share**: drag cards out to other apps, give them titles, or send them through the macOS share menu.
- **Shortcuts actions on macOS**: get recent clips, search, create a text clip or add one to a collection from the Shortcuts app.
- **Made to fit in**: light and dark appearance, English and Simplified Chinese, customizable shortcuts.

<div align="center">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/settings-dark.png">
  <img alt="The settings window, with a live preview above the options" src="docs/images/settings-light.png" width="720">
</picture>
</div>

## Install

### macOS 14 or later

1. Install Apple's [TestFlight](https://apps.apple.com/app/testflight/id899247664) from the App Store.
2. Open the [OpenPaste beta](https://testflight.apple.com/join/7NVwzHEY) and choose **Install**.

The first time you choose a card, OpenPaste asks whether it may paste for you. macOS keeps that permission under Privacy & Security, in **Accessibility**, **Device Control and Data Access** (macOS 27) or **System & App Protection Override** (macOS 27.3 and later). Without it, or with **Paste Directly** turned off in Settings, choosing a card only copies it to the clipboard.

### Windows 10 or 11

Coming soon. Until then you can build it from source.

### Build from source

You need [Go](https://go.dev/dl/) 1.27.3 or later. No C compiler is needed.

On macOS:

```bash
git clone https://github.com/DeepenLau/OpenPaste.git
cd OpenPaste
./scripts/release-macos.sh --unsigned
open dist/macos
```

Drag `OpenPaste.app` to Applications and open it. macOS ties the paste permission to the app's signature, so an unsigned build has to be granted it again after each rebuild.

The actions for the Shortcuts app need a full Xcode installation to build. Without it, the script prints a warning and leaves them out.

On Windows:

```powershell
git clone https://github.com/DeepenLau/OpenPaste.git
cd OpenPaste
$env:CGO_ENABLED = "0"
go build -ldflags "-H=windowsgui" -o OpenPaste.exe ./cmd/openpaste
.\OpenPaste.exe
```

## Keyboard shortcuts

| Action | macOS | Windows |
|---|---|---|
| Show or hide the panel \* | `⇧⌘V` | `Ctrl+Shift+V` |
| Paste the selected card | `Return` | `Enter` |
| Paste as plain text \* | `⇧Return` | `Shift+Enter` |
| Paste one of the first nine cards \* | `⌘1` – `⌘9` | `Ctrl+1` – `Ctrl+9` |
| Open or close the paste queue \* | `⇧⌘C` | `Ctrl+Shift+C` |
| Paste the next queued clip | `⌘V` | `Ctrl+V` |
| Paste the whole queue | `⌃⌥⌘V` | `Ctrl+Alt+Shift+V` |
| Copy without pasting | `⌘C` | `Ctrl+C` |
| Previous or next collection \* | `⌘←` / `⌘→` | `Ctrl+←` / `Ctrl+→` |
| Extend the selection | `⇧←` / `⇧→` | `Shift+←` / `Shift+→` |
| Search | `⌘F` | `Ctrl+F` |
| Preview | `Space` | `Space` |
| Edit | `⌘E` | `Ctrl+E` |
| Rename | `⌘R` | `Ctrl+R` |
| New text clip | `⌘N` | `Ctrl+N` |
| Open a link or file | `⌘O` | `Ctrl+O` |
| Lock collections now | `⇧⌘L` | `Ctrl+Shift+L` |
| Delete, undo | `Delete`, `⌘Z` | `Delete`, `Ctrl+Z` |

\* Can be changed in Settings. You can also set a shortcut there that pauses recording.

## Privacy

- **Local by default.** No account, no telemetry. History is stored in a SQLite database on your computer. It is not encrypted. There is no sync today; if it is added, it will be off until you turn it on.
- **Network access is limited to two things.** Fetching titles and images for links you copy, and checking for updates. Each can be turned off in Settings.
- **Locking hides, it does not encrypt.** Clips in a locked collection stay out of the panel, search and Shortcuts, but anyone who can read the database file can read them.
- **Images are read on your computer.** Text recognition uses what macOS and Windows have built in, and sends nothing anywhere.
- **Passwords are skipped.** Content that password managers mark as confidential or temporary is not recorded by default, and you can exclude any app.
- **Hidden from screen sharing.** The panel stays out of screenshots, recordings and shared screens unless you allow it.
- **Protected storage on macOS.** Signed builds keep their data in an app group container, which macOS 15 and later stops other apps from reading. Unsigned builds, macOS 14 and Windows do not have this protection.

## Development

OpenPaste is written in pure Go without cgo. The interface is drawn on the GPU by [MyGo](https://github.com/egoist/mygo), and storage uses [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) with FTS5.

```bash
export CGO_ENABLED=0
go run ./cmd/openpaste   # run from source
go test ./...            # run the tests
go vet ./...
GOOS=windows go build -o /dev/null ./cmd/openpaste   # check the Windows build
```

Only one copy of OpenPaste can run at a time, so quit the installed one first. Set `OPENPASTE_DATA_DIR` to a scratch folder to keep your real history out of testing.

| Path | Contents |
|---|---|
| `cmd/openpaste` | Entry point |
| `internal/domain` | Core types and state logic, with no UI dependency |
| `internal/storage` | SQLite, search index and file storage, with no UI dependency |
| `internal/app` | Clipboard recording, pasting, link previews and settings |
| `internal/platform` | macOS and Windows system calls |
| `internal/ui` | Panel, settings, onboarding and translations |
| `packaging` | macOS entitlements and the Swift library for the Shortcuts actions |
| `scripts` | Release, local install and benchmark scripts |
| `website` | The website at openpaste.deepen.dev |

The [technical design](docs/tech-design-p0.md) is written in Chinese.

## Roadmap

- First stable macOS release
- Testing on real Windows hardware

Optional sync between Macs through your own iCloud is planned, and an iOS app may follow later. The Windows version stays on one computer, without sync.

## Contributing

Bug reports and pull requests are welcome. For larger changes, please [open an issue](https://github.com/DeepenLau/OpenPaste/issues) first so we can agree on the approach.

Before sending a pull request:

1. Run `go test ./...` and `go vet ./...`, and check that the Windows build compiles.
2. Keep the code free of cgo, and keep `internal/domain` and `internal/storage` independent of the UI.
3. Add both English and Simplified Chinese for any new interface text.
4. Use only original icons, sounds and images, and never commit certificates or keys.

## License

[MIT](LICENSE)
