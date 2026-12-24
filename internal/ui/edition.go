//go:build !appstore

package ui

// storeEdition is set in the build for the Mac App Store, which updates the
// app itself and keeps it in a sandbox.
const storeEdition = false
