<div align="center">

<img src="website/img/icon.png" width="96" height="96" alt="HamClip app icon" />

# HamClip

**Everything you copy, one shortcut away.**<br>
A local-first, open-source clipboard manager built in pure Go.

[English](README.md) · [简体中文](README.zh-CN.md)

<p>
  <a href="https://testflight.apple.com/join/SgCCxzg9"><img src="https://img.shields.io/badge/TestFlight-macOS%20Beta-2563EB?style=flat-square&logo=apple&logoColor=white" alt="TestFlight macOS Beta" /></a>
  <img src="https://img.shields.io/badge/macOS-14%2B-1E293B?style=flat-square" alt="macOS 14+" />
  <img src="https://img.shields.io/badge/Windows-Coming%20Soon-64748B?style=flat-square" alt="Windows Coming Soon" />
  <img src="https://img.shields.io/badge/Go-Pure%20Go%20%C2%B7%20Zero%20CGO-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Pure Go Zero CGO" />
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-GPLv3%20%2F%20Commercial-0F766E?style=flat-square" alt="License GPLv3 / Commercial" /></a>
</p>

<p>
  <a href="https://testflight.apple.com/join/SgCCxzg9"><strong>Try macOS Beta</strong></a> ·
  <a href="https://hamclip.deepen.dev">Website</a> ·
  <a href="#layouts">Layouts</a> ·
  <a href="#features">Features</a> ·
  <a href="#editions">Editions</a> ·
  <a href="#keyboard-shortcuts">Shortcuts</a> ·
  <a href="#privacy">Privacy</a> ·
  <a href="#build-from-source">Build from Source</a>
</p>

<br />

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/panel-dark.png" />
  <img src="docs/images/panel-light.png" alt="HamClip panel showing copied text, code, image, link, and color cards" width="900" />
</picture>

<p><sub>Press <kbd>⇧</kbd> <kbd>⌘</kbd> <kbd>V</kbd> to summon your history as a bottom card strip or a vertical list. Pick a card to paste directly without stealing focus.</sub></p>

</div>

---

> [!NOTE]
> HamClip's core source code is public under [GNU GPLv3 with commercial dual licensing](LICENSE). Building from this repository gives you the full app for free with no paywall or account. Official signed prebuilt builds on [hamclip.deepen.dev](https://hamclip.deepen.dev), GitHub Releases, and the Mac App Store fund ongoing development.

## Editions

