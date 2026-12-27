package app

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"

	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/platform"
	"github.com/DeepenLau/HamClip/internal/storage"
)

type fakeClipboardWriter struct {
	mu      sync.Mutex
	writes  []transfer.Data
	err     error
	onWrite func()
}

func (f *fakeClipboardWriter) Write(data transfer.Data) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.onWrite != nil {
		f.onWrite()
	}
	if f.err != nil {
		return f.err
	}
	f.writes = append(f.writes, data)
	return nil
}

func (f *fakeClipboardWriter) lastWrite(t *testing.T) transfer.Data {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.writes) == 0 {
		t.Fatal("expected at least one clipboard write, got 0")
	}
	return f.writes[len(f.writes)-1]
}

type fakePasteSystem struct {
	mu            sync.Mutex
	accessible    bool
	sendErr       error
	sendCalls     int
	onSendPasteFn func()
}

func (f *fakePasteSystem) HasAccessibility() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.accessible
}

func (f *fakePasteSystem) CanPaste() bool { return f.HasAccessibility() }

func (f *fakePasteSystem) RequestAccessibility() bool { return false }

func (f *fakePasteSystem) SendPaste() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sendCalls++
	if f.onSendPasteFn != nil {
		f.onSendPasteFn()
	}
	return f.sendErr
}

type fakeItemOpener struct {
	mu      sync.Mutex
	urls    []string
	paths   []string
	urlErr  error
	pathErr error
}

func (f *fakeItemOpener) OpenURL(rawURL string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.urls = append(f.urls, rawURL)
	return f.urlErr
}

func (f *fakeItemOpener) OpenPath(path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paths = append(f.paths, path)
	return f.pathErr
}

type fakeSoundPlayer struct {
	mu     sync.Mutex
	beeps  int
	onBeep func()
}

func (f *fakeSoundPlayer) Beep() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.beeps++
	if f.onBeep != nil {
		f.onBeep()
	}
}

type transferDataClipboardSource struct {
	data           transfer.Data
	formatsCalls   int
	payloadReads   int
	readFormatHits int
}

func (a *transferDataClipboardSource) Formats() []string {
	a.formatsCalls++
	formats := a.data.Formats()
	out := make([]string, len(formats))
	for i, f := range formats {
		out[i] = string(f)
	}
	return out
}

func (a *transferDataClipboardSource) ReadFormat(format string) ([]byte, error) {
	a.readFormatHits++
	a.payloadReads++
	return a.data.Read(transfer.Format(format))
}

func (a *transferDataClipboardSource) ReadText() string {
	a.payloadReads++
	b, err := a.data.Read(transfer.Text)
	if err != nil {
		return ""
	}
	return string(b)
}

func (a *transferDataClipboardSource) ReadHTML() string {
	a.payloadReads++
	b, err := a.data.Read(transfer.HTML)
	if err != nil {
		return ""
	}
	return string(b)
}

func (a *transferDataClipboardSource) ReadImage() []byte {
	a.payloadReads++
	b, err := a.data.Read(transfer.PNG)
	if err != nil {
		return nil
	}
	return b
}

func (a *transferDataClipboardSource) ReadFiles() ([]string, error) {
	a.payloadReads++
	return a.data.Files()
}

func assertHasInternalMarker(t *testing.T, data transfer.Data) {
	t.Helper()
	got, err := data.Read(transfer.Format(domain.InternalClipboardFormat))
	if err != nil {
		t.Fatalf("expected %s marker in transfer.Data, got err=%v (formats=%v)", domain.InternalClipboardFormat, err, data.Formats())
	}
	if string(got) != "1" {
		t.Fatalf("internal marker payload = %q, want %q", string(got), "1")
	}
}

func mustUpsertClip(t *testing.T, store *storage.Store, in storage.UpsertClipInput) domain.ClipItemID {
	t.Helper()
	res, err := store.UpsertClipItem(context.Background(), in)
	if err != nil {
		t.Fatalf("UpsertClipItem: %v", err)
	}
	return res.ID
}

