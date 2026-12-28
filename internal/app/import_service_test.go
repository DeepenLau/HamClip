package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/storage"
	"github.com/DeepenLau/HamClip/pkg/clipimport"
	"golang.org/x/image/tiff"
)

var importNow = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

func daysAgo(n int) time.Time { return importNow.AddDate(0, 0, -n) }

// testLibrary is a source whose content is made as it is read.
type testLibrary struct {
	boards  []clipimport.Board
	entries []clipimport.Entry
	clips   map[string]clipimport.Clip
	onLoad  func(ctx context.Context, n int)
	loads   int
	closed  atomic.Bool
}

func (l *testLibrary) Boards() []clipimport.Board  { return l.boards }
func (l *testLibrary) Entries() []clipimport.Entry { return l.entries }
func (l *testLibrary) Close() error                { l.closed.Store(true); return nil }
func (l *testLibrary) Load(ctx context.Context, key string) (clipimport.Clip, error) {
	l.loads++
	if l.onLoad != nil {
		l.onLoad(ctx, l.loads)
	}
	clip, ok := l.clips[key]
	if !ok {
		return clipimport.Clip{}, clipimport.ErrUnusable
	}
	return clip, nil
}

func (l *testLibrary) add(key, board string, copied time.Time, clip clipimport.Clip) {
	l.entries = append(l.entries, clipimport.Entry{Key: key, BoardKey: board, CreatedAt: copied, CopiedAt: copied, StoredBytes: 100})
	if l.clips == nil {
		l.clips = map[string]clipimport.Clip{}
	}
	l.clips[key] = clip
}

func textClip(text string) clipimport.Clip {
	return clipimport.Clip{Items: []clipimport.Item{{{Type: "public.utf8-plain-text", Data: []byte(text)}}}}
}

type importFixture struct {
	*ImportService
	t     *testing.T
	dir   string
	lib   *testLibrary
	store *storage.Store
}

func newImportFixture(t *testing.T) *importFixture {
	t.Helper()
	f := &importFixture{t: t, dir: t.TempDir(), lib: &testLibrary{}}
	f.launch()
	return f
}

func (f *importFixture) launch() {
	f.t.Helper()
	store, err := storage.Open(context.Background(), f.dir)
	if err != nil {
		f.t.Fatal(err)
	}
	settings, err := NewSettingsStore(f.dir)
	if err != nil {
		f.t.Fatal(err)
	}
	f.store = store
	f.ImportService = NewImportService(ImportServiceConfig{
		Store: store, Settings: settings, DataDir: f.dir, Now: func() time.Time { return importNow },
		OnState: func() {}, OnStored: func() {},
	})
	f.t.Cleanup(func() { f.Close(); _ = store.Close() })
}

func (f *importFixture) source() clipimport.Source {
	return clipimport.Source{
		ID: "other",
		Open: func(_ context.Context, dir, workDir string) (clipimport.Library, error) {
			if dir != "right" {
				return nil, clipimport.ErrWrongFolder
			}
			return f.lib, os.WriteFile(filepath.Join(workDir, "copy"), []byte("x"), 0o600)
		},
	}
}

func (f *importFixture) rest() ImportState {
	f.t.Helper()
	f.work.Wait()
	return f.State()
}

func (f *importFixture) scan() ImportState {
	f.t.Helper()
	if !f.Scan(f.source(), "right") {
		f.t.Fatal("scan did not start")
	}
	st := f.rest()
	if st.Phase != ImportReady {
		f.t.Fatalf("after scan: %+v", st)
	}
	return st
}

func (f *importFixture) run(keepAll bool) ImportState {
	f.t.Helper()
	if !f.Import(keepAll) {
		f.t.Fatal("import did not start")
	}
	return f.rest()
}

func (f *importFixture) cards(q domain.SearchQuery) []domain.ClipCardSummary {
	f.t.Helper()
	found, err := f.store.SearchClips(context.Background(), q)
	if err != nil {
		f.t.Fatal(err)
	}
	return found
}

func (f *importFixture) history() []string {
	texts := []string{}
	for _, card := range f.cards(domain.SearchQuery{Filters: domain.SearchFilters{OnlyHistory: true, Limit: 1000}}) {
		texts = append(texts, card.PreviewText)
	}
	return texts
}

