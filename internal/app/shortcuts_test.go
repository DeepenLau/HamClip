package app

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/storage"
)

type shortcutsFixture struct {
	t       *testing.T
	store   *storage.Store
	service *ShortcutsService
	changes int
}

func newShortcutsFixture(t *testing.T) *shortcutsFixture {
	pasting, store := newUpdateTestService(t)
	f := &shortcutsFixture{t: t, store: store}
	f.service = NewShortcutsService(store, pasting, func() { f.changes++ })
	return f
}

func (f *shortcutsFixture) ask(request string) shortcutReply {
	f.t.Helper()
	var reply shortcutReply
	if err := json.Unmarshal(f.service.Handle(context.Background(), []byte(request)), &reply); err != nil {
		f.t.Fatal(err)
	}
	return reply
}

func (f *shortcutsFixture) expectTexts(request string, want ...string) []shortcutClip {
	f.t.Helper()
	reply := f.ask(request)
	var got []string
	for _, clip := range reply.Clips {
		got = append(got, clip.Text)
	}
	if reply.Error != "" || !slices.Equal(got, want) {
		f.t.Errorf("%s answered %q, error %q; want %q", request, got, reply.Error, want)
	}
	return reply.Clips
}

func TestShortcutsCreateFindAndCollect(t *testing.T) {
	f := newShortcutsFixture(t)
	work, err := f.store.CreatePinboard(context.Background(), "Work", "#2563EB", 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.ask(`{"action":"collections"}`).Collections; len(got) != 1 || got[0].Name != "Work" {
		t.Fatalf("collections = %+v", got)
	}

	f.expectTexts(`{"action":"create","text":"季度发票"}`)
	f.expectTexts(`{"action":"create","text":"lunch","collection":"` + string(work.ID) + `"}`)
	if f.changes != 2 {
		t.Errorf("told of %d changes, want 2", f.changes)
	}
	found := f.expectTexts(`{"action":"search","text":"发票","count":5}`, "季度发票")
	f.expectTexts(`{"action":"clips","clips":["`+string(found[0].ID)+`"]}`, "季度发票")
	f.expectTexts(`{"action":"clips","clips":[]}`)

	f.expectTexts(`{"action":"add","clips":["` + string(found[0].ID) + `"],"collection":"` + string(work.ID) + `"}`)
	pinned, err := f.store.SearchClips(context.Background(), domain.SearchQuery{Filters: domain.SearchFilters{PinboardID: &work.ID}})
	if err != nil || len(pinned) != 2 {
		t.Errorf("the collection has %d clips, %v; want 2", len(pinned), err)
	}
	if got := f.ask(`{"action":"create","text":"  "}`); got.Error == "" {
		t.Error("creating an empty clip succeeded")
	}
}

func TestShortcutsCannotReachLockedClips(t *testing.T) {
	f := newShortcutsFixture(t)
	ctx := context.Background()
	f.ask(`{"action":"create","text":"door code"}`)
	clip := f.expectTexts(`{"action":"recent","count":1}`, "door code")[0]
	private, err := f.store.CreatePinboard(ctx, "Private", "#2563EB", 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.store.SetPinboardLocked(ctx, private.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := f.store.MoveItem(ctx, private.ID, clip.ID, 2); err != nil {
		t.Fatal(err)
	}
	id := string(clip.ID)
	f.expectTexts(`{"action":"recent","count":9}`)
	f.expectTexts(`{"action":"search","text":"door","count":9}`)
	f.expectTexts(`{"action":"clips","clips":["` + id + `"]}`)
	if got := f.ask(`{"action":"add","clips":["` + id + `"],"collection":"` + string(private.ID) + `"}`); got.Error == "" {
		t.Error("a locked clip could be used")
	}
}

func TestShortcutsGiveImages(t *testing.T) {
	f := newShortcutsFixture(t)
	id, png := seedCornerImage(t, f.store)
	if got := f.ask(`{"action":"image","clips":["` + string(id) + `"]}`); string(got.Image) != string(png) {
		t.Errorf("the image has %d bytes, error %q; want %d", len(got.Image), got.Error, len(png))
	}
}
