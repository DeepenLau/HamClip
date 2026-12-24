//go:build e2e

package ui

import (
	"context"
	"os"

	"github.com/DeepenLau/OpenPaste/internal/platform"
)

// OPENPASTE_TEST_AUTH answers for the user in test builds: "yes" or "no".
func init() {
	switch os.Getenv("OPENPASTE_TEST_AUTH") {
	case "yes":
		askSystem = func(context.Context, string) error { return nil }
	case "no":
		askSystem = func(context.Context, string) error { return platform.ErrAuthRefused }
	}
}