// nothingLeft checks that an import that did not happen left no trace.
func (f *importFixture) nothingLeft(history ...string) {
	f.t.Helper()
	if got := f.history(); !slices.Equal(got, history) {
		f.t.Errorf("history = %q, want %q", got, history)
	}
	if all := f.cards(domain.SearchQuery{}); len(all) != len(history) {
		f.t.Errorf("%d clips in all, want %d", len(all), len(history))
	}
	if boards, err := f.store.ListPinboards(context.Background()); err != nil || len(boards) != 0 {
		f.t.Errorf("pinboards = %v, %v", boards, err)
	}
	if files, _ := filepath.Glob(filepath.Join(f.dir, importWorkDirName, "*")); len(files) != 0 {
		f.t.Errorf("work files left: %q", files)
	}
}

func testPicture() image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	img.Set(1, 1, color.NRGBA{R: 200, G: 10, B: 30, A: 255})
	return img
}

func TestImportEveryKindOfClip(t *testing.T) {
	t.Parallel()
	f := newImportFixture(t)
	png := encodeTestPNG(t, testPicture())
	var tif bytes.Buffer
	if err := tiff.Encode(&tif, testPicture(), nil); err != nil {
		t.Fatal(err)
	}
	var wide []byte
	for _, unit := range utf16.Encode([]rune("宽字符")) {
		wide = binary.LittleEndian.AppendUint16(wide, unit)
	}
	item := func(pairs ...any) clipimport.Item {
		var out clipimport.Item
		for i := 0; i < len(pairs); i += 2 {
			data, ok := pairs[i+1].([]byte)
			if !ok {
				data = []byte(pairs[i+1].(string))
			}
			out = append(out, clipimport.Representation{Type: pairs[i].(string), Data: data})
		}
		return out
	}
	clip := func(items ...clipimport.Item) clipimport.Clip { return clipimport.Clip{Items: items} }
	link := clip(item("public.url", "https://example.com/a"))
	link.Link = clipimport.Link{Title: "Example", Icon: png, Image: png}
	titled := clip(item("public.utf8-plain-text", "plain", "public.html", "<b>plain</b>"))
	titled.Title, titled.App = "My title", clipimport.App{ID: "com.example.editor", Name: "Editor", IconPNG: png}

	want := []struct {
		kind domain.ClipKind
		clip clipimport.Clip
	}{
		{domain.KindRichText, titled},
		{domain.KindText, clip(item("public.utf16-external-plain-text", wide))},
		{domain.KindLink, link},
		{domain.KindImage, clip(item("public.tiff", tif.Bytes()))},
		{domain.KindFile, clip(item("public.file-url", "file:///tmp/a%20b.txt"), item("public.file-url", "file:///tmp/c.txt"))},
		{domain.KindColor, clip(item("public.utf8-plain-text", "#FF8800"))},
	}
	for i, w := range want {
		f.lib.add(fmt.Sprint(i), "", daysAgo(i+1), w.clip)
	}
	if st := f.scan(); st.Plan.History != len(want) || st.Plan.Expired != 0 || !st.Plan.Oldest.Equal(daysAgo(len(want))) {
		t.Fatalf("plan = %+v", st.Plan)
	}
	st := f.run(false)
	if st.Phase != ImportDone || st.Result.Created != len(want) || !st.Undoable {
		t.Fatalf("state = %+v", st)
	}

	cards := f.cards(domain.SearchQuery{})
	for i, w := range want {
		if cards[i].Kind != w.kind || cards[i].UpdatedAtMs != daysAgo(i+1).UnixMilli() {
			t.Errorf("clip %d is %s of %d, want %s", i, cards[i].Kind, cards[i].UpdatedAtMs, w.kind)
		}
	}
	if app := cards[0].SourceApp; cards[0].CustomTitle != "My title" || app == nil || app.DisplayName != "Editor" || !fileExists(app.IconPath) {
		t.Errorf("rich text = %+v", cards[0])
	}
	if cards[1].PreviewText != "宽字符" {
		t.Errorf("UTF-16 text = %q", cards[1].PreviewText)
	}
	blobs := f.store.Blobs()
	if meta := cards[2].Metadata.Link; meta.URL != "https://example.com/a" || meta.PageTitle != "Example" || !blobs.HasBlob(meta.FaviconHash) || !blobs.HasBlob(meta.PreviewImageHash) {
		t.Errorf("link = %+v", meta)
	}
	if meta := cards[3].Metadata.Image; meta.PixelWidth != 3 || meta.PixelHeight != 2 || meta.FormatLabel != "PNG" || !blobs.HasThumb(meta.ThumbHash) {
		t.Errorf("image = %+v", meta)
	}
	if meta := cards[4].Metadata.File; !slices.Equal(meta.Paths, []string{"/tmp/a b.txt", "/tmp/c.txt"}) {
		t.Errorf("files = %+v", meta)
	}
	if _, err := os.Stat(filepath.Join(f.dir, importWorkDirName, "copy")); err == nil || !f.lib.closed.Load() {
		t.Error("the library stays open")
	}
}

