package ui

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/storage"
	"github.com/egoist/mygo/transfer"
	mygoui "github.com/egoist/mygo/ui"
)

func TestFormatRelativeTime(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC).UnixMilli()

	cases := []struct {
		name string
		ts   int64
		want string
	}{
		{name: "zero timestamp", ts: 0, want: "Just now"},
		{name: "future timestamp", ts: now + 10_000, want: "Just now"},
		{name: "under a minute", ts: now - 30_000, want: "Just now"},
		{name: "one minute", ts: now - int64(time.Minute/time.Millisecond), want: "1m ago"},
		{name: "five minutes", ts: now - int64(5*time.Minute/time.Millisecond), want: "5m ago"},
		{name: "two hours", ts: now - int64(2*time.Hour/time.Millisecond), want: "2h ago"},
		{name: "three days", ts: now - int64(3*24*time.Hour/time.Millisecond), want: "3d ago"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatRelativeTime(tc.ts, now); got != tc.want {
				t.Fatalf("formatRelativeTime(%d, %d) = %q, want %q", tc.ts, now, got, tc.want)
			}
		})
	}
}

func TestFormatByteSize(t *testing.T) {
	cases := []struct {
		bytes int64
		want  string
	}{
		{bytes: 0, want: "0 B"},
		{bytes: -10, want: "0 B"},
		{bytes: 512, want: "512 B"},
		{bytes: 1024, want: "1 KB"},
		{bytes: 1536, want: "1.5 KB"},
		{bytes: 1_258_291, want: "1.2 MB"},
		{bytes: 150 * 1024 * 1024, want: "150 MB"},
		{bytes: 2_684_354_560, want: "2.5 GB"},
	}

	for _, tc := range cases {
		if got := formatByteSize(tc.bytes); got != tc.want {
			t.Fatalf("formatByteSize(%d) = %q, want %q", tc.bytes, got, tc.want)
		}
	}
}

