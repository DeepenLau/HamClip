package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/DeepenLau/HamClip/internal/domain"
)

const importStart = 1_000_000

var workBoard = &ImportPinboard{Key: "board-work", Name: "Work", ColorHex: "#2563EB"}

func importOf(key, text string, copiedAt int64, board *ImportPinboard) ImportClipInput {
	c := domain.ClassifyPlainText(text)
	return ImportClipInput{
		SourceKey: key,
		Clip: UpsertClipInput{
			ContentHash: c.ContentHash, Kind: c.Kind, PlainText: c.PlainText, Metadata: c.Metadata, CreatedAtMs: copiedAt,
			Representations: []RawRepresentation{{Format: "text/plain", Data: []byte(text)}},
		},
		UpdatedAtMs: copiedAt, Pinboard: board,
	}
}

func (f lockFixture) begin() ImportBatch {
	f.t.Helper()
	batch, err := f.store.BeginImport(context.Background(), "other", importStart, "")
	f.must(err)
	return batch
}

func (f lockFixture) add(batch ImportBatch, clips ...ImportClipInput) ImportCounts {
	f.t.Helper()
	counts, err := f.store.ImportClips(context.Background(), batch, clips)
	f.must(err)
	return counts
}

func (f lockFixture) boards() map[string]domain.PinboardID {
	f.t.Helper()
	list, err := f.store.ListPinboards(context.Background())
	f.must(err)
	out := map[string]domain.PinboardID{}
	for _, b := range list {
		out[b.Name] = b.ID
	}
	return out
}

func (f lockFixture) find(text string, q domain.SearchQuery) domain.ClipCardSummary {
	f.t.Helper()
	found, err := f.store.SearchClips(context.Background(), q)
	f.must(err)
	for _, card := range found {
		if card.PreviewText == text {
			return card
		}
	}
	f.t.Fatalf("no clip %q", text)
	return domain.ClipCardSummary{}
}

func TestImportMergesOnTheTimelineAndUndoRestoresIt(t *testing.T) {
	ctx := context.Background()
	f := newLockFixture(t)
	f.clip("copied here later", 500)
	f.clip("copied there later", 100)
	f.clip("only here", 300)

	batch := f.begin()
	counts := f.add(batch,
		importOf("1", "copied here later", 200, nil),
		importOf("2", "copied there later", 400, nil),
		importOf("3", "only there", 350, nil),
		importOf("4", "only there", 50, nil),
	)
	if counts != (ImportCounts{Created: 1, Merged: 3}) {
		t.Fatalf("counts = %+v", counts)
	}
	f.expect("merged", history, "copied here later", "copied there later", "only there", "only here")
	if card := f.find("copied here later", history); card.CreatedAtMs != 200 {
		t.Errorf("first copied at %d, want the earlier of the two", card.CreatedAtMs)
	}
	f.must(f.store.FinishImport(ctx, batch, importStart+1))

	f.must(f.store.UndoImport(ctx, batch.ID))
	f.expect("undone", history, "copied here later", "only here", "copied there later")
	if card := f.find("copied here later", history); card.CreatedAtMs != 500 {
		t.Errorf("first copied at %d after undo, want 500", card.CreatedAtMs)
	}
	if _, err := f.store.LastImport(ctx); !errors.Is(err, ErrNotFound) {
		t.Errorf("LastImport after undo: %v", err)
	}
}

func TestImportingAgainAddsNothingAndKeepsTheFirstUndoable(t *testing.T) {
	ctx := context.Background()
	f := newLockFixture(t)
	first := f.begin()
	f.add(first, importOf("1", "a", 1, nil), importOf("2", "b", 2, workBoard))
	f.must(f.store.FinishImport(ctx, first, importStart+1))

	keys, err := f.store.ImportedKeys(ctx, "other")
	f.must(err)
	if _, a := keys["1"]; !a || len(keys) != 2 {
		t.Fatalf("imported keys = %v", keys)
	}
	second := f.begin()
	f.must(f.store.FinishImport(ctx, second, importStart+2))
	if last, err := f.store.LastImport(ctx); err != nil || last.ID != first.ID {
		t.Fatalf("last import = %+v, %v; want the first", last, err)
	}

	f.must(f.store.SoftDeleteClipItems(ctx, []domain.ClipItemID{f.find("a", history).ID}, 9))
	keys, err = f.store.ImportedKeys(ctx, "other")
	f.must(err)
	if _, a := keys["1"]; a || len(keys) != 1 {
		t.Fatalf("a deleted clip must be importable again, got %v", keys)
	}
}

