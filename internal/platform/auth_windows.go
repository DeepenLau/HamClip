//go:build windows

package platform

import (
	"context"
	"strings"
)

const authScript = `
[Console]::InputEncoding = New-Object System.Text.UTF8Encoding $false
$verifier = [Windows.Security.Credentials.UI.UserConsentVerifier, Windows.Security.Credentials.UI, ContentType = WindowsRuntime]
$availability = Await ($verifier::CheckAvailabilityAsync()) ([Windows.Security.Credentials.UI.UserConsentVerifierAvailability])
if ($availability -ne 'Available') { exit 3 }
$reason = [Console]::In.ReadToEnd()
$answer = Await ($verifier::RequestVerificationAsync($reason)) ([Windows.Security.Credentials.UI.UserConsentVerificationResult])
[Console]::Write($answer)
`

// Authenticate asks Windows Hello to make sure that the user is at the
// computer. It returns ErrUnsupported when Windows Hello is not set up.
func Authenticate(ctx context.Context, reason string) error {
	answer, err := runWinRT(ctx, authScript, []byte(reason))
	if err != nil {
		return err
	}
	if strings.TrimSpace(answer) != "Verified" {
		return ErrAuthRefused
	}
	return nil
}
