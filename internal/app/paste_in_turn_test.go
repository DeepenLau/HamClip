package app

import (
	"context"
	"errors"
	"image"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"

	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/platform"
	"github.com/DeepenLau/OpenPaste/internal/storage"
)

func upsertText(t *testing.T, store *storage.Store, text string) domain.ClipItemID {
	t.Helper()
	return mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte(text)), Kind: domain.KindText, PlainText: text, CreatedAtMs: 1700000000000,
		Representations: []storage.RawRepresentation{{Format: "text/plain", Data: []byte(text)}},
	})
}

func upsertImage(t *testing.T, store *storage.Store, side int) domain.ClipItemID {
	t.Helper()
	data := encodeTestPNG(t, image.NewNRGBA(image.Rect(0, 0, side, side)))
	return mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes(data), Kind: domain.KindImage, CreatedAtMs: 1700000000000,
		Representations: []storage.RawRepresentation{{Format: "image/png", Data: data}},
	})
}

func upsertFile(t *testing.T, store *storage.Store, path string) domain.ClipItemID {
	t.Helper()
	return mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte(path)), Kind: domain.KindFile, CreatedAtMs: 1700000000000,
		Metadata: domain.ClipMetadata{File: &domain.FileMeta{Paths: []string{path}}},
	})
}

func newTestPasteService(t *testing.T, store *storage.Store, accessible bool) (*PasteService, *fakeClipboardWriter, *fakePasteSystem) {
	t.Helper()
	writer, sys := &fakeClipboardWriter{}, &fakePasteSystem{accessible: accessible}
	svc, err := NewPasteService(PasteServiceConfig{Store: store, Writer: writer, System: sys, SettleDelay: -1})
	if err != nil {
		t.Fatalf("NewPasteService: %v", err)
	}
	svc.PasteGap = 0
	return svc, writer, sys
}

func TestPasteInTurnKeepsEveryItemWhole(t *testing.T) {
	store := openTestStore(t)
	dir := t.TempDir()
	ids := []domain.ClipItemID{
		upsertText(t, store, "one"), upsertText(t, store, "two"),
		upsertImage(t, store, 4), upsertImage(t, store, 5),
		upsertFile(t, store, dir+"/a.txt"), upsertFile(t, store, dir+"/b.txt"),
		upsertText(t, store, "three"),
	}
	svc, writer, sys := newTestPasteService(t, store, true)
	prepared := 0
	outcome, err := svc.PasteInTurn(context.Background(), PasteRequest{ItemIDs: ids, BeforeInject: func() { prepared++ }})
	if err != nil || outcome.Mode != PasteModeInjected || outcome.ItemCount != len(ids) {
		t.Fatalf("PasteInTurn = %+v, %v", outcome, err)
	}
	if sys.sendCalls != 5 || len(writer.writes) != 5 || prepared != 1 {
		t.Fatalf("%d pastes of %d writes, prepared %d times, want 5, 5 and 1", sys.sendCalls, len(writer.writes), prepared)
	}
	for i, want := range map[int]string{0: "one\ntwo", 4: "three"} {
		if got, err := writer.writes[i].Read(transfer.Text); err != nil || string(got) != want {
			t.Errorf("paste %d = %q, %v, want %q", i, got, err, want)
		}
	}
	for _, i := range []int{1, 2} {
		if !slices.Contains(writer.writes[i].Formats(), transfer.PNG) {
			t.Errorf("paste %d has %v, want an image", i, writer.writes[i].Formats())
		}
	}
	if files, err := writer.writes[3].Files(); err != nil || !slices.Equal(files, []string{dir + "/a.txt", dir + "/b.txt"}) {
		t.Errorf("paste 3 = %q, %v", files, err)
	}
}