func TestImportPinsKeepTheirOrderAndStayOutOfTheHistory(t *testing.T) {
	ctx := context.Background()
	f := newLockFixture(t)
	f.board("Work", f.clip("mine", 5))
	f.clip("shared", 10)

	batch := f.begin()
	f.add(batch,
		importOf("1", "third", 30, workBoard),
		importOf("2", "shared", 999, workBoard),
		importOf("3", "first", 90, workBoard),
	)
	imported := f.boards()["Work 2"]
	f.expect("the new pinboard", inBoard(imported, false), "third", "shared", "first")
	f.expect("history", history, "shared", "mine")
	if card := f.find("shared", history); card.UpdatedAtMs != 10 {
		t.Errorf("pinning moved the clip to %d", card.UpdatedAtMs)
	}

	f.must(f.store.UndoImport(ctx, batch.ID))
	f.expect("history after undo", history, "shared", "mine")
	if boards := f.boards(); len(boards) != 1 {
		t.Errorf("pinboards after undo = %v", boards)
	}
}

func TestImportNeverTouchesLockedClips(t *testing.T) {
	ctx := context.Background()
	f := newLockFixture(t)
	secret := f.board("Secret", f.clip("password", 5))
	f.lock(secret, true)

	batch := f.begin()
	f.add(batch, importOf("1", "password", 50, nil), importOf("2", "note", 60, workBoard))
	f.expect("history", history, "password")
	f.expect("locked", inBoard(secret, true), "password")
	if f.find("password", history).ID == f.find("password", inBoard(secret, true)).ID {
		t.Fatal("the history must have its own copy")
	}

	// The user locks the imported pinboard and imports into it once more.
	work := f.boards()["Work"]
	f.lock(work, true)
	f.clip("public", 70)
	f.add(batch, importOf("3", "public", 80, workBoard), importOf("4", "note", 80, workBoard))
	f.expect("history has its clips", history, "public", "password")
	f.expect("the locked pinboard has copies", inBoard(work, true), "note", "public")
	f.must(f.store.UndoImport(ctx, batch.ID))
	f.expect("after undo", history, "public")
	f.expect("the locked clip stays", inBoard(secret, true), "password")
}

func TestUndoTakesPinnedClipsOutOfTheHistoryAgain(t *testing.T) {
	ctx := context.Background()
	f := newLockFixture(t)
	mine := f.board("Mine", f.clip("pinned only", 5))
	if _, err := f.store.ClearHistory(ctx); err != nil {
		t.Fatal(err)
	}
	batch := f.begin()
	f.add(batch, importOf("1", "pinned only", 9, nil))
	f.expect("history", history, "pinned only")
	f.must(f.store.UndoImport(ctx, batch.ID))
	f.expect("history after undo", history)
	f.expect("the pinboard", inBoard(mine, false), "pinned only")
}

func TestUndoKeepsWhatTheUserTouched(t *testing.T) {
	ctx := context.Background()
	f := newLockFixture(t)
	mine := f.board("Mine")
	f.clip("had no title", 5)
	f.clip("retitled since", 6)

	batch := f.begin()
	var clips []ImportClipInput
	for i, text := range []string{"untouched", "copied again", "renamed", "edited", "pinned", "had no title", "retitled since"} {
		in := importOf(fmt.Sprint(i), text, int64(10+i), nil)
		in.Clip.CustomTitle = "title of " + text
		clips = append(clips, in)
	}
	clips = append(clips, importOf("board", "renamed in board", 50, workBoard))
	f.add(batch, clips...)
	if got := f.find("had no title", history).CustomTitle; got != "title of had no title" {
		t.Fatalf("title = %q", got)
	}

	f.clip("copied again", 2000)
	f.must(f.store.RenameClipItem(ctx, f.find("renamed", history).ID, "mine"))
	f.must(f.store.RenameClipItem(ctx, f.find("retitled since", history).ID, "mine"))
	work := f.boards()["Work"]
	f.must(f.store.RenameClipItem(ctx, f.find("renamed in board", inBoard(work, false)).ID, "mine"))
	f.must(f.store.PinItem(ctx, mine, f.find("pinned", history).ID, 1))
	c := domain.ClassifyPlainText("edited text")
	f.must(f.store.ReplaceClipItemContent(ctx, f.find("edited", history).ID, ReplaceClipContentInput{
		ContentHash: c.ContentHash, Kind: c.Kind, PlainText: c.PlainText, Metadata: c.Metadata,
	}))

	f.must(f.store.UndoImport(ctx, batch.ID))
	f.expect("history", history, "copied again", "pinned", "edited text", "renamed", "retitled since", "had no title")
	f.expect("a clip kept in an imported pinboard keeps its place", inBoard(work, false), "renamed in board")
	if got := f.find("had no title", history).CustomTitle; got != "" {
		t.Errorf("imported title stayed: %q", got)
	}
	if got := f.find("retitled since", history).CustomTitle; got != "mine" {
		t.Errorf("the user's title became %q", got)
	}
	f.expect("search by an undone title", domain.SearchQuery{RawText: "title of had"})
}

