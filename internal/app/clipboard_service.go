package app

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/platform"
	"github.com/DeepenLau/HamClip/internal/storage"
)

const (
	defaultAppIconSize        = 64
	defaultClipboardQueueSize = 32
)

var (
	ErrNilClipboardSource = errors.New("app: clipboard source is required")
	ErrNilStore           = errors.New("app: store is required")
)

type ClipboardSource interface {
	Formats() []string
	ReadFormat(format string) ([]byte, error)
	ReadText() string
	ReadHTML() string
	ReadImage() []byte
	ReadFiles() ([]string, error)
}

type IconLoader func(appPath string, size int) ([]byte, error)

type ClipboardServiceConfig struct {
	Source       ClipboardSource
	Store        *storage.Store
	Settings     *SettingsStore
	FrontApp     platform.FrontmostAppProvider
	IconLoader   IconLoader
	LinkFetcher  *LinkMetaFetcher
	FileAccess   *FileAccess
	OnCaptured   func(storage.UpsertClipResult)
	CanRecord    func() bool
	CanAutoPrune func() bool
	Now          func() time.Time
}

type cachedAppIcon struct {
	appPath   string
	accentHex domain.ColorHex
	iconPath  string
}

type clipboardSnapshot struct {
	probe        domain.ClipboardProbe
	reps         []storage.RawRepresentation
	frontApp     platform.FrontmostAppInfo
	hasFrontApp  bool
	capturedAtMs int64
}

type ClipboardService struct {
	source       ClipboardSource
	store        *storage.Store
	settings     *SettingsStore
	frontApp     platform.FrontmostAppProvider
	iconLoader   IconLoader
	linkFetcher  *LinkMetaFetcher
	fileAccess   *FileAccess
	onCaptured   func(storage.UpsertClipResult)
	canRecord    func() bool
	canAutoPrune func() bool
	now          func() time.Time

	paused atomic.Bool

	iconMu    sync.Mutex
	iconCache map[domain.AppID]cachedAppIcon
}

