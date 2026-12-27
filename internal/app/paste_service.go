package app

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/transfer"

	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/platform"
	"github.com/DeepenLau/HamClip/internal/storage"
)

const (
	defaultDarwinSettleDelay  = 35 * time.Millisecond
	defaultWindowsSettleDelay = 30 * time.Millisecond
	// defaultPasteGap is how long an app gets to read one paste from the
	// clipboard before the next one replaces it.
	defaultPasteGap         = 200 * time.Millisecond
	internalClipboardFormat = transfer.Format(domain.InternalClipboardFormat)
)

var (
	ErrNilClipboardWriter  = errors.New("app: clipboard writer is required")
	ErrNilItemOpener       = errors.New("app: item opener is required")
	ErrEmptyPasteSelection = errors.New("app: no items selected to paste")
	ErrItemNotOpenable     = errors.New("app: item cannot be opened")
	ErrEmptyTextItem       = errors.New("app: text item cannot be empty")
	ErrEmptyPastePayload   = errors.New("app: item has no clipboard data to write")
)

type ClipboardWriter interface {
	Write(data transfer.Data) error
}

type ItemOpener interface {
	OpenURL(rawURL string) error
	OpenPath(path string) error
}

type SoundPlayer interface {
	Beep()
}

type PasteSystem interface {
	platform.AccessibilityChecker
	platform.PasteInjector
}

type PasteMode int

const (
	PasteModeInjected PasteMode = iota
	PasteModeCopiedOnly
	PasteModeFallbackAccessibility
)

func (m PasteMode) String() string {
	switch m {
	case PasteModeInjected:
		return "injected"
	case PasteModeCopiedOnly:
		return "copied_only"
	case PasteModeFallbackAccessibility:
		return "fallback_accessibility"
	default:
		return fmt.Sprintf("PasteMode(%d)", int(m))
	}
}

type PasteRequest struct {
	ItemIDs      []domain.ClipItemID
	PlainText    bool
	CopyOnly     bool
	BeforeInject func()
}

type PasteOutcome struct {
	Mode               PasteMode
	ItemCount          int
	NeedsAccessibility bool
	// Unreached is how many of the last requested items were not pasted
	// because the permission or a paste failed. It is set on errors too.
	Unreached int
}

type PasteServiceConfig struct {
	Store          *storage.Store
	Writer         ClipboardWriter
	System         PasteSystem
	Opener         ItemOpener
	Sound          SoundPlayer
	Settings       *SettingsStore
	FileAccess     *FileAccess
	CanDirectPaste func() bool
	SettleDelay    time.Duration
	Now            func() time.Time
}

type PasteService struct {
	store          *storage.Store
	writer         ClipboardWriter
	system         PasteSystem
	opener         ItemOpener
	sound          SoundPlayer
	settings       *SettingsStore
	files          *FileAccess
	canDirectPaste func() bool
	now            func() time.Time

	SettleDelay time.Duration
	PasteGap    time.Duration

	pasteMu    sync.Mutex
	lastPasted time.Time
}

func DefaultPasteSettleDelay() time.Duration {
	if runtime.GOOS == "darwin" {
		return defaultDarwinSettleDelay
	}
	return defaultWindowsSettleDelay
}