func TestUndoKeepsTheUsersClipsTheyUnpinned(t *testing.T) {
	ctx := context.Background()
	f := newLockFixture(t)
	mine := f.board("Mine", f.clip("came in the history", 5), f.clip("came in a pinboard", 6))
	if _, err := f.store.ClearHistory(ctx); err != nil {
		t.Fatal(err)
	}
	batch := f.begin()
	f.add(batch, importOf("1", "came in the history", 9, nil), importOf("2", "came in a pinboard", 10, workBoard))
	for _, text := range []string{"came in the history", "came in a pinboard"} {
		f.must(f.store.UnpinItem(ctx, mine, f.find(text, inBoard(mine, false)).ID))
	}
	f.must(f.store.UndoImport(ctx, batch.ID))
	if _, err := f.store.PruneExpiredHistory(ctx, importStart); err != nil {
		t.Fatal(err)
	}
	found, err := f.store.SearchClips(ctx, history)
	if err != nil || len(found) != 2 {
		t.Errorf("history after undo and expiry = %v, %v", found, err)
	}
}

func TestUndoKeepsLockedClipsLocked(t *testing.T) {
	ctx := context.Background()
	f := newLockFixture(t)
	f.clip("password", 5)
	batch := f.begin()
	f.add(batch, importOf("1", "password", 9, workBoard), importOf("2", "imported secret", 10, workBoard))
	work := f.boards()["Work"]
	f.must(f.store.SetPinboardLocked(ctx, work, true))
	f.must(f.store.UndoImport(ctx, batch.ID))
	f.expect("history", history)
	f.expect("the locked pinboard", inBoard(work, true), "password", "imported secret")
}

func TestUndoKeepsTheUsersClipsTheyChangedInAnImportedPinboard(t *testing.T) {
	ctx := context.Background()
	f := newLockFixture(t)
	f.clip("renamed", 5)
	f.clip("edited", 6)
	f.clip("unchanged", 7)
	batch := f.begin()
	f.add(batch, importOf("1", "renamed", 9, workBoard), importOf("2", "edited", 10, workBoard), importOf("3", "unchanged", 11, workBoard))
	work := f.boards()["Work"]
	f.must(f.store.RenameClipItem(ctx, f.find("renamed", history).ID, "mine"))
	c := domain.ClassifyPlainText("edited text")
	f.must(f.store.ReplaceClipItemContent(ctx, f.find("edited", history).ID, ReplaceClipContentInput{
		ContentHash: c.ContentHash, Kind: c.Kind, PlainText: c.PlainText, Metadata: c.Metadata,
	}))
	if _, err := f.store.ClearHistory(ctx); err != nil {
		t.Fatal(err)
	}
	f.must(f.store.UndoImport(ctx, batch.ID))
	f.expect("the imported pinboard", inBoard(work, false), "renamed", "edited text")
	f.expect("everything", domain.SearchQuery{}, "edited text", "renamed")
}

func TestUndoDoesNotShowWhatWasLockedSince(t *testing.T) {
	ctx := context.Background()
	f := newLockFixture(t)
	mine := f.board("Mine", f.clip("password", 5))
	if _, err := f.store.ClearHistory(ctx); err != nil {
		t.Fatal(err)
	}
	batch := f.begin()
	f.add(batch, importOf("1", "password", 9, workBoard))
	f.must(f.store.SetPinboardLocked(ctx, mine, true))
	f.must(f.store.UndoImport(ctx, batch.ID))
	f.expect("everything unlocked", domain.SearchQuery{})
	f.expect("the locked pinboard", inBoard(mine, true), "password")
}

func TestAnImportThatCannotBeFinishedStaysUnfinished(t *testing.T) {
	ctx := context.Background()
	f := newLockFixture(t)
	batch := f.begin()
	if _, err := f.store.writer.Exec(`CREATE TRIGGER no BEFORE DELETE ON import_batches BEGIN SELECT RAISE(ABORT, 'no'); END`); err != nil {
		t.Fatal(err)
	}
	if err := f.store.FinishImport(ctx, batch, importStart+1); err == nil {
		t.Fatal("finished")
	}
	if left, err := f.store.UnfinishedImports(ctx); err != nil || len(left) != 1 {
		t.Errorf("unfinished = %v, %v", left, err)
	}
}