func TestImportMatchesWhatWasCopiedHere(t *testing.T) {
	t.Parallel()
	f := newImportFixture(t)
	png := encodeTestPNG(t, testPicture())
	source := newFakeClipboard()
	service, err := NewClipboardService(ClipboardServiceConfig{Source: source, Store: f.store, Now: func() time.Time { return daysAgo(9) }})
	if err != nil {
		t.Fatal(err)
	}
	source.formats, source.text, source.html = []string{"public.html", "public.utf8-plain-text"}, "same", "<i>same</i>"
	if ok, _, err := service.HandleChange(context.Background()); !ok || err != nil {
		t.Fatal(ok, err)
	}
	source.formats, source.img = []string{"public.png"}, png
	if ok, _, err := service.HandleChange(context.Background()); !ok || err != nil {
		t.Fatal(ok, err)
	}

	f.lib.add("1", "", daysAgo(1), clipimport.Clip{Items: []clipimport.Item{{
		{Type: "public.html", Data: []byte("<i>same</i>")}, {Type: "public.utf8-plain-text", Data: []byte("same")},
	}}})
	f.lib.add("2", "", daysAgo(2), clipimport.Clip{Items: []clipimport.Item{{{Type: "public.png", Data: png}}}})
	f.scan()
	if st := f.run(false); st.Result.Created != 0 || st.Result.Merged != 2 {
		t.Fatalf("result = %+v, want both merged", st.Result)
	}
}

func TestImportLeavesOutWhatItShould(t *testing.T) {
	t.Parallel()
	f := newImportFixture(t)
	if _, err := f.Settings.Update(func(s *Settings) { s.IgnoredApps = []domain.AppID{"com.example.vault"} }); err != nil {
		t.Fatal(err)
	}
	f.lib.boards = []clipimport.Board{{Key: "b", Name: "Work", ColorHex: "#112233"}, {Key: "l", Name: "Secret", ColorHex: "#112233", Locked: true}}
	f.lib.add("pinned", "b", daysAgo(400), textClip("pinned"))
	f.lib.add("locked", "l", daysAgo(1), textClip("locked"))
	f.lib.add("fine", "", daysAgo(1), textClip("fine"))
	secret := textClip("secret")
	secret.Items[0] = append(secret.Items[0], clipimport.Representation{Type: domain.ConcealedTypeFormat})
	f.lib.add("concealed", "", daysAgo(1), secret)
	vault := textClip("vault")
	vault.App.ID = "com.example.vault"
	f.lib.add("ignored app", "", daysAgo(1), vault)
	f.lib.add("empty", "", daysAgo(1), clipimport.Clip{})
	f.lib.add("broken", "", daysAgo(1), textClip(""))
	delete(f.lib.clips, "broken")

	st := f.scan()
	if st.Plan.Boards != 1 || st.Plan.LockedBoards != 1 || st.Plan.Pinned != 1 || st.Plan.History != 5 || st.Plan.Expired != 0 {
		t.Fatalf("plan = %+v", st.Plan)
	}
	st = f.run(false)
	if st.Result.Created != 2 || st.Result.Ignored != 2 || st.Result.Unusable != 2 {
		t.Fatalf("result = %+v", st.Result)
	}
	if got := f.history(); !slices.Equal(got, []string{"fine"}) {
		t.Errorf("history = %q", got)
	}

	f.lib.loads = 0
	if st = f.scan(); st.Plan.Known != 2 || st.Plan.Total() != 4 {
		t.Fatalf("second plan = %+v", st.Plan)
	}
	if st = f.run(false); st.Result.Created != 0 || st.Result.Merged != 0 || f.lib.loads != 4 {
		t.Fatalf("second import = %+v after %d loads", st.Result, f.lib.loads)
	}
}

