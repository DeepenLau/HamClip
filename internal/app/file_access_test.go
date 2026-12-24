package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/DeepenLau/OpenPaste/internal/domain"
)

// fakeBookmarker plays a sandbox: a bookmark is the path it was made of, and
// open counts how often each file is open.
type fakeBookmarker struct {
	free  bool
	renew bool
	fail  string
	made  []string
	open  map[string]int
}

func (f *fakeBookmarker) Needed() bool { return !f.free }

func (f *fakeBookmarker) Create(path string) ([]byte, error) {
	if path == f.fail {
		return nil, errors.New("no access")
	}
	f.made = append(f.made, path)
	return []byte(path), nil
}

func (f *fakeBookmarker) Open(bookmark []byte) (func(), []byte, error) {
	path := string(bookmark)
	if path == f.fail {
		return nil, nil, errors.New("no access")
	}
	if f.open == nil {
		f.open = map[string]int{}
	}
	f.open[path]++
	var renewed []byte
	if f.renew {
		renewed = []byte("renewed")
	}
	return func() { f.open[path]-- }, renewed, nil
}

func writeTestFile(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFileAccessSurvivesARestart(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	one, two := writeTestFile(t, "one.txt"), writeTestFile(t, "two.txt")

	before := &fakeBookmarker{}
	clip := newFakeClipboard()
	clip.formats, clip.files = []string{"public.file-url"}, []string{one, two}
	svc, err := NewClipboardService(ClipboardServiceConfig{Source: clip, Store: store, FileAccess: NewFileAccess(store, before)})
	if err != nil {
		t.Fatal(err)
	}
	ok, id, err := svc.HandleChange(ctx)
	if err != nil || !ok {
		t.Fatalf("HandleChange = %v, %v", ok, err)
	}
	if !slices.Equal(before.made, []string{one, two}) {
		t.Fatalf("bookmarks made of %v", before.made)
	}

	after := &fakeBookmarker{}
	opener := &fakeItemOpener{}
	paste, err := NewPasteService(PasteServiceConfig{
		Store: store, Writer: &fakeClipboardWriter{}, System: &fakePasteSystem{accessible: true}, Opener: opener,
		FileAccess: NewFileAccess(store, after), SettleDelay: -1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := paste.Paste(ctx, PasteRequest{ItemIDs: []domain.ClipItemID{id}}); err != nil {
		t.Fatal(err)
	}
	if after.open[one] != 1 || after.open[two] != 1 {
		t.Fatalf("open after pasting: %v", after.open)
	}
	if err := paste.OpenItem(ctx, id); err != nil {
		t.Fatal(err)
	}
	if after.open[one] != 1 {
		t.Fatalf("the files were opened again: %v", after.open)
	}
}

func TestFileAccessKeepsTheFilesItCanRead(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	good, bad := writeTestFile(t, "good.txt"), writeTestFile(t, "bad.txt")
	gone := filepath.Join(t.TempDir(), "gone.txt")
	id := upsertFile(t, store, good)

	marks := &fakeBookmarker{fail: bad, renew: true}
	NewFileAccess(store, marks).Remember(ctx, id, []string{good, bad, gone})
	NewFileAccess(store, marks).Restore(ctx, id)
	if marks.open[good] != 1 || marks.open[gone] != 0 {
		t.Fatalf("open: %v", marks.open)
	}

	stored, err := store.FileBookmarks(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, b := range stored {
		got[b.Path] = string(b.Data)
	}
	if len(got) != 2 || got[good] != "renewed" || got[gone] != gone {
		t.Fatalf("stored bookmarks: %v", got)
	}
}

func TestFileAccessClosesTheOldestClips(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	marks := &fakeBookmarker{}
	files := NewFileAccess(store, marks)
	dir := t.TempDir()
	var first string
	for i := range maxOpenFileClips + 1 {
		path := filepath.Join(dir, string(rune('a'+i%26))+string(rune('a'+i/26)))
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = path
		}
		id := upsertFile(t, store, path)
		files.Remember(ctx, id, []string{path})
		files.Restore(ctx, id)
	}
	total := 0
	for _, n := range marks.open {
		total += n
	}
	if total != maxOpenFileClips || marks.open[first] != 0 {
		t.Fatalf("%d files open, the first one %d times", total, marks.open[first])
	}
}

func TestFileAccessIsOffWhereItIsNotNeeded(t *testing.T) {
	store := openTestStore(t)
	files := NewFileAccess(store, &fakeBookmarker{free: true})
	if files != nil {
		t.Fatal("an app that keeps its access needs no bookmarks")
	}
	id := upsertFile(t, store, "/tmp/a")
	files.Remember(context.Background(), id, []string{"/tmp/a"})
	files.Restore(context.Background(), id)
	if got, err := store.FileBookmarks(context.Background(), id); err != nil || len(got) != 0 {
		t.Fatalf("stored %v, %v", got, err)
	}
}