func TestUndoLeavesNothingInvisible(t *testing.T) {
	ctx := context.Background()
	f := newLockFixture(t)
	f.clip("cleared since", 5)
	batch := f.begin()
	f.add(batch, importOf("1", "cleared since", 9, workBoard))
	if _, err := f.store.ClearHistory(ctx); err != nil {
		t.Fatal(err)
	}
	f.must(f.store.UndoImport(ctx, batch.ID))
	f.expect("everything", domain.SearchQuery{})
	if boards := f.boards(); len(boards) != 0 {
		t.Errorf("pinboards = %v", boards)
	}
}

func TestUndoTakesFilesAndUnusedAppsAlong(t *testing.T) {
	ctx := context.Background()
	f := newLockFixture(t)
	known := domain.SourceApp{AppID: "com.example.known", DisplayName: "Known", AccentHex: "#111111", UpdatedAtMs: 1}
	f.must(f.store.UpsertSourceApp(ctx, known))

	large := func(key string, fill byte, app domain.AppID) (ImportClipInput, domain.BlobHash) {
		in := importOf(key, "clip "+key, 10, nil)
		data := bytes.Repeat([]byte{fill}, domain.InlineThresholdBytes+1)
		in.Clip.Representations = []RawRepresentation{{Format: "text/plain", Data: data}}
		in.Clip.SourceAppID = app
		in.App = domain.SourceApp{DisplayName: "From there", AccentHex: "#222222", UpdatedAtMs: 10}
		return in, domain.HashBytes(data)
	}
	one, oneHash := large("1", 1, "com.example.known")
	two, twoHash := large("2", 2, "com.example.new")
	batch := f.begin()
	f.add(batch, one, two)
	if _, err := f.store.GCOrphanBlobs(ctx); err != nil {
		t.Fatal(err)
	}
	if !f.store.Blobs().HasBlob(oneHash) || !f.store.Blobs().HasBlob(twoHash) {
		t.Fatal("imported files must survive a sweep")
	}
	if app := f.find("clip 1", history).SourceApp; app == nil || app.DisplayName != "Known" {
		t.Fatalf("an app known here changed to %+v", app)
	}

	keep := f.clip("from the known app", 20)
	if _, err := f.store.writer.Exec(`UPDATE clip_items SET source_app_id = 'com.example.known' WHERE id = ?`, keep.String()); err != nil {
		t.Fatal(err)
	}
	f.must(f.store.UndoImport(ctx, batch.ID))
	if f.store.Blobs().HasBlob(oneHash) || f.store.Blobs().HasBlob(twoHash) {
		t.Error("undo must remove the files")
	}
	apps, err := f.store.ListSourceApps(ctx)
	f.must(err)
	if ids := appIDs(apps); !slices.Equal(ids, []domain.AppID{"com.example.known"}) {
		t.Errorf("apps after undo = %v", ids)
	}
}

func appIDs(apps []domain.SourceApp) (ids []domain.AppID) {
	for _, app := range apps {
		ids = append(ids, app.AppID)
	}
	return ids
}

func TestUnfinishedImportIsTakenBackAtTheNextLaunch(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	f := lockFixture{t, store}
	f.clip("mine", 1)
	done := f.begin()
	f.add(done, importOf("1", "settled", 2, nil))
	f.must(store.FinishImport(ctx, done, importStart+1))
	f.add(f.begin(), importOf("2", "half way", 3, workBoard), importOf("3", "mine", 4, nil))
	f.must(store.Close())

	store, err = Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	f.store = store
	unfinished, err := store.UnfinishedImports(ctx)
	if err != nil || len(unfinished) != 1 {
		t.Fatalf("unfinished = %v, %v", unfinished, err)
	}
	f.must(store.UndoImport(ctx, unfinished[0].ID))
	f.expect("history", history, "settled", "mine")
	f.expect("everything", domain.SearchQuery{}, "settled", "mine")
}

func TestImportClipsIsAllOrNothing(t *testing.T) {
	f := newLockFixture(t)
	batch := f.begin()
	bad := importOf("2", "bad", 2, nil)
	bad.UpdatedAtMs = 1
	if _, err := f.store.ImportClips(context.Background(), batch, []ImportClipInput{importOf("1", "good", 1, workBoard), bad}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err = %v", err)
	}
	f.expect("everything", domain.SearchQuery{})
	if boards := f.boards(); len(boards) != 0 {
		t.Errorf("pinboards = %v", boards)
	}
}
