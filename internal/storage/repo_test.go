package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/DeepenLau/OpenPaste/internal/domain"
)

func openTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	store, err := Open(context.Background(), dir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("Close failed: %v", err)
		}
	})
	return store, dir
}

func mustUpsertApp(t *testing.T, s *Store, id, name, accent string, updatedAt int64) domain.AppID {
	t.Helper()
	app := domain.SourceApp{
		AppID:       domain.AppID(id),
		DisplayName: name,
		AppPath:     "/Applications/" + name + ".app",
		AccentHex:   domain.ColorHex(accent),
		UpdatedAtMs: updatedAt,
	}
	if err := s.UpsertSourceApp(context.Background(), app); err != nil {
		t.Fatalf("UpsertSourceApp(%s) failed: %v", id, err)
	}
	return app.AppID
}

func TestOpenWALSchemaAndIdempotentReopen(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	store, err := Open(ctx, dir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	var mode string
	if err := store.writer.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatalf("PRAGMA journal_mode failed: %v", err)
	}
	if !strings.EqualFold(mode, "wal") {
		t.Fatalf("journal_mode = %q, want wal", mode)
	}

	var fk int
	if err := store.writer.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&fk); err != nil {
		t.Fatalf("PRAGMA foreign_keys failed: %v", err)
	}
	if fk != 1 {
		t.Fatalf("foreign_keys = %d, want 1", fk)
	}

	var queryOnly int
	if err := store.reader.QueryRowContext(ctx, `PRAGMA query_only`).Scan(&queryOnly); err != nil {
		t.Fatalf("PRAGMA query_only failed: %v", err)
	}
	if queryOnly != 1 {
		t.Fatalf("reader query_only = %d, want 1", queryOnly)
	}

	expectedTables := []string{
		"source_apps",
		"clip_items",
		"clip_representations",
		"pinboards",
		"pinboard_items",
		"blob_refs",
		"clip_items_fts",
	}
	for _, table := range expectedTables {
		var name string
		err := store.reader.QueryRowContext(
			ctx,
			`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`,
			table,
		).Scan(&name)
		if err != nil {
			t.Fatalf("expected table %q missing: %v", table, err)
		}
	}

	for _, sub := range []string{"blobs", "thumbs", "app-icons"} {
		info, err := os.Stat(filepath.Join(dir, sub))
		if err != nil || !info.IsDir() {
			t.Fatalf("expected subdir %q to exist", sub)
		}
	}

	appID := mustUpsertApp(t, store, "com.apple.Terminal", "Terminal", "#222222", 1000)
	text := "persist across reopen"
	res, err := store.UpsertClipItem(ctx, UpsertClipInput{
		ContentHash: domain.HashBytes([]byte(text)),
		Kind:        domain.KindText,
		PlainText:   text,
		SourceAppID: appID,
		CreatedAtMs: 1000,
		Representations: []RawRepresentation{
			{Format: "text/plain", Data: []byte(text)},
		},
	})
	if err != nil {
		t.Fatalf("UpsertClipItem failed: %v", err)
	}

	if err := store.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	reopened, err := Open(ctx, dir)
	if err != nil {
		t.Fatalf("reopen failed: %v", err)
	}
	defer func() { _ = reopened.Close() }()

	got, err := reopened.GetClipItem(ctx, res.ID)
	if err != nil {
		t.Fatalf("GetClipItem after reopen failed: %v", err)
	}
	if got.PlainText != text {
		t.Fatalf("PlainText = %q, want %q", got.PlainText, text)
	}
}