func TestImportKeepsOldHistoryOnlyIfAsked(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T) *importFixture {
		f := newImportFixture(t)
		f.lib.add("new", "", daysAgo(1), textClip("new"))
		f.lib.add("old", "", daysAgo(90), textClip("old"))
		if st := f.scan(); st.Plan.Expired != 1 {
			t.Fatalf("plan = %+v", st.Plan)
		}
		return f
	}
	t.Run("all", func(t *testing.T) {
		f := setup(t)
		f.run(true)
		if got := f.history(); !slices.Equal(got, []string{"new", "old"}) || f.Settings.Get().Retention != RetentionForever {
			t.Errorf("history = %q, kept %s", got, f.Settings.Get().Retention)
		}
	})
	t.Run("recent", func(t *testing.T) {
		f := setup(t)
		f.run(false)
		if got := f.history(); !slices.Equal(got, []string{"new"}) || f.Settings.Get().Retention != Retention1Month {
			t.Errorf("history = %q, kept %s", got, f.Settings.Get().Retention)
		}
	})
}

// manyClips makes an import of several batches.
func (f *importFixture) manyClips(n int) {
	f.lib.boards = []clipimport.Board{{Key: "b", Name: "Work", ColorHex: "#112233"}}
	f.lib.add("pinned", "b", daysAgo(100), textClip("pinned"))
	for i := range n {
		f.lib.add(fmt.Sprint(i), "", daysAgo(60).Add(-time.Duration(i)*time.Minute), textClip(fmt.Sprintf("clip %d", i)))
	}
}

func TestImportCanceledAtAnyPointLeavesNothing(t *testing.T) {
	t.Parallel()
	for _, at := range []int{1, importBatchClips, importBatchClips + 1, 2*importBatchClips + 5} {
		t.Run(fmt.Sprint(at), func(t *testing.T) {
			t.Parallel()
			f := newImportFixture(t)
			f.manyClips(3 * importBatchClips)
			f.lib.onLoad = func(_ context.Context, n int) {
				if n == at {
					f.Cancel()
				}
			}
			f.scan()
			if st := f.run(true); st.Phase != ImportIdle || st.Undoable || st.Err != nil {
				t.Errorf("state = %+v", st)
			}
			f.nothingLeft()
			if got := f.Settings.Get().Retention; got != Retention1Month {
				t.Errorf("history is kept %s after canceling", got)
			}
		})
	}
}

func TestQuittingDuringAnImportIsTakenBackAtTheNextLaunch(t *testing.T) {
	t.Parallel()
	f := newImportFixture(t)
	f.manyClips(3 * importBatchClips)
	reached := make(chan struct{})
	f.lib.onLoad = func(ctx context.Context, n int) {
		if n == 2*importBatchClips+5 {
			close(reached)
			<-ctx.Done()
		}
	}
	f.scan()
	f.Import(true)
	<-reached
	if f.Import(false) || f.Scan(f.source(), "right") || f.Undo() {
		t.Error("a second job started")
	}
	f.Close()
	if len(f.history()) == 0 {
		t.Fatal("nothing was stored before quitting, so the test shows nothing")
	}
	if err := os.MkdirAll(filepath.Join(f.dir, importWorkDirName, "stale"), 0o700); err != nil {
		t.Fatal(err)
	}
	_ = f.store.Close()

	f.launch()
	f.Recover()
	if st := f.rest(); st.Phase != ImportIdle || st.Undoable {
		t.Errorf("state = %+v", st)
	}
	f.nothingLeft()
}

func TestTimePassingAfterTheScanDoesNotAskAgain(t *testing.T) {
	t.Parallel()
	f := newImportFixture(t)
	f.lib.add("1", "", importNow.AddDate(0, 0, -29), textClip("nearly expired"))
	if st := f.scan(); st.Plan.Expired != 0 {
		t.Fatalf("plan = %+v", st.Plan)
	}
	f.Now = func() time.Time { return importNow.AddDate(0, 0, 3) }
	if st := f.run(false); st.Phase != ImportDone || st.Result.Created != 1 {
		t.Errorf("state = %+v", st)
	}
}

