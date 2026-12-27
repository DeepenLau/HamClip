package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DeepenLau/HamClip/internal/app"
	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/storage"
	mygoui "github.com/egoist/mygo/ui"
)

// TestWriteReadmeScreenshots regenerates the 2x Retina screenshots under docs/images
// when HAMCLIP_README_SHOTS is set to a target directory.
func TestWriteReadmeScreenshots(t *testing.T) {
	dir := os.Getenv("HAMCLIP_README_SHOTS")
	if dir == "" {
		t.Skip("set HAMCLIP_README_SHOTS to render README screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}

	scratch := t.TempDir()
	blobs := storage.NewBlobStore(scratch)
	bitmaps := NewBitmapCache(DefaultBitmapCacheBytes)

	photoBytes := renderLayeredMountainPhoto(960, 640)
	photoHash, err := blobs.PutBlob(photoBytes)
	if err != nil {
		t.Fatalf("PutBlob(photo): %v", err)
	}

	writeIcon := func(name string, bg color.RGBA, glyph string) string {
		path := filepath.Join(scratch, "icon-"+name+".png")
		if err := os.WriteFile(path, renderBadgeIcon(64, bg, glyph), 0o644); err != nil {
			t.Fatalf("write icon %s: %v", name, err)
		}
		return path
	}

	chat := &domain.SourceApp{
		AppID:       "example.chat",
		DisplayName: "Chat",
		AccentHex:   "#C2185B",
		IconPath:    writeIcon("chat", color.RGBA{0xC2, 0x18, 0x5B, 0xFF}, "chat"),
	}
	editor := &domain.SourceApp{
		AppID:       "example.editor",
		DisplayName: "Editor",
		AccentHex:   "#6366F1",
		IconPath:    writeIcon("editor", color.RGBA{0x63, 0x66, 0xF1, 0xFF}, "code"),
	}
	photos := &domain.SourceApp{
		AppID:       "example.photos",
		DisplayName: "Photos",
		AccentHex:   "#10B981",
		IconPath:    writeIcon("photos", color.RGBA{0x10, 0xB9, 0x81, 0xFF}, "photo"),
	}
	browser := &domain.SourceApp{
		AppID:       "example.browser",
		DisplayName: "Browser",
		AccentHex:   "#2563EB",
		IconPath:    writeIcon("browser", color.RGBA{0x25, 0x63, 0xEB, 0xFF}, "globe"),
	}
	palette := &domain.SourceApp{
		AppID:       "example.color",
		DisplayName: "Color",
		AccentHex:   "#2563EB",
		IconPath:    writeIcon("color", color.RGBA{0x1D, 0x4E, 0xD8, 0xFF}, "swatch"),
	}
	terminal := &domain.SourceApp{
		AppID:       "example.terminal",
		DisplayName: "Terminal",
		AccentHex:   "#3B49DF",
		IconPath:    writeIcon("terminal", color.RGBA{0x3B, 0x49, 0xDF, 0xFF}, "term"),
	}
	finder := &domain.SourceApp{
		AppID:       "example.finder",
		DisplayName: "Finder",
		AccentHex:   "#0EA5E9",
		IconPath:    writeIcon("finder", color.RGBA{0x0E, 0xA5, 0xE9, 0xFF}, "file"),
	}

	nowMs := time.Date(2026, 12, 27, 14, 50, 0, 0, time.UTC).UnixMilli()
	items := []domain.ClipCardSummary{
		{
			ID:          "readme-text",
			Kind:        domain.KindText,
			PreviewText: "Please confirm the plan by Friday 18:00, then I will let the team know.",
			Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 71, LineCount: 1}},
			SourceApp:   chat,
			UpdatedAtMs: nowMs - 60_000,
		},
		{
			ID:   "readme-code",
			Kind: domain.KindText,
			PreviewText: "func (r *PanelReducer) Select(i int) {\n" +
				"  if i < 0 || i >= len(r.Items) {\n    return\n  }\n" +
				"  r.Focused = i\n}",
			Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 101, LineCount: 6}},
			SourceApp:   editor,
			UpdatedAtMs: nowMs - 4*60_000,
		},
		{
			ID:          "readme-image",
			Kind:        domain.KindImage,
			ContentHash: photoHash,
			PreviewText: "960 x 640",
			Metadata: domain.ClipMetadata{Image: &domain.ImageMeta{
				PixelWidth:  960,
				PixelHeight: 640,
				ByteSize:    len(photoBytes),
				FormatLabel: "PNG",
			}},
			SourceApp:   photos,
			UpdatedAtMs: nowMs - 9*60_000,
		},
		{
			ID:          "readme-link",
			Kind:        domain.KindLink,
			PreviewText: "https://sqlite.org/fts5.html",
			Metadata: domain.ClipMetadata{Link: &domain.LinkMeta{
				URL:       "https://sqlite.org/fts5.html",
				Host:      "sqlite.org",
				PageTitle: "SQLite FTS5 Extension",
			}},
			SourceApp:   browser,
			UpdatedAtMs: nowMs - 22*60_000,
		},
		{
			ID:          "readme-color",
			Kind:        domain.KindColor,
			PreviewText: "#12B981",
			Metadata: domain.ClipMetadata{Color: &domain.ColorMeta{
				Hex:   "#12B981",
				Red:   18.0 / 255,
				Green: 185.0 / 255,
				Blue:  129.0 / 255,
				Alpha: 1,
			}},
			SourceApp:   palette,
			UpdatedAtMs: nowMs - 47*60_000,
		},
		{
			ID:          "readme-term",
			Kind:        domain.KindText,
			PreviewText: "git log --oneline main..HEAD",
			Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 28, LineCount: 1}},
			SourceApp:   terminal,
			UpdatedAtMs: nowMs - 65*60_000,
		},
		{
			ID:          "readme-file",
			Kind:        domain.KindFile,
			PreviewText: "/Users/someone/Documents/release-notes.pdf",
			Metadata: domain.ClipMetadata{File: &domain.FileMeta{
				Paths:       []string{"/Users/someone/Documents/release-notes.pdf", "/Users/someone/Documents/checklist.md"},
				PrimaryName: "release-notes.pdf",
				TotalBytes:  1_258_291,
			}},
			SourceApp:   finder,
			UpdatedAtMs: nowMs - 26*60*60_000,
		},
	}

	horizontalPinboards := []domain.Pinboard{
		{ID: "pb-replies", Name: "Replies", ColorHex: "#10B981"},
		{ID: "pb-commands", Name: "Commands", ColorHex: "#2563EB"},
		{ID: "pb-colors", Name: "Colors", ColorHex: "#F59E0B"},
	}
	compactPinboards := []domain.Pinboard{
		{ID: "pb-replies", Name: "Replies", ColorHex: "#10B981"},
		{ID: "pb-colors", Name: "Colors", ColorHex: "#F59E0B"},
	}
	accordionPinboards := []domain.Pinboard{
		{ID: "pb-replies", Name: "Replies", ColorHex: "#10B981"},
		{ID: "pb-work", Name: "Work", ColorHex: "#F59E0B"},
	}

	writePNG := func(name string, tester *mygoui.Tester) {
		path := filepath.Join(dir, name)
		f, err := os.Create(path)
		if err != nil {
			t.Fatalf("create %s: %v", path, err)
		}
		if err := png.Encode(f, tester.Image()); err != nil {
			f.Close()
			t.Fatalf("encode %s: %v", path, err)
		}
		if err := f.Close(); err != nil {
			t.Fatalf("close %s: %v", path, err)
		}
		t.Logf("wrote %s (%dx%d)", path, tester.Image().Bounds().Dx(), tester.Image().Bounds().Dy())
	}

	renderPanelShot := func(
		filename string,
		width, height int,
		dark bool,
		layout app.PanelLayout,
		vStyle app.VerticalPanelStyle,
		pinboards []domain.Pinboard,
		focusIdx int,
	) {
		state := domain.NewPanelState()
		state.Visible = true
		state.Pinboards = pinboards
		state, _ = domain.ReducePanel(state, domain.ActionItemsLoaded{Items: items}, domain.PanelConfig{}, nowMs)
		if focusIdx > 0 {
			state, _ = domain.ReducePanel(state, domain.ActionSelectIndex{Index: focusIdx}, domain.PanelConfig{}, nowMs)
		}
		settings := app.DefaultSettings()
		settings.PanelLayout = layout
		settings.VerticalStyle = vStyle
		var uiState panelUIState
		var moreOpen bool

		tester := mygoui.NewTester(func(c *mygoui.Context) {
			renderPanelView(c, state, panelViewHooks{
				Blobs:                 blobs,
				Bitmaps:               bitmaps,
				Settings:              settings,
				UIState:               &uiState,
				NowMs:                 nowMs,
				MoreMenuOpen:          &moreOpen,
				OnToggleLayout:        func() {},
				OnSelectVerticalStyle: func(app.VerticalPanelStyle) {},
				OnAction:              func(domain.PanelAction) {},
			})
		}, width, height)
		tester.SetScale(2)
		tester.SetDark(dark)
		tester.Advance(900 * time.Millisecond)
		writePNG(filename, tester)
	}

	for _, mode := range []struct {
		suffix string
		dark   bool
	}{
		{"light", false},
		{"dark", true},
	} {
		renderPanelShot(
			"panel-"+mode.suffix+".png",
			1440, 340,
			mode.dark,
			app.PanelLayoutHorizontal,
			app.VerticalStyleCards,
			horizontalPinboards,
			0,
		)

		renderPanelShot(
			"panel-vertical-cards-"+mode.suffix+".png",
			domain.DefaultVerticalPanelWidth, domain.DefaultVerticalPanelHeight,
			mode.dark,
			app.PanelLayoutVertical,
			app.VerticalStyleCards,
			compactPinboards,
			0,
		)

		splitSpec := domain.PanelModeVerticalSplit.Spec()
		renderPanelShot(
			"panel-vertical-split-"+mode.suffix+".png",
			splitSpec.DefaultWidth, splitSpec.DefaultHeight,
			mode.dark,
			app.PanelLayoutVertical,
			app.VerticalStyleSplit,
			compactPinboards,
			2, // Focus the sunset image in Split mode so the right preview shines
		)

		accSpec := domain.PanelModeVerticalAccordion.Spec()
		renderPanelShot(
			"panel-vertical-accordion-"+mode.suffix+".png",
			accSpec.DefaultWidth, accSpec.DefaultHeight,
			mode.dark,
			app.PanelLayoutVertical,
			app.VerticalStyleAccordion,
			accordionPinboards,
			1, // Focus the code snippet in Accordion mode
		)

		swGeneral := openSettingsWindow(t, func(s *app.Settings) {
			if mode.dark {
				s.Appearance = app.AppearanceDark
			} else {
				s.Appearance = app.AppearanceLight
			}
		})
		swGeneral.SetScale(2)
		swGeneral.Advance(900 * time.Millisecond)
		writePNG("settings-"+mode.suffix+".png", swGeneral.Tester)

		swLayout := openSettingsWindow(t, func(s *app.Settings) {
			if mode.dark {
				s.Appearance = app.AppearanceDark
			} else {
				s.Appearance = app.AppearanceLight
			}
			s.PanelLayout = app.PanelLayoutVertical
			s.VerticalStyle = app.VerticalStyleSplit
		})
		swLayout.SetScale(2)
		swLayout.click("Layout", "Vertical Style: Split")
		swLayout.Advance(900 * time.Millisecond)
		writePNG("settings-layout-"+mode.suffix+".png", swLayout.Tester)
	}
}