func TestPasteServiceSingleRichTextRestoresAllFormatsAndOrdersBeforeInject(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	htmlBytes := []byte("<p><strong>Hello</strong> HamClip</p>")
	rtfBytes := []byte(`{\rtf1\ansi {\b Hello} HamClip}`)
	plainBytes := []byte("Hello HamClip")

	richID := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("rich-item-1")),
		Kind:        domain.KindRichText,
		PlainText:   string(plainBytes),
		Metadata: domain.ClipMetadata{
			RichText: &domain.RichTextMeta{CharCount: len(plainBytes), LineCount: 1, FormatLabel: "HTML"},
		},
		CreatedAtMs: 1700000000001,
		Representations: []storage.RawRepresentation{
			{Format: "text/html", Data: htmlBytes},
			{Format: "text/rtf", Data: rtfBytes},
			{Format: "text/plain", Data: plainBytes},
		},
	})

	var events []string
	writer := &fakeClipboardWriter{
		onWrite: func() { events = append(events, "write") },
	}
	sys := &fakePasteSystem{
		accessible:    true,
		onSendPasteFn: func() { events = append(events, "send_paste") },
	}
	sound := &fakeSoundPlayer{
		onBeep: func() { events = append(events, "beep") },
	}

	svc, err := NewPasteService(PasteServiceConfig{
		Store:  store,
		Writer: writer,
		System: sys,
		Sound:  sound,
	})
	if err != nil {
		t.Fatalf("NewPasteService: %v", err)
	}
	svc.SettleDelay = 0

	outcome, err := svc.Paste(ctx, PasteRequest{
		ItemIDs: []domain.ClipItemID{richID},
		BeforeInject: func() {
			events = append(events, "before_inject")
		},
	})
	if err != nil {
		t.Fatalf("Paste: %v", err)
	}
	if outcome.Mode != PasteModeInjected || outcome.ItemCount != 1 || outcome.NeedsAccessibility {
		t.Fatalf("unexpected outcome: %+v", outcome)
	}

	wantOrder := []string{"write", "before_inject", "send_paste", "beep"}
	if !slices.Equal(events, wantOrder) {
		t.Fatalf("event order = %v, want %v", events, wantOrder)
	}

	written := writer.lastWrite(t)
	assertHasInternalMarker(t, written)

	gotHTML, err := written.Read(transfer.HTML)
	if err != nil || !bytes.Equal(gotHTML, htmlBytes) {
		t.Fatalf("HTML rep = %q err=%v, want %q", gotHTML, err, htmlBytes)
	}
	gotRTF, err := written.Read(transfer.Format("text/rtf"))
	if err != nil || !bytes.Equal(gotRTF, rtfBytes) {
		t.Fatalf("RTF rep = %q err=%v, want %q", gotRTF, err, rtfBytes)
	}
	gotPlain, err := written.Read(transfer.Text)
	if err != nil || !bytes.Equal(gotPlain, plainBytes) {
		t.Fatalf("Text rep = %q err=%v, want %q", gotPlain, err, plainBytes)
	}
}

func TestPasteServicePlainTextStripsRichFormattingAndUsesFallbacks(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	richID := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("rich-strip")),
		Kind:        domain.KindRichText,
		PlainText:   "Clean text",
		Metadata: domain.ClipMetadata{
			RichText: &domain.RichTextMeta{CharCount: 10, LineCount: 1, FormatLabel: "HTML"},
		},
		CreatedAtMs: 1700000001000,
		Representations: []storage.RawRepresentation{
			{Format: "text/html", Data: []byte("<b>Clean</b> <i>text</i>")},
			{Format: "text/rtf", Data: []byte(`{\rtf1\ansi Clean text}`)},
			{Format: "text/plain", Data: []byte("Clean text")},
		},
	})

	linkID := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("link-fallback")),
		Kind:        domain.KindLink,
		PlainText:   "",
		Metadata: domain.ClipMetadata{
			Link: &domain.LinkMeta{URL: "https://hamclip.dev/docs", Host: "hamclip.dev"},
		},
		CreatedAtMs: 1700000002000,
		Representations: []storage.RawRepresentation{
			{Format: "text/uri-list", Data: []byte("https://hamclip.dev/docs")},
		},
	})

	colorID := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("color-fallback")),
		Kind:        domain.KindColor,
		PlainText:   "",
		Metadata: domain.ClipMetadata{
			Color: &domain.ColorMeta{Hex: "#3B82F6", Red: 0.23, Green: 0.51, Blue: 0.96, Alpha: 1},
		},
		CreatedAtMs: 1700000003000,
		Representations: []storage.RawRepresentation{
			{Format: domain.AppleColorFormat, Data: []byte("raw-nscolor")},
		},
	})

	tmpDir := t.TempDir()
	path1 := filepath.Join(tmpDir, "alpha.txt")
	path2 := filepath.Join(tmpDir, "beta.txt")
	fileID := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("file-fallback")),
		Kind:        domain.KindFile,
		PlainText:   "",
		Metadata: domain.ClipMetadata{
			File: &domain.FileMeta{Paths: []string{path1, path2}, PrimaryName: "alpha.txt"},
		},
		CreatedAtMs: 1700000004000,
	})

	writer := &fakeClipboardWriter{}
	sys := &fakePasteSystem{accessible: true}
	svc, err := NewPasteService(PasteServiceConfig{
		Store:  store,
		Writer: writer,
		System: sys,
	})
	if err != nil {
		t.Fatalf("NewPasteService: %v", err)
	}
	svc.SettleDelay = 0

	cases := []struct {
		name     string
		id       domain.ClipItemID
		wantText string
	}{
		{name: "rich text strips HTML and RTF", id: richID, wantText: "Clean text"},
		{name: "link falls back to URL", id: linkID, wantText: "https://hamclip.dev/docs"},
		{name: "color falls back to hex", id: colorID, wantText: "#3B82F6"},
		{name: "file falls back to joined paths", id: fileID, wantText: path1 + "\n" + path2},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outcome, err := svc.Paste(ctx, PasteRequest{
				ItemIDs:   []domain.ClipItemID{tc.id},
				PlainText: true,
			})
			if err != nil {
				t.Fatalf("Paste(PlainText=true): %v", err)
			}
			if outcome.Mode != PasteModeInjected || outcome.ItemCount != 1 {
				t.Fatalf("unexpected outcome: %+v", outcome)
			}

			written := writer.lastWrite(t)
			assertHasInternalMarker(t, written)

			formats := written.Formats()
			if len(formats) != 2 {
				t.Fatalf("PlainText formats = %v, want only [text/plain %s]", formats, domain.InternalClipboardFormat)
			}
			if !slices.Contains(formats, transfer.Text) || !slices.Contains(formats, transfer.Format(domain.InternalClipboardFormat)) {
				t.Fatalf("unexpected formats: %v", formats)
			}
			gotText, err := written.Read(transfer.Text)
			if err != nil || string(gotText) != tc.wantText {
				t.Fatalf("plain text = %q err=%v, want %q", string(gotText), err, tc.wantText)
			}
		})
	}
}