func TestFormatCardFooterAllSixKinds(t *testing.T) {
	cases := []struct {
		name string
		item domain.ClipCardSummary
		want string
	}{
		{
			name: "text multi char",
			item: domain.ClipCardSummary{
				Kind:        domain.KindText,
				PreviewText: "hello",
				Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 142}},
			},
			want: "142 chars",
		},
		{
			name: "text single char",
			item: domain.ClipCardSummary{
				Kind:        domain.KindText,
				PreviewText: "x",
				Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 1}},
			},
			want: "1 char",
		},
		{
			name: "rich text",
			item: domain.ClipCardSummary{
				Kind:        domain.KindRichText,
				PreviewText: "styled snippet",
				Metadata:    domain.ClipMetadata{RichText: &domain.RichTextMeta{CharCount: 88, FormatLabel: "HTML"}},
			},
			want: "88 chars",
		},
		{
			name: "image dimensions",
			item: domain.ClipCardSummary{
				Kind: domain.KindImage,
				Metadata: domain.ClipMetadata{
					Image: &domain.ImageMeta{PixelWidth: 1920, PixelHeight: 1080, ByteSize: 409600},
				},
			},
			want: "1920 × 1080",
		},
		{
			name: "image size fallback",
			item: domain.ClipCardSummary{
				Kind: domain.KindImage,
				Metadata: domain.ClipMetadata{
					Image: &domain.ImageMeta{ByteSize: 2048},
				},
			},
			want: "2 KB",
		},
		{
			name: "multiple files with size",
			item: domain.ClipCardSummary{
				Kind: domain.KindFile,
				Metadata: domain.ClipMetadata{
					File: &domain.FileMeta{
						Paths:       []string{"/tmp/a.pdf", "/tmp/b.pdf", "/tmp/c.pdf"},
						PrimaryName: "a.pdf",
						TotalBytes:  1_258_291,
					},
				},
			},
			want: "3 files · 1.2 MB",
		},
		{
			name: "single directory",
			item: domain.ClipCardSummary{
				Kind: domain.KindFile,
				Metadata: domain.ClipMetadata{
					File: &domain.FileMeta{
						Paths:       []string{"/tmp/docs"},
						PrimaryName: "docs",
						IsDirectory: true,
					},
				},
			},
			want: "1 folder",
		},
		{
			name: "link host",
			item: domain.ClipCardSummary{
				Kind: domain.KindLink,
				Metadata: domain.ClipMetadata{
					Link: &domain.LinkMeta{
						URL:  "https://github.com/DeepenLau/OpenPaste",
						Host: "github.com",
					},
				},
			},
			want: "github.com",
		},
		{
			name: "color opaque rgb",
			item: domain.ClipCardSummary{
				Kind: domain.KindColor,
				Metadata: domain.ClipMetadata{
					Color: &domain.ColorMeta{
						Hex:   "#3B82F6",
						Red:   59.0 / 255.0,
						Green: 130.0 / 255.0,
						Blue:  246.0 / 255.0,
						Alpha: 1,
					},
				},
			},
			want: "RGB(59, 130, 246)",
		},
		{
			name: "color translucent rgba",
			item: domain.ClipCardSummary{
				Kind: domain.KindColor,
				Metadata: domain.ClipMetadata{
					Color: &domain.ColorMeta{
						Hex:   "#3B82F680",
						Red:   59.0 / 255.0,
						Green: 130.0 / 255.0,
						Blue:  246.0 / 255.0,
						Alpha: 0.5,
					},
				},
			},
			want: "RGBA(59, 130, 246, 0.50)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatCardFooter(tc.item); got != tc.want {
				t.Fatalf("formatCardFooter() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestBitmapCacheLRUEvictionAndNegativeCache(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	decodeCounts := map[string]int{}

	makeBitmap := func(w, h int) *mygoui.Bitmap {
		return mygoui.NewBitmap(image.NewRGBA(image.Rect(0, 0, w, h)))
	}

	cache := newBitmapCacheWithHooks(
		800,
		func() time.Time { return now },
		func(path string, maxSide int) (*mygoui.Bitmap, int64, error) {
			decodeCounts[path]++
			if path == "missing.png" {
				return nil, 0, errors.New("not found")
			}
			bmp := makeBitmap(10, 10)
			return bmp, 400, nil
		},
	)

	if cache.Get("a.png", 64) == nil {
		t.Fatal("expected bitmap for a.png")
	}
	if cache.Get("b.png", 64) == nil {
		t.Fatal("expected bitmap for b.png")
	}
	if cache.Bytes() != 800 || cache.Len() != 2 {
		t.Fatalf("cache stats = (%d bytes, %d items), want (800, 2)", cache.Bytes(), cache.Len())
	}

	_ = cache.Get("a.png", 64)
	if decodeCounts["a.png"] != 1 {
		t.Fatalf("a.png decoded %d times, want 1", decodeCounts["a.png"])
	}

	if cache.Get("c.png", 64) == nil {
		t.Fatal("expected bitmap for c.png")
	}
	if cache.Bytes() != 800 || cache.Len() != 2 {
		t.Fatalf("after eviction stats = (%d bytes, %d items), want (800, 2)", cache.Bytes(), cache.Len())
	}

	_ = cache.Get("a.png", 64)
	if decodeCounts["a.png"] != 1 {
		t.Fatalf("a.png should have remained cached, got %d decodes", decodeCounts["a.png"])
	}
	_ = cache.Get("b.png", 64)
	if decodeCounts["b.png"] != 2 {
		t.Fatalf("b.png should have been evicted and re-decoded, got %d decodes", decodeCounts["b.png"])
	}

	if cache.Get("missing.png", 64) != nil {
		t.Fatal("expected nil for missing.png")
	}
	if cache.Get("missing.png", 64) != nil {
		t.Fatal("expected nil for cached missing.png")
	}
	if decodeCounts["missing.png"] != 1 {
		t.Fatalf("missing.png decoded %d times within TTL, want 1", decodeCounts["missing.png"])
	}

	now = now.Add(bitmapMissingTTL + time.Second)
	_ = cache.Get("missing.png", 64)
	if decodeCounts["missing.png"] != 2 {
		t.Fatalf("missing.png should retry after TTL, got %d decodes", decodeCounts["missing.png"])
	}
}

func TestBitmapCacheDecodesRealFilesOnDisk(t *testing.T) {
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "sample.png")
	if err := os.WriteFile(imgPath, encodeSolidPNG(t, 48, 32, color.NRGBA{R: 37, G: 99, B: 235, A: 255}), 0o644); err != nil {
		t.Fatalf("write sample.png: %v", err)
	}

	cache := NewBitmapCache(DefaultBitmapCacheBytes)
	bmp := cache.Get(imgPath, 24)
	if bmp == nil {
		t.Fatal("expected decoded bitmap from disk")
	}
	w, h := bmp.Size()
	if w != 24 || h != 16 {
		t.Fatalf("scaled bitmap size = %dx%d, want 24x16", w, h)
	}
	if cache.Bytes() != int64(24*16*4) {
		t.Fatalf("cache.Bytes() = %d, want %d", cache.Bytes(), 24*16*4)
	}
}

