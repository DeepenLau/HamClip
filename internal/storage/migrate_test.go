package storage

import (
	"context"
	"testing"

	"github.com/DeepenLau/OpenPaste/internal/domain"
)

func TestOpenUpgradesTheFirstReleasesDatabase(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	all := schemaMigrations
	schemaMigrations = all[:1]
	t.Cleanup(func() { schemaMigrations = all })
	old, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	image := domain.HashBytes([]byte("image"))
	if _, err := old.writer.ExecContext(ctx, `
		INSERT INTO clip_items (id, content_hash, kind, metadata_json, created_at, updated_at)
		VALUES ('old-image', ?, 'image', '{}', 1, 1);
		INSERT INTO clip_items_fts (item_id) VALUES ('old-image');
		INSERT INTO pinboards (id, name, color_hex, sort_order, created_at) VALUES ('old-board', 'Work', '#2563EB', 0, 1)`, image.String()); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	schemaMigrations = all
	store, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	id, err := store.NextUnreadImage(ctx)
	if err != nil || id != "old-image" {
		t.Fatalf("NextUnreadImage = %q, %v", id, err)
	}
	if err := store.SetImageText(ctx, id, image, "季度发票"); err != nil {
		t.Fatal(err)
	}
	found, err := store.SearchClips(ctx, domain.SearchQuery{RawText: "发票"})
	if err != nil || len(found) != 1 {
		t.Fatalf("found %d clips by the text of the image, %v", len(found), err)
	}
	boards, err := store.ListPinboards(ctx)
	if err != nil || len(boards) != 1 || boards[0].Locked {
		t.Fatalf("pinboards = %+v, %v; want the old one, not locked", boards, err)
	}
}