func TestPasteServiceSingleItemRestoresLinkBlobImageFileAndColor(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	linkID := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("link-restore")),
		Kind:        domain.KindLink,
		PlainText:   "https://example.org/paste",
		Metadata: domain.ClipMetadata{
			Link: &domain.LinkMeta{URL: "https://example.org/paste", Host: "example.org"},
		},
		CreatedAtMs: 1700000010000,
		Representations: []storage.RawRepresentation{
			{Format: "text/plain", Data: []byte("https://example.org/paste")},
		},
	})

	largeImg := image.NewNRGBA(image.Rect(0, 0, 220, 220))
	var state uint32 = 0x12345678
	for y := 0; y < 220; y++ {
		for x := 0; x < 220; x++ {
			state = state*1664525 + 1013904223
			largeImg.SetNRGBA(x, y, color.NRGBA{
				R: uint8(state >> 24),
				G: uint8(state >> 16),
				B: uint8(state >> 8),
				A: 255,
			})
		}
	}
	pngBytes := encodeTestPNG(t, largeImg)
	if len(pngBytes) <= domain.InlineThresholdBytes {
		t.Fatalf("expected test PNG > %d bytes to exercise blob storage, got %d", domain.InlineThresholdBytes, len(pngBytes))
	}

	imgID := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes(pngBytes),
		Kind:        domain.KindImage,
		Metadata: domain.ClipMetadata{
			Image: &domain.ImageMeta{PixelWidth: 220, PixelHeight: 220, ByteSize: len(pngBytes), FormatLabel: "PNG"},
		},
		CreatedAtMs: 1700000011000,
		Representations: []storage.RawRepresentation{
			{Format: "image/png", Data: pngBytes},
		},
	})

	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "report.pdf")
	fileID := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("file-restore")),
		Kind:        domain.KindFile,
		PlainText:   filePath,
		Metadata: domain.ClipMetadata{
			File: &domain.FileMeta{Paths: []string{filePath}, PrimaryName: "report.pdf"},
		},
		CreatedAtMs: 1700000012000,
	})

	colorBlob := []byte("apple-color-bytes")
	colorID := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("color-restore")),
		Kind:        domain.KindColor,
		PlainText:   "#10B981",
		Metadata: domain.ClipMetadata{
			Color: &domain.ColorMeta{Hex: "#10B981", Red: 0.06, Green: 0.72, Blue: 0.50, Alpha: 1},
		},
		CreatedAtMs: 1700000013000,
		Representations: []storage.RawRepresentation{
			{Format: domain.AppleColorFormat, Data: colorBlob},
			{Format: "text/plain", Data: []byte("#10B981")},
		},
	})

	writer := &fakeClipboardWriter{}
	sys := &fakePasteSystem{accessible: true}
	svc, err := NewPasteService(PasteServiceConfig{
		Store:  store,
		Writer: writer,
		System: sys,
	})
	if err != nil {
		t.Fatalf("NewPasteService: %v", err)
	}
	svc.SettleDelay = 0

	if _, err := svc.Paste(ctx, PasteRequest{ItemIDs: []domain.ClipItemID{linkID}}); err != nil {
		t.Fatalf("Paste link: %v", err)
	}
	linkData := writer.lastWrite(t)
	assertHasInternalMarker(t, linkData)
	if urls, err := linkData.URLs(); err != nil || !slices.Equal(urls, []string{"https://example.org/paste"}) {
		t.Fatalf("link URLs = %v err=%v", urls, err)
	}
	if txt, err := linkData.Read(transfer.Text); err != nil || string(txt) != "https://example.org/paste" {
		t.Fatalf("link text = %q err=%v", string(txt), err)
	}

	if _, err := svc.Paste(ctx, PasteRequest{ItemIDs: []domain.ClipItemID{imgID}}); err != nil {
		t.Fatalf("Paste image: %v", err)
	}
	imgData := writer.lastWrite(t)
	assertHasInternalMarker(t, imgData)
	if gotPNG, err := imgData.Read(transfer.PNG); err != nil || !bytes.Equal(gotPNG, pngBytes) {
		t.Fatalf("image PNG bytes mismatch: len=%d want=%d err=%v", len(gotPNG), len(pngBytes), err)
	}

	if _, err := svc.Paste(ctx, PasteRequest{ItemIDs: []domain.ClipItemID{fileID}}); err != nil {
		t.Fatalf("Paste file: %v", err)
	}
	fileData := writer.lastWrite(t)
	assertHasInternalMarker(t, fileData)
	if gotFiles, err := fileData.Files(); err != nil || !slices.Equal(gotFiles, []string{filePath}) {
		t.Fatalf("files = %v err=%v, want [%s]", gotFiles, err, filePath)
	}

	if _, err := svc.Paste(ctx, PasteRequest{ItemIDs: []domain.ClipItemID{colorID}}); err != nil {
		t.Fatalf("Paste color: %v", err)
	}
	colorData := writer.lastWrite(t)
	assertHasInternalMarker(t, colorData)
	if gotColor, err := colorData.Read(transfer.Format(domain.AppleColorFormat)); err != nil || !bytes.Equal(gotColor, colorBlob) {
		t.Fatalf("apple color rep = %q err=%v, want %q", gotColor, err, colorBlob)
	}
	if gotText, err := colorData.Read(transfer.Text); err != nil || string(gotText) != "#10B981" {
		t.Fatalf("color text = %q err=%v, want #10B981", gotText, err)
	}
}

