package storage

import (
	"context"
	"slices"
	"testing"

	"github.com/DeepenLau/OpenPaste/internal/domain"
)

type lockFixture struct {
	t     *testing.T
	store *Store
}

func newLockFixture(t *testing.T) lockFixture {
	store, _ := openTestStore(t)
	return lockFixture{t, store}
}

func (f lockFixture) clip(text string, at int64) domain.ClipItemID {
	f.t.Helper()
	c := domain.ClassifyPlainText(text)
	res, err := f.store.UpsertClipItem(context.Background(), UpsertClipInput{
		ContentHash: c.ContentHash, Kind: c.Kind, PlainText: c.PlainText, Metadata: c.Metadata, CreatedAtMs: at,
		Representations: []RawRepresentation{{Format: "text/plain", Data: []byte(text)}},
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return res.ID
}

func (f lockFixture) board(name string, items ...domain.ClipItemID) domain.PinboardID {
	f.t.Helper()
	pb, err := f.store.CreatePinboard(context.Background(), name, "#2563EB", 1)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, id := range items {
		f.must(f.store.PinItem(context.Background(), pb.ID, id, 1))
	}
	return pb.ID
}

func (f lockFixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f lockFixture) lock(id domain.PinboardID, locked bool) {
	f.t.Helper()
	f.must(f.store.SetPinboardLocked(context.Background(), id, locked))
}

// expect compares the texts a search finds, in order.
func (f lockFixture) expect(what string, q domain.SearchQuery, want ...string) {
	f.t.Helper()
	found, err := f.store.SearchClips(context.Background(), q)
	if err != nil {
		f.t.Fatal(err)
	}
	var got []string
	for _, card := range found {
		got = append(got, card.PreviewText)
	}
	if !slices.Equal(got, want) {
		f.t.Errorf("%s: found %q, want %q", what, got, want)
	}
}

var history = domain.SearchQuery{Filters: domain.SearchFilters{OnlyHistory: true}}

func inBoard(id domain.PinboardID, unlocked bool) domain.SearchQuery {
	return domain.SearchQuery{Filters: domain.SearchFilters{PinboardID: &id, Unlocked: unlocked}}
}

func TestLockedClipsAreFoundOnlyInTheirUnlockedPinboard(t *testing.T) {
	f := newLockFixture(t)
	secret := f.clip("secret plan", 100)
	f.clip("lunch plan", 200)
	board := f.board("Private", secret)
	f.lock(board, true)

	f.expect("history", history, "lunch plan")
	f.expect("search", domain.SearchQuery{RawText: "plan"}, "lunch plan")
	f.expect("by id", domain.SearchQuery{Filters: domain.SearchFilters{ItemIDs: []domain.ClipItemID{secret}}})
	f.expect("the pinboard while locked", inBoard(board, false))
	f.expect("the pinboard once unlocked", inBoard(board, true), "secret plan")

	if again := f.clip("secret plan", 300); again == secret {
		t.Error("copying the text again changed the locked clip")
	}
	f.expect("history after copying it again", history, "secret plan", "lunch plan")
}

func TestRemovingTheLockPutsClipsBackAtTheirOwnTime(t *testing.T) {
	f := newLockFixture(t)
	first, second := f.clip("first", 100), f.clip("second", 200)
	f.clip("third", 300)
	board := f.board("Private", second)
	f.lock(board, true)
	f.must(f.store.MoveItem(context.Background(), board, first, 2))
	f.expect("history while locked", history, "third")
	f.lock(board, false)
	f.expect("history", history, "third", "second", "first")
}

func TestClipInBothKindsOfPinboardIsSplit(t *testing.T) {
	f := newLockFixture(t)
	id := f.clip("shared", 100)
	private, work := f.board("Private", id), f.board("Work", id)

	f.lock(private, true)
	f.expect("history", history)
	f.expect("the other pinboard", inBoard(work, false), "shared")
	f.expect("the locked pinboard", inBoard(private, true), "shared")

	f.lock(private, false)
	f.expect("history without the lock", history, "shared")
}

func TestPinningToLockedPinboardCopiesOrMoves(t *testing.T) {
	ctx := context.Background()
	f := newLockFixture(t)
	id := f.clip("note", 100)
	work, private := f.board("Work", id), f.board("Private")
	f.lock(private, true)

	f.must(f.store.PinItem(ctx, private, id, 2))
	f.must(f.store.PinItem(ctx, private, id, 3))
	f.expect("a copy, made once", inBoard(private, true), "note")
	f.expect("history after copying", history, "note")

	other := f.clip("moved", 200)
	f.must(f.store.PinItem(ctx, work, other, 2))
	f.must(f.store.MoveItem(ctx, private, other, 4))
	f.expect("the locked pinboard", inBoard(private, true), "note", "moved")
	f.expect("the pinboard it was in", inBoard(work, false), "note")
	f.expect("history after moving", history, "note")

	f.must(f.store.PinItem(ctx, work, other, 5))
	f.expect("a locked clip pinned elsewhere", inBoard(work, false), "note", "moved")
	f.expect("still in the locked pinboard", inBoard(private, true), "note", "moved")
}

func TestDeletingLockedPinboardDeletesItsClips(t *testing.T) {
	f := newLockFixture(t)
	board := f.board("Private", f.clip("secret", 100))
	f.lock(board, true)
	f.must(f.store.DeletePinboard(context.Background(), board))
	f.expect("history", history)
	f.expect("search", domain.SearchQuery{RawText: "secret"})
}

func TestLockingLeavesDeletedClipsDeleted(t *testing.T) {
	f := newLockFixture(t)
	id := f.clip("gone", 100)
	private, work := f.board("Private", id), f.board("Work", id)
	f.must(f.store.SoftDeleteClipItems(context.Background(), []domain.ClipItemID{id}, 500))
	f.lock(private, true)
	f.expect("the locked pinboard", inBoard(private, true))
	f.expect("the other pinboard", inBoard(work, false))
}
