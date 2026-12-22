package app

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/DeepenLau/OpenPaste/internal/domain"
)

func encodeTestPNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func TestGenerateThumbnailJPEG(t *testing.T) {
	t.Run("landscape PNG downscales proportionally", func(t *testing.T) {
		img := image.NewNRGBA(image.Rect(0, 0, 1200, 600))
		for y := 0; y < 600; y++ {
			for x := 0; x < 1200; x++ {
				img.SetNRGBA(x, y, color.NRGBA{R: 30, G: 144, B: 255, A: 255})
			}
		}
		jpg, w, h, fmtLabel, ok := GenerateThumbnailJPEG(encodeTestPNG(t, img), 480)
		if !ok {
			t.Fatal("expected ok=true")
		}
		if w != 1200 || h != 600 {
			t.Errorf("orig size = %dx%d, want 1200x600", w, h)
		}
		if fmtLabel != "PNG" {
			t.Errorf("formatLabel = %q, want PNG", fmtLabel)
		}
		cfg, decFmt, err := image.DecodeConfig(bytes.NewReader(jpg))
		if err != nil {
			t.Fatalf("DecodeConfig(thumb): %v", err)
		}
		if decFmt != "jpeg" {
			t.Errorf("thumb format = %q, want jpeg", decFmt)
		}
		if cfg.Width != 480 || cfg.Height != 240 {
			t.Errorf("thumb size = %dx%d, want 480x240", cfg.Width, cfg.Height)
		}
	})

	t.Run("portrait JPEG downscales proportionally", func(t *testing.T) {
		img := image.NewRGBA(image.Rect(0, 0, 500, 1000))
		var srcBuf bytes.Buffer
		if err := jpeg.Encode(&srcBuf, img, &jpeg.Options{Quality: 90}); err != nil {
			t.Fatalf("jpeg.Encode: %v", err)
		}
		jpg, w, h, fmtLabel, ok := GenerateThumbnailJPEG(srcBuf.Bytes(), 480)
		if !ok {
			t.Fatal("expected ok=true")
		}
		if w != 500 || h != 1000 || fmtLabel != "JPEG" {
			t.Errorf("got (%dx%d, %q), want (500x1000, JPEG)", w, h, fmtLabel)
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(jpg))
		if err != nil {
			t.Fatalf("DecodeConfig: %v", err)
		}
		if cfg.Width != 240 || cfg.Height != 480 {
			t.Errorf("thumb size = %dx%d, want 240x480", cfg.Width, cfg.Height)
		}
	})

	t.Run("small GIF keeps original size", func(t *testing.T) {
		pal := color.Palette{color.RGBA{R: 255, G: 0, B: 0, A: 255}}
		palImg := image.NewPaletted(image.Rect(0, 0, 120, 80), pal)
		var srcBuf bytes.Buffer
		if err := gif.Encode(&srcBuf, palImg, nil); err != nil {
			t.Fatalf("gif.Encode: %v", err)
		}
		jpg, w, h, fmtLabel, ok := GenerateThumbnailJPEG(srcBuf.Bytes(), 480)
		if !ok {
			t.Fatal("expected ok=true")
		}
		if w != 120 || h != 80 || fmtLabel != "GIF" {
			t.Errorf("got (%dx%d, %q), want (120x80, GIF)", w, h, fmtLabel)
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(jpg))
		if err != nil {
			t.Fatalf("DecodeConfig: %v", err)
		}
		if cfg.Width != 120 || cfg.Height != 80 {
			t.Errorf("small image should not upscale: got %dx%d", cfg.Width, cfg.Height)
		}
	})

	t.Run("invalid bytes fail cleanly", func(t *testing.T) {
		if _, _, _, _, ok := GenerateThumbnailJPEG(nil, 480); ok {
			t.Error("expected ok=false for nil")
		}
		if _, _, _, _, ok := GenerateThumbnailJPEG([]byte("not an image"), 480); ok {
			t.Error("expected ok=false for invalid bytes")
		}
	})
}

func TestExtractAccentHex(t *testing.T) {
	t.Run("extracts dominant saturated color ignoring transparent and white pixels", func(t *testing.T) {
		img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
		for y := 8; y < 56; y++ {
			for x := 8; x < 56; x++ {
				img.SetNRGBA(x, y, color.NRGBA{R: 249, G: 115, B: 22, A: 255})
			}
		}
		for y := 24; y < 40; y++ {
			for x := 24; x < 40; x++ {
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
		got := ExtractAccentHex(encodeTestPNG(t, img))
		if _, err := domain.ParseColorHex(string(got)); err != nil {
			t.Fatalf("invalid ColorHex %q: %v", got, err)
		}
		r, g, b := parseRGBHex(got)
		if r < 200 || g < 70 || g > 160 || b > 80 {
			t.Errorf("expected orange accent near #F97316, got %s (r=%d g=%d b=%d)", got, r, g, b)
		}
	})

	t.Run("monochrome icon falls back to default accent", func(t *testing.T) {
		img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
		for y := 0; y < 32; y++ {
			for x := 0; x < 32; x++ {
				v := uint8((x + y) * 4)
				img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
			}
		}
		if got := ExtractAccentHex(encodeTestPNG(t, img)); got != DefaultAccentHex {
			t.Errorf("monochrome icon accent = %q, want %q", got, DefaultAccentHex)
		}
	})

	t.Run("empty or corrupt input falls back to default accent", func(t *testing.T) {
		if got := ExtractAccentHex(nil); got != DefaultAccentHex {
			t.Errorf("nil accent = %q, want %q", got, DefaultAccentHex)
		}
		if got := ExtractAccentHex([]byte("corrupt")); got != DefaultAccentHex {
			t.Errorf("corrupt accent = %q, want %q", got, DefaultAccentHex)
		}
	})
}

func TestReadableTextColorHex(t *testing.T) {
	cases := []struct {
		bg   domain.ColorHex
		want domain.ColorHex
	}{
		{"#000000", LightTextHex},
		{"#111827", LightTextHex},
		{"#1E3A8A", LightTextHex},
		{"#991B1B", LightTextHex},
		{"#FFFFFF", DarkTextHex},
		{"#F3F4F6", DarkTextHex},
		{"#FACC15", DarkTextHex},
		{"#A7F3D0", DarkTextHex},
	}
	for _, tc := range cases {
		if got := ReadableTextColorHex(tc.bg); got != tc.want {
			t.Errorf("ReadableTextColorHex(%q) = %q, want %q", tc.bg, got, tc.want)
		}
	}
	got := ReadableTextColorHex("not-a-hex")
	if got != LightTextHex && got != DarkTextHex {
		t.Errorf("unexpected fallback text color: %q", got)
	}
}