func TestPasteServiceMultiItemSelectionPreservesExactOrderAndMergesFiles(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	idA := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("multi-a")),
		Kind:        domain.KindText,
		PlainText:   "first",
		Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 5, LineCount: 1}},
		CreatedAtMs: 1700000020001,
	})
	idB := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("multi-b")),
		Kind:        domain.KindText,
		PlainText:   "second",
		Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 6, LineCount: 1}},
		CreatedAtMs: 1700000020002,
	})
	idC := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("multi-c")),
		Kind:        domain.KindLink,
		PlainText:   "https://third.example",
		Metadata:    domain.ClipMetadata{Link: &domain.LinkMeta{URL: "https://third.example", Host: "third.example"}},
		CreatedAtMs: 1700000020003,
	})

	tmpDir := t.TempDir()
	f1 := filepath.Join(tmpDir, "one.txt")
	f2 := filepath.Join(tmpDir, "two.txt")
	f3 := filepath.Join(tmpDir, "three.txt")

	fileID1 := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("file-group-1")),
		Kind:        domain.KindFile,
		PlainText:   f1 + "\n" + f2,
		Metadata:    domain.ClipMetadata{File: &domain.FileMeta{Paths: []string{f1, f2}, PrimaryName: "one.txt"}},
		CreatedAtMs: 1700000020010,
	})
	fileID2 := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("file-group-2")),
		Kind:        domain.KindFile,
		PlainText:   f3,
		Metadata:    domain.ClipMetadata{File: &domain.FileMeta{Paths: []string{f3}, PrimaryName: "three.txt"}},
		CreatedAtMs: 1700000020020,
	})

	writer := &fakeClipboardWriter{}
	sys := &fakePasteSystem{accessible: true}
	svc, err := NewPasteService(PasteServiceConfig{
		Store:  store,
		Writer: writer,
		System: sys,
	})
	if err != nil {
		t.Fatalf("NewPasteService: %v", err)
	}
	svc.SettleDelay = 0

	outcome, err := svc.Paste(ctx, PasteRequest{
		ItemIDs: []domain.ClipItemID{idC, idA, idB},
	})
	if err != nil {
		t.Fatalf("Paste multi text: %v", err)
	}
	if outcome.Mode != PasteModeInjected || outcome.ItemCount != 3 {
		t.Fatalf("unexpected outcome: %+v", outcome)
	}
	written := writer.lastWrite(t)
	assertHasInternalMarker(t, written)
	gotText, err := written.Read(transfer.Text)
	if err != nil || string(gotText) != "https://third.example\nfirst\nsecond" {
		t.Fatalf("joined text = %q err=%v, want %q", string(gotText), err, "https://third.example\nfirst\nsecond")
	}

	fileOutcome, err := svc.Paste(ctx, PasteRequest{
		ItemIDs: []domain.ClipItemID{fileID2, fileID1},
	})
	if err != nil {
		t.Fatalf("Paste multi file: %v", err)
	}
	if fileOutcome.Mode != PasteModeInjected || fileOutcome.ItemCount != 2 {
		t.Fatalf("unexpected file outcome: %+v", fileOutcome)
	}
	fileWritten := writer.lastWrite(t)
	assertHasInternalMarker(t, fileWritten)
	gotFiles, err := fileWritten.Files()
	wantFiles := []string{f3, f1, f2}
	if err != nil || !slices.Equal(gotFiles, wantFiles) {
		t.Fatalf("merged files = %v err=%v, want %v", gotFiles, err, wantFiles)
	}

	if _, err := svc.Paste(ctx, PasteRequest{
		ItemIDs:   []domain.ClipItemID{fileID2, fileID1},
		PlainText: true,
	}); err != nil {
		t.Fatalf("Paste multi file plain text: %v", err)
	}
	plainFileWritten := writer.lastWrite(t)
	assertHasInternalMarker(t, plainFileWritten)
	if slices.Contains(plainFileWritten.Formats(), transfer.FileList) {
		t.Fatalf("PlainText multi-file must not include FileList, formats=%v", plainFileWritten.Formats())
	}
	gotPlainPaths, err := plainFileWritten.Read(transfer.Text)
	wantPlainPaths := strings.Join(wantFiles, "\n")
	if err != nil || string(gotPlainPaths) != wantPlainPaths {
		t.Fatalf("plain file paths = %q err=%v, want %q", string(gotPlainPaths), err, wantPlainPaths)
	}
}

