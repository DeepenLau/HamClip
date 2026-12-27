package app

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/platform"
	"github.com/DeepenLau/HamClip/internal/storage"
)

type fakeClipboard struct {
	mu      sync.Mutex
	formats []string
	raw     map[string][]byte
	text    string
	html    string
	img     []byte
	files   []string

	formatsCalls    int
	readFormatCalls map[string]int
	readTextCalls   int
	readHTMLCalls   int
	readImageCalls  int
	readFilesCalls  int
}

func newFakeClipboard() *fakeClipboard {
	return &fakeClipboard{
		raw:             make(map[string][]byte),
		readFormatCalls: make(map[string]int),
	}
}

func (f *fakeClipboard) resetCounts() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.formatsCalls = 0
	f.readFormatCalls = make(map[string]int)
	f.readTextCalls = 0
	f.readHTMLCalls = 0
	f.readImageCalls = 0
	f.readFilesCalls = 0
}

func (f *fakeClipboard) payloadReadCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.readTextCalls + f.readHTMLCalls + f.readImageCalls + f.readFilesCalls
}

func (f *fakeClipboard) Formats() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.formatsCalls++
	return append([]string(nil), f.formats...)
}

func (f *fakeClipboard) ReadFormat(format string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.readFormatCalls[format]++
	if b, ok := f.raw[format]; ok {
		out := make([]byte, len(b))
		copy(out, b)
		return out, nil
	}
	return nil, errors.New("format unavailable")
}

func (f *fakeClipboard) ReadText() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.readTextCalls++
	return f.text
}

func (f *fakeClipboard) ReadHTML() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.readHTMLCalls++
	return f.html
}

func (f *fakeClipboard) ReadImage() []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.readImageCalls++
	out := make([]byte, len(f.img))
	copy(out, f.img)
	return out
}

func (f *fakeClipboard) ReadFiles() ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.readFilesCalls++
	return append([]string(nil), f.files...), nil
}

type fakeFrontmostApp struct {
	mu   sync.Mutex
	info platform.FrontmostAppInfo
	err  error
}

func (f *fakeFrontmostApp) set(info platform.FrontmostAppInfo, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.info = info
	f.err = err
}

func (f *fakeFrontmostApp) FrontmostApp() (platform.FrontmostAppInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return platform.FrontmostAppInfo{}, f.err
	}
	return f.info, nil
}

