package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/platform"
	mygoui "github.com/egoist/mygo/ui"
)

type queueHarness struct {
	*mygoui.Tester
	t      *testing.T
	queue  domain.PasteQueue
	hooks  pasteQueueHooks
	list   mygoui.ListState
	pasted []domain.ClipItemID
	calls  []string
}

func openQueue(t *testing.T, locale app.LocaleChoice, clips ...domain.ClipCardSummary) *queueHarness {
	t.Helper()
	h := &queueHarness{t: t}
	h.queue.Open()
	cards := map[domain.ClipItemID]domain.ClipCardSummary{}
	for _, clip := range clips {
		h.queue.Add(clip.ID)
		cards[clip.ID] = clip
	}
	settings := app.DefaultSettings()
	settings.Locale = locale
	call := func(name string) func() { return func() { h.calls = append(h.calls, name) } }
	h.hooks = pasteQueueHooks{
		GOOS: "darwin", Settings: settings, Cards: cards, List: &h.list, CanPaste: true,
		OnPaste: func(key int) {
			entry, _ := h.queue.Take(key)
			h.pasted = append(h.pasted, entry.ItemID)
		},
		OnRemove:  func(key int) { h.queue.Take(key) },
		OnMove:    h.queue.Move,
		OnReverse: h.queue.Reverse,
		OnClear:   func() { h.queue.TakeAll() },
		OnAll:     call("all"), OnClose: call("close"), OnGuide: call("guide"),
	}
	h.Tester = mygoui.NewTester(func(c *mygoui.Context) {
		h.hooks.Entries = h.queue.Entries()
		renderPasteQueue(c, h.hooks)
	}, queueWindowWidth, queueWindowHeight(len(clips)))
	return h
}

func (h *queueHarness) wantOrder(want ...domain.ClipItemID) {
	h.t.Helper()
	var got []domain.ClipItemID
	for _, e := range h.queue.Entries() {
		got = append(got, e.ItemID)
	}
	if !slices.Equal(got, want) {
		h.t.Fatalf("queue = %q, want %q", got, want)
	}
}

func (h *queueHarness) row(text string) mygoui.Rect {
	h.t.Helper()
	r, ok := h.Find(text)
	if !ok {
		h.t.Fatalf("no row %q in %q", text, h.Texts())
	}
	return r
}

const (
	queueRowShort = "安装包稍后发你，先用测试版。"
	queueRowColor = "#12B981"
	queueRowLink  = "SQLite FTS5 Extension"
	queueRowFile  = "spec.pdf +1 more"
)

func queueClips() []domain.ClipCardSummary {
	items := sampleLayoutItems(time.Now().UnixMilli())
	return []domain.ClipCardSummary{items[0], items[2], items[3], items[5]}
}

func TestQueueShowsClipsInPastingOrder(t *testing.T) {
	h := openQueue(t, app.LocaleEn, queueClips()...)
	last := float32(-1)
	for _, text := range []string{queueRowShort, queueRowColor, queueRowLink, queueRowFile} {
		r := h.row(text)
		if r.Y <= last {
			t.Fatalf("%q is not below the row before it", text)
		}
		last = r.Y
	}
	if !h.HasText("4") || !h.HasText("⌘V pastes the first one") {
		t.Fatalf("texts = %q", h.Texts())
	}
}

func TestQueueDoubleClickPastesOutOfTurn(t *testing.T) {
	h := openQueue(t, app.LocaleEn, queueClips()...)
	r := h.row(queueRowLink)
	h.ClickAt(r.X+5, r.Y+5)
	if len(h.pasted) != 0 {
		t.Fatal("one click pasted")
	}
	h.ClickAt(r.X+5, r.Y+5)
	if !slices.Equal(h.pasted, []domain.ClipItemID{"clip-link"}) {
		t.Fatalf("pasted %q", h.pasted)
	}
	h.wantOrder("clip-short", "clip-color", "clip-file")
}

func TestQueueDragChangesTheOrder(t *testing.T) {
	h := openQueue(t, app.LocaleEn, queueClips()...)
	from, to := h.row(queueRowShort), h.row(queueRowLink)
	x, y := from.X+20, from.Y+from.H/2
	h.Move(x, y)
	h.Press(x, y)
	for step := float32(1); step <= 10; step++ {
		h.Move(x, y+(to.Y+to.H-from.Y)*step/10)
	}
	h.Release(x, to.Y+to.H)
	h.wantOrder("clip-color", "clip-link", "clip-short", "clip-file")
}