func TestPasteServiceCopyOnlyAndSoundSetting(t *testing.T) {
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

	textID := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("copy-only")),
		Kind:        domain.KindText,
		PlainText:   "copy without inject",
		Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 19, LineCount: 1}},
		CreatedAtMs: 1700000030000,
	})

	writer := &fakeClipboardWriter{}
	sys := &fakePasteSystem{accessible: true}
	sound := &fakeSoundPlayer{}
	svc, err := NewPasteService(PasteServiceConfig{
		Store:    store,
		Writer:   writer,
		System:   sys,
		Sound:    sound,
		Settings: settings,
	})
	if err != nil {
		t.Fatalf("NewPasteService: %v", err)
	}
	svc.SettleDelay = 0

	beforeInjectCalled := false
	outcome, err := svc.Paste(ctx, PasteRequest{
		ItemIDs:  []domain.ClipItemID{textID},
		CopyOnly: true,
		BeforeInject: func() {
			beforeInjectCalled = true
		},
	})
	if err != nil {
		t.Fatalf("Paste(CopyOnly): %v", err)
	}
	if outcome.Mode != PasteModeCopiedOnly || outcome.ItemCount != 1 || outcome.NeedsAccessibility {
		t.Fatalf("unexpected outcome: %+v", outcome)
	}
	if !beforeInjectCalled {
		t.Fatal("expected BeforeInject to be called on CopyOnly")
	}
	if sys.sendCalls != 0 {
		t.Fatalf("CopyOnly must never call SendPaste, got %d calls", sys.sendCalls)
	}
	if sound.beeps != 1 {
		t.Fatalf("expected 1 beep when SoundEnabled=true, got %d", sound.beeps)
	}
	assertHasInternalMarker(t, writer.lastWrite(t))

	if _, err := settings.Update(func(s *Settings) {
		s.SoundEnabled = false
	}); err != nil {
		t.Fatalf("Update settings: %v", err)
	}
	if _, err := svc.Paste(ctx, PasteRequest{
		ItemIDs:  []domain.ClipItemID{textID},
		CopyOnly: true,
	}); err != nil {
		t.Fatalf("Paste(CopyOnly, sound disabled): %v", err)
	}
	if sound.beeps != 1 {
		t.Fatalf("expected no additional beep when SoundEnabled=false, got %d", sound.beeps)
	}
}

func TestPasteServiceAccessibilityFallbackGracefully(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	textID := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("ax-fallback")),
		Kind:        domain.KindText,
		PlainText:   "fallback text",
		Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 13, LineCount: 1}},
		CreatedAtMs: 1700000040000,
	})

	t.Run("HasAccessibility false", func(t *testing.T) {
		writer := &fakeClipboardWriter{}
		sys := &fakePasteSystem{accessible: false}
		sound := &fakeSoundPlayer{}
		svc, err := NewPasteService(PasteServiceConfig{
			Store:  store,
			Writer: writer,
			System: sys,
			Sound:  sound,
		})
		if err != nil {
			t.Fatalf("NewPasteService: %v", err)
		}
		svc.SettleDelay = 0

		beforeInjectCalled := false
		outcome, err := svc.Paste(ctx, PasteRequest{
			ItemIDs: []domain.ClipItemID{textID},
			BeforeInject: func() {
				beforeInjectCalled = true
			},
		})
		if err != nil {
			t.Fatalf("expected nil err on accessibility fallback, got %v", err)
		}
		if outcome.Mode != PasteModeFallbackAccessibility || !outcome.NeedsAccessibility || outcome.ItemCount != 1 {
			t.Fatalf("unexpected outcome: %+v", outcome)
		}
		if !beforeInjectCalled {
			t.Fatal("expected BeforeInject to be called before accessibility fallback")
		}
		if sys.sendCalls != 0 {
			t.Fatalf("expected 0 SendPaste calls when HasAccessibility is false, got %d", sys.sendCalls)
		}
		if sound.beeps != 1 {
			t.Fatalf("expected 1 beep, got %d", sound.beeps)
		}
		written := writer.lastWrite(t)
		assertHasInternalMarker(t, written)
		if got, err := written.Read(transfer.Text); err != nil || string(got) != "fallback text" {
			t.Fatalf("written text = %q err=%v, want %q", string(got), err, "fallback text")
		}
	})

	t.Run("SendPaste returns ErrAccessibilityDenied", func(t *testing.T) {
		writer := &fakeClipboardWriter{}
		sys := &fakePasteSystem{
			accessible: true,
			sendErr:    platform.ErrAccessibilityDenied,
		}
		svc, err := NewPasteService(PasteServiceConfig{
			Store:  store,
			Writer: writer,
			System: sys,
		})
		if err != nil {
			t.Fatalf("NewPasteService: %v", err)
		}
		svc.SettleDelay = 0

		outcome, err := svc.Paste(ctx, PasteRequest{
			ItemIDs: []domain.ClipItemID{textID},
		})
		if err != nil {
			t.Fatalf("expected nil err when SendPaste returns ErrAccessibilityDenied, got %v", err)
		}
		if outcome.Mode != PasteModeFallbackAccessibility || !outcome.NeedsAccessibility || outcome.ItemCount != 1 {
			t.Fatalf("unexpected outcome: %+v", outcome)
		}
		if sys.sendCalls != 1 {
			t.Fatalf("expected 1 SendPaste attempt, got %d", sys.sendCalls)
		}
	})
}