func TestClipboardServiceCapturesAllSixKindsAndFileOverImage(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	store, err := storage.Open(ctx, dataDir)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	settings, err := NewSettingsStore(dataDir)
	if err != nil {
		t.Fatalf("NewSettingsStore: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<html><head><title>HamClip Home</title></head></html>`)
	}))
	defer srv.Close()

	fetcher := NewLinkMetaFetcher(LinkFetcherConfig{
		Store:      store,
		HTTPClient: srv.Client(),
		Enabled:    func() bool { return settings.Get().FetchLinkPreviews },
	})
	defer fetcher.Close()

	appIconImg := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 4; y < 28; y++ {
		for x := 4; x < 28; x++ {
			appIconImg.SetNRGBA(x, y, color.NRGBA{R: 16, G: 185, B: 129, A: 255})
		}
	}
	appIconPNG := encodeTestPNG(t, appIconImg)

	var iconCalls atomic.Int32
	clip := newFakeClipboard()
	front := &fakeFrontmostApp{
		info: platform.FrontmostAppInfo{
			AppID:       "com.apple.Safari",
			DisplayName: "Safari",
			AppPath:     "/Applications/Safari.app",
		},
	}

	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	var capturedEvents []storage.UpsertClipResult
	svc, err := NewClipboardService(ClipboardServiceConfig{
		Source:   clip,
		Store:    store,
		Settings: settings,
		FrontApp: front,
		IconLoader: func(appPath string, size int) ([]byte, error) {
			iconCalls.Add(1)
			return appIconPNG, nil
		},
		LinkFetcher: fetcher,
		OnCaptured: func(res storage.UpsertClipResult) {
			capturedEvents = append(capturedEvents, res)
		},
		Now: func() time.Time {
			now = now.Add(time.Second)
			return now
		},
	})
	if err != nil {
		t.Fatalf("NewClipboardService: %v", err)
	}

	clip.formats = []string{"text/plain"}
	clip.text = "Hello HamClip"
	captured, textID, err := svc.HandleChange(ctx)
	if err != nil || !captured {
		t.Fatalf("plain text capture failed: captured=%v err=%v", captured, err)
	}
	textItem, err := store.GetClipItem(ctx, textID)
	if err != nil || textItem.Kind != domain.KindText || textItem.PlainText != "Hello HamClip" {
		t.Fatalf("unexpected text item: %+v err=%v", textItem, err)
	}

	clip.formats = []string{"text/html", "text/plain"}
	clip.html = "<b>Bold</b> text"
	clip.text = "Bold text"
	captured, richID, err := svc.HandleChange(ctx)
	if err != nil || !captured {
		t.Fatalf("rich text capture failed: captured=%v err=%v", captured, err)
	}
	richItem, err := store.GetClipItem(ctx, richID)
	if err != nil || richItem.Kind != domain.KindRichText || len(richItem.Representations) != 2 {
		t.Fatalf("unexpected rich text item: %+v err=%v", richItem, err)
	}

	clip.formats = []string{"text/plain"}
	clip.html = ""
	clip.text = srv.URL + "/home"
	captured, linkID, err := svc.HandleChange(ctx)
	if err != nil || !captured {
		t.Fatalf("link capture failed: captured=%v err=%v", captured, err)
	}
	fetcher.Wait()
	linkItem, err := store.GetClipItem(ctx, linkID)
	if err != nil || linkItem.Kind != domain.KindLink || linkItem.Metadata.Link == nil || linkItem.Metadata.Link.PageTitle != "HamClip Home" {
		t.Fatalf("unexpected link item: %+v err=%v", linkItem, err)
	}

	largeImg := image.NewNRGBA(image.Rect(0, 0, 800, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 800; x++ {
			largeImg.SetNRGBA(x, y, color.NRGBA{R: 59, G: 130, B: 246, A: 255})
		}
	}
	clip.formats = []string{"image/png"}
	clip.text = ""
	clip.img = encodeTestPNG(t, largeImg)
	captured, imgID, err := svc.HandleChange(ctx)
	if err != nil || !captured {
		t.Fatalf("image capture failed: captured=%v err=%v", captured, err)
	}
	imgItem, err := store.GetClipItem(ctx, imgID)
	if err != nil || imgItem.Kind != domain.KindImage || imgItem.Metadata.Image == nil {
		t.Fatalf("unexpected image item: %+v err=%v", imgItem, err)
	}
	if imgItem.Metadata.Image.PixelWidth != 800 || imgItem.Metadata.Image.PixelHeight != 400 {
		t.Errorf("image dims = %dx%d, want 800x400", imgItem.Metadata.Image.PixelWidth, imgItem.Metadata.Image.PixelHeight)
	}
	if imgItem.Metadata.Image.ThumbHash == "" || !store.Blobs().HasThumb(imgItem.Metadata.Image.ThumbHash) {
		t.Errorf("expected persisted thumbnail, got hash=%q", imgItem.Metadata.Image.ThumbHash)
	}

	sampleFile := filepath.Join(dataDir, "sample.txt")
	if err := os.WriteFile(sampleFile, []byte("1234567890"), 0o644); err != nil {
		t.Fatalf("write sample file: %v", err)
	}
	clip.formats = []string{"application/x-mygo-file-list", "image/png"}
	clip.files = []string{sampleFile}
	captured, fileID, err := svc.HandleChange(ctx)
	if err != nil || !captured {
		t.Fatalf("file+image capture failed: captured=%v err=%v", captured, err)
	}
	fileItem, err := store.GetClipItem(ctx, fileID)
	if err != nil || fileItem.Kind != domain.KindFile || fileItem.Metadata.File == nil {
		t.Fatalf("expected File+Image to classify as KindFile, got %+v err=%v", fileItem, err)
	}
	if fileItem.Metadata.File.TotalBytes != 10 || fileItem.Metadata.File.IsDirectory {
		t.Errorf("unexpected FileMeta: %+v", fileItem.Metadata.File)
	}

	subDir := filepath.Join(dataDir, "folder")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	clip.formats = []string{"application/x-mygo-file-list"}
	clip.files = []string{subDir}
	clip.img = nil
	captured, dirID, err := svc.HandleChange(ctx)
	if err != nil || !captured {
		t.Fatalf("dir capture failed: captured=%v err=%v", captured, err)
	}
	dirItem, err := store.GetClipItem(ctx, dirID)
	if err != nil || dirItem.Kind != domain.KindFile || !dirItem.Metadata.File.IsDirectory {
		t.Fatalf("expected directory FileMeta, got %+v", dirItem.Metadata.File)
	}

	clip.formats = []string{"text/plain"}
	clip.files = nil
	clip.text = "#FF5500"
	captured, colorID, err := svc.HandleChange(ctx)
	if err != nil || !captured {
		t.Fatalf("color capture failed: captured=%v err=%v", captured, err)
	}
	colorItem, err := store.GetClipItem(ctx, colorID)
	if err != nil || colorItem.Kind != domain.KindColor || colorItem.Metadata.Color == nil || colorItem.Metadata.Color.Hex != "#FF5500" {
		t.Fatalf("unexpected color item: %+v err=%v", colorItem, err)
	}

	if iconCalls.Load() != 1 {
		t.Errorf("IconLoader calls = %d, want 1 (cached)", iconCalls.Load())
	}
	apps, err := store.ListSourceApps(ctx)
	if err != nil || len(apps) != 1 || apps[0].IconPath == "" {
		t.Fatalf("unexpected source apps: %+v err=%v", apps, err)
	}
	if len(capturedEvents) != 7 {
		t.Errorf("OnCaptured count = %d, want 7", len(capturedEvents))
	}
}