func TestBlobSpillingAndReadRepresentationData(t *testing.T) {
	ctx := context.Background()
	store, _ := openTestStore(t)

	inlinePayload := bytes.Repeat([]byte("a"), domain.InlineThresholdBytes)
	emptyPayload := []byte{}
	blobPayload := bytes.Repeat([]byte("B"), domain.InlineThresholdBytes+1)
	blobHash := domain.HashBytes(blobPayload)

	thumbPayload := []byte{0xff, 0xd8, 0xff, 0xd9}
	thumbHash := domain.HashBytes(thumbPayload)
	if err := store.Blobs().PutThumb(thumbHash, thumbPayload); err != nil {
		t.Fatalf("PutThumb failed: %v", err)
	}
	if !store.Blobs().HasThumb(thumbHash) {
		t.Fatalf("HasThumb = false, want true")
	}

	iconPath, err := store.Blobs().PutAppIcon("com.apple.Terminal", []byte("png-v1"))
	if err != nil {
		t.Fatalf("PutAppIcon failed: %v", err)
	}
	iconPath2, err := store.Blobs().PutAppIcon("com.apple.Terminal", []byte("png-v2"))
	if err != nil {
		t.Fatalf("PutAppIcon overwrite failed: %v", err)
	}
	if iconPath != iconPath2 {
		t.Fatalf("iconPath mismatch: %q vs %q", iconPath, iconPath2)
	}
	gotIcon, err := os.ReadFile(iconPath2)
	if err != nil || string(gotIcon) != "png-v2" {
		t.Fatalf("icon bytes = %q, err = %v", string(gotIcon), err)
	}

	res, err := store.UpsertClipItem(ctx, UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("spill-test")),
		Kind:        domain.KindImage,
		PlainText:   "large image",
		Metadata: domain.ClipMetadata{
			Image: &domain.ImageMeta{
				PixelWidth:  1920,
				PixelHeight: 1080,
				ByteSize:    len(blobPayload),
				FormatLabel: "PNG",
				ThumbHash:   thumbHash,
			},
		},
		CreatedAtMs: 2000,
		Representations: []RawRepresentation{
			{Format: "text/plain", Data: inlinePayload},
			{Format: "text/empty", Data: emptyPayload},
			{Format: "image/png", Data: blobPayload},
		},
	})
	if err != nil {
		t.Fatalf("UpsertClipItem failed: %v", err)
	}

	item, err := store.GetClipItem(ctx, res.ID)
	if err != nil {
		t.Fatalf("GetClipItem failed: %v", err)
	}
	if len(item.Representations) != 3 {
		t.Fatalf("len(Representations) = %d, want 3", len(item.Representations))
	}

	if item.Representations[0].Storage != domain.StorageInline || item.Representations[0].BlobHash != "" || len(item.Representations[0].InlineData) != domain.InlineThresholdBytes {
		t.Fatalf("rep[0] should be inline of threshold size")
	}
	if item.Representations[1].Storage != domain.StorageInline || item.Representations[1].BlobHash != "" || len(item.Representations[1].InlineData) != 0 {
		t.Fatalf("rep[1] should be empty inline representation")
	}
	if item.Representations[2].Storage != domain.StorageBlob || len(item.Representations[2].InlineData) != 0 || item.Representations[2].BlobHash != blobHash {
		t.Fatalf("rep[2] should be spilled blob with hash %s, got %+v", blobHash, item.Representations[2])
	}
	if !store.Blobs().HasBlob(blobHash) {
		t.Fatalf("expected blob file at %s", store.Blobs().BlobPath(blobHash))
	}

	for i, want := range [][]byte{inlinePayload, emptyPayload, blobPayload} {
		got, err := store.ReadRepresentationData(item.Representations[i])
		if err != nil {
			t.Fatalf("ReadRepresentationData[%d] failed: %v", i, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("ReadRepresentationData[%d] mismatch", i)
		}
	}
}