func TestPasteServiceSettleDelayDefaultsAndContextCancellation(t *testing.T) {
	wantDefault := 30 * time.Millisecond
	if runtime.GOOS == "darwin" {
		wantDefault = 35 * time.Millisecond
	}
	if got := DefaultPasteSettleDelay(); got != wantDefault {
		t.Fatalf("DefaultPasteSettleDelay() = %v, want %v", got, wantDefault)
	}

	store := openTestStore(t)
	textID := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("cancel-settle")),
		Kind:        domain.KindText,
		PlainText:   "cancel me",
		Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 9, LineCount: 1}},
		CreatedAtMs: 1700000050000,
	})

	writer := &fakeClipboardWriter{}
	sys := &fakePasteSystem{accessible: true}
	svc, err := NewPasteService(PasteServiceConfig{
		Store:       store,
		Writer:      writer,
		System:      sys,
		SettleDelay: 250 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewPasteService: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	_, err = svc.Paste(ctx, PasteRequest{
		ItemIDs: []domain.ClipItemID{textID},
		BeforeInject: func() {
			cancel()
		},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled during settle delay, got %v", err)
	}
	if sys.sendCalls != 0 {
		t.Fatalf("SendPaste must not run after context cancel, got %d calls", sys.sendCalls)
	}
}

func TestPasteServiceOpenItemDispatchesLinkFileAndRejectsText(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	linkID := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("open-link")),
		Kind:        domain.KindLink,
		PlainText:   "https://github.com/DeepenLau/HamClip",
		Metadata: domain.ClipMetadata{
			Link: &domain.LinkMeta{URL: "https://github.com/DeepenLau/HamClip", Host: "github.com"},
		},
		CreatedAtMs: 1700000060001,
	})

	tmpDir := t.TempDir()
	firstPath := filepath.Join(tmpDir, "primary.txt")
	secondPath := filepath.Join(tmpDir, "secondary.txt")
	fileID := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("open-file")),
		Kind:        domain.KindFile,
		PlainText:   firstPath + "\n" + secondPath,
		Metadata: domain.ClipMetadata{
			File: &domain.FileMeta{Paths: []string{firstPath, secondPath}, PrimaryName: "primary.txt"},
		},
		CreatedAtMs: 1700000060002,
	})

	textID := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("open-text")),
		Kind:        domain.KindText,
		PlainText:   "plain note",
		Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 10, LineCount: 1}},
		CreatedAtMs: 1700000060003,
	})

	opener := &fakeItemOpener{}
	svc, err := NewPasteService(PasteServiceConfig{
		Store:  store,
		Writer: &fakeClipboardWriter{},
		Opener: opener,
	})
	if err != nil {
		t.Fatalf("NewPasteService: %v", err)
	}

	if err := svc.OpenItem(ctx, linkID); err != nil {
		t.Fatalf("OpenItem(link): %v", err)
	}
	if !slices.Equal(opener.urls, []string{"https://github.com/DeepenLau/HamClip"}) {
		t.Fatalf("opened URLs = %v, want [https://github.com/DeepenLau/HamClip]", opener.urls)
	}

	if err := svc.OpenItem(ctx, fileID); err != nil {
		t.Fatalf("OpenItem(file): %v", err)
	}
	if !slices.Equal(opener.paths, []string{firstPath}) {
		t.Fatalf("opened paths = %v, want [%s]", opener.paths, firstPath)
	}

	if err := svc.OpenItem(ctx, textID); !errors.Is(err, ErrItemNotOpenable) {
		t.Fatalf("OpenItem(text) err = %v, want ErrItemNotOpenable", err)
	}
	if len(opener.urls) != 1 || len(opener.paths) != 1 {
		t.Fatalf("non-openable item must not invoke opener: urls=%v paths=%v", opener.urls, opener.paths)
	}
}