func renderLayeredMountainPhoto(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	skyTop := color.RGBA{0xF6, 0xD2, 0xB8, 0xFF}
	skyBot := color.RGBA{0xEA, 0xB8, 0x9E, 0xFF}
	sunCenterX, sunCenterY, sunR := float64(w)*0.68, float64(h)*0.27, float64(h)*0.11

	layers := []struct {
		baseY float64
		amp1  float64
		freq1 float64
		ph1   float64
		amp2  float64
		freq2 float64
		ph2   float64
		col   color.RGBA
	}{
		{0.53, 0.08, 1.35, 0.4, 0.03, 3.1, 1.2, color.RGBA{0xBA, 0xA2, 0xB2, 0xFF}},
		{0.64, 0.09, 1.15, 2.3, 0.035, 2.8, 0.5, color.RGBA{0x8E, 0x84, 0xA8, 0xFF}},
		{0.76, 0.075, 1.50, 4.1, 0.025, 3.6, 2.0, color.RGBA{0x64, 0x6A, 0x98, 0xFF}},
		{0.87, 0.055, 1.25, 1.1, 0.02, 4.2, 3.4, color.RGBA{0x42, 0x4E, 0x7A, 0xFF}},
	}

	for y := 0; y < h; y++ {
		ty := float64(y) / float64(h)
		c := lerpRGBA(skyTop, skyBot, ty)
		for x := 0; x < w; x++ {
			px := c
			dx := float64(x) - sunCenterX
			dy := float64(y) - sunCenterY
			dist := math.Hypot(dx, dy)
			if dist < sunR {
				px = color.RGBA{0xFE, 0xF3, 0xD8, 0xFF}
			} else if dist < sunR*1.65 {
				glow := 1 - (dist-sunR)/(sunR*0.65)
				px = lerpRGBA(px, color.RGBA{0xFD, 0xE6, 0xC4, 0xFF}, glow*glow*0.45)
			}
			tx := float64(x) / float64(w)
			for _, l := range layers {
				ridge := l.baseY +
					l.amp1*math.Sin(tx*math.Pi*2*l.freq1+l.ph1) +
					l.amp2*math.Cos(tx*math.Pi*2*l.freq2+l.ph2)
				if ty >= ridge {
					px = l.col
				}
			}
			img.SetRGBA(x, y, px)
		}
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func renderBadgeIcon(size int, bg color.RGBA, glyph string) []byte {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	r := float64(size) * 0.24
	w, h := float64(size), float64(size)
	white := color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			if insideRoundedRect(fx, fy, w, h, r) {
				img.SetRGBA(x, y, bg)
			}
		}
	}

	fillRect := func(x0, y0, x1, y1 float64) {
		for y := int(y0 * h); y < int(y1*h); y++ {
			for x := int(x0 * w); x < int(x1*w); x++ {
				if x >= 0 && x < size && y >= 0 && y < size {
					img.SetRGBA(x, y, white)
				}
			}
		}
	}
	fillCircle := func(cx, cy, cr float64) {
		for y := 0; y < size; y++ {
			for x := 0; x < size; x++ {
				if math.Hypot(float64(x)+0.5-cx*w, float64(y)+0.5-cy*h) <= cr*w {
					img.SetRGBA(x, y, white)
				}
			}
		}
	}

	switch glyph {
	case "chat":
		fillRect(0.24, 0.27, 0.76, 0.62)
		fillRect(0.32, 0.62, 0.44, 0.73)
	case "code":
		fillRect(0.24, 0.34, 0.34, 0.66)
		fillRect(0.66, 0.34, 0.76, 0.66)
		fillRect(0.45, 0.28, 0.55, 0.72)
	case "photo":
		fillCircle(0.36, 0.36, 0.08)
		for y := int(0.46 * h); y < int(0.74*h); y++ {
			ty := (float64(y) - 0.46*h) / (0.28 * h)
			span := int(ty * 0.24 * w)
			cx := int(0.56 * w)
			for x := cx - span; x <= cx+span; x++ {
				if x >= int(0.22*w) && x < int(0.80*w) {
					img.SetRGBA(x, y, white)
				}
			}
		}
	case "globe":
		for y := 0; y < size; y++ {
			for x := 0; x < size; x++ {
				d := math.Hypot(float64(x)+0.5-0.5*w, float64(y)+0.5-0.5*h)
				if d <= 0.28*w && d >= 0.21*w {
					img.SetRGBA(x, y, white)
				}
			}
		}
		fillRect(0.24, 0.47, 0.76, 0.53)
		fillRect(0.47, 0.24, 0.53, 0.76)
	case "swatch":
		fillCircle(0.50, 0.50, 0.24)
	case "term":
		fillRect(0.24, 0.36, 0.44, 0.44)
		fillRect(0.24, 0.56, 0.44, 0.64)
		fillRect(0.48, 0.58, 0.76, 0.66)
	case "file":
		fillRect(0.28, 0.22, 0.64, 0.78)
		fillRect(0.64, 0.36, 0.74, 0.78)
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func insideRoundedRect(x, y, w, h, r float64) bool {
	if x < 0 || y < 0 || x > w || y > h {
		return false
	}
	if x >= r && x <= w-r {
		return true
	}
	if y >= r && y <= h-r {
		return true
	}
	cx := r
	if x > w-r {
		cx = w - r
	}
	cy := r
	if y > h-r {
		cy = h - r
	}
	return math.Hypot(x-cx, y-cy) <= r
}

func lerpRGBA(a, b color.RGBA, t float64) color.RGBA {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return color.RGBA{
		R: uint8(float64(a.R) + (float64(b.R)-float64(a.R))*t),
		G: uint8(float64(a.G) + (float64(b.G)-float64(a.G))*t),
		B: uint8(float64(a.B) + (float64(b.B)-float64(a.B))*t),
		A: 0xFF,
	}
}