func TestDeduplicationUpdatesTimestampAppAndInHistoryWithoutNewBlobs(t *testing.T) {
	ctx := context.Background()
	store, _ := openTestStore(t)

	appA := mustUpsertApp(t, store, "com.app.alpha", "AlphaEditor", "#112233", 1000)
	appB := mustUpsertApp(t, store, "com.app.beta", "BetaBrowser", "#445566", 1000)

	largeData := bytes.Repeat([]byte("Z"), domain.InlineThresholdBytes+512)
	contentHash := domain.HashBytes(largeData)

	first, err := store.UpsertClipItem(ctx, UpsertClipInput{
		ContentHash: contentHash,
		Kind:        domain.KindRichText,
		PlainText:   "dedupe payload 剪贴板",
		SourceAppID: appA,
		CreatedAtMs: 1000,
		Representations: []RawRepresentation{
			{Format: "text/html", Data: largeData},
		},
	})
	if err != nil {
		t.Fatalf("first UpsertClipItem failed: %v", err)
	}
	if first.Deduplicated {
		t.Fatalf("first.Deduplicated = true, want false")
	}

	pb, err := store.CreatePinboard(ctx, "Saved", "#FF0000", 1100)
	if err != nil {
		t.Fatalf("CreatePinboard failed: %v", err)
	}
	if err := store.PinItem(ctx, pb.ID, first.ID, 1200); err != nil {
		t.Fatalf("PinItem failed: %v", err)
	}
	if _, err := store.ClearHistory(ctx); err != nil {
		t.Fatalf("ClearHistory failed: %v", err)
	}

	beforeItem, err := store.GetClipItem(ctx, first.ID)
	if err != nil {
		t.Fatalf("GetClipItem failed: %v", err)
	}
	if beforeItem.InHistory {
		t.Fatalf("expected in_history = false after ClearHistory")
	}

	blobPath := store.Blobs().BlobPath(contentHash)
	statBefore, err := os.Stat(blobPath)
	if err != nil {
		t.Fatalf("stat blob before dedupe: %v", err)
	}

	second, err := store.UpsertClipItem(ctx, UpsertClipInput{
		ContentHash: contentHash,
		Kind:        domain.KindRichText,
		PlainText:   "dedupe payload 剪贴板",
		SourceAppID: appB,
		CreatedAtMs: 5000,
		Representations: []RawRepresentation{
			{Format: "text/html", Data: largeData},
		},
	})
	if err != nil {
		t.Fatalf("second UpsertClipItem failed: %v", err)
	}
	if !second.Deduplicated || second.ID != first.ID {
		t.Fatalf("second = %+v, want ID=%s Deduplicated=true", second, first.ID)
	}

	afterItem, err := store.GetClipItem(ctx, first.ID)
	if err != nil {
		t.Fatalf("GetClipItem after dedupe failed: %v", err)
	}
	if !afterItem.InHistory || afterItem.UpdatedAtMs != 5000 || afterItem.SourceAppID != appB {
		t.Fatalf("unexpected deduped item: %+v", afterItem)
	}

	var totalRows int
	if err := store.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM clip_items`).Scan(&totalRows); err != nil {
		t.Fatalf("count clip_items failed: %v", err)
	}
	if totalRows != 1 {
		t.Fatalf("clip_items count = %d, want 1", totalRows)
	}

	statAfter, err := os.Stat(blobPath)
	if err != nil {
		t.Fatalf("stat blob after dedupe: %v", err)
	}
	if !statAfter.ModTime().Equal(statBefore.ModTime()) {
		t.Fatalf("blob file was rewritten during dedupe")
	}

	foundByNewApp, err := store.SearchClips(ctx, domain.SearchQuery{RawText: "BetaBrowser"})
	if err != nil {
		t.Fatalf("SearchClips by new app failed: %v", err)
	}
	if len(foundByNewApp) != 1 || foundByNewApp[0].ID != first.ID {
		t.Fatalf("expected deduped item searchable by updated source app, got %+v", foundByNewApp)
	}
}

func TestClearHistoryAndPrunePreservePinboardsAndGCBlobs(t *testing.T) {
	ctx := context.Background()
	store, _ := openTestStore(t)

	pb, err := store.CreatePinboard(ctx, "Work", "#0088FF", 1000)
	if err != nil {
		t.Fatalf("CreatePinboard failed: %v", err)
	}

	oldUnpinnedData := bytes.Repeat([]byte("1"), domain.InlineThresholdBytes+10)
	oldPinnedData := bytes.Repeat([]byte("2"), domain.InlineThresholdBytes+20)
	newUnpinnedData := bytes.Repeat([]byte("3"), domain.InlineThresholdBytes+30)

	oldUnpinnedThumb := []byte("thumb-old-unpinned")
	oldPinnedThumb := []byte("thumb-old-pinned")
	oldUnpinnedThumbHash := domain.HashBytes(oldUnpinnedThumb)
	oldPinnedThumbHash := domain.HashBytes(oldPinnedThumb)
	if err := store.Blobs().PutThumb(oldUnpinnedThumbHash, oldUnpinnedThumb); err != nil {
		t.Fatalf("PutThumb failed: %v", err)
	}
	if err := store.Blobs().PutThumb(oldPinnedThumbHash, oldPinnedThumb); err != nil {
		t.Fatalf("PutThumb failed: %v", err)
	}

	oldUnpinned, err := store.UpsertClipItem(ctx, UpsertClipInput{
		ContentHash: domain.HashBytes(oldUnpinnedData),
		Kind:        domain.KindImage,
		PlainText:   "old unpinned",
		Metadata:    domain.ClipMetadata{Image: &domain.ImageMeta{ThumbHash: oldUnpinnedThumbHash}},
		CreatedAtMs: 1000,
		Representations: []RawRepresentation{
			{Format: "image/png", Data: oldUnpinnedData},
		},
	})
	if err != nil {
		t.Fatalf("Upsert oldUnpinned failed: %v", err)
	}

	oldPinned, err := store.UpsertClipItem(ctx, UpsertClipInput{
		ContentHash: domain.HashBytes(oldPinnedData),
		Kind:        domain.KindImage,
		PlainText:   "old pinned",
		Metadata:    domain.ClipMetadata{Image: &domain.ImageMeta{ThumbHash: oldPinnedThumbHash}},
		CreatedAtMs: 1500,
		Representations: []RawRepresentation{
			{Format: "image/png", Data: oldPinnedData},
		},
	})
	if err != nil {
		t.Fatalf("Upsert oldPinned failed: %v", err)
	}
	if err := store.PinItem(ctx, pb.ID, oldPinned.ID, 1600); err != nil {
		t.Fatalf("PinItem failed: %v", err)
	}

	newUnpinned, err := store.UpsertClipItem(ctx, UpsertClipInput{
		ContentHash: domain.HashBytes(newUnpinnedData),
		Kind:        domain.KindImage,
		PlainText:   "new unpinned",
		CreatedAtMs: 5000,
		Representations: []RawRepresentation{
			{Format: "image/png", Data: newUnpinnedData},
		},
	})
	if err != nil {
		t.Fatalf("Upsert newUnpinned failed: %v", err)
	}

	pruneRes, err := store.PruneExpiredHistory(ctx, 3000)
	if err != nil {
		t.Fatalf("PruneExpiredHistory failed: %v", err)
	}
	if pruneRes.DeletedCount != 1 || pruneRes.RetainedInPinboards != 1 || pruneRes.BlobsRemoved != 2 {
		t.Fatalf("PruneExpiredHistory = %+v, want deleted=1 retained=1 blobs=2", pruneRes)
	}

	if _, err := store.GetClipItem(ctx, oldUnpinned.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("oldUnpinned should be gone, got err=%v", err)
	}
	if store.Blobs().HasBlob(domain.HashBytes(oldUnpinnedData)) || store.Blobs().HasThumb(oldUnpinnedThumbHash) {
		t.Fatalf("oldUnpinned blobs/thumbs should have been GCed")
	}
	if !store.Blobs().HasBlob(domain.HashBytes(oldPinnedData)) || !store.Blobs().HasThumb(oldPinnedThumbHash) {
		t.Fatalf("oldPinned blobs/thumbs must be preserved")
	}

	historyCards, err := store.SearchClips(ctx, domain.SearchQuery{
		Filters: domain.SearchFilters{OnlyHistory: true},
	})
	if err != nil {
		t.Fatalf("SearchClips OnlyHistory failed: %v", err)
	}
	if len(historyCards) != 1 || historyCards[0].ID != newUnpinned.ID {
		t.Fatalf("historyCards = %+v, want only newUnpinned", historyCards)
	}

	pinCards, err := store.SearchClips(ctx, domain.SearchQuery{
		Filters: domain.SearchFilters{PinboardID: &pb.ID},
	})
	if err != nil {
		t.Fatalf("SearchClips PinboardID failed: %v", err)
	}
	if len(pinCards) != 1 || pinCards[0].ID != oldPinned.ID || pinCards[0].InHistory {
		t.Fatalf("pinCards = %+v, want oldPinned with in_history=false", pinCards)
	}

	clearRes, err := store.ClearHistory(ctx)
	if err != nil {
		t.Fatalf("ClearHistory failed: %v", err)
	}
	if clearRes.DeletedCount != 1 || clearRes.RetainedInPinboards != 0 || clearRes.BlobsRemoved != 1 {
		t.Fatalf("ClearHistory = %+v, want deleted=1 retained=0 blobs=1", clearRes)
	}
	if store.Blobs().HasBlob(domain.HashBytes(newUnpinnedData)) {
		t.Fatalf("newUnpinned blob should be GCed after ClearHistory")
	}
	if !store.Blobs().HasBlob(domain.HashBytes(oldPinnedData)) {
		t.Fatalf("oldPinned blob must remain after ClearHistory")
	}
}

func TestSoftDeleteRestorePurgeAndOrphanGC(t *testing.T) {
	ctx := context.Background()
	store, _ := openTestStore(t)

	blobData := bytes.Repeat([]byte("X"), domain.InlineThresholdBytes+100)
	blobHash := domain.HashBytes(blobData)

	res, err := store.UpsertClipItem(ctx, UpsertClipInput{
		ContentHash: blobHash,
		Kind:        domain.KindText,
		PlainText:   "undo soft delete target",
		CreatedAtMs: 1000,
		Representations: []RawRepresentation{
			{Format: "text/plain", Data: blobData},
		},
	})
	if err != nil {
		t.Fatalf("UpsertClipItem failed: %v", err)
	}

	if err := store.SoftDeleteClipItems(ctx, []domain.ClipItemID{res.ID}, 2000); err != nil {
		t.Fatalf("SoftDeleteClipItems failed: %v", err)
	}
	if _, err := store.GetClipItem(ctx, res.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetClipItem on soft-deleted item = %v, want ErrNotFound", err)
	}
	searchAfterDelete, err := store.SearchClips(ctx, domain.SearchQuery{RawText: "undo"})
	if err != nil {
		t.Fatalf("SearchClips failed: %v", err)
	}
	if len(searchAfterDelete) != 0 {
		t.Fatalf("expected 0 results for soft-deleted item, got %d", len(searchAfterDelete))
	}

	if err := store.RestoreClipItems(ctx, []domain.ClipItemID{res.ID}); err != nil {
		t.Fatalf("RestoreClipItems failed: %v", err)
	}
	restored, err := store.GetClipItem(ctx, res.ID)
	if err != nil || restored.ID != res.ID {
		t.Fatalf("GetClipItem after restore failed: %v", err)
	}

	if err := store.SoftDeleteClipItems(ctx, []domain.ClipItemID{res.ID}, 3000); err != nil {
		t.Fatalf("second SoftDeleteClipItems failed: %v", err)
	}
	purged, blobsRemoved, err := store.PurgeSoftDeleted(ctx)
	if err != nil {
		t.Fatalf("PurgeSoftDeleted failed: %v", err)
	}
	if purged != 1 || blobsRemoved != 1 {
		t.Fatalf("PurgeSoftDeleted = (%d, %d), want (1, 1)", purged, blobsRemoved)
	}
	if store.Blobs().HasBlob(blobHash) {
		t.Fatalf("expected purged blob to be deleted from disk")
	}

	var ftsCount int
	if err := store.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM clip_items_fts WHERE item_id = ?`, res.ID.String()).Scan(&ftsCount); err != nil {
		t.Fatalf("count fts failed: %v", err)
	}
	if ftsCount != 0 {
		t.Fatalf("expected FTS row removed after purge, got %d", ftsCount)
	}
}