// failUndo makes taking imports back fail until the returned func is called.
func (f *importFixture) failUndo() (repair func()) {
	f.t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(f.dir, "hamclip.sqlite"))
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { _ = db.Close() })
	exec := func(stmt string) {
		f.t.Helper()
		if _, err := db.Exec(stmt); err != nil {
			f.t.Fatal(err)
		}
	}
	exec(`PRAGMA busy_timeout = 5000`)
	exec(`CREATE TRIGGER fail_undo BEFORE DELETE ON import_batches BEGIN SELECT RAISE(ABORT, 'no'); END`)
	return func() { exec(`DROP TRIGGER fail_undo`) }
}

func TestAnImportThatCouldNotBeUndoneIsUndoneBeforeTheNext(t *testing.T) {
	t.Parallel()
	f := newImportFixture(t)
	f.manyClips(2 * importBatchClips)
	f.scan()
	repair := f.failUndo()
	f.lib.onLoad = func(_ context.Context, n int) {
		if n == importBatchClips+5 {
			f.Cancel()
		}
	}
	if st := f.run(true); st.Phase != ImportFailed || !errors.Is(st.Err, ErrImportNotUndone) {
		t.Fatalf("after canceling: %+v", st)
	}
	f.Scan(f.source(), "right")
	if st := f.rest(); st.Phase != ImportFailed || !errors.Is(st.Err, ErrImportNotUndone) {
		t.Fatalf("scan on top of what is left: %+v", st)
	}

	repair()
	f.lib.onLoad = nil
	if st := f.scan(); st.Plan.Known != 0 || st.Plan.Total() != 2*importBatchClips+1 {
		t.Fatalf("plan = %+v", st.Plan)
	}
	if st := f.run(true); st.Phase != ImportDone {
		t.Fatalf("second import: %+v", st)
	}
	f.Close()
	_ = f.store.Close()
	f.launch()
	f.Recover()
	f.rest()
	if n := len(f.history()); n != 2*importBatchClips {
		t.Errorf("%d clips after the next launch, want %d", n, 2*importBatchClips)
	}
}

func TestACrashDuringAnImportGivesBackHowLongTheHistoryIsKept(t *testing.T) {
	t.Parallel()
	f := newImportFixture(t)
	batch, err := f.store.BeginImport(context.Background(), "other", importNow.UnixMilli(), string(Retention1Month))
	if err != nil || batch.ID == "" {
		t.Fatal(err)
	}
	if _, err := f.Settings.Update(func(s *Settings) { s.Retention = RetentionForever }); err != nil {
		t.Fatal(err)
	}
	f.Close()
	_ = f.store.Close()
	f.launch()
	f.Recover()
	f.rest()
	if got := f.Settings.Get().Retention; got != Retention1Month {
		t.Errorf("history is kept %s", got)
	}
}

func TestChangingHowLongTheHistoryIsKeptAsksAgain(t *testing.T) {
	t.Parallel()
	f := newImportFixture(t)
	keep := func(p RetentionPolicy) {
		t.Helper()
		if _, err := f.Settings.Update(func(s *Settings) { s.Retention = p }); err != nil {
			t.Fatal(err)
		}
	}
	f.lib.add("new", "", daysAgo(1), textClip("new"))
	f.lib.add("old", "", daysAgo(90), textClip("old"))
	keep(RetentionForever)
	if st := f.scan(); st.Plan.Expired != 0 {
		t.Fatalf("plan = %+v", st.Plan)
	}
	keep(Retention1Month)
	if f.Import(false) {
		t.Error("imported by the old limit")
	}
	if st := f.rest(); st.Phase != ImportReady || st.Plan.Expired != 1 {
		t.Fatalf("state = %+v", st)
	}
	f.run(false)
	if got := f.history(); !slices.Equal(got, []string{"new"}) {
		t.Errorf("history = %q", got)
	}
}

