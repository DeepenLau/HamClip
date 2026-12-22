# OpenPaste

Open-source cross-platform desktop clipboard manager (macOS and Windows).

## Highlights (Planned)

- **Fast cross-platform native UI**: Built in pure Go (`CGO_ENABLED=0`) with [MyGo](https://github.com/egoist/mygo) (`package ui` GPU renderer on Metal and Direct3D 11), targeting macOS 14+ and Windows 10/11.
- **Bottom card strip**: Summon with `⇧⌘V` (`Ctrl+Shift+V` on Windows) without stealing focus from the active app, browse horizontally, and paste directly back to the cursor.
- **Fast local search**: Local SQLite (`modernc.org/sqlite`) + CJK-aware FTS5 full-text search with filters by content type, source app, date, and Pinboard.
- **Pinboards**: Permanently organize frequently used snippets, links, images, files, and colors.
- **Privacy-first and offline-ready**: Local-only storage, respects `nspasteboard.org` (macOS) and Windows clipboard privacy markers, app ignore list, screen-sharing content protection, zero telemetry.
- **Direct distribution**: Signed and notarized macOS DMG and Windows installer via GitHub Releases with built-in signed auto-updates.

## Documentation

- [P0 Technical Design](docs/tech-design-p0.md)

## Status

Currently in planning / pre-M0 development. The repository will be made public once P0 is complete.

## License

[MIT](LICENSE)