func TestRenameAndMultiFilterAndFTSPunctuationSafety(t *testing.T) {
	ctx := context.Background()
	store, _ := openTestStore(t)

	appTerm := mustUpsertApp(t, store, "com.apple.Terminal", "Terminal", "#111111", 1000)
	appSafari := mustUpsertApp(t, store, "com.apple.Safari", "Safari", "#0066CC", 1000)

	c1, err := store.UpsertClipItem(ctx, UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("item-1")),
		Kind:        domain.KindText,
		PlainText:   "数据库配置文件 sqlite WAL",
		SourceAppID: appTerm,
		CreatedAtMs: 1000,
		Representations: []RawRepresentation{
			{Format: "text/plain", Data: []byte("数据库配置文件 sqlite WAL")},
		},
	})
	if err != nil {
		t.Fatalf("Upsert c1 failed: %v", err)
	}

	c2, err := store.UpsertClipItem(ctx, UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("item-2")),
		Kind:        domain.KindLink,
		PlainText:   "https://example.com/docs",
		Metadata: domain.ClipMetadata{
			Link: &domain.LinkMeta{
				URL:       "https://example.com/docs",
				Host:      "example.com",
				PageTitle: "OpenPaste 架构设计文档",
			},
		},
		SourceAppID: appSafari,
		CreatedAtMs: 2000,
		Representations: []RawRepresentation{
			{Format: "text/plain", Data: []byte("https://example.com/docs")},
		},
	})
	if err != nil {
		t.Fatalf("Upsert c2 failed: %v", err)
	}

	_, err = store.UpsertClipItem(ctx, UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("item-3")),
		Kind:        domain.KindFile,
		PlainText:   "/Users/someone/report.pdf",
		Metadata: domain.ClipMetadata{
			File: &domain.FileMeta{
				Paths:       []string{"/Users/someone/report.pdf"},
				PrimaryName: "年度总结报告.pdf",
			},
		},
		SourceAppID: appTerm,
		CreatedAtMs: 3000,
		Representations: []RawRepresentation{
			{Format: "text/uri-list", Data: []byte("/Users/someone/report.pdf")},
		},
	})
	if err != nil {
		t.Fatalf("Upsert c3 failed: %v", err)
	}

	if err := store.RenameClipItem(ctx, c1.ID, "生产环境秘钥备忘"); err != nil {
		t.Fatalf("RenameClipItem failed: %v", err)
	}
	renamed, err := store.SearchClips(ctx, domain.SearchQuery{RawText: "秘钥备忘"})
	if err != nil {
		t.Fatalf("SearchClips renamed failed: %v", err)
	}
	if len(renamed) != 1 || renamed[0].ID != c1.ID || renamed[0].CustomTitle != "生产环境秘钥备忘" {
		t.Fatalf("unexpected renamed search result: %+v", renamed)
	}

	from := int64(1500)
	to := int64(2500)
	filtered, err := store.SearchClips(ctx, domain.SearchQuery{
		RawText: "架构设计",
		Filters: domain.SearchFilters{
			Kinds:        []domain.ClipKind{domain.KindLink},
			SourceAppIDs: []domain.AppID{appSafari},
			FromMs:       &from,
			ToMs:         &to,
		},
	})
	if err != nil {
		t.Fatalf("SearchClips filtered failed: %v", err)
	}
	if len(filtered) != 1 || filtered[0].ID != c2.ID || filtered[0].SourceApp == nil || filtered[0].SourceApp.DisplayName != "Safari" {
		t.Fatalf("unexpected filtered result: %+v", filtered)
	}

	fileMatches, err := store.SearchClips(ctx, domain.SearchQuery{RawText: "年度总结"})
	if err != nil {
		t.Fatalf("SearchClips file meta failed: %v", err)
	}
	if len(fileMatches) != 1 {
		t.Fatalf("expected 1 file match, got %d", len(fileMatches))
	}

	for _, tricky := range []string{"!!!", `""""`, "---", "   ", "???", `((()))`} {
		got, err := store.SearchClips(ctx, domain.SearchQuery{RawText: tricky})
		if err != nil {
			t.Fatalf("SearchClips(%q) returned error: %v", tricky, err)
		}
		if strings.TrimSpace(tricky) != "" && len(got) != 0 {
			t.Fatalf("SearchClips(%q) = %d items, want 0", tricky, len(got))
		}
	}

	for _, mixed := range []string{`sqlite"AND(OR)`, `a*b+c`, `NOT:test`} {
		if _, err := store.SearchClips(ctx, domain.SearchQuery{RawText: mixed}); err != nil {
			t.Fatalf("SearchClips(%q) returned error: %v", mixed, err)
		}
	}
}