func NewPasteService(cfg PasteServiceConfig) (*PasteService, error) {
	if cfg.Store == nil {
		return nil, ErrNilStore
	}
	if cfg.Writer == nil {
		return nil, ErrNilClipboardWriter
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	settleDelay := DefaultPasteSettleDelay()
	if cfg.SettleDelay > 0 {
		settleDelay = cfg.SettleDelay
	} else if cfg.SettleDelay < 0 {
		settleDelay = 0
	}

	return &PasteService{
		store:          cfg.Store,
		writer:         cfg.Writer,
		system:         cfg.System,
		opener:         cfg.Opener,
		sound:          cfg.Sound,
		settings:       cfg.Settings,
		files:          cfg.FileAccess,
		canDirectPaste: cfg.CanDirectPaste,
		now:            nowFn,
		SettleDelay:    settleDelay,
		PasteGap:       defaultPasteGap,
	}, nil
}

// Paste pastes the items at once, as one piece of content.
func (s *PasteService) Paste(ctx context.Context, req PasteRequest) (PasteOutcome, error) {
	return s.paste(ctx, req, func(items []domain.ClipItem) [][]domain.ClipItem {
		return [][]domain.ClipItem{items}
	})
}

func (s *PasteService) allowsDirectPaste() bool {
	return s.canDirectPaste == nil || s.canDirectPaste()
}

// PasteInTurn pastes the items one after the other in as few pastes as keep
// every one of them whole: text joins the text next to it, line by line,
// files join files, and an image goes alone.
func (s *PasteService) PasteInTurn(ctx context.Context, req PasteRequest) (PasteOutcome, error) {
	if !s.allowsDirectPaste() || s.system == nil || !s.system.CanPaste() {
		// The user pastes this one, and has one paste to do it with.
		return s.Paste(ctx, req)
	}
	return s.paste(ctx, req, groupForPasting)
}

func groupForPasting(items []domain.ClipItem) [][]domain.ClipItem {
	joins := func(a, b domain.ClipKind) bool {
		isText := func(k domain.ClipKind) bool { return k != domain.KindImage && k != domain.KindFile }
		return isText(a) && isText(b) || a == domain.KindFile && b == domain.KindFile
	}
	var groups [][]domain.ClipItem
	for i, item := range items {
		if i > 0 && joins(items[i-1].Kind, item.Kind) {
			groups[len(groups)-1] = append(groups[len(groups)-1], item)
		} else {
			groups = append(groups, []domain.ClipItem{item})
		}
	}
	return groups
}

func (s *PasteService) paste(
	ctx context.Context,
	req PasteRequest,
	group func([]domain.ClipItem) [][]domain.ClipItem,
) (PasteOutcome, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(req.ItemIDs) == 0 {
		return PasteOutcome{}, ErrEmptyPasteSelection
	}

	items := make([]domain.ClipItem, 0, len(req.ItemIDs))
	var asked []int // the place of each item in the request
	for i, id := range req.ItemIDs {
		item, err := s.loadItem(ctx, id)
		if err != nil {
			if errors.Is(err, storage.ErrNotFound) {
				continue
			}
			return PasteOutcome{Unreached: len(req.ItemIDs)}, err
		}
		items = append(items, item)
		asked = append(asked, i)
	}
	if len(items) == 0 {
		return PasteOutcome{}, storage.ErrNotFound
	}

	s.pasteMu.Lock()
	defer s.pasteMu.Unlock()

	outcome := PasteOutcome{ItemCount: len(items)}
	written := false
	var unreadable error
	first := 0
	unreached := func() int { return len(req.ItemIDs) - asked[first] }
	for _, part := range group(items) {
		data, err := s.buildTransferData(part, req.PlainText)
		if err != nil {
			// The others can still be pasted.
			unreadable = errors.Join(unreadable, err)
			outcome.ItemCount -= len(part)
			first += len(part)
			continue
		}
		if err := sleep(ctx, s.PasteGap-time.Since(s.lastPasted)); err != nil {
			return PasteOutcome{Unreached: unreached()}, err
		}
		if err := s.writer.Write(data); err != nil {
			return PasteOutcome{Unreached: unreached()}, err
		}
		if !written && req.BeforeInject != nil {
			req.BeforeInject()
		}
		written = true
		if outcome.Mode, err = s.inject(ctx, req.CopyOnly); err != nil {
			return PasteOutcome{Unreached: unreached()}, err
		}
		if outcome.Mode == PasteModeFallbackAccessibility {
			outcome.NeedsAccessibility = true
			outcome.Unreached = unreached()
			break
		}
		first += len(part)
	}
	if !written {
		return PasteOutcome{}, unreadable
	}
	s.playSound()
	return outcome, nil
}

// loadItem reads an item to hand it to another app, with its files readable.
func (s *PasteService) loadItem(ctx context.Context, id domain.ClipItemID) (domain.ClipItem, error) {
	item, err := s.store.GetClipItem(ctx, id)
	if err == nil && item.Kind == domain.KindFile {
		s.files.Restore(ctx, id)
	}
	return item, err
}

// inject presses the paste keys for what the clipboard holds.
func (s *PasteService) inject(ctx context.Context, copyOnly bool) (PasteMode, error) {
	if copyOnly || !s.allowsDirectPaste() {
		return PasteModeCopiedOnly, nil
	}
	if s.system == nil || !s.system.CanPaste() {
		return PasteModeFallbackAccessibility, nil
	}
	if err := sleep(ctx, s.SettleDelay); err != nil {
		return 0, err
	}
	if err := s.system.SendPaste(); err != nil {
		if errors.Is(err, platform.ErrAccessibilityDenied) {
			return PasteModeFallbackAccessibility, nil
		}
		return 0, err
	}
	s.lastPasted = time.Now()
	return PasteModeInjected, nil
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (s *PasteService) OpenItem(ctx context.Context, id domain.ClipItemID) error {
	if ctx == nil {
		ctx = context.Background()
	}

	item, err := s.loadItem(ctx, id)
	if err != nil {
		return err
	}

	switch item.Kind {
	case domain.KindLink:
		targetURL := ""
		if item.Metadata.Link != nil {
			targetURL = strings.TrimSpace(item.Metadata.Link.URL)
		}
		if targetURL == "" {
			targetURL = strings.TrimSpace(item.PlainText)
		}
		if targetURL == "" {
			return ErrItemNotOpenable
		}
		if s.opener == nil {
			return ErrNilItemOpener
		}
		return s.opener.OpenURL(targetURL)

	case domain.KindFile:
		paths := s.extractFilePaths(item)
		if len(paths) == 0 {
			return ErrItemNotOpenable
		}
		if s.opener == nil {
			return ErrNilItemOpener
		}
		return s.opener.OpenPath(paths[0])

	default:
		return ErrItemNotOpenable
	}
}

func (s *PasteService) CreateTextItem(ctx context.Context, text string, pinboardID *domain.PinboardID) (domain.ClipItemID, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(text) == "" {
		return "", ErrEmptyTextItem
	}

	var parsedPinboardID domain.PinboardID
	if pinboardID != nil {
		var err error
		parsedPinboardID, err = domain.ParsePinboardID(string(*pinboardID))
		if err != nil {
			return "", storage.ErrInvalidInput
		}
	}

	nowMs := s.now().UnixMilli()
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}

	classified := domain.ClassifyPlainText(text)
	if !classified.Valid {
		return "", ErrEmptyTextItem
	}

	res, err := s.store.UpsertClipItem(ctx, storage.UpsertClipInput{
		ContentHash: classified.ContentHash,
		Kind:        classified.Kind,
		PlainText:   classified.PlainText,
		Metadata:    classified.Metadata,
		CreatedAtMs: nowMs,
		Representations: []storage.RawRepresentation{
			{
				Format: string(transfer.Text),
				Data:   []byte(text),
			},
		},
	})
	if err != nil {
		return "", err
	}

	if pinboardID != nil {
		pin := s.store.MoveItem
		if res.Deduplicated {
			// The clip was there before, so it is not this pinboard's own.
			pin = s.store.PinItem
		}
		if err := pin(ctx, parsedPinboardID, res.ID, nowMs); err != nil {
			return "", err
		}
	}

	return res.ID, nil
}

// UpdateTextItem replaces an item's content with edited text. The text is
// reclassified, so a link edited to another valid link stays a link and a
// color stays a color; rich text loses its formatting and becomes plain text.
func (s *PasteService) UpdateTextItem(ctx context.Context, id domain.ClipItemID, text string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(text) == "" {
		return ErrEmptyTextItem
	}

	classified := domain.Classify(domain.ClipboardProbe{Text: text})
	if !classified.Valid {
		return ErrEmptyTextItem
	}

	return s.store.ReplaceClipItemContent(ctx, id, storage.ReplaceClipContentInput{
		ContentHash: classified.ContentHash,
		Kind:        classified.Kind,
		PlainText:   classified.PlainText,
		Metadata:    classified.Metadata,
		Representations: []storage.RawRepresentation{
			{
				Format: string(transfer.Text),
				Data:   []byte(text),
			},
		},
	})
}

func (s *PasteService) playSound() {
	if s.sound == nil {
		return
	}
	if s.settings != nil && !s.settings.Get().SoundEnabled {
		return
	}
	s.sound.Beep()
}

func (s *PasteService) buildTransferData(items []domain.ClipItem, plainText bool) (transfer.Data, error) {
	if len(items) == 1 {
		return s.buildSingleItemTransferData(items[0], plainText)
	}
	return s.buildMultiItemTransferData(items, plainText)
}

func (s *PasteService) buildSingleItemTransferData(item domain.ClipItem, plainText bool) (transfer.Data, error) {
	// An image has no text to paste, so it goes as it is rather than
	// replacing the clipboard with an empty string.
	if text := extractItemPlainText(item); plainText && (text != "" || item.Kind != domain.KindImage) {
		return transfer.New(transfer.NewItem(
			transfer.Bytes(transfer.Text, []byte(text)),
			internalMarkerRep(),
		)), nil
	}

	if item.Kind == domain.KindFile {
		paths := s.extractFilePaths(item)
		if len(paths) == 0 {
			return transfer.Data{}, ErrEmptyPastePayload
		}
		fileData, err := transfer.FileData(paths...)
		if err != nil {
			return transfer.Data{}, err
		}
		return mergeInternalMarker(fileData), nil
	}

	var b repBuilder

	if item.Kind == domain.KindLink {
		linkURL := extractLinkURL(item)
		if linkURL != "" {
			b.add(transfer.URIList, []byte(linkURL))
		}
	}

	for _, rep := range item.Representations {
		format, ok := sanitizeTransferFormat(rep.Format)
		if !ok || format == internalClipboardFormat {
			continue
		}
		payload, err := s.store.ReadRepresentationData(rep)
		if err != nil {
			return transfer.Data{}, err
		}
		b.add(format, payload)
	}

	switch item.Kind {
	case domain.KindLink:
		linkURL := extractLinkURL(item)
		if linkURL != "" {
			b.add(transfer.Text, []byte(linkURL))
		}
	case domain.KindRichText:
		if plain := extractItemPlainText(item); plain != "" {
			b.add(transfer.Text, []byte(plain))
		}
	case domain.KindText, domain.KindColor:
		if plain := extractItemPlainText(item); plain != "" {
			b.add(transfer.Text, []byte(plain))
		}
	}

	if b.len() == 0 {
		return transfer.Data{}, ErrEmptyPastePayload
	}

	b.add(internalClipboardFormat, []byte("1"))
	return transfer.New(transfer.NewItem(b.reps...)), nil
}

func (s *PasteService) buildMultiItemTransferData(items []domain.ClipItem, plainText bool) (transfer.Data, error) {
	if !plainText && allItemsKind(items, domain.KindFile) {
		paths := make([]string, 0, len(items))
		for _, item := range items {
			paths = append(paths, s.extractFilePaths(item)...)
		}
		if len(paths) == 0 {
			return transfer.Data{}, ErrEmptyPastePayload
		}
		fileData, err := transfer.FileData(paths...)
		if err != nil {
			return transfer.Data{}, err
		}
		return mergeInternalMarker(fileData), nil
	}

	parts := make([]string, 0, len(items))
	for _, item := range items {
		parts = append(parts, extractItemPlainText(item))
	}
	joined := strings.Join(parts, "\n")
	return transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.Text, []byte(joined)),
		internalMarkerRep(),
	)), nil
}