func TestClipboardServicePrivacyAndSelfWriteShortCircuitBeforeReadingPayload(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	store, err := storage.Open(ctx, dataDir)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	settings, err := NewSettingsStore(dataDir)
	if err != nil {
		t.Fatalf("NewSettingsStore: %v", err)
	}

	clip := newFakeClipboard()
	clip.text = "super-secret-password"
	clip.html = "<p>secret</p>"
	clip.img = []byte{1, 2, 3}
	clip.files = []string{"/tmp/secret.txt"}

	svc, err := NewClipboardService(ClipboardServiceConfig{
		Source:   clip,
		Store:    store,
		Settings: settings,
	})
	if err != nil {
		t.Fatalf("NewClipboardService: %v", err)
	}

	blockedCases := []struct {
		name    string
		formats []string
		raw     map[string][]byte
	}{
		{
			name:    "self-write org.hamclip.internal",
			formats: []string{"text/plain", domain.InternalClipboardFormat},
		},
		{
			name:    "macOS ConcealedType",
			formats: []string{"text/plain", "text/html", "image/png", domain.ConcealedTypeFormat},
		},
		{
			name:    "macOS TransientType",
			formats: []string{"text/plain", domain.TransientTypeFormat},
		},
		{
			name:    "macOS AutoGeneratedType",
			formats: []string{"text/plain", domain.AutoGeneratedTypeFormat},
		},
		{
			name:    "Windows ExcludeClipboardContentFromMonitorProcessing",
			formats: []string{"text/plain", domain.ExcludeFromMonitorFormat},
		},
		{
			name:    "Windows CanIncludeInClipboardHistory DWORD 0",
			formats: []string{"text/plain", domain.CanIncludeInClipboardHistoryFormat},
			raw: map[string][]byte{
				domain.CanIncludeInClipboardHistoryFormat: {0, 0, 0, 0},
			},
		},
	}

	for _, tc := range blockedCases {
		t.Run(tc.name, func(t *testing.T) {
			clip.resetCounts()
			clip.formats = tc.formats
			clip.raw = make(map[string][]byte)
			for k, v := range tc.raw {
				clip.raw[k] = v
			}

			captured, itemID, err := svc.HandleChange(ctx)
			if err != nil {
				t.Fatalf("HandleChange error: %v", err)
			}
			if captured || itemID != "" {
				t.Fatalf("expected ignored, got captured=%v id=%q", captured, itemID)
			}
			if reads := clip.payloadReadCount(); reads != 0 {
				t.Fatalf("privacy short-circuit violated: payload reads = %d, want 0", reads)
			}
		})
	}

	rows, err := store.SearchClips(ctx, domain.SearchQuery{})
	if err != nil {
		t.Fatalf("SearchClips: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("expected 0 stored items for blocked clipboard events, got %d", len(rows))
	}

	var dword1 [4]byte
	binary.LittleEndian.PutUint32(dword1[:], 1)
	clip.resetCounts()
	clip.formats = []string{"text/plain", domain.CanIncludeInClipboardHistoryFormat}
	clip.raw = map[string][]byte{
		domain.CanIncludeInClipboardHistoryFormat: dword1[:],
	}
	clip.text = "allowed-windows-history"

	captured, itemID, err := svc.HandleChange(ctx)
	if err != nil || !captured || itemID == "" {
		t.Fatalf("expected DWORD 1 to be captured, got captured=%v id=%q err=%v", captured, itemID, err)
	}
}

func TestClipboardServiceIgnoredAppsShortCircuitBeforeReadingPayload(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	store, err := storage.Open(ctx, dataDir)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	settings, err := NewSettingsStore(dataDir)
	if err != nil {
		t.Fatalf("NewSettingsStore: %v", err)
	}
	if _, err := settings.Update(func(s *Settings) {
		s.IgnoredApps = []domain.AppID{"com.1password.1password"}
	}); err != nil {
		t.Fatalf("Update settings: %v", err)
	}

	clip := newFakeClipboard()
	clip.formats = []string{"text/plain", "image/png"}
	clip.text = "vault-secret"
	clip.img = []byte{1, 2, 3}

	front := &fakeFrontmostApp{
		info: platform.FrontmostAppInfo{
			AppID:       "COM.1PASSWORD.1PASSWORD",
			DisplayName: "1Password",
		},
	}

	svc, err := NewClipboardService(ClipboardServiceConfig{
		Source:   clip,
		Store:    store,
		Settings: settings,
		FrontApp: front,
	})
	if err != nil {
		t.Fatalf("NewClipboardService: %v", err)
	}

	captured, itemID, err := svc.HandleChange(ctx)
	if err != nil || captured || itemID != "" {
		t.Fatalf("expected ignored app skip, got captured=%v id=%q err=%v", captured, itemID, err)
	}
	if reads := clip.payloadReadCount(); reads != 0 {
		t.Fatalf("ignored app must not read payload: reads=%d", reads)
	}
}

func TestClipboardServicePauseAndResumeWithoutBackfill(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	clip := newFakeClipboard()
	svc, err := NewClipboardService(ClipboardServiceConfig{
		Source: clip,
		Store:  store,
	})
	if err != nil {
		t.Fatalf("NewClipboardService: %v", err)
	}

	if svc.Paused() {
		t.Fatal("expected service initially unpaused")
	}
	if paused := svc.TogglePaused(); !paused || !svc.Paused() {
		t.Fatal("expected TogglePaused to pause")
	}

	clip.formats = []string{"text/plain"}
	clip.text = "copied-while-paused"
	captured, itemID, err := svc.HandleChange(ctx)
	if err != nil || captured || itemID != "" {
		t.Fatalf("paused HandleChange should ignore: captured=%v id=%q err=%v", captured, itemID, err)
	}
	if clip.formatsCalls != 0 || clip.payloadReadCount() != 0 {
		t.Fatalf("paused service must not touch clipboard: formats=%d payload=%d", clip.formatsCalls, clip.payloadReadCount())
	}

	svc.SetPaused(false)
	if svc.Paused() {
		t.Fatal("expected unpaused")
	}
	items, err := store.SearchClips(ctx, domain.SearchQuery{})
	if err != nil {
		t.Fatalf("SearchClips: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("expected 0 items right after resume (no backfill), got %d", len(items))
	}

	clip.text = "copied-after-resume"
	captured, _, err = svc.HandleChange(ctx)
	if err != nil || !captured {
		t.Fatalf("expected capture after resume, got captured=%v err=%v", captured, err)
	}
	items, err = store.SearchClips(ctx, domain.SearchQuery{})
	if err != nil {
		t.Fatalf("SearchClips: %v", err)
	}
	if len(items) != 1 || items[0].PreviewText != "copied-after-resume" {
		t.Fatalf("unexpected items after resume: %+v", items)
	}
}

func TestClipboardServiceDeduplicationUpdatesTimestampAndSourceApp(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	clip := newFakeClipboard()
	front := &fakeFrontmostApp{}

	t1 := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	t2 := t1.Add(5 * time.Minute)
	currentTime := t1

	svc, err := NewClipboardService(ClipboardServiceConfig{
		Source:   clip,
		Store:    store,
		FrontApp: front,
		Now:      func() time.Time { return currentTime },
	})
	if err != nil {
		t.Fatalf("NewClipboardService: %v", err)
	}

	clip.formats = []string{"text/plain"}
	clip.text = "duplicate me"
	front.set(platform.FrontmostAppInfo{AppID: "com.app.one", DisplayName: "App One"}, nil)
	captured1, id1, err := svc.HandleChange(ctx)
	if err != nil || !captured1 {
		t.Fatalf("first capture failed: %v", err)
	}

	currentTime = t2
	front.set(platform.FrontmostAppInfo{AppID: "com.app.two", DisplayName: "App Two"}, nil)
	captured2, id2, err := svc.HandleChange(ctx)
	if err != nil || !captured2 {
		t.Fatalf("second capture failed: %v", err)
	}

	if id1 != id2 {
		t.Fatalf("expected deduplicated item ID %q, got %q", id1, id2)
	}

	items, err := store.SearchClips(ctx, domain.SearchQuery{})
	if err != nil {
		t.Fatalf("SearchClips: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 row after dedup, got %d", len(items))
	}
	if items[0].UpdatedAtMs != t2.UnixMilli() {
		t.Errorf("UpdatedAtMs = %d, want %d", items[0].UpdatedAtMs, t2.UnixMilli())
	}
	if items[0].SourceApp == nil || items[0].SourceApp.AppID != "com.app.two" {
		t.Errorf("SourceApp = %+v, want com.app.two", items[0].SourceApp)
	}
}

func TestClipboardServiceOfflineModeMakesZeroHTTPRequests(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	store, err := storage.Open(ctx, dataDir)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	settings, err := NewSettingsStore(dataDir)
	if err != nil {
		t.Fatalf("NewSettingsStore: %v", err)
	}
	if _, err := settings.Update(func(s *Settings) {
		s.FetchLinkPreviews = false
	}); err != nil {
		t.Fatalf("Update settings: %v", err)
	}

	var httpRequests atomic.Int32
	fetcher := NewLinkMetaFetcher(LinkFetcherConfig{
		Store: store,
		HTTPClient: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				httpRequests.Add(1)
				t.Errorf("offline mode must make 0 HTTP requests, got %s", req.URL)
				return nil, errors.New("network disabled")
			}),
		},
		Enabled: func() bool { return settings.Get().FetchLinkPreviews },
	})
	defer fetcher.Close()

	clip := newFakeClipboard()
	clip.formats = []string{"text/plain"}
	clip.text = "https://example.org/offline-test"

	svc, err := NewClipboardService(ClipboardServiceConfig{
		Source:      clip,
		Store:       store,
		Settings:    settings,
		LinkFetcher: fetcher,
	})
	if err != nil {
		t.Fatalf("NewClipboardService: %v", err)
	}

	captured, id, err := svc.HandleChange(ctx)
	if err != nil || !captured || id == "" {
		t.Fatalf("link capture failed: captured=%v id=%q err=%v", captured, id, err)
	}
	fetcher.Wait()

	if httpRequests.Load() != 0 {
		t.Fatalf("expected 0 HTTP requests, got %d", httpRequests.Load())
	}
}