func TestPinboardCRUDReorderDeleteAndUnpinCleanup(t *testing.T) {
	ctx := context.Background()
	store, _ := openTestStore(t)

	pbA, err := store.CreatePinboard(ctx, "Design", "#FF5500", 1000)
	if err != nil {
		t.Fatalf("CreatePinboard A failed: %v", err)
	}
	pbB, err := store.CreatePinboard(ctx, "Snippets", "#00AA55", 1001)
	if err != nil {
		t.Fatalf("CreatePinboard B failed: %v", err)
	}

	if err := store.RenamePinboard(ctx, pbA.ID, "UI Design"); err != nil {
		t.Fatalf("RenamePinboard failed: %v", err)
	}
	if err := store.UpdatePinboardColor(ctx, pbA.ID, "#112233"); err != nil {
		t.Fatalf("UpdatePinboardColor failed: %v", err)
	}
	if err := store.ReorderPinboards(ctx, []domain.PinboardID{pbB.ID, pbA.ID}); err != nil {
		t.Fatalf("ReorderPinboards failed: %v", err)
	}

	boards, err := store.ListPinboards(ctx)
	if err != nil {
		t.Fatalf("ListPinboards failed: %v", err)
	}
	if len(boards) != 2 || boards[0].ID != pbB.ID || boards[1].ID != pbA.ID || boards[1].Name != "UI Design" || boards[1].ColorHex != "#112233" {
		t.Fatalf("unexpected pinboards: %+v", boards)
	}

	blob1 := bytes.Repeat([]byte("P"), domain.InlineThresholdBytes+10)
	blob2 := bytes.Repeat([]byte("Q"), domain.InlineThresholdBytes+20)
	item1, err := store.UpsertClipItem(ctx, UpsertClipInput{
		ContentHash:     domain.HashBytes(blob1),
		Kind:            domain.KindText,
		PlainText:       "pinned item one",
		CreatedAtMs:     2000,
		Representations: []RawRepresentation{{Format: "text/plain", Data: blob1}},
	})
	if err != nil {
		t.Fatalf("Upsert item1 failed: %v", err)
	}
	item2, err := store.UpsertClipItem(ctx, UpsertClipInput{
		ContentHash:     domain.HashBytes(blob2),
		Kind:            domain.KindText,
		PlainText:       "pinned item two",
		CreatedAtMs:     2001,
		Representations: []RawRepresentation{{Format: "text/plain", Data: blob2}},
	})
	if err != nil {
		t.Fatalf("Upsert item2 failed: %v", err)
	}

	if err := store.PinItem(ctx, pbA.ID, item1.ID, 3000); err != nil {
		t.Fatalf("PinItem 1 failed: %v", err)
	}
	if err := store.PinItem(ctx, pbA.ID, item1.ID, 3001); err != nil {
		t.Fatalf("idempotent PinItem failed: %v", err)
	}
	if err := store.PinItem(ctx, pbA.ID, item2.ID, 3002); err != nil {
		t.Fatalf("PinItem 2 failed: %v", err)
	}
	if err := store.PinItem(ctx, pbB.ID, item2.ID, 3003); err != nil {
		t.Fatalf("PinItem 2 in pbB failed: %v", err)
	}

	if err := store.ReorderPinboardItems(ctx, pbA.ID, []domain.ClipItemID{item2.ID, item1.ID}); err != nil {
		t.Fatalf("ReorderPinboardItems failed: %v", err)
	}
	ordered, err := store.SearchClips(ctx, domain.SearchQuery{
		Filters: domain.SearchFilters{PinboardID: &pbA.ID},
	})
	if err != nil {
		t.Fatalf("SearchClips pbA failed: %v", err)
	}
	if len(ordered) != 2 || ordered[0].ID != item2.ID || ordered[1].ID != item1.ID {
		t.Fatalf("unexpected pinboard order: %+v", ordered)
	}

	if _, err := store.ClearHistory(ctx); err != nil {
		t.Fatalf("ClearHistory failed: %v", err)
	}

	if err := store.UnpinItem(ctx, pbA.ID, item1.ID); err != nil {
		t.Fatalf("UnpinItem item1 failed: %v", err)
	}
	if _, err := store.GetClipItem(ctx, item1.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected item1 cleaned up after unpinning with in_history=0, err=%v", err)
	}
	if store.Blobs().HasBlob(domain.HashBytes(blob1)) {
		t.Fatalf("expected blob1 GCed after unpinning last pinboard of in_history=0 item")
	}

	if err := store.UnpinItem(ctx, pbA.ID, item2.ID); err != nil {
		t.Fatalf("UnpinItem item2 from pbA failed: %v", err)
	}
	if _, err := store.GetClipItem(ctx, item2.ID); err != nil {
		t.Fatalf("item2 must survive because it is still pinned in pbB: %v", err)
	}

	if err := store.DeletePinboard(ctx, pbB.ID); err != nil {
		t.Fatalf("DeletePinboard pbB failed: %v", err)
	}
	if _, err := store.GetClipItem(ctx, item2.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected item2 cleaned up after deleting last pinboard, err=%v", err)
	}
	if store.Blobs().HasBlob(domain.HashBytes(blob2)) {
		t.Fatalf("expected blob2 GCed after deleting last pinboard")
	}
}