func TestTrayIconPNGActiveAndPausedDistinct(t *testing.T) {
	for _, mono := range []bool{true, false} {
		active := trayIconPNG(mono, false)
		paused := trayIconPNG(mono, true)
		if len(active) == 0 || len(paused) == 0 {
			t.Fatalf("trayIconPNG(mono=%v) returned empty bytes", mono)
		}
		if bytes.Equal(active, paused) {
			t.Fatalf("trayIconPNG(mono=%v) active and paused icons must differ", mono)
		}
		if _, err := png.Decode(bytes.NewReader(active)); err != nil {
			t.Fatalf("invalid active tray PNG (mono=%v): %v", mono, err)
		}
		if _, err := png.Decode(bytes.NewReader(paused)); err != nil {
			t.Fatalf("invalid paused tray PNG (mono=%v): %v", mono, err)
		}
	}
}

func TestPanelViewRenderAllSixCardKindsWithTester(t *testing.T) {
	tmpDir := t.TempDir()
	blobs := storage.NewBlobStore(tmpDir)

	appIconPath, err := blobs.PutAppIcon("com.apple.Safari", encodeSolidPNG(t, 32, 32, color.NRGBA{R: 14, G: 165, B: 233, A: 255}))
	if err != nil {
		t.Fatalf("PutAppIcon: %v", err)
	}

	thumbBytes := encodeSolidJPEG(t, 120, 80, color.RGBA{R: 16, G: 185, B: 129, A: 255})
	thumbHash := domain.HashBytes(thumbBytes)
	if err := blobs.PutThumb(thumbHash, thumbBytes); err != nil {
		t.Fatalf("PutThumb: %v", err)
	}

	previewHash, err := blobs.PutBlob(encodeSolidPNG(t, 160, 90, color.NRGBA{R: 59, G: 130, B: 246, A: 255}))
	if err != nil {
		t.Fatalf("PutBlob preview: %v", err)
	}
	faviconHash, err := blobs.PutBlob(encodeSolidPNG(t, 16, 16, color.NRGBA{R: 245, G: 158, B: 11, A: 255}))
	if err != nil {
		t.Fatalf("PutBlob favicon: %v", err)
	}

	nowMs := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC).UnixMilli()
	safari := &domain.SourceApp{
		AppID:       "com.apple.Safari",
		DisplayName: "Safari",
		AccentHex:   "#0EA5E9",
		IconPath:    appIconPath,
	}

	items := []domain.ClipCardSummary{
		{
			ID:          "clip-text",
			Kind:        domain.KindText,
			PreviewText: "Plain text clipboard snippet for testing",
			Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 40, LineCount: 1}},
			SourceApp:   safari,
			UpdatedAtMs: nowMs - 20_000,
		},
		{
			ID:          "clip-rich",
			Kind:        domain.KindRichText,
			CustomTitle: "Release Notes",
			PreviewText: "Bold formatted release notes preview",
			Metadata:    domain.ClipMetadata{RichText: &domain.RichTextMeta{CharCount: 36, FormatLabel: "HTML"}},
			UpdatedAtMs: nowMs - 5*60_000,
		},
		{
			ID:          "clip-link",
			Kind:        domain.KindLink,
			PreviewText: "https://github.com/DeepenLau/OpenPaste",
			Metadata: domain.ClipMetadata{
				Link: &domain.LinkMeta{
					URL:              "https://github.com/DeepenLau/OpenPaste",
					Host:             "github.com",
					PageTitle:        "OpenPaste Repository",
					FaviconHash:      faviconHash,
					PreviewImageHash: previewHash,
				},
			},
			SourceApp:   safari,
			UpdatedAtMs: nowMs - 2*3600_000,
		},
		{
			ID:   "clip-image",
			Kind: domain.KindImage,
			Metadata: domain.ClipMetadata{
				Image: &domain.ImageMeta{
					PixelWidth:  1920,
					PixelHeight: 1080,
					ByteSize:    204800,
					FormatLabel: "PNG",
					ThumbHash:   thumbHash,
				},
			},
			UpdatedAtMs: nowMs - 3*3600_000,
		},
		{
			ID:          "clip-file",
			Kind:        domain.KindFile,
			PreviewText: "/Users/someone/Documents/spec.pdf",
			Metadata: domain.ClipMetadata{
				File: &domain.FileMeta{
					Paths:       []string{"/Users/someone/Documents/spec.pdf", "/Users/someone/Documents/notes.md"},
					PrimaryName: "spec.pdf",
					TotalBytes:  1_258_291,
				},
			},
			UpdatedAtMs: nowMs - 24*3600_000,
		},
		{
			ID:          "clip-color",
			Kind:        domain.KindColor,
			PreviewText: "#3B82F6",
			Metadata: domain.ClipMetadata{
				Color: &domain.ColorMeta{
					Hex:   "#3B82F6",
					Red:   59.0 / 255.0,
					Green: 130.0 / 255.0,
					Blue:  246.0 / 255.0,
					Alpha: 1,
				},
			},
			UpdatedAtMs: nowMs - 48*3600_000,
		},
	}

	state := domain.NewPanelState()
	state.Visible = true
	state.Paused = true
	state.Notice = "Ready for M3 verification"
	state.Pinboards = []domain.Pinboard{
		{ID: "pb-work", Name: "Work", ColorHex: "#10B981"},
	}
	state, _ = domain.ReducePanel(state, domain.ActionItemsLoaded{Items: items}, domain.PanelConfig{}, nowMs)

	bitmaps := NewBitmapCache(DefaultBitmapCacheBytes)
	moreOpen := false
	tester := mygoui.NewTester(func(c *mygoui.Context) {
		renderPanelView(c, state, panelViewHooks{
			Blobs:        blobs,
			Bitmaps:      bitmaps,
			NowMs:        nowMs,
			MoreMenuOpen: &moreOpen,
			OnAction: func(a domain.PanelAction) {
				state, _ = domain.ReducePanel(state, a, domain.PanelConfig{}, nowMs)
			},
			OnTogglePause: func() {
				state.Paused = !state.Paused
			},
		})
	}, 1600, 340)

	for _, wantText := range []string{
		"Clipboard History",
		"Work",
		"Paused",
		"Ready for M3 verification",
		"Release Notes",
		"OpenPaste Repository",
		"1920 × 1080",
		"spec.pdf",
		"+1 more",
		"#3B82F6",
		"RGB(59, 130, 246)",
	} {
		if !tester.HasText(wantText) {
			t.Errorf("expected panel view to render text %q (rendered: %v)", wantText, tester.Texts())
		}
	}

	tester.Key(0, mygoui.KeyRight)
	if state.FocusedIndex != 1 {
		t.Fatalf("FocusedIndex after KeyRight = %d, want 1", state.FocusedIndex)
	}

	if err := tester.Click("Toggle filters"); err != nil {
		t.Fatalf("click Filter: %v", err)
	}
	if !state.FilterOpen {
		t.Fatal("expected FilterOpen to be true after clicking Filter")
	}

	tester.Key(0, mygoui.KeyEscape)
	if state.Visible {
		t.Fatal("expected panel to hide on Escape")
	}

	state.Visible = true
	state.Items = nil
	state.SearchText = "nonexistent"
	tester.Frame()
	if !tester.HasText("No matching clips") {
		t.Fatalf("expected no-matches empty state, got %v", tester.Texts())
	}

	state.SearchText = ""
	pbID := domain.PinboardID("pb-work")
	state.ActivePinboardID = &pbID
	tester.Frame()
	if !tester.HasText("Collection is empty") {
		t.Fatalf("expected pinboard empty state, got %v", tester.Texts())
	}
}