func TestPasteInTurnSkipsWhatCannotBeRead(t *testing.T) {
	store := openTestStore(t)
	empty := mustUpsertClip(t, store, storage.UpsertClipInput{
		ContentHash: domain.HashBytes([]byte("lost image")), Kind: domain.KindImage, CreatedAtMs: 1700000000000,
	})
	svc, writer, _ := newTestPasteService(t, store, true)
	ids := []domain.ClipItemID{upsertText(t, store, "one"), empty, upsertText(t, store, "two")}
	if outcome, err := svc.PasteInTurn(context.Background(), PasteRequest{ItemIDs: ids}); err != nil || outcome.ItemCount != 2 {
		t.Fatalf("PasteInTurn = %+v, %v, want 2 items", outcome, err)
	}
	if len(writer.writes) != 2 {
		t.Fatalf("%d pastes, want 2", len(writer.writes))
	}
	if _, err := svc.PasteInTurn(context.Background(), PasteRequest{ItemIDs: ids[1:2]}); err == nil {
		t.Fatal("nothing could be pasted, and no error said so")
	}
}

func TestPasteInTurnWithoutPermissionCopiesEverythingOnce(t *testing.T) {
	store := openTestStore(t)
	svc, writer, sys := newTestPasteService(t, store, false)
	ids := []domain.ClipItemID{upsertText(t, store, "one"), upsertImage(t, store, 4), upsertText(t, store, "two")}
	outcome, err := svc.PasteInTurn(context.Background(), PasteRequest{ItemIDs: ids})
	if err != nil || outcome.Mode != PasteModeFallbackAccessibility {
		t.Fatalf("PasteInTurn = %+v, %v", outcome, err)
	}
	if len(writer.writes) != 1 || sys.sendCalls != 0 {
		t.Fatalf("%d writes and %d pastes, want 1 and 0", len(writer.writes), sys.sendCalls)
	}
}

func TestPastesLeaveTimeToReadTheClipboard(t *testing.T) {
	store := openTestStore(t)
	svc, _, sys := newTestPasteService(t, store, true)
	svc.PasteGap = 60 * time.Millisecond
	var pressed []time.Time
	sys.onSendPasteFn = func() { pressed = append(pressed, time.Now()) }
	for _, text := range []string{"one", "two"} {
		if _, err := svc.Paste(context.Background(), PasteRequest{ItemIDs: []domain.ClipItemID{upsertText(t, store, text)}}); err != nil {
			t.Fatal(err)
		}
	}
	if gap := pressed[1].Sub(pressed[0]); gap < svc.PasteGap {
		t.Fatalf("the clipboard changed %v after a paste, want at least %v", gap, svc.PasteGap)
	}
}

func TestPasteInTurnTellsWhatItDidNotReach(t *testing.T) {
	store := openTestStore(t)
	missing, err := domain.NewClipItemID()
	if err != nil {
		t.Fatal(err)
	}
	ids := []domain.ClipItemID{
		missing, upsertText(t, store, "one"), upsertImage(t, store, 4), upsertText(t, store, "two"), upsertText(t, store, "three"),
	}
	broken := errors.New("broken")
	for _, tc := range []struct {
		name string
		fail error
		err  error
	}{
		{"permission lost", platform.ErrAccessibilityDenied, nil},
		{"paste failed", broken, broken},
	} {
		svc, _, sys := newTestPasteService(t, store, true)
		sys.onSendPasteFn = func() {
			if sys.sendCalls == 3 {
				sys.sendErr = tc.fail
			}
		}
		outcome, err := svc.PasteInTurn(context.Background(), PasteRequest{ItemIDs: ids})
		if !errors.Is(err, tc.err) || outcome.Unreached != 2 {
			t.Errorf("%s: PasteInTurn = %+v, %v, want 2 unreached and %v", tc.name, outcome, err, tc.err)
		}
	}
	svc, _, _ := newTestPasteService(t, store, true)
	if outcome, err := svc.PasteInTurn(context.Background(), PasteRequest{ItemIDs: ids}); err != nil || outcome.Unreached != 0 {
		t.Errorf("PasteInTurn = %+v, %v, want nothing unreached", outcome, err)
	}
}