func TestConcurrentWALReadersAndWriter(t *testing.T) {
	ctx := context.Background()
	store, _ := openTestStore(t)
	appID := mustUpsertApp(t, store, "com.test.concurrent", "ConcurrentApp", "#336699", 1000)

	var wg sync.WaitGroup
	errCh := make(chan error, 16)

	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			txt := fmt.Sprintf("concurrent 剪贴板 entry %d", i)
			if _, err := store.UpsertClipItem(ctx, UpsertClipInput{
				ContentHash:     domain.HashBytes([]byte(txt)),
				Kind:            domain.KindText,
				PlainText:       txt,
				SourceAppID:     appID,
				CreatedAtMs:     int64(1000 + i),
				Representations: []RawRepresentation{{Format: "text/plain", Data: []byte(txt)}},
			}); err != nil {
				errCh <- err
				return
			}
		}
	}()

	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				if _, err := store.SearchClips(ctx, domain.SearchQuery{
					RawText: "剪贴板",
					Filters: domain.SearchFilters{OnlyHistory: true},
				}); err != nil {
					errCh <- err
					return
				}
			}
		}()
	}

	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent WAL access error: %v", err)
	}
}

func TestUpdateClipLinkMetaUpdatesSearchAndProtectsBlobs(t *testing.T) {
	ctx := context.Background()
	store, _ := openTestStore(t)

	linkRes, err := store.UpsertClipItem(ctx, UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("link-meta-test")),
		Kind:        domain.KindLink,
		PlainText:   "https://openpaste.dev/guide",
		Metadata: domain.ClipMetadata{
			Link: &domain.LinkMeta{
				URL:  "https://openpaste.dev/guide",
				Host: "openpaste.dev",
			},
		},
		CreatedAtMs: 1000,
		Representations: []RawRepresentation{
			{Format: "text/plain", Data: []byte("https://openpaste.dev/guide")},
		},
	})
	if err != nil {
		t.Fatalf("UpsertClipItem link failed: %v", err)
	}

	textRes, err := store.UpsertClipItem(ctx, UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("plain-text-item")),
		Kind:        domain.KindText,
		PlainText:   "plain text",
		CreatedAtMs: 1001,
		Representations: []RawRepresentation{
			{Format: "text/plain", Data: []byte("plain text")},
		},
	})
	if err != nil {
		t.Fatalf("UpsertClipItem text failed: %v", err)
	}

	faviconHash, err := store.Blobs().PutBlob([]byte("favicon-ico-bytes"))
	if err != nil {
		t.Fatalf("PutBlob favicon failed: %v", err)
	}
	previewHash, err := store.Blobs().PutBlob([]byte("preview-png-bytes"))
	if err != nil {
		t.Fatalf("PutBlob preview failed: %v", err)
	}
	orphanHash, err := store.Blobs().PutBlob([]byte("orphan-blob-bytes"))
	if err != nil {
		t.Fatalf("PutBlob orphan failed: %v", err)
	}

	updatedLink := domain.LinkMeta{
		PageTitle:        "OpenPaste 剪贴板指南",
		FaviconHash:      faviconHash,
		PreviewImageHash: previewHash,
	}
	extraRefs := []BlobRefEntry{
		{Hash: faviconHash, Kind: domain.BlobRefFavicon},
		{Hash: previewHash, Kind: domain.BlobRefLinkPreview},
	}

	if err := store.UpdateClipLinkMeta(ctx, linkRes.ID, updatedLink, extraRefs); err != nil {
		t.Fatalf("UpdateClipLinkMeta failed: %v", err)
	}
	if err := store.UpdateClipLinkMeta(ctx, linkRes.ID, updatedLink, extraRefs); err != nil {
		t.Fatalf("idempotent UpdateClipLinkMeta failed: %v", err)
	}

	got, err := store.GetClipItem(ctx, linkRes.ID)
	if err != nil {
		t.Fatalf("GetClipItem failed: %v", err)
	}
	if got.Metadata.Link == nil {
		t.Fatalf("expected Link metadata after update")
	}
	if got.Metadata.Link.URL != "https://openpaste.dev/guide" ||
		got.Metadata.Link.Host != "openpaste.dev" ||
		got.Metadata.Link.PageTitle != "OpenPaste 剪贴板指南" ||
		got.Metadata.Link.FaviconHash != faviconHash ||
		got.Metadata.Link.PreviewImageHash != previewHash {
		t.Fatalf("unexpected updated LinkMeta: %+v", got.Metadata.Link)
	}

	matches, err := store.SearchClips(ctx, domain.SearchQuery{RawText: "剪贴板指南"})
	if err != nil {
		t.Fatalf("SearchClips by updated PageTitle failed: %v", err)
	}
	if len(matches) != 1 || matches[0].ID != linkRes.ID {
		t.Fatalf("SearchClips(剪贴板指南) = %+v, want [%s]", matches, linkRes.ID)
	}

	removed, err := store.GCOrphanBlobs(ctx)
	if err != nil {
		t.Fatalf("GCOrphanBlobs failed: %v", err)
	}
	if removed != 1 {
		t.Fatalf("GCOrphanBlobs removed = %d, want 1", removed)
	}
	if !store.Blobs().HasBlob(faviconHash) || !store.Blobs().HasBlob(previewHash) {
		t.Fatalf("favicon and preview blobs must be protected by blob_refs")
	}
	if store.Blobs().HasBlob(orphanHash) {
		t.Fatalf("unreferenced orphan blob should have been removed")
	}

	if err := store.UpdateClipLinkMeta(ctx, textRes.ID, updatedLink, nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("UpdateClipLinkMeta on non-link item = %v, want ErrInvalidInput", err)
	}
	if err := store.UpdateClipLinkMeta(ctx, domain.ClipItemID("missing-id"), updatedLink, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpdateClipLinkMeta on missing item = %v, want ErrNotFound", err)
	}
	if err := store.UpdateClipLinkMeta(ctx, linkRes.ID, domain.LinkMeta{FaviconHash: "bad-hash"}, nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("UpdateClipLinkMeta with bad hash = %v, want ErrInvalidInput", err)
	}

	if err := store.SoftDeleteClipItems(ctx, []domain.ClipItemID{linkRes.ID}, 2000); err != nil {
		t.Fatalf("SoftDeleteClipItems failed: %v", err)
	}
	if err := store.UpdateClipLinkMeta(ctx, linkRes.ID, updatedLink, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpdateClipLinkMeta on soft-deleted item = %v, want ErrNotFound", err)
	}
}
