//go:build windows

package platform

import (
	"context"
	"strings"
)

const ocrScript = `
$null = [Windows.Media.Ocr.OcrEngine, Windows.Foundation, ContentType = WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapDecoder, Windows.Graphics, ContentType = WindowsRuntime]
$null = [Windows.Graphics.Imaging.SoftwareBitmap, Windows.Graphics, ContentType = WindowsRuntime]
$engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromUserProfileLanguages()
if ($null -eq $engine) { exit 3 }
$bytes = New-Object System.IO.MemoryStream
[Console]::OpenStandardInput().CopyTo($bytes)
$bytes.Position = 0
$stream = [System.IO.WindowsRuntimeStreamExtensions]::AsRandomAccessStream($bytes)
$decoder = Await ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($stream)) ([Windows.Graphics.Imaging.BitmapDecoder])
$bitmap = Await ($decoder.GetSoftwareBitmapAsync()) ([Windows.Graphics.Imaging.SoftwareBitmap])
$found = Await ($engine.RecognizeAsync($bitmap)) ([Windows.Media.Ocr.OcrResult])
foreach ($line in $found.Lines) { [Console]::WriteLine($line.Text) }
`

// RecognizeText reads the text in an encoded image on this computer, a line
// for each line of the image, in the languages Windows is set up for.
func RecognizeText(ctx context.Context, image []byte) (string, error) {
	out, err := runWinRT(ctx, ocrScript, image)
	if err != nil {
		return "", err
	}
	return joinCJK(strings.ReplaceAll(out, "\r\n", "\n")), nil
}
