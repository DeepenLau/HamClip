package storage

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/DeepenLau/OpenPaste/internal/domain"
)

func seedTextClip(t *testing.T, s *Store, text string, createdAtMs int64, appID domain.AppID) domain.ClipItemID {
	t.Helper()
	res, err := s.UpsertClipItem(context.Background(), UpsertClipInput{
		ContentHash: domain.HashBytes([]byte(text)),
		Kind:        domain.KindText,
		CustomTitle: "Kept Title",
		PlainText:   text,
		Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: len(text), LineCount: 1}},
		SourceAppID: appID,
		CreatedAtMs: createdAtMs,
		Representations: []RawRepresentation{
			{Format: "text/plain", Data: []byte(text)},
		},
	})
	if err != nil {
		t.Fatalf("UpsertClipItem failed: %v", err)
	}
	return res.ID
}

func replaceWithText(t *testing.T, s *Store, id domain.ClipItemID, text string) {
	t.Helper()
	err := s.ReplaceClipItemContent(context.Background(), id, ReplaceClipContentInput{
		ContentHash: domain.HashBytes([]byte(text)),
		Kind:        domain.KindText,
		PlainText:   text,
		Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: len(text), LineCount: 1}},
		Representations: []RawRepresentation{
			{Format: "text/plain", Data: []byte(text)},
		},
	})
	if err != nil {
		t.Fatalf("ReplaceClipItemContent failed: %v", err)
	}
}

func searchIDs(t *testing.T, s *Store, query string) []domain.ClipItemID {
	t.Helper()
	results, err := s.SearchClips(context.Background(), domain.SearchQuery{RawText: query})
	if err != nil {
		t.Fatalf("SearchClips(%q) failed: %v", query, err)
	}
	ids := make([]domain.ClipItemID, 0, len(results))
	for _, r := range results {
		ids = append(ids, r.ID)
	}
	return ids
}

func TestReplaceClipItemContentKeepsIdentityAndReindexes(t *testing.T) {
	ctx := context.Background()
	store, _ := openTestStore(t)
	appID := mustUpsertApp(t, store, "com.apple.Terminal", "Terminal", "#222222", 1000)

	id := seedTextClip(t, store, "gooseberry marmalade", 1000, appID)
	before, err := store.GetClipItem(ctx, id)
	if err != nil {
		t.Fatalf("GetClipItem failed: %v", err)
	}

	if ids := searchIDs(t, store, "gooseberry"); len(ids) != 1 || ids[0] != id {
		t.Fatalf("pre-edit search = %v, want [%s]", ids, id)
	}

	replaceWithText(t, store, id, "rhubarb compote")

	after, err := store.GetClipItem(ctx, id)
	if err != nil {
		t.Fatalf("GetClipItem after replace failed: %v", err)
	}
	if after.ID != before.ID {
		t.Fatalf("ID changed: %s -> %s", before.ID, after.ID)
	}
	if after.CustomTitle != "Kept Title" {
		t.Fatalf("CustomTitle = %q, want it kept", after.CustomTitle)
	}
	if after.SourceAppID != before.SourceAppID {
		t.Fatalf("SourceAppID = %q, want %q", after.SourceAppID, before.SourceAppID)
	}
	if after.CreatedAtMs != before.CreatedAtMs || after.UpdatedAtMs != before.UpdatedAtMs {
		t.Fatalf("timestamps moved: created %d->%d updated %d->%d",
			before.CreatedAtMs, after.CreatedAtMs, before.UpdatedAtMs, after.UpdatedAtMs)
	}
	if after.PlainText != "rhubarb compote" || after.PreviewText != "rhubarb compote" {
		t.Fatalf("content = %q / %q, want the new text", after.PlainText, after.PreviewText)
	}
	if after.ContentHash == before.ContentHash {
		t.Fatal("content_hash was not updated")
	}
	if len(after.Representations) != 1 {
		t.Fatalf("representations = %d, want exactly the new one", len(after.Representations))
	}
	data, err := store.ReadRepresentationData(after.Representations[0])
	if err != nil || string(data) != "rhubarb compote" {
		t.Fatalf("representation data = %q, err = %v", string(data), err)
	}

	if ids := searchIDs(t, store, "rhubarb"); len(ids) != 1 || ids[0] != id {
		t.Fatalf("post-edit search for the new text = %v, want [%s]", ids, id)
	}
	if ids := searchIDs(t, store, "gooseberry"); len(ids) != 0 {
		t.Fatalf("post-edit search for the old text = %v, want none", ids)
	}
}

func TestReplaceClipItemContentKeepsPinboardMembershipAndOrder(t *testing.T) {
	ctx := context.Background()
	store, _ := openTestStore(t)

	pb, err := store.CreatePinboard(ctx, "Snippets", "#2563EB", 1000)
	if err != nil {
		t.Fatalf("CreatePinboard failed: %v", err)
	}
	first := seedTextClip(t, store, "alpha entry", 1000, "")
	second := seedTextClip(t, store, "beta entry", 2000, "")
	third := seedTextClip(t, store, "gamma entry", 3000, "")
	for _, id := range []domain.ClipItemID{first, second, third} {
		if err := store.PinItem(ctx, pb.ID, id, 4000); err != nil {
			t.Fatalf("PinItem(%s) failed: %v", id, err)
		}
	}

	replaceWithText(t, store, second, "beta rewritten")

	results, err := store.SearchClips(ctx, domain.SearchQuery{
		Filters: domain.SearchFilters{PinboardID: &pb.ID},
	})
	if err != nil {
		t.Fatalf("SearchClips failed: %v", err)
	}
	gotOrder := make([]domain.ClipItemID, 0, len(results))
	for _, r := range results {
		gotOrder = append(gotOrder, r.ID)
	}
	wantOrder := []domain.ClipItemID{first, second, third}
	if len(gotOrder) != 3 || gotOrder[0] != wantOrder[0] || gotOrder[1] != wantOrder[1] || gotOrder[2] != wantOrder[2] {
		t.Fatalf("pinboard order = %v, want %v", gotOrder, wantOrder)
	}
	if results[1].PreviewText != "beta rewritten" {
		t.Fatalf("pinned card text = %q, want the new text", results[1].PreviewText)
	}
}