func (s *PasteService) extractFilePaths(item domain.ClipItem) []string {
	if item.Metadata.File != nil && len(item.Metadata.File.Paths) > 0 {
		out := make([]string, 0, len(item.Metadata.File.Paths))
		for _, p := range item.Metadata.File.Paths {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		if len(out) > 0 {
			return out
		}
	}

	for _, rep := range item.Representations {
		if !strings.EqualFold(strings.TrimSpace(rep.Format), string(transfer.FileList)) {
			continue
		}
		raw, err := s.store.ReadRepresentationData(rep)
		if err != nil || len(raw) == 0 {
			continue
		}
		lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
		out := make([]string, 0, len(lines))
		for _, line := range lines {
			if trimmed := strings.TrimSpace(line); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

func allItemsKind(items []domain.ClipItem, kind domain.ClipKind) bool {
	for _, item := range items {
		if item.Kind != kind {
			return false
		}
	}
	return len(items) > 0
}

func extractLinkURL(item domain.ClipItem) string {
	if item.Metadata.Link != nil {
		if raw := strings.TrimSpace(item.Metadata.Link.URL); raw != "" {
			return raw
		}
	}
	return strings.TrimSpace(item.PlainText)
}

func extractItemPlainText(item domain.ClipItem) string {
	if item.PlainText != "" {
		return item.PlainText
	}
	if item.Metadata.Link != nil && item.Metadata.Link.URL != "" {
		return item.Metadata.Link.URL
	}
	if item.Metadata.Color != nil && item.Metadata.Color.Hex != "" {
		return item.Metadata.Color.Hex
	}
	if item.Metadata.File != nil && len(item.Metadata.File.Paths) > 0 {
		return strings.Join(item.Metadata.File.Paths, "\n")
	}
	return ""
}

func internalMarkerRep() transfer.Representation {
	return transfer.Bytes(internalClipboardFormat, []byte("1"))
}

func mergeInternalMarker(data transfer.Data) transfer.Data {
	items := data.Items()
	if len(items) == 0 {
		return transfer.New(transfer.NewItem(internalMarkerRep()))
	}
	out := make([]transfer.Item, len(items))
	copy(out, items)

	first := items[0]
	if slices.Contains(first.Formats(), internalClipboardFormat) {
		return transfer.New(out...)
	}

	reps := make([]transfer.Representation, 0, len(first.Formats())+1)
	for _, f := range first.Formats() {
		b, err := first.Read(f)
		if err != nil {
			continue
		}
		reps = append(reps, transfer.Bytes(f, b))
	}
	reps = append(reps, internalMarkerRep())
	out[0] = transfer.NewItem(reps...)
	return transfer.New(out...)
}

type repBuilder struct {
	reps []transfer.Representation
	seen map[transfer.Format]struct{}
}

func (b *repBuilder) add(format transfer.Format, data []byte) {
	if b.seen == nil {
		b.seen = make(map[transfer.Format]struct{}, 4)
	}
	if _, exists := b.seen[format]; exists {
		return
	}
	b.seen[format] = struct{}{}
	b.reps = append(b.reps, transfer.Bytes(format, data))
}

func (b *repBuilder) len() int {
	return len(b.reps)
}

func sanitizeTransferFormat(raw string) (transfer.Format, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, "\x00\r\n") {
		return "", false
	}
	return transfer.Format(trimmed), true
}