func TestClipboardServiceRetentionPruningPreservesPinboards(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	store, err := storage.Open(ctx, dataDir)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	settings, err := NewSettingsStore(dataDir)
	if err != nil {
		t.Fatalf("NewSettingsStore: %v", err)
	}
	if _, err := settings.Update(func(s *Settings) {
		s.Retention = Retention1Day
	}); err != nil {
		t.Fatalf("Update settings: %v", err)
	}

	baseNow := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	current := baseNow.Add(-48 * time.Hour)

	clip := newFakeClipboard()
	svc, err := NewClipboardService(ClipboardServiceConfig{
		Source:   clip,
		Store:    store,
		Settings: settings,
		Now:      func() time.Time { return current },
	})
	if err != nil {
		t.Fatalf("NewClipboardService: %v", err)
	}

	clip.formats = []string{"text/plain"}
	clip.text = "expired-unpinned"
	_, oldUnpinnedID, err := svc.HandleChange(ctx)
	if err != nil {
		t.Fatalf("capture old unpinned: %v", err)
	}

	clip.text = "expired-pinned"
	_, oldPinnedID, err := svc.HandleChange(ctx)
	if err != nil {
		t.Fatalf("capture old pinned: %v", err)
	}

	pb, err := store.CreatePinboard(ctx, "Snippets", "#3B82F6", current.UnixMilli())
	if err != nil {
		t.Fatalf("CreatePinboard: %v", err)
	}
	if err := store.PinItem(ctx, pb.ID, oldPinnedID, current.UnixMilli()); err != nil {
		t.Fatalf("PinItem: %v", err)
	}

	current = baseNow.Add(-2 * time.Hour)
	clip.text = "fresh-item"
	_, freshID, err := svc.HandleChange(ctx)
	if err != nil {
		t.Fatalf("capture fresh: %v", err)
	}

	current = baseNow
	res, err := svc.PruneExpiredHistory(ctx)
	if err != nil {
		t.Fatalf("PruneExpiredHistory: %v", err)
	}
	if res.DeletedCount != 1 || res.RetainedInPinboards != 1 {
		t.Fatalf("unexpected prune result: %+v", res)
	}

	if _, err := store.GetClipItem(ctx, oldUnpinnedID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("expected old unpinned item deleted, got err=%v", err)
	}

	history, err := store.SearchClips(ctx, domain.SearchQuery{
		Filters: domain.SearchFilters{OnlyHistory: true},
	})
	if err != nil {
		t.Fatalf("SearchClips history: %v", err)
	}
	if len(history) != 1 || history[0].ID != freshID {
		t.Fatalf("expected only fresh item in history, got %+v", history)
	}

	pinned, err := store.SearchClips(ctx, domain.SearchQuery{
		Filters: domain.SearchFilters{PinboardID: &pb.ID},
	})
	if err != nil {
		t.Fatalf("SearchClips pinboard: %v", err)
	}
	if len(pinned) != 1 || pinned[0].ID != oldPinnedID || pinned[0].InHistory {
		t.Fatalf("expected old pinned item intact with InHistory=false, got %+v", pinned)
	}

	if _, err := settings.Update(func(s *Settings) {
		s.Retention = RetentionForever
	}); err != nil {
		t.Fatalf("Update RetentionForever: %v", err)
	}
	current = baseNow.Add(365 * 24 * time.Hour)
	resForever, err := svc.PruneExpiredHistory(ctx)
	if err != nil {
		t.Fatalf("PruneExpiredHistory forever: %v", err)
	}
	if resForever.DeletedCount != 0 || resForever.RetainedInPinboards != 0 {
		t.Fatalf("RetentionForever should not prune, got %+v", resForever)
	}
}