func TestReplaceClipItemContentMovesTextAcrossTheBlobThreshold(t *testing.T) {
	ctx := context.Background()
	store, _ := openTestStore(t)

	id := seedTextClip(t, store, "small", 1000, "")
	large := string(bytes.Repeat([]byte("L"), domain.InlineThresholdBytes+64))

	replaceWithText(t, store, id, large)

	item, err := store.GetClipItem(ctx, id)
	if err != nil {
		t.Fatalf("GetClipItem failed: %v", err)
	}
	if len(item.Representations) != 1 {
		t.Fatalf("representations = %d, want 1", len(item.Representations))
	}
	rep := item.Representations[0]
	if rep.Storage != domain.StorageBlob {
		t.Fatalf("storage = %q, want blob for %d bytes", rep.Storage, len(large))
	}
	data, err := store.ReadRepresentationData(rep)
	if err != nil || string(data) != large {
		t.Fatalf("blob read back %d bytes, err = %v", len(data), err)
	}
	if !store.Blobs().HasBlob(rep.BlobHash) {
		t.Fatal("blob file missing after replace")
	}

	// Shrinking it back drops the blob and leaves nothing orphaned on disk.
	replaceWithText(t, store, id, "small again")
	shrunk, err := store.GetClipItem(ctx, id)
	if err != nil {
		t.Fatalf("GetClipItem after shrink failed: %v", err)
	}
	if shrunk.Representations[0].Storage != domain.StorageInline {
		t.Fatalf("storage = %q, want inline", shrunk.Representations[0].Storage)
	}
	if store.Blobs().HasBlob(rep.BlobHash) {
		t.Fatal("the old blob survived the replace and its GC")
	}
}

func TestReplaceClipItemContentRejectsMissingAndDeletedItems(t *testing.T) {
	ctx := context.Background()
	store, _ := openTestStore(t)

	id := seedTextClip(t, store, "doomed", 1000, "")
	if err := store.SoftDeleteClipItems(ctx, []domain.ClipItemID{id}, 5000); err != nil {
		t.Fatalf("SoftDeleteClipItems failed: %v", err)
	}
	err := store.ReplaceClipItemContent(ctx, id, ReplaceClipContentInput{
		ContentHash: domain.HashBytes([]byte("x")),
		Kind:        domain.KindText,
		PlainText:   "x",
	})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("soft-deleted replace err = %v, want ErrNotFound", err)
	}

	missing, err := domain.NewClipItemID()
	if err != nil {
		t.Fatalf("NewClipItemID failed: %v", err)
	}
	err = store.ReplaceClipItemContent(ctx, missing, ReplaceClipContentInput{
		ContentHash: domain.HashBytes([]byte("x")),
		Kind:        domain.KindText,
		PlainText:   "x",
	})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing replace err = %v, want ErrNotFound", err)
	}

	err = store.ReplaceClipItemContent(ctx, "   ", ReplaceClipContentInput{
		ContentHash: domain.HashBytes([]byte("x")),
		Kind:        domain.KindText,
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("blank id replace err = %v, want ErrInvalidInput", err)
	}

	live := seedTextClip(t, store, "alive", 1000, "")
	err = store.ReplaceClipItemContent(ctx, live, ReplaceClipContentInput{
		ContentHash: domain.HashBytes([]byte("x")),
		Kind:        domain.ClipKind("nonsense"),
		PlainText:   "x",
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("bad kind replace err = %v, want ErrInvalidInput", err)
	}
}

func TestReplaceClipItemContentSwapsLinkMetadataInTheIndex(t *testing.T) {
	ctx := context.Background()
	store, _ := openTestStore(t)

	res, err := store.UpsertClipItem(ctx, UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("https://old.example.com/a")),
		Kind:        domain.KindLink,
		PlainText:   "https://old.example.com/a",
		Metadata: domain.ClipMetadata{Link: &domain.LinkMeta{
			URL:  "https://old.example.com/a",
			Host: "old.example.com",
		}},
		CreatedAtMs: 1000,
		Representations: []RawRepresentation{
			{Format: "text/plain", Data: []byte("https://old.example.com/a")},
		},
	})
	if err != nil {
		t.Fatalf("UpsertClipItem failed: %v", err)
	}

	newURL := "https://fresh.example.org/b"
	if err := store.ReplaceClipItemContent(ctx, res.ID, ReplaceClipContentInput{
		ContentHash: domain.HashBytes([]byte(newURL)),
		Kind:        domain.KindLink,
		PlainText:   newURL,
		Metadata: domain.ClipMetadata{Link: &domain.LinkMeta{
			URL:  newURL,
			Host: "fresh.example.org",
		}},
		Representations: []RawRepresentation{
			{Format: "text/plain", Data: []byte(newURL)},
		},
	}); err != nil {
		t.Fatalf("ReplaceClipItemContent failed: %v", err)
	}

	if ids := searchIDs(t, store, "fresh.example.org"); len(ids) != 1 || ids[0] != res.ID {
		t.Fatalf("search for the new host = %v, want [%s]", ids, res.ID)
	}
	if ids := searchIDs(t, store, "old.example.com"); len(ids) != 0 {
		t.Fatalf("search for the old host = %v, want none", ids)
	}
}