func NewClipboardService(cfg ClipboardServiceConfig) (*ClipboardService, error) {
	if cfg.Source == nil {
		return nil, ErrNilClipboardSource
	}
	if cfg.Store == nil {
		return nil, ErrNilStore
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	return &ClipboardService{
		source:       cfg.Source,
		store:        cfg.Store,
		settings:     cfg.Settings,
		frontApp:     cfg.FrontApp,
		iconLoader:   cfg.IconLoader,
		linkFetcher:  cfg.LinkFetcher,
		fileAccess:   cfg.FileAccess,
		onCaptured:   cfg.OnCaptured,
		canRecord:    cfg.CanRecord,
		canAutoPrune: cfg.CanAutoPrune,
		now:          nowFn,
		iconCache:    make(map[domain.AppID]cachedAppIcon),
	}, nil
}

func (s *ClipboardService) Paused() bool {
	return s.paused.Load()
}

func (s *ClipboardService) SetPaused(paused bool) {
	s.paused.Store(paused)
}

func (s *ClipboardService) TogglePaused() bool {
	for {
		cur := s.paused.Load()
		next := !cur
		if s.paused.CompareAndSwap(cur, next) {
			return next
		}
	}
}

func (s *ClipboardService) HandleChange(ctx context.Context) (captured bool, itemID domain.ClipItemID, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	snap, ok := s.snapshotClipboard()
	if !ok {
		return false, "", nil
	}
	return s.processSnapshot(ctx, snap)
}

func (s *ClipboardService) Start(subscribe func(fn func()) func()) (stop func()) {
	if subscribe == nil {
		return func() {}
	}

	workerCtx, cancel := context.WithCancel(context.Background())
	queue := make(chan clipboardSnapshot, defaultClipboardQueueSize)

	var (
		mu       sync.Mutex
		stopped  bool
		stopOnce sync.Once
		wg       sync.WaitGroup
	)

	wg.Add(1)
	go func() {
		defer wg.Done()
		for snap := range queue {
			_, _, _ = s.processSnapshot(workerCtx, snap)
		}
	}()

	unsub := subscribe(func() {
		mu.Lock()
		if stopped {
			mu.Unlock()
			return
		}
		mu.Unlock()

		snap, ok := s.snapshotClipboard()
		if !ok {
			return
		}

		mu.Lock()
		if !stopped {
			select {
			case queue <- snap:
			default:
			}
		}
		mu.Unlock()
	})

	return func() {
		stopOnce.Do(func() {
			if unsub != nil {
				unsub()
			}
			mu.Lock()
			stopped = true
			close(queue)
			mu.Unlock()
			wg.Wait()
			cancel()
		})
	}
}

func (s *ClipboardService) PruneExpiredHistory(ctx context.Context) (storage.ClearHistoryResult, error) {
	if s.canAutoPrune != nil && !s.canAutoPrune() {
		return storage.ClearHistoryResult{}, nil
	}
	if s.settings == nil {
		return storage.ClearHistoryResult{}, nil
	}
	dur, ok := s.settings.Get().Retention.Duration()
	if !ok || dur <= 0 {
		return storage.ClearHistoryResult{}, nil
	}
	cutoffMs := s.now().Add(-dur).UnixMilli()
	if cutoffMs <= 0 {
		return storage.ClearHistoryResult{}, nil
	}
	return s.store.PruneExpiredHistory(ctx, cutoffMs)
}

func (s *ClipboardService) privacyRules() domain.PrivacyRules {
	if s.settings == nil {
		return domain.DefaultPrivacyRules()
	}
	return s.settings.PrivacyRules()
}

func (s *ClipboardService) fetchLinkPreviewsEnabled() bool {
	if s.settings == nil {
		return true
	}
	return s.settings.Get().FetchLinkPreviews
}

func (s *ClipboardService) snapshotClipboard() (clipboardSnapshot, bool) {
	if s.Paused() {
		return clipboardSnapshot{}, false
	}
	if s.canRecord != nil && !s.canRecord() {
		return clipboardSnapshot{}, false
	}

	formats := s.source.Formats()
	if len(formats) == 0 {
		return clipboardSnapshot{}, false
	}

	rules := s.privacyRules()
	if domain.ShouldIgnoreFormatMarkers(formats, rules) {
		return clipboardSnapshot{}, false
	}

	if canIncludeFmt, hasCanInclude := findFormatFold(formats, domain.CanIncludeInClipboardHistoryFormat); hasCanInclude && rules.IgnoreConfidential {
		data, err := s.source.ReadFormat(canIncludeFmt)
		if err != nil || domain.ShouldIgnoreCanIncludeHistory(data) {
			return clipboardSnapshot{}, false
		}
	}

	var (
		frontApp    platform.FrontmostAppInfo
		hasFrontApp bool
	)
	if s.frontApp != nil {
		if info, err := s.frontApp.FrontmostApp(); err == nil && strings.TrimSpace(string(info.AppID)) != "" {
			frontApp = info
			hasFrontApp = true
			if domain.ShouldIgnoreApp(frontApp.AppID, rules) {
				return clipboardSnapshot{}, false
			}
		}
	}

	probe, reps := readRepresentations(s.source, formats)
	return clipboardSnapshot{
		probe:        probe,
		reps:         reps,
		frontApp:     frontApp,
		hasFrontApp:  hasFrontApp,
		capturedAtMs: s.now().UnixMilli(),
	}, true
}

// readRepresentations reads the formats a clip keeps, and what tells its kind.
func readRepresentations(source ClipboardSource, formats []string) (domain.ClipboardProbe, []storage.RawRepresentation) {
	probe := domain.ClipboardProbe{
		Formats: append([]string(nil), formats...),
	}
	reps := make([]storage.RawRepresentation, 0, 4)
	addedRep := make(map[string]struct{}, 4)
	appendRep := func(format string, data []byte) {
		if len(data) == 0 {
			return
		}
		key := strings.ToLower(strings.TrimSpace(format))
		if key == "" {
			return
		}
		if _, exists := addedRep[key]; exists {
			return
		}
		addedRep[key] = struct{}{}
		cloned := make([]byte, len(data))
		copy(cloned, data)
		reps = append(reps, storage.RawRepresentation{
			Format: format,
			Data:   cloned,
		})
	}

	if hasFileListFormat(formats) {
		if files, err := source.ReadFiles(); err == nil && len(files) > 0 {
			probe.Files = files
			appendRep("application/x-mygo-file-list", []byte(strings.Join(files, "\n")))
		}
	}

	if uriFmt, ok := findFormatFold(formats, "text/uri-list"); ok {
		if rawURI, err := source.ReadFormat(uriFmt); err == nil && len(rawURI) > 0 {
			probe.URIList = parseURIListBytes(rawURI)
			appendRep("text/uri-list", rawURI)
		} else if len(probe.Files) == 0 {
			if files, err := source.ReadFiles(); err == nil && len(files) > 0 {
				probe.Files = files
				appendRep("application/x-mygo-file-list", []byte(strings.Join(files, "\n")))
			}
		}
	}

	if imgFmt, ok := findImageFormat(formats); ok {
		imgBytes := source.ReadImage()
		if len(imgBytes) == 0 {
			if rawImg, err := source.ReadFormat(imgFmt); err == nil {
				imgBytes = rawImg
			}
		}
		if len(imgBytes) > 0 {
			detectedMIME := detectImageMIME(imgBytes, imgFmt)
			probe.ImageBytes = imgBytes
			probe.ImageFormat = detectedMIME
			appendRep(detectedMIME, imgBytes)
		}
	}

	if htmlFmt, ok := findHTMLFormat(formats); ok {
		htmlStr := source.ReadHTML()
		if htmlStr == "" {
			if rawHTML, err := source.ReadFormat(htmlFmt); err == nil {
				htmlStr = string(rawHTML)
			}
		}
		if htmlStr != "" {
			probe.HTML = htmlStr
			appendRep("text/html", []byte(htmlStr))
		}
	}

	if rtfFmt, ok := findRTFFormat(formats); ok {
		if rtfBytes, err := source.ReadFormat(rtfFmt); err == nil && len(rtfBytes) > 0 {
			probe.RTF = rtfBytes
			appendRep("text/rtf", rtfBytes)
		}
	}

	if textFmt, ok := findTextFormat(formats); ok {
		text := source.ReadText()
		if text == "" {
			if rawText, err := source.ReadFormat(textFmt); err == nil {
				text = string(rawText)
			}
		}
		if text != "" {
			probe.Text = text
			appendRep("text/plain", []byte(text))
		}
	}

	if colorFmt, ok := findFormatFold(formats, domain.AppleColorFormat); ok {
		if rawColor, err := source.ReadFormat(colorFmt); err == nil && len(rawColor) > 0 {
			appendRep(domain.AppleColorFormat, rawColor)
		}
		if probe.Text == "" {
			if text := source.ReadText(); text != "" {
				probe.Text = text
				appendRep("text/plain", []byte(text))
			}
		}
	}

	return probe, reps
}

func (s *ClipboardService) processSnapshot(ctx context.Context, snap clipboardSnapshot) (bool, domain.ClipItemID, error) {
	classified := domain.Classify(snap.probe)
	if !classified.Valid {
		return false, "", nil
	}

	defer s.store.Blobs().Hold()()
	var extraRefs []storage.BlobRefEntry
	if classified.Kind == domain.KindImage && classified.Metadata.Image != nil && len(snap.probe.ImageBytes) > 0 {
		var err error
		extraRefs, err = attachImageThumb(s.store, classified.Metadata.Image, snap.probe.ImageBytes)
		if err != nil {
			return false, "", err
		}
	}

	if classified.Kind == domain.KindFile && classified.Metadata.File != nil {
		enrichFileMetadata(classified.Metadata.File)
	}

	var sourceAppID domain.AppID
	if snap.hasFrontApp && snap.frontApp.AppID != "" {
		appRecord := s.resolveSourceApp(snap.frontApp, snap.capturedAtMs)
		if err := s.store.UpsertSourceApp(ctx, appRecord); err != nil {
			return false, "", err
		}
		sourceAppID = appRecord.AppID
	}

	res, err := s.store.UpsertClipItem(ctx, storage.UpsertClipInput{
		ContentHash:     classified.ContentHash,
		Kind:            classified.Kind,
		PlainText:       classified.PlainText,
		Metadata:        classified.Metadata,
		SourceAppID:     sourceAppID,
		CreatedAtMs:     snap.capturedAtMs,
		Representations: snap.reps,
		ExtraBlobRefs:   extraRefs,
	})
	if err != nil {
		return false, "", err
	}

	if classified.Kind == domain.KindFile && classified.Metadata.File != nil {
		s.fileAccess.Remember(ctx, res.ID, classified.Metadata.File.Paths)
	}

	if classified.Kind == domain.KindLink &&
		classified.Metadata.Link != nil &&
		!res.Deduplicated &&
		s.linkFetcher != nil &&
		s.fetchLinkPreviewsEnabled() {
		s.linkFetcher.Enqueue(res.ID, classified.Metadata.Link.URL)
	}

	if s.onCaptured != nil {
		s.onCaptured(res)
	}

	return true, res.ID, nil
}

func (s *ClipboardService) resolveSourceApp(info platform.FrontmostAppInfo, nowMs int64) domain.SourceApp {
	s.iconMu.Lock()
	cached, found := s.iconCache[info.AppID]
	s.iconMu.Unlock()

	accent := DefaultAccentHex
	iconPath := ""

	if found && cached.appPath == info.AppPath && (cached.iconPath == "" || fileExists(cached.iconPath)) {
		accent = cached.accentHex
		iconPath = cached.iconPath
	} else {
		if s.iconLoader != nil && strings.TrimSpace(info.AppPath) != "" {
			if pngBytes, err := s.iconLoader(info.AppPath, defaultAppIconSize); err == nil && len(pngBytes) > 0 {
				accent = ExtractAccentHex(pngBytes)
				if storedPath, putErr := s.store.Blobs().PutAppIcon(string(info.AppID), pngBytes); putErr == nil {
					iconPath = storedPath
				}
			}
		}
		s.iconMu.Lock()
		s.iconCache[info.AppID] = cachedAppIcon{
			appPath:   info.AppPath,
			accentHex: accent,
			iconPath:  iconPath,
		}
		s.iconMu.Unlock()
	}

	displayName := strings.TrimSpace(info.DisplayName)
	if displayName == "" {
		displayName = info.AppID.String()
	}

	return domain.SourceApp{
		AppID:       info.AppID,
		DisplayName: displayName,
		AppPath:     info.AppPath,
		AccentHex:   accent,
		IconPath:    iconPath,
		UpdatedAtMs: nowMs,
	}
}

func enrichFileMetadata(meta *domain.FileMeta) {
	if meta == nil || len(meta.Paths) == 0 {
		return
	}
	var totalBytes int64
	isDir := false
	for i, p := range meta.Paths {
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		if i == 0 && info.IsDir() {
			isDir = true
		}
		if !info.IsDir() && info.Size() > 0 {
			totalBytes += info.Size()
		}
	}
	meta.IsDirectory = isDir
	meta.TotalBytes = totalBytes
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func parseURIListBytes(raw []byte) []string {
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

func findFormatFold(formats []string, target string) (string, bool) {
	for _, f := range formats {
		if strings.EqualFold(strings.TrimSpace(f), target) {
			return f, true
		}
	}
	return "", false
}

func hasFileListFormat(formats []string) bool {
	for _, f := range formats {
		switch strings.ToLower(strings.TrimSpace(f)) {
		case "application/x-mygo-file-list", "public.file-url", "cf_hdrop", "filedrop":
			return true
		}
	}
	return false
}

func findImageFormat(formats []string) (string, bool) {
	for _, f := range formats {
		switch strings.ToLower(strings.TrimSpace(f)) {
		case "image/png", "public.png",
			"image/jpeg", "image/jpg", "public.jpeg",
			"image/tiff", "public.tiff",
			"image/gif", "com.compuserve.gif",
			"image/webp", "org.webmproject.webp",
			"image/bmp", "com.microsoft.bmp", "cf_dib", "cf_dibv5", "cf_bitmap",
			"public.image":
			return f, true
		}
	}
	return "", false
}

func detectImageMIME(data []byte, fallbackFormat string) string {
	switch {
	case len(data) >= 8 && data[0] == 0x89 && data[1] == 'P' && data[2] == 'N' && data[3] == 'G':
		return "image/png"
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return "image/jpeg"
	case len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"):
		return "image/gif"
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "image/webp"
	case len(data) >= 4 && ((data[0] == 'I' && data[1] == 'I' && data[2] == 42 && data[3] == 0) || (data[0] == 'M' && data[1] == 'M' && data[2] == 0 && data[3] == 42)):
		return "image/tiff"
	case len(data) >= 2 && data[0] == 'B' && data[1] == 'M':
		return "image/bmp"
	}
	switch strings.ToLower(strings.TrimSpace(fallbackFormat)) {
	case "image/png", "public.png":
		return "image/png"
	case "image/jpeg", "image/jpg", "public.jpeg":
		return "image/jpeg"
	case "image/gif", "com.compuserve.gif":
		return "image/gif"
	case "image/webp", "org.webmproject.webp":
		return "image/webp"
	case "image/tiff", "public.tiff":
		return "image/tiff"
	case "image/bmp", "com.microsoft.bmp", "cf_dib", "cf_dibv5", "cf_bitmap":
		return "image/bmp"
	default:
		trimmed := strings.TrimSpace(fallbackFormat)
		if trimmed != "" {
			return trimmed
		}
		return "application/octet-stream"
	}
}

func findHTMLFormat(formats []string) (string, bool) {
	for _, f := range formats {
		switch strings.ToLower(strings.TrimSpace(f)) {
		case "text/html", "public.html", "html format":
			return f, true
		}
	}
	return "", false
}

func findRTFFormat(formats []string) (string, bool) {
	for _, f := range formats {
		switch strings.ToLower(strings.TrimSpace(f)) {
		case "text/rtf", "public.rtf", "rich text format", "application/rtf":
			return f, true
		}
	}
	return "", false
}

func findTextFormat(formats []string) (string, bool) {
	for _, f := range formats {
		switch strings.ToLower(strings.TrimSpace(f)) {
		case "text/plain", "public.utf8-plain-text", "public.utf16-external-plain-text", "public.text",
			"cf_unicodetext", "cf_text", "text/markdown", "net.daringfireball.markdown":
			return f, true
		}
	}
	return "", false
}