func TestClipboardServiceStartSerializesAndStopsCleanly(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	clip := newFakeClipboard()

	var (
		mu       sync.Mutex
		captured []domain.ClipItemID
	)
	svc, err := NewClipboardService(ClipboardServiceConfig{
		Source: clip,
		Store:  store,
		OnCaptured: func(res storage.UpsertClipResult) {
			mu.Lock()
			captured = append(captured, res.ID)
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatalf("NewClipboardService: %v", err)
	}

	var notify func()
	unsubscribed := false
	stop := svc.Start(func(fn func()) func() {
		notify = fn
		return func() { unsubscribed = true }
	})

	clip.formats = []string{"text/plain", domain.ConcealedTypeFormat}
	clip.text = "secret"
	notify()
	if clip.payloadReadCount() != 0 {
		t.Fatalf("expected 0 payload reads for concealed event, got %d", clip.payloadReadCount())
	}

	clip.formats = []string{"text/plain"}
	clip.text = "async-1"
	notify()
	clip.text = "async-2"
	notify()

	stop()
	stop()

	if !unsubscribed {
		t.Error("expected unsubscribe function to be called")
	}
	mu.Lock()
	gotCount := len(captured)
	mu.Unlock()
	if gotCount != 2 {
		t.Fatalf("expected 2 captured items via Start(), got %d", gotCount)
	}
	stored, err := store.SearchClips(ctx, domain.SearchQuery{})
	if err != nil || len(stored) != 2 {
		t.Fatalf("expected 2 persisted items after Start/stop drain, got %d err=%v", len(stored), err)
	}
}

func TestClipboardServiceCapabilityGates(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	settings, err := NewSettingsStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewSettingsStore: %v", err)
	}
	if _, err := settings.Update(func(s *Settings) {
		s.Retention = Retention1Day
	}); err != nil {
		t.Fatalf("update retention: %v", err)
	}

	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	canRecord := false
	canAutoPrune := false
	clip := newFakeClipboard()

	svc, err := NewClipboardService(ClipboardServiceConfig{
		Source:       clip,
		Store:        store,
		Settings:     settings,
		CanRecord:    func() bool { return canRecord },
		CanAutoPrune: func() bool { return canAutoPrune },
		Now:          func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewClipboardService: %v", err)
	}

	clip.formats = []string{"text/plain"}
	clip.text = "blocked while disabled"
	captured, id, err := svc.HandleChange(ctx)
	if err != nil || captured || id != "" {
		t.Fatalf("expected blocked capture, got captured=%v id=%q err=%v", captured, id, err)
	}
	if clip.payloadReadCount() != 0 {
		t.Fatalf("expected 0 payload reads while CanRecord=false, got %d", clip.payloadReadCount())
	}

	canRecord = true
	clip.text = "recorded when allowed"
	captured, id, err = svc.HandleChange(ctx)
	if err != nil || !captured || id == "" {
		t.Fatalf("expected allowed capture, got captured=%v id=%q err=%v", captured, id, err)
	}

	now = now.Add(48 * time.Hour)
	pruneRes, err := svc.PruneExpiredHistory(ctx)
	if err != nil {
		t.Fatalf("PruneExpiredHistory(blocked): %v", err)
	}
	if pruneRes.DeletedCount != 0 {
		t.Fatalf("expected 0 deletions while CanAutoPrune=false, got %d", pruneRes.DeletedCount)
	}
	stored, err := store.SearchClips(ctx, domain.SearchQuery{})
	if err != nil || len(stored) != 1 {
		t.Fatalf("expected existing clip preserved while CanAutoPrune=false, got %d err=%v", len(stored), err)
	}

	canAutoPrune = true
	pruneRes, err = svc.PruneExpiredHistory(ctx)
	if err != nil {
		t.Fatalf("PruneExpiredHistory(allowed): %v", err)
	}
	if pruneRes.DeletedCount != 1 {
		t.Fatalf("expected 1 deletion once CanAutoPrune=true, got %d", pruneRes.DeletedCount)
	}
}
