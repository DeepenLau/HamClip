# Cross-platform zero-CGO build

Cross-platform zero-CGO build verifies that OpenPaste's pure-Go domain logic passes all unit tests, passes `go vet`, and compiles cleanly for both macOS and Windows `amd64` with `CGO_ENABLED=0`.

## Sub-features

- `build-domain-isolation` confirms `internal/domain` has zero UI or framework imports.
- `build-unit-tests` runs uncached Go tests across all packages with `CGO_ENABLED=0`.
- `build-windows-cross` cross-compiles the entire module for `GOOS=windows GOARCH=amd64` without a C compiler.

## How to get to it (user POV)

- Developers and CI run Go test, vet, and cross-build commands from the repository root before committing or cutting a release.

## Driving it with control-openpaste

Preconditions:

- Working directory is the folder that contains `go.mod`.
- Go toolchain `go1.27.4` (or `>= 1.27.3`) is available locally.

- **Verify domain import boundary.** Run `GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go list -f '{{.Imports}}' ./internal/domain`. Output contains only Go standard library packages (currently `[]`) and zero `github.com/egoist/mygo` imports.
- **Run uncached unit tests and vet.** Run `GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go test -count=1 -v ./... && GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go vet ./...`. All tests pass with exit code `0` and `go vet` emits no diagnostics.
- **Cross-compile for Windows.** Run `GOTOOLCHAIN=go1.27.4 GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./...`. Command exits `0` with no errors.
- **Verify release-tag build.** Run `GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go build -tags mygo_noinspector ./...`. Command exits `0`, proving the production build compiles cleanly without the automation inspector.

## Gotchas

- Without `GOTOOLCHAIN=go1.27.4` on a host whose default `go` is `< 1.27.3`, Go may attempt to download a newer toolchain (`go1.27.5+`) over the network and stall on slow links. Pin `GOTOOLCHAIN=go1.27.4` when cached locally.
- Always pass `-count=1` to `go test` when producing final verification proof so cached test results are never mistaken for fresh runs.