func encodeSolidPNG(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func encodeSolidJPEG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("jpeg.Encode: %v", err)
	}
	return buf.Bytes()
}

func TestBuildDragDataAllSixKinds(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	store, err := storage.Open(ctx, dir)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	nowMs := time.Now().UnixMilli()

	textRes, err := store.UpsertClipItem(ctx, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("full-text-body")),
		Kind:        domain.KindText,
		PlainText:   "full-text-body",
		Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 14, LineCount: 1}},
		CreatedAtMs: nowMs,
		Representations: []storage.RawRepresentation{
			{Format: "text/plain", Data: []byte("full-text-body")},
		},
	})
	if err != nil {
		t.Fatalf("upsert text: %v", err)
	}
	textDrag := buildDragData(store, nil, domain.ClipCardSummary{ID: textRes.ID, Kind: domain.KindText, PreviewText: "truncated"})
	gotText, err := textDrag.Read(transfer.Text)
	if err != nil || string(gotText) != "full-text-body" {
		t.Fatalf("text drag Read = (%q, %v), want (%q, nil)", string(gotText), err, "full-text-body")
	}

	richRes, err := store.UpsertClipItem(ctx, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("<b>rich</b>")),
		Kind:        domain.KindRichText,
		PlainText:   "rich",
		Metadata:    domain.ClipMetadata{RichText: &domain.RichTextMeta{CharCount: 4, FormatLabel: "HTML"}},
		CreatedAtMs: nowMs + 1,
		Representations: []storage.RawRepresentation{
			{Format: "text/html", Data: []byte("<b>rich</b>")},
			{Format: "text/plain", Data: []byte("rich")},
		},
	})
	if err != nil {
		t.Fatalf("upsert rich: %v", err)
	}
	richDrag := buildDragData(store, nil, domain.ClipCardSummary{ID: richRes.ID, Kind: domain.KindRichText, PreviewText: "rich"})
	if gotHTML, err := richDrag.Read(transfer.HTML); err != nil || string(gotHTML) != "<b>rich</b>" {
		t.Fatalf("rich drag HTML = (%q, %v), want <b>rich</b>", string(gotHTML), err)
	}
	if gotPlain, err := richDrag.Read(transfer.Text); err != nil || string(gotPlain) != "rich" {
		t.Fatalf("rich drag Text = (%q, %v), want rich", string(gotPlain), err)
	}

	pngBytes := encodeSolidPNG(t, 12, 12, color.NRGBA{R: 16, G: 185, B: 129, A: 255})
	imgRes, err := store.UpsertClipItem(ctx, storage.UpsertClipInput{
		ContentHash: domain.HashBytes(pngBytes),
		Kind:        domain.KindImage,
		Metadata:    domain.ClipMetadata{Image: &domain.ImageMeta{PixelWidth: 12, PixelHeight: 12, ByteSize: len(pngBytes)}},
		CreatedAtMs: nowMs + 2,
		Representations: []storage.RawRepresentation{
			{Format: "image/png", Data: pngBytes},
		},
	})
	if err != nil {
		t.Fatalf("upsert image: %v", err)
	}
	imgDrag := buildDragData(store, nil, domain.ClipCardSummary{ID: imgRes.ID, Kind: domain.KindImage})
	if gotPNG, err := imgDrag.Read(transfer.PNG); err != nil || !bytes.Equal(gotPNG, pngBytes) {
		t.Fatalf("image drag PNG len=%d err=%v, want len=%d", len(gotPNG), err, len(pngBytes))
	}

	linkDrag := buildDragData(store, nil, domain.ClipCardSummary{
		Kind: domain.KindLink,
		Metadata: domain.ClipMetadata{
			Link: &domain.LinkMeta{URL: "https://example.com/docs", Host: "example.com"},
		},
	})
	if urls, err := linkDrag.URLs(); err != nil || len(urls) != 1 || urls[0] != "https://example.com/docs" {
		t.Fatalf("link drag URLs = (%v, %v)", urls, err)
	}

	filePath := filepath.Join(dir, "readme.txt")
	if err := os.WriteFile(filePath, []byte("hello"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	fileDrag := buildDragData(store, nil, domain.ClipCardSummary{
		Kind: domain.KindFile,
		Metadata: domain.ClipMetadata{
			File: &domain.FileMeta{Paths: []string{filePath}, PrimaryName: "readme.txt"},
		},
	})
	if files, err := fileDrag.Files(); err != nil || len(files) != 1 || files[0] != filePath {
		t.Fatalf("file drag Files = (%v, %v), want [%s]", files, err, filePath)
	}

	colorDrag := buildDragData(store, nil, domain.ClipCardSummary{
		Kind: domain.KindColor,
		Metadata: domain.ClipMetadata{
			Color: &domain.ColorMeta{Hex: "#3B82F6"},
		},
	})
	if gotColor, err := colorDrag.Read(transfer.Text); err != nil || string(gotColor) != "#3B82F6" {
		t.Fatalf("color drag Read = (%q, %v), want #3B82F6", string(gotColor), err)
	}
}