func TestPasteServiceCreateTextItemPersistsAndOptionallyPins(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	fixedTime := time.Date(2026, 12, 22, 15, 30, 0, 0, time.UTC)
	svc, err := NewPasteService(PasteServiceConfig{
		Store:  store,
		Writer: &fakeClipboardWriter{},
		Now:    func() time.Time { return fixedTime },
	})
	if err != nil {
		t.Fatalf("NewPasteService: %v", err)
	}

	if _, err := svc.CreateTextItem(ctx, "   \n\t  ", nil); !errors.Is(err, ErrEmptyTextItem) {
		t.Fatalf("whitespace text err = %v, want ErrEmptyTextItem", err)
	}

	noteText := "https://hamclip.dev\nsecond line"
	noteID, err := svc.CreateTextItem(ctx, noteText, nil)
	if err != nil {
		t.Fatalf("CreateTextItem(history): %v", err)
	}
	noteItem, err := store.GetClipItem(ctx, noteID)
	if err != nil {
		t.Fatalf("GetClipItem: %v", err)
	}
	if noteItem.Kind != domain.KindText {
		t.Fatalf("Kind = %q, want %q", noteItem.Kind, domain.KindText)
	}
	if noteItem.PlainText != noteText {
		t.Fatalf("PlainText = %q, want %q", noteItem.PlainText, noteText)
	}
	if noteItem.Metadata.Text == nil || noteItem.Metadata.Text.LineCount != 2 || noteItem.Metadata.Text.CharCount != len([]rune(noteText)) {
		t.Fatalf("unexpected TextMeta: %+v", noteItem.Metadata.Text)
	}
	if len(noteItem.Representations) != 1 || noteItem.Representations[0].Format != "text/plain" {
		t.Fatalf("unexpected representations: %+v", noteItem.Representations)
	}

	classified := domain.Classify(domain.ClipboardProbe{Formats: []string{"text/plain"}, Text: noteText})
	if noteItem.ContentHash != classified.ContentHash {
		t.Fatalf("ContentHash = %q, want %q (matching domain.Classify)", noteItem.ContentHash, classified.ContentHash)
	}

	pb, err := store.CreatePinboard(ctx, "Prompts", "#10B981", fixedTime.UnixMilli())
	if err != nil {
		t.Fatalf("CreatePinboard: %v", err)
	}

	pinnedID, err := svc.CreateTextItem(ctx, "#FF5500", &pb.ID)
	if err != nil {
		t.Fatalf("CreateTextItem(pinned): %v", err)
	}
	pinnedItem, err := store.GetClipItem(ctx, pinnedID)
	if err != nil {
		t.Fatalf("GetClipItem(pinned): %v", err)
	}
	if pinnedItem.Kind != domain.KindText {
		t.Fatalf("pinned text item Kind = %q, want %q even for hex string", pinnedItem.Kind, domain.KindText)
	}

	pbItems, err := store.SearchClips(ctx, domain.SearchQuery{
		Filters: domain.SearchFilters{PinboardID: &pb.ID},
	})
	if err != nil {
		t.Fatalf("SearchClips(pinboard): %v", err)
	}
	if len(pbItems) != 1 || pbItems[0].ID != pinnedID {
		t.Fatalf("expected item %q pinned in pinboard, got %+v", pinnedID, pbItems)
	}
}

func TestPasteServiceRoundTripLoopPreventionWithClipboardService(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	richID := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("loop-rich")),
		Kind:        domain.KindRichText,
		PlainText:   "no feedback loop",
		Metadata:    domain.ClipMetadata{RichText: &domain.RichTextMeta{CharCount: 16, LineCount: 1, FormatLabel: "HTML"}},
		CreatedAtMs: 1700000070001,
		Representations: []storage.RawRepresentation{
			{Format: "text/html", Data: []byte("<b>no feedback loop</b>")},
			{Format: "text/plain", Data: []byte("no feedback loop")},
		},
	})

	tmpDir := t.TempDir()
	f1 := filepath.Join(tmpDir, "loop1.txt")
	f2 := filepath.Join(tmpDir, "loop2.txt")
	fileID1 := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("loop-file-1")),
		Kind:        domain.KindFile,
		PlainText:   f1,
		Metadata:    domain.ClipMetadata{File: &domain.FileMeta{Paths: []string{f1}, PrimaryName: "loop1.txt"}},
		CreatedAtMs: 1700000070002,
	})
	fileID2 := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("loop-file-2")),
		Kind:        domain.KindFile,
		PlainText:   f2,
		Metadata:    domain.ClipMetadata{File: &domain.FileMeta{Paths: []string{f2}, PrimaryName: "loop2.txt"}},
		CreatedAtMs: 1700000070003,
	})

	writer := &fakeClipboardWriter{}
	sys := &fakePasteSystem{accessible: true}
	pasteSvc, err := NewPasteService(PasteServiceConfig{
		Store:  store,
		Writer: writer,
		System: sys,
	})
	if err != nil {
		t.Fatalf("NewPasteService: %v", err)
	}
	pasteSvc.SettleDelay = 0

	beforeRows, err := store.SearchClips(ctx, domain.SearchQuery{})
	if err != nil {
		t.Fatalf("SearchClips(before): %v", err)
	}

	requests := []struct {
		name string
		req  PasteRequest
	}{
		{name: "single rich text", req: PasteRequest{ItemIDs: []domain.ClipItemID{richID}}},
		{name: "single plain text", req: PasteRequest{ItemIDs: []domain.ClipItemID{richID}, PlainText: true}},
		{name: "multi file", req: PasteRequest{ItemIDs: []domain.ClipItemID{fileID1, fileID2}}},
	}

	for _, tc := range requests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := pasteSvc.Paste(ctx, tc.req); err != nil {
				t.Fatalf("Paste: %v", err)
			}

			adapter := &transferDataClipboardSource{data: writer.lastWrite(t)}
			clipSvc, err := NewClipboardService(ClipboardServiceConfig{
				Source: adapter,
				Store:  store,
			})
			if err != nil {
				t.Fatalf("NewClipboardService: %v", err)
			}

			captured, itemID, err := clipSvc.HandleChange(ctx)
			if err != nil {
				t.Fatalf("HandleChange: %v", err)
			}
			if captured || itemID != "" {
				t.Fatalf("ClipboardService must ignore PasteService self-write: captured=%v id=%q", captured, itemID)
			}
			if adapter.formatsCalls != 1 {
				t.Fatalf("expected 1 Formats() check, got %d", adapter.formatsCalls)
			}
			if adapter.payloadReads != 0 {
				t.Fatalf("expected 0 payload reads on self-write short-circuit, got %d", adapter.payloadReads)
			}
		})
	}

	afterRows, err := store.SearchClips(ctx, domain.SearchQuery{})
	if err != nil {
		t.Fatalf("SearchClips(after): %v", err)
	}
	if len(afterRows) != len(beforeRows) {
		t.Fatalf("row count changed after round-trip self-writes: got %d, want %d", len(afterRows), len(beforeRows))
	}
}