> **New Year sale, Jan 1–7, 2027:** HamClip Plus is half price on [hamclip.deepen.dev](https://hamclip.deepen.dev/en/), $4.95 instead of $9.9, with code `NEWYEAR2027`. Ends January 8 at 00:00 UTC.

| Edition | Price | Signing & Updates | Details |
| :--- | :--- | :--- | :--- |
| **Build from Source**<br><sub>This repository</sub> | **Free** | Self-built, no built-in updater | Full unrestricted app under GPLv3, zero network license checks |
| **Website / GitHub Releases**<br><sub>Official direct build</sub> | **7-day free trial**<br>$9.9 one-time | Developer ID signed & Apple notarized, built-in signed updates | Up to 3 personal macOS/Windows devices, all updates before v2.0, no license checks online after activation, 14-day full refund (`support@deepen.dev`) |
| **Mac App Store**<br><sub>Official store build</sub> | **Sold separately**<br>via Apple StoreKit | Signed and updated by Apple | Free macOS beta currently available on TestFlight |

> Paid entitlements do not transfer between the Website / GitHub Releases edition and the Mac App Store edition. Both macOS editions share your local clipboard history.

## Layouts

Switch between the bottom horizontal strip and three vertical modes tailored to cursor-adjacent pasting and dense browsing.

<table>
  <tr>
    <td width="27%" align="center" valign="bottom">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/panel-vertical-cards-dark.png" />
        <img src="docs/images/panel-vertical-cards-light.png" alt="HamClip vertical Cards layout" />
      </picture>
      <p><strong>Cards</strong><br><sub>Full-detail vertical stack</sub></p>
    </td>
    <td width="47%" align="center" valign="bottom">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/panel-vertical-split-dark.png" />
        <img src="docs/images/panel-vertical-split-light.png" alt="HamClip vertical Split layout with live preview pane" />
      </picture>
      <p><strong>Split</strong><br><sub>Dense list beside a live preview</sub></p>
    </td>
    <td width="26%" align="center" valign="bottom">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/panel-vertical-accordion-dark.png" />
        <img src="docs/images/panel-vertical-accordion-light.png" alt="HamClip vertical Accordion layout" />
      </picture>
      <p><strong>Accordion</strong><br><sub>Slim rows, focused clip expands</sub></p>
    </td>
  </tr>
</table>

## Features

<table>
  <tr>
    <td width="50%" valign="top">
      <h3>Fast Pasting</h3>
      <ul>
        <li><strong>Paste directly.</strong> Press <kbd>Return</kbd> for the selected card, or <kbd>⌘</kbd> <kbd>1</kbd> through <kbd>⌘</kbd> <kbd>9</kbd> for the first nine, with formatting kept or stripped.</li>
        <li><strong>Paste queue.</strong> Line up several clips and paste them one by one with your normal paste shortcut, or paste the whole queue at once.</li>
      </ul>
    </td>
    <td width="50%" valign="top">
      <h3>Instant Search</h3>
      <ul>
        <li><strong>Six content types.</strong> Text, rich text, links, images, files, and colors. History defaults to 30 days and scales from one day to forever.</li>
        <li><strong>CJK full-text search &amp; OCR.</strong> SQLite FTS5 search handles Chinese, Japanese, and Korean, filters by type/app/date/collection, and searches text inside images locally.</li>
      </ul>
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <h3>Clean Organization</h3>
      <ul>
        <li><strong>Collections.</strong> Pin snippets you reuse. Collections stay intact when history is cleared or expires.</li>
        <li><strong>Locked collections.</strong> Hide sensitive collections until unlocked with Touch ID, Windows Hello, or your password.</li>
        <li><strong>Quick preview &amp; edit.</strong> Press <kbd>Space</kbd> to inspect any clip, edit text inline, or rotate an image.</li>
      </ul>
    </td>
    <td width="50%" valign="top">
      <h3>Flexible Layout &amp; Native Feel</h3>
      <ul>
        <li><strong>Horizontal &amp; vertical modes.</strong> Use a bottom horizontal strip or switch to vertical layout with <strong>Cards</strong>, <strong>Split</strong>, or <strong>Accordion</strong> styles.</li>
        <li><strong>System integration.</strong> Drag cards into other apps, use the macOS Share menu, or automate with macOS Shortcuts.</li>
        <li><strong>Native polish.</strong> GPU-rendered UI with Light/Dark appearance, English/Simplified Chinese, and custom shortcuts.</li>
      </ul>
    </td>
  </tr>
</table>

<table>
  <tr>
    <td width="50%" align="center" valign="top">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/settings-dark.png" />
        <img src="docs/images/settings-light.png" alt="HamClip General settings with live horizontal preview" />
      </picture>
      <p><sub>General settings with live horizontal preview</sub></p>
    </td>
    <td width="50%" align="center" valign="top">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/settings-layout-dark.png" />
        <img src="docs/images/settings-layout-light.png" alt="HamClip Layout settings with live vertical Split preview" />
      </picture>
      <p><sub>Layout settings with live cursor-side vertical preview</sub></p>
    </td>
  </tr>
</table>

## Install

### macOS 14 or later (TestFlight beta)

1. Install Apple's [TestFlight](https://apps.apple.com/app/testflight/id899247664) from the App Store.
2. Open the [HamClip beta](https://testflight.apple.com/join/SgCCxzg9) and click **Install**.
3. Copy anything, then press <kbd>⇧</kbd> <kbd>⌘</kbd> <kbd>V</kbd>.

The first time you paste a card, HamClip asks for macOS paste permission. Without it, picking a card copies it to your clipboard instead.

<details>
<summary>Where macOS keeps the paste permission</summary>

<br />

Open **System Settings** > **Privacy & Security**. The list name depends on your macOS version:

| macOS | Permission list |
| :--- | :--- |
| 14 to 26 | **Accessibility** |
| 27 | **Device Control and Data Access** |
| 27.3 and later | **System & App Protection Override** |

To always copy without auto-pasting, turn off **Paste Directly** in HamClip Settings.

</details>

### Windows 10 or 11

Coming soon. The Windows binary compiles with zero CGO, and awaits real-hardware QA. You can [build it from source](#build-from-source) today.

## Keyboard shortcuts

| Action | macOS | Windows |
| :--- | :--- | :--- |
| Show or hide panel \* | <kbd>⇧</kbd> <kbd>⌘</kbd> <kbd>V</kbd> | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>V</kbd> |
| Paste selected card | <kbd>Return</kbd> | <kbd>Enter</kbd> |
| Paste as plain text \* | <kbd>⇧</kbd> <kbd>Return</kbd> | <kbd>Shift</kbd> <kbd>Enter</kbd> |
| Quick paste first nine \* | <kbd>⌘</kbd> <kbd>1</kbd> .. <kbd>⌘</kbd> <kbd>9</kbd> | <kbd>Ctrl</kbd> <kbd>1</kbd> .. <kbd>Ctrl</kbd> <kbd>9</kbd> |
| Toggle paste queue \* | <kbd>⇧</kbd> <kbd>⌘</kbd> <kbd>C</kbd> | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>C</kbd> |
| Search | <kbd>⌘</kbd> <kbd>F</kbd> | <kbd>Ctrl</kbd> <kbd>F</kbd> |
| Preview | <kbd>Space</kbd> | <kbd>Space</kbd> |

<details>
<summary>Show all other shortcuts</summary>

<br />

| Action | macOS | Windows |
| :--- | :--- | :--- |
| Paste next queued clip | <kbd>⌘</kbd> <kbd>V</kbd> | <kbd>Ctrl</kbd> <kbd>V</kbd> |
| Paste entire queue | <kbd>⌃</kbd> <kbd>⌥</kbd> <kbd>⌘</kbd> <kbd>V</kbd> | <kbd>Ctrl</kbd> <kbd>Alt</kbd> <kbd>Shift</kbd> <kbd>V</kbd> |
| Copy without pasting | <kbd>⌘</kbd> <kbd>C</kbd> | <kbd>Ctrl</kbd> <kbd>C</kbd> |
| Previous / next collection \* | <kbd>⌘</kbd> <kbd>←</kbd> / <kbd>⌘</kbd> <kbd>→</kbd> | <kbd>Ctrl</kbd> <kbd>←</kbd> / <kbd>Ctrl</kbd> <kbd>→</kbd> |
| Extend selection | <kbd>⇧</kbd> <kbd>←</kbd> / <kbd>⇧</kbd> <kbd>→</kbd> | <kbd>Shift</kbd> <kbd>←</kbd> / <kbd>Shift</kbd> <kbd>→</kbd> |
| Edit clip | <kbd>⌘</kbd> <kbd>E</kbd> | <kbd>Ctrl</kbd> <kbd>E</kbd> |
| Rename clip | <kbd>⌘</kbd> <kbd>R</kbd> | <kbd>Ctrl</kbd> <kbd>R</kbd> |
| New text clip | <kbd>⌘</kbd> <kbd>N</kbd> | <kbd>Ctrl</kbd> <kbd>N</kbd> |
| Open link or file | <kbd>⌘</kbd> <kbd>O</kbd> | <kbd>Ctrl</kbd> <kbd>O</kbd> |
| Lock collections now | <kbd>⇧</kbd> <kbd>⌘</kbd> <kbd>L</kbd> | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>L</kbd> |
| Delete / undo | <kbd>Delete</kbd> / <kbd>⌘</kbd> <kbd>Z</kbd> | <kbd>Delete</kbd> / <kbd>Ctrl</kbd> <kbd>Z</kbd> |

</details>

<sub>\* Customizable in Settings. You can also bind a shortcut to pause or resume recording.</sub>

## Privacy

- **Local-only history.** No account, no telemetry, and no cloud upload.
- **Minimal network activity.** Link metadata previews and update checks can each be turned off. Official Website and Windows commercial builds contact Creem, the payment provider, only when activating or removing a device, with no license calls in daily use. Source builds and the Mac App Store edition never check a license online, and App Store or TestFlight builds leave updates to Apple.
- **Passwords skipped automatically.** Content marked confidential or transient by password managers is never stored, and you can ignore any app.
- **Hidden from screen sharing.** The panel stays out of screenshots and recordings unless you explicitly allow it.
- **On-device OCR.** Image text recognition runs locally using built-in macOS and Windows APIs.

> [!IMPORTANT]
> History is stored in an unencrypted SQLite database. Locking a collection hides it from the panel, search, and Shortcuts, but any process that can read the database file can read its rows. Signed builds on macOS 15+ keep the database inside an App Group container protected from other apps; unsigned builds, macOS 14, and Windows do not have this OS-level container protection.

## Build from source

Requires [Go](https://go.dev/dl/) 1.27.3 or later. Personal source builds need **no C compiler, no Apple Developer account, and no paid signing certificate**.

### macOS

```bash
git clone https://github.com/DeepenLau/HamClip.git
cd HamClip
./scripts/release-macos.sh --unsigned
codesign --force --deep --sign - dist/macos/HamClip.app
open dist/macos
```

Drag `HamClip.app` into `/Applications` and open it. The ad-hoc `codesign` command lets Apple Silicon Macs launch the unsigned universal binary. Because macOS ties paste permission to the app signature, you need to re-grant it after each unsigned rebuild. macOS Shortcuts actions require full Xcode; without Xcode, the script warns and skips them.

To run directly without packaging an `.app`:

```bash
CGO_ENABLED=0 go run ./cmd/hamclip
```

### Windows

```powershell
git clone https://github.com/DeepenLau/HamClip.git
cd HamClip
$env:CGO_ENABLED = "0"
go build -ldflags "-H=windowsgui" -o HamClip.exe ./cmd/hamclip
.\HamClip.exe
```

> Redistributing modified binaries to others requires complying with GPLv3 in [LICENSE](LICENSE) and replacing the app name, bundle ID, icon, and signing certificates per [TRADEMARKS.md](TRADEMARKS.md).

## Architecture & development

HamClip is written in pure Go (`CGO_ENABLED=0`), rendered on the GPU with [MyGo](https://github.com/egoist/mygo), and backed by [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) with FTS5.

```bash
export CGO_ENABLED=0
go run ./cmd/hamclip                               # Run from source
go test ./...                                      # Run unit tests
go vet ./...                                       # Static analysis
GOOS=windows go build -o /dev/null ./cmd/hamclip   # Verify Windows cross-compile
```

Only one copy of HamClip runs at a time, so quit any installed instance first. Set `HAMCLIP_DATA_DIR` to a temporary folder to test without touching your real history.

<details>
<summary>Repository layout</summary>

<br />

| Path | Responsibility |
| :--- | :--- |
| `cmd/hamclip` | Community entry point (runs unrestricted) |
| `pkg/hamclip` | Neutral extension facade (`Options` and capability hooks; zero-value defaults run unrestricted) |
| `internal/domain` | Core domain models, classifier, and panel state logic (zero UI dependency) |
| `internal/storage` | SQLite WAL store, CJK FTS5 index, and blob store (zero UI dependency) |
| `internal/app` | Clipboard capture, paste service, link previews, OCR, and settings |
| `internal/platform` | Thin macOS and Windows OS adapters |
| `internal/ui` | GPU panel, layouts, settings, onboarding, and localization |
| `packaging` | macOS entitlements, icons, and Shortcuts Swift library |
| `scripts` | Build, release, local install, and benchmark scripts |
| `website` | Product website at `hamclip.deepen.dev` |

See the [technical design doc](docs/tech-design-p0.md) (in Chinese) for schema and architecture details.

</details>

## Roadmap

- First stable macOS release
- Real-hardware Windows 10/11 verification
- Optional Mac-to-Mac sync through your own iCloud (off by default)
- Future iOS companion app (Windows stays single-device with no sync)

## Contributing & security

- Read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request. External pull requests require agreeing to the Contributor License Agreement (CLA).
- Report security issues privately via [GitHub Security Advisories](https://github.com/DeepenLau/HamClip/security/advisories/new) instead of opening a public issue.

## License & trademarks

- **Source code:** [GNU GPLv3 + Commercial Dual License](LICENSE)
- **Brand name & original artwork:** [TRADEMARKS.md](TRADEMARKS.md)