func TestQueueRemovesTheRowUnderThePointer(t *testing.T) {
	h := openQueue(t, app.LocaleEn, queueClips()...)
	r := h.row(queueRowColor)
	h.Move(r.X+5, r.Y+5)
	if err := h.Click("Remove from Queue"); err != nil {
		t.Fatal(err)
	}
	h.wantOrder("clip-short", "clip-link", "clip-file")

	if err := h.RightClick(queueRowFile); err != nil {
		t.Fatal(err)
	}
	if err := h.ChooseMenuItem("Paste Now"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h.pasted, []domain.ClipItemID{"clip-file"}) {
		t.Fatalf("pasted %q", h.pasted)
	}
}

func TestQueueMenu(t *testing.T) {
	h := openQueue(t, app.LocaleEn, queueClips()...)
	choose := func(item string) {
		t.Helper()
		if err := h.Click("More options"); err != nil {
			t.Fatal(err)
		}
		if err := h.ChooseMenuItem(item); err != nil {
			t.Fatalf("choose %q of %q: %v", item, h.Menu(), err)
		}
	}
	choose("Reverse Order")
	h.wantOrder("clip-file", "clip-link", "clip-color", "clip-short")
	choose("Paste All  ⌃⌥⌘V")
	choose("Clear Queue")
	h.wantOrder()
	h.Frame()
	if !h.HasText("What you copy next lines up here.") {
		t.Fatalf("an empty queue says %q", h.Texts())
	}
	choose("Close Paste Queue")
	if want := []string{"all", "close"}; !slices.Equal(h.calls, want) {
		t.Fatalf("calls = %q, want %q", h.calls, want)
	}
}

func TestQueueSaysWhyItCannotPasteOrCollect(t *testing.T) {
	h := openQueue(t, app.LocaleEn, queueClips()...)
	h.hooks.Paused = true
	h.Frame()
	if !h.HasText("Capture is paused, so new copies stay out") {
		t.Fatalf("paused: %q", h.Texts())
	}
	h.hooks.CanPaste = false
	h.Frame()
	if err := h.Click("Grant Accessibility"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h.calls, []string{"guide"}) {
		t.Fatalf("calls = %q", h.calls)
	}
}

type fakeSystem struct {
	platform.System
	accessible bool
}

func (s *fakeSystem) HasAccessibility() bool { return s.accessible }

// The queue may only take the system's paste key while pressing it can mean
// the queue's next clip.
func TestQueueHoldsThePasteKeyOnlyWhileItCanPaste(t *testing.T) {
	registered := map[string]bool{}
	system := &fakeSystem{accessible: true}
	a := &openPasteApp{system: system, state: domain.NewPanelState()}
	a.shortcuts = newGlobalShortcuts(app.DefaultSettings(), map[shortcutSlot]func(){slotQueuedPaste: func() {}, slotQueuedPasteAll: func() {}},
		func(acc string, _ func()) error { registered[acc] = true; return nil },
		func(acc string) { delete(registered, acc) })
	want := func(when string, held bool) {
		t.Helper()
		a.syncQueueShortcuts()
		if registered[domain.PasteShortcut] != held || (len(registered) == 2) != held {
			t.Fatalf("%s: holding %v, want held %v", when, registered, held)
		}
	}
	want("closed", false)
	a.queue.clips.Open()
	want("open and empty", false)
	a.queue.clips.Add("one", "two")
	want("with clips", true)
	a.state.Visible = true
	want("panel showing", false)
	a.state.Visible = false
	want("panel hidden again", true)
	a.shortcuts.suspend()
	want("recording a shortcut", false)
	a.shortcuts.resume()
	want("done recording", true)
	system.accessible = false
	want("permission gone", false)
	system.accessible = true
	a.queue.clips.TakeNext()
	want("one left", true)
	a.queue.clips.TakeNext()
	want("all pasted", false)
	a.queue.clips.Add("three")
	a.queue.clips.Close()
	want("closed again", false)
}

func TestQueueTextsFitInBothLanguages(t *testing.T) {
	for _, locale := range []app.LocaleChoice{app.LocaleEn, app.LocaleZhHans} {
		for name, set := range map[string]func(*pasteQueueHooks){
			"ready": func(*pasteQueueHooks) {}, "paused": func(h *pasteQueueHooks) { h.Paused = true },
			"no permission": func(h *pasteQueueHooks) { h.CanPaste = false }, "windows": func(h *pasteQueueHooks) { h.GOOS = "windows" },
		} {
			h := openQueue(t, locale, queueClips()...)
			set(&h.hooks)
			h.Frame()
			for _, text := range h.Texts() {
				if r, _ := h.Find(text); r.X < 0 || r.X+r.W > queueWindowWidth-4 {
					t.Errorf("%s %s: %q at %+v leaves the window", locale, name, text, r)
				}
			}
			if dir := os.Getenv("OPENPASTE_QUEUE_SHOTS"); dir != "" {
				f, err := os.Create(filepath.Join(dir, string(locale)+"-"+name+".png"))
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(f, h.Image()); err != nil {
					t.Fatal(err)
				}
				f.Close()
			}
		}
	}
}
