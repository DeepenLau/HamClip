# Contributing to HamClip

Thank you for your interest in contributing to HamClip. Bug reports, focused pull requests, and real-world Windows testing feedback are welcome.

For larger changes, open an [issue](https://github.com/DeepenLau/HamClip/issues) first to align on the design before writing code.

## Local checks before opening a pull request

Run the following checks from the repository root with cgo disabled:

```bash
export CGO_ENABLED=0
go test ./...
go vet ./...
GOOS=windows go build -o /dev/null ./cmd/hamclip
```

If you changed files under `website/`, also run the layout check:

```bash
python3 website/scripts/check-overlap.py
```

## Engineering guardrails

1. **Zero cgo.** Keep all Go packages compiling with `CGO_ENABLED=0`.
2. **Strict module boundaries.** `internal/domain` and `internal/storage` must never import `github.com/egoist/mygo/ui`.
3. **Neutral public core.** Keep `pkg/hamclip` and `internal/` free of licensing, payment, or storefront logic. Building `./cmd/hamclip` from source must always run unrestricted.
4. **Bilingual UI.** Add both English (`en`) and Simplified Chinese (`zh-Hans`) strings in `internal/ui/i18n/i18n.go` for any user-visible text, and verify `go test ./internal/ui/i18n`.
5. **Original assets and zero secrets.** Submit only original code, icons, and sounds. Never commit certificates, `.p8` keys, `.env` files, or API keys.
6. **Respect trademarks.** Follow [TRADEMARKS.md](TRADEMARKS.md).

## Contributor License Agreement (CLA)

HamClip is dual-licensed under the GNU General Public License v3.0 (GPL-3.0-or-later) and a separate commercial license used for official prebuilt distributions (including the signed installers on `hamclip.deepen.dev` / GitHub Releases and the Mac App Store edition). See [LICENSE](LICENSE).

Because official commercial distributions ship code from this repository alongside closed commercial packaging, **every external contributor must accept this Contributor License Agreement before a pull request can be merged**. Pull requests without CLA acceptance will not be merged.

### Terms of the CLA

By submitting a pull request or patch to this repository and posting the sign-off statement below (or completing the repository's CLA Assistant check when enabled), you agree to the following terms for all past, present, and future contributions you submit to HamClip:

1. **Copyright License.** You retain copyright ownership of your contributions. You grant the HamClip project author (deepen) a perpetual, worldwide, non-exclusive, no-charge, royalty-free, irrevocable copyright license to reproduce, prepare derivative works of, publicly display, publicly perform, sublicense, and distribute your contributions and such derivative works under both open-source licenses (including GPLv3 or later) and commercial licenses (including official website, GitHub Releases, and Mac App Store distributions).
2. **Patent License.** You grant the HamClip project author and recipients of software distributed by the project a perpetual, worldwide, non-exclusive, no-charge, royalty-free, irrevocable patent license to make, have made, use, offer to sell, sell, import, and otherwise transfer the work where such license applies only to those patent claims licensable by you that are necessarily infringed by your contribution alone or by combination of your contribution with the project.
3. **Authority to Contribute.** You represent that each contribution is your original creation, or that you have sufficient rights and authorization from your employer or rights holder to grant the licenses above.
4. **No Obligation.** You understand that the decision to include your contribution rests solely with the project maintainer.

### How to sign

When opening your first pull request, either complete the automated CLA check if enabled on the repository or add the following exact line as a comment on the pull request:

```text
I have read and agree to the HamClip Contributor License Agreement in CONTRIBUTING.md.
```

## Security issues

Do not open a public issue for a security vulnerability. Report it privately through [GitHub Security Advisories](https://github.com/DeepenLau/HamClip/security/advisories/new) or email `support@deepen.dev`.
