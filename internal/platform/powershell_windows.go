//go:build windows

package platform

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// powerShellUnsupported is what a script exits with when this computer lacks
// the feature it needs.
const powerShellUnsupported = 3

// winRTPrelude lets a script await Windows Runtime calls.
const winRTPrelude = `
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$asTask = [System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
  $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and
  $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`" + `1'
} | Select-Object -First 1
function Await($operation, [Type]$result) {
  $task = $asTask.MakeGenericMethod($result).Invoke($null, @($operation))
  $task.GetAwaiter().GetResult()
}
`

// runWinRT runs a script in the PowerShell that comes with Windows, without a
// window, and returns what it writes.
func runWinRT(ctx context.Context, script string, input []byte) (string, error) {
	cmd := exec.CommandContext(ctx, "powershell.exe",
		"-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-EncodedCommand", encodePowerShell(winRTPrelude+script))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Stdin = bytes.NewReader(input)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var exit *exec.ExitError
	switch {
	case errors.Is(err, exec.ErrNotFound), errors.As(err, &exit) && exit.ExitCode() == powerShellUnsupported:
		return "", ErrUnsupported
	case err != nil:
		return "", fmt.Errorf("platform: powershell: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

func encodePowerShell(script string) string {
	units := utf16.Encode([]rune(script))
	raw := make([]byte, 0, len(units)*2)
	for _, unit := range units {
		raw = binary.LittleEndian.AppendUint16(raw, unit)
	}
	return base64.StdEncoding.EncodeToString(raw)
}