func TestTextCreatedInLockedPinboardStaysOutOfTheHistory(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	svc, _, _ := newTestPasteService(t, store, true)
	pb, err := store.CreatePinboard(ctx, "Private", "#2563EB", 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetPinboardLocked(ctx, pb.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateTextItem(ctx, "door code 4417", &pb.ID); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		filters domain.SearchFilters
		want    int
	}{
		{domain.SearchFilters{OnlyHistory: true}, 0},
		{domain.SearchFilters{PinboardID: &pb.ID, Unlocked: true}, 1},
	} {
		found, err := store.SearchClips(ctx, domain.SearchQuery{Filters: tc.filters})
		if err != nil || len(found) != tc.want {
			t.Errorf("%+v found %d clips, %v; want %d", tc.filters, len(found), err, tc.want)
		}
	}
}

func TestPasteServiceCanDirectPasteDowngradesToCopyOnly(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	writer := &fakeClipboardWriter{}
	sys := &fakePasteSystem{accessible: true}
	allowDirect := false

	svc, err := NewPasteService(PasteServiceConfig{
		Store:          store,
		Writer:         writer,
		System:         sys,
		CanDirectPaste: func() bool { return allowDirect },
		SettleDelay:    -1,
	})
	if err != nil {
		t.Fatalf("NewPasteService: %v", err)
	}
	svc.PasteGap = 0

	id1, err := svc.CreateTextItem(ctx, "first clip", nil)
	if err != nil {
		t.Fatalf("CreateTextItem 1: %v", err)
	}
	id2, err := svc.CreateTextItem(ctx, "second clip", nil)
	if err != nil {
		t.Fatalf("CreateTextItem 2: %v", err)
	}

	outcome, err := svc.Paste(ctx, PasteRequest{ItemIDs: []domain.ClipItemID{id1}})
	if err != nil {
		t.Fatalf("Paste(disabled): %v", err)
	}
	if outcome.Mode != PasteModeCopiedOnly || outcome.NeedsAccessibility {
		t.Fatalf("expected PasteModeCopiedOnly without accessibility prompt, got %+v", outcome)
	}
	if sys.sendCalls != 0 {
		t.Fatalf("expected 0 SendPaste calls while CanDirectPaste=false, got %d", sys.sendCalls)
	}

	turnOutcome, err := svc.PasteInTurn(ctx, PasteRequest{ItemIDs: []domain.ClipItemID{id1, id2}})
	if err != nil {
		t.Fatalf("PasteInTurn(disabled): %v", err)
	}
	if turnOutcome.Mode != PasteModeCopiedOnly || sys.sendCalls != 0 {
		t.Fatalf("expected PasteInTurn copy-only downgrade, got %+v sendCalls=%d", turnOutcome, sys.sendCalls)
	}

	allowDirect = true
	outcome, err = svc.Paste(ctx, PasteRequest{ItemIDs: []domain.ClipItemID{id1}})
	if err != nil {
		t.Fatalf("Paste(enabled): %v", err)
	}
	if outcome.Mode != PasteModeInjected || sys.sendCalls != 1 {
		t.Fatalf("expected PasteModeInjected once re-enabled, got %+v sendCalls=%d", outcome, sys.sendCalls)
	}
}