func TestImportFailures(t *testing.T) {
	t.Parallel()
	f := newImportFixture(t)
	f.Scan(f.source(), "wrong")
	if st := f.rest(); st.Phase != ImportFailed || !errors.Is(st.Err, clipimport.ErrWrongFolder) {
		t.Fatalf("wrong folder: %+v", st)
	}
	f.Dismiss()
	full := f.source()
	full.Open = func(context.Context, string, string) (clipimport.Library, error) {
		return nil, &os.PathError{Op: "write", Path: "copy", Err: syscall.ENOSPC}
	}
	f.Scan(full, "right")
	if st := f.rest(); !errors.Is(st.Err, ErrImportNoSpace) {
		t.Fatalf("disk full while copying: %+v", st)
	}
	f.nothingLeft()

	f.lib.add("1", "", daysAgo(1), textClip("a"))
	f.scan()
	f.FreeSpace = func(string) (int64, error) { return 199, nil }
	if st := f.run(false); st.Phase != ImportFailed || !errors.Is(st.Err, ErrImportNoSpace) {
		t.Fatalf("no space: %+v", st)
	}
	f.nothingLeft()

	f.scan()
	f.FreeSpace = func(string) (int64, error) { return 200, nil }
	if st := f.run(false); st.Phase != ImportDone {
		t.Fatalf("just enough space: %+v", st)
	}
	f.scan()
	f.Dismiss()
	if files, _ := filepath.Glob(filepath.Join(f.dir, importWorkDirName, "*")); len(files) != 0 {
		t.Errorf("work files left: %q", files)
	}
	f.Undo()
	if st := f.rest(); st.Phase != ImportIdle || st.Undoable {
		t.Errorf("after undo: %+v", st)
	}
	f.nothingLeft()
}

func TestImportedTimesNeverLieAhead(t *testing.T) {
	t.Parallel()
	f := newImportFixture(t)
	f.lib.add("1", "", importNow.Add(time.Hour), textClip("from a clock that is fast"))
	f.scan()
	f.run(false)
	if got := f.cards(domain.SearchQuery{})[0].UpdatedAtMs; got != importNow.UnixMilli() {
		t.Errorf("copied at %d, want now", got)
	}
}

// Capturing, searching and sweeping go on while an import runs.
func TestImportAlongsideEverythingElse(t *testing.T) {
	t.Parallel()
	f := newImportFixture(t)
	large := func(i int) []byte {
		return append(fmt.Appendf(nil, "%06d", i), bytes.Repeat([]byte("x"), domain.InlineThresholdBytes)...)
	}
	const imported, captured = 300, 60
	for i := range imported {
		clip := textClip(fmt.Sprintf("clip %06d", i))
		clip.Items[0] = append(clip.Items[0], clipimport.Representation{Type: "public.rtf", Data: large(i)})
		f.lib.add(fmt.Sprint(i), "", daysAgo(2), clip)
	}
	f.scan()

	ctx := context.Background()
	source := newFakeClipboard()
	source.formats = []string{"public.rtf", "public.utf8-plain-text"}
	service, err := NewClipboardService(ClipboardServiceConfig{Source: source, Store: f.store})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range captured {
			source.mu.Lock()
			source.text, source.raw["public.rtf"] = fmt.Sprintf("clip %06d", imported+i), large(imported+i)
			source.mu.Unlock()
			if ok, _, err := service.HandleChange(ctx); !ok || err != nil {
				t.Errorf("capture %d: %v, %v", i, ok, err)
			}
			if _, err := f.store.GCOrphanBlobs(ctx); err != nil {
				t.Errorf("sweep: %v", err)
			}
			if _, err := f.store.SearchClips(ctx, domain.SearchQuery{RawText: "0000"}); err != nil {
				t.Errorf("search: %v", err)
			}
		}
	}()
	st := f.run(false)
	<-done
	if st.Phase != ImportDone || st.Result.Created != imported {
		t.Fatalf("state = %+v", st)
	}
	for _, card := range f.cards(domain.SearchQuery{Filters: domain.SearchFilters{Limit: 1000}}) {
		item, err := f.store.GetClipItem(ctx, card.ID)
		if err != nil {
			t.Fatal(err)
		}
		if data, err := f.store.ReadRepresentationData(item.Representations[0]); err != nil || item.Representations[0].Format != "text/rtf" || len(data) != domain.InlineThresholdBytes+6 {
			t.Fatalf("lost the content of a clip: %d bytes, %v", len(data), err)
		}
	}
	f.Undo()
	f.rest()
	if got := len(f.history()); got != captured {
		t.Errorf("%d clips after undo, want the %d copied meanwhile", got, captured)
	}
}
