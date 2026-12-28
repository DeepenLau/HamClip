package ui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/DeepenLau/HamClip/internal/app"
	"github.com/DeepenLau/HamClip/internal/storage"
	"github.com/DeepenLau/HamClip/internal/ui/i18n"
	"github.com/DeepenLau/HamClip/pkg/clipimport"
	mygoui "github.com/egoist/mygo/ui"
)

func testImportSource() app.Located {
	return app.Located{Source: clipimport.Source{ID: "other", Name: func(string) string { return "Other App" }}, Dir: "/data"}
}

func openImportSettings(t *testing.T, lang app.LocaleChoice) *settingsWindow {
	t.Helper()
	w := openSettingsWindow(t, func(s *app.Settings) { s.Locale = lang })
	call := func(name string) { w.calls = append(w.calls, name) }
	w.hooks.Import = importHooks{
		Sources: []app.Located{testImportSource()}, Allowed: true,
		OnChoose: func(source app.Located) { call("choose " + source.Dir) },
		OnImport: func(keepAll bool) {
			if keepAll {
				call("import all")
			} else {
				call("import recent")
			}
		},
		OnCancel: func() { call("cancel") }, OnUndo: func() { call("undo") }, OnDismiss: func() { call("dismiss") },
	}
	w.click(i18n.T(i18n.Lang(lang), i18n.KeySettingsTabData))
	return w
}

func (w *settingsWindow) importState(state app.ImportState) {
	state.Source = "other"
	w.hooks.Import.State = state
	w.Frame()
}

func (w *settingsWindow) wantCalls(want ...string) {
	w.t.Helper()
	if !slices.Equal(w.calls, want) {
		w.t.Errorf("calls = %q, want %q", w.calls, want)
	}
	w.calls = nil
}

func TestImportRowFollowsTheImport(t *testing.T) {
	w := openImportSettings(t, app.LocaleEn)
	w.wantText("Import from Other App")
	w.click("Import…")
	w.wantCalls("choose /data")

	w.importState(app.ImportState{Phase: app.ImportScanning})
	w.wantText("Reading the data of Other App…")
	w.click("Cancel")
	w.wantCalls("cancel")

	plan := app.ImportPlan{Boards: 1, Pinned: 10, History: 113, Oldest: time.Date(2026, 1, 2, 12, 0, 0, 0, time.Local), Bytes: 2 << 20}
	w.importState(app.ImportState{Phase: app.ImportReady, Plan: plan})
	w.click("Import")
	w.wantCalls("import recent")
	plan.Expired = 40
	w.importState(app.ImportState{Phase: app.ImportReady, Plan: plan})
	w.click("Skip Older Items", "Import All", "Cancel")
	w.wantCalls("import recent", "import all", "dismiss")
	w.importState(app.ImportState{Phase: app.ImportReady, Plan: app.ImportPlan{Known: 123}})
	w.wantText("There is nothing new to import. Imported before, so skipped: 123.")
	if _, ok := w.Access("Import"); ok {
		t.Error("offers to import nothing")
	}

	done := app.ImportState{Phase: app.ImportDone, Undoable: true, Result: app.ImportResult{ImportCounts: storage.ImportCounts{Created: 7, Merged: 2}, Unusable: 1}}
	w.importState(done)
	w.wantText("Added: 7. Already here: 2. Could not be read: 1.")
	w.click("Undo Import…")
	w.wantCalls()
	w.click("Cancel")
	w.wantCalls()
	w.click("Undo Import…", "Undo Import")
	w.wantCalls("undo")

	done.Result = app.ImportResult{Unusable: 1}
	w.importState(done)
	if _, ok := w.Access("Undo Import…"); ok {
		t.Error("offers to undo an import that added nothing, which would undo the one before")
	}
	w.click("Close")
	w.wantCalls("dismiss")
	w.importState(app.ImportState{Undoable: true})
	w.click("Undo Import…", "Undo Import")
	w.wantCalls("undo")
}

func TestImportProgressBar(t *testing.T) {
	w := openImportSettings(t, app.LocaleEn)
	bar := func() mygoui.AccessInfo {
		t.Helper()
		info, ok := w.AccessByRole(mygoui.RoleProgress, "Import from Other App")
		if !ok {
			t.Fatal("no progress bar")
		}
		return info
	}
	// filled is how far the green goes, as a share of the bar.
	filled := func() float64 {
		t.Helper()
		b, img := bar().Bounds, w.Image()
		scale := float32(img.Bounds().Dx()) / 884
		y, n := int((b.Y+b.H/2)*scale), 0
		for x := int(b.X * scale); x < int((b.X+b.W)*scale); x++ {
			if px := img.RGBAAt(x, y); int(px.G) > int(px.R)+40 {
				n++
			}
		}
		return float64(n) / float64(b.W*scale)
	}
	near := func(got, want float64) bool { return math.Abs(got-want) < 0.03 }

	w.importState(app.ImportState{Phase: app.ImportRunning})
	if info := bar(); w.HasText("0%") || info.Now >= info.Min {
		t.Error("a percentage shows before the total is known")
	}
	w.importState(app.ImportState{Phase: app.ImportRunning, Done: 250, Total: 1000})
	w.Advance(time.Second)
	if got := filled(); !near(got, 0.25) {
		t.Errorf("filled = %.2f, want 0.25", got)
	}
	w.importState(app.ImportState{Phase: app.ImportRunning, Done: 999, Total: 1000})
	w.wantText("99%")
	if got := bar().Value; got != "999 of 1000 done. You can close this window." {
		t.Errorf("read out as %q", got)
	}
	w.Advance(60 * time.Millisecond)
	if got := filled(); got < 0.27 || got > 0.95 {
		t.Errorf("filled = %.2f just after the change, want it on the way", got)
	}
	w.Advance(time.Second)
	if got := filled(); !near(got, 1) {
		t.Errorf("filled = %.2f, want 1", got)
	}
	w.importState(app.ImportState{Phase: app.ImportDone})
	if _, ok := w.AccessByRole(mygoui.RoleProgress, ""); ok {
		t.Error("the bar stays after the import")
	}

	w.SetPreferences(mygoui.Preferences{ReduceMotion: true})
	w.importState(app.ImportState{Phase: app.ImportScanning})
	w.Advance(time.Second)
	before := w.Image()
	w.Advance(progressGlide / 3)
	if !bytes.Equal(before.Pix, w.Image().Pix) {
		t.Error("the bar moves although less motion is asked for")
	}
}

func TestImportRowExplainsFailures(t *testing.T) {
	w := openImportSettings(t, app.LocaleEn)
	for err, text := range map[error]string{
		clipimport.ErrWrongFolder:        "That folder has no data of Other App. Choose again and keep the folder that is selected at first.",
		clipimport.ErrUnsupportedVersion: "This version of Other App stores its data in a way HamClip does not know yet. Nothing was imported.",
		app.ErrImportNoSpace:             "There is not enough disk space. Nothing was imported.",
		fmt.Errorf("%w: %w", app.ErrImportNotUndone, app.ErrImportNoSpace): "The import could not be undone, so its clips are still in HamClip. Try again later.",
		errors.New("disk I/O error"):                                       "The import failed and was undone. Try again.",
	} {
		w.importState(app.ImportState{Phase: app.ImportFailed, Err: err})
		w.wantText(text)
	}
}

func TestImportRowShowsOnlyWithASource(t *testing.T) {
	w := openImportSettings(t, app.LocaleEn)
	w.hooks.Import.Allowed = false
	w.Frame()
	w.click("Import…")
	w.wantCalls()
	w.hooks.Import.Sources = nil
	w.Frame()
	if w.HasText("Import from Other App") {
		t.Error("the row shows without a source")
	}
}

func TestOnboardingOffersToImportOnce(t *testing.T) {
	source := testImportSource()
	opened := false
	settings := app.DefaultSettings()
	settings.Locale = app.LocaleEn
	state := &onboardingViewState{ImportFrom: &source, StepIndex: 3}
	tester := mygoui.NewTester(func(c *mygoui.Context) {
		renderOnboardingView(c, onboardingViewHooks{GOOS: "darwin", Settings: settings, State: state, OnOpenImport: func() { opened = true }})
	}, 480, 380)
	if !tester.HasText("Bring Your Other App History") || !tester.HasText("Step 4 of 4") {
		t.Fatalf("texts = %q", tester.Texts())
	}
	if err := tester.Click("Go to Import"); err != nil || !opened {
		t.Errorf("open import: %v, %v", opened, err)
	}
	saveImportShot(t, tester, "onboarding-en")
	if slices.Contains(onboardingStepsFor("darwin", nil, nil), onboardingStepImport) {
		t.Error("the step shows without a source")
	}
}

// The longest texts have to fit, in both languages. With HAMCLIP_IMPORT_SHOTS
// set to a folder, the pictures are saved there.
func TestImportRowPictures(t *testing.T) {
	plan := app.ImportPlan{Boards: 12, Pinned: 1043, History: 18230, Known: 123, LockedBoards: 2, Expired: 9120, Oldest: time.Date(2023, 1, 2, 0, 0, 0, 0, time.Local), Bytes: 3 << 30}
	for _, lang := range []app.LocaleChoice{app.LocaleEn, app.LocaleZhHans} {
		w := openImportSettings(t, lang)
		for name, state := range map[string]app.ImportState{
			"idle":     {Undoable: true},
			"ready":    {Phase: app.ImportReady, Plan: plan},
			"scanning": {Phase: app.ImportScanning},
			"running":  {Phase: app.ImportRunning, Done: 12640, Total: 19273},
			"undoing":  {Phase: app.ImportUndoing},
			"done":     {Phase: app.ImportDone, Undoable: true, Result: app.ImportResult{ImportCounts: storage.ImportCounts{Created: 19000, Merged: 260}, Ignored: 9, Unusable: 4}},
			"failed":   {Phase: app.ImportFailed, Err: clipimport.ErrWrongFolder},
		} {
			w.importState(state)
			title, ok := w.Find(i18n.Tf(i18n.Lang(lang), i18n.KeySettingsImport, "Other App"))
			if !ok {
				t.Fatalf("%s %s: no row", lang, name)
			}
			for _, key := range []i18n.Key{i18n.KeySettingsImportAll, i18n.KeySettingsImportRecent, i18n.KeyButtonCancel, i18n.KeySettingsImportChooseAgain} {
				if button, ok := w.Access(i18n.T(i18n.Lang(lang), key)); ok && button.Bounds.X < title.X+title.W+8 {
					t.Errorf("%s %s: %s covers the title", lang, name, key)
				}
			}
			w.Advance(progressGlide / 2)
			saveImportShot(t, w.Tester, string(lang)+"-"+name)
			if lang == app.LocaleZhHans {
				w.SetDark(true)
				w.Advance(time.Second)
				saveImportShot(t, w.Tester, string(lang)+"-"+name+"-dark")
				w.SetDark(false)
			}
		}
	}
}

func saveImportShot(t *testing.T, tester *mygoui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("HAMCLIP_IMPORT_SHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tester.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestImportAsksForTheFolderOnlyUntilItIsAllowed(t *testing.T) {
	dir, dataDir, elsewhere := filepath.Join(t.TempDir(), "source"), t.TempDir(), t.TempDir()
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	store, err := storage.Open(t.Context(), dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	opened := make(chan string, 1)
	var openErr error
	source := testImportSource()
	source.Dir = dir
	source.Open = func(_ context.Context, dir, _ string) (clipimport.Library, error) {
		opened <- dir
		if openErr != nil {
			return nil, openErr
		}
		return emptyLibrary{}, nil
	}

	var a *hamClipApp
	launch := func(sandboxed bool) {
		t.Helper()
		settings, err := app.NewSettingsStore(dataDir)
		if err != nil {
			t.Fatal(err)
		}
		a = &hamClipApp{settings: settings, storeManaged: sandboxed}
		a.imports = app.NewImportService(app.ImportServiceConfig{Store: store, Settings: settings, DataDir: dataDir, OnState: func() {}, OnStored: func() {}})
		t.Cleanup(a.imports.Close)
	}
	// choose clicks the button and picks a folder if asked, "" to cancel.
	choose := func(name, pick string, wantAsked bool, wantRead string) {
		t.Helper()
		asked, read := false, ""
		a.chooseImport(source, func(app.Located) string { asked = true; return pick })
		if wantRead != "" {
			select {
			case read = <-opened:
			case <-time.After(5 * time.Second):
			}
		}
		for a.imports.State().Phase.Busy() {
			time.Sleep(time.Millisecond)
		}
		if asked != wantAsked || read != wantRead {
			t.Errorf("%s: asked %v and read %q, want %v and %q", name, asked, read, wantAsked, wantRead)
		}
	}

	launch(true)
	choose("sandbox", dir, true, dir)
	launch(true)
	choose("sandbox after a restart", dir, true, dir)

	launch(false)
	choose("canceled", "", true, "")
	choose("another folder", elsewhere, true, elsewhere)
	choose("first time", dir, true, dir)
	choose("second time", "", false, dir)
	launch(false)
	openErr = clipimport.ErrWrongFolder
	choose("after a restart", "", false, dir)
	choose("after a failure", elsewhere, true, elsewhere)

	openErr = nil
	launch(false)
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	choose("permission taken back", "", true, "")
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	source.Dir = elsewhere
	choose("the data has moved", elsewhere, true, elsewhere)
}

type emptyLibrary struct{}

func (emptyLibrary) Boards() []clipimport.Board  { return nil }
func (emptyLibrary) Entries() []clipimport.Entry { return nil }
func (emptyLibrary) Close() error                { return nil }
func (emptyLibrary) Load(context.Context, string) (clipimport.Clip, error) {
	return clipimport.Clip{}, errors.New("empty")
}

func TestImportCaptionTellsOfThePermission(t *testing.T) {
	w := openImportSettings(t, app.LocaleEn)
	w.app.settingsState.Focus = settingImport
	w.Frame()
	w.wantText("Brings in collections and history. macOS asks you to confirm: just click Allow Reading.")
	saveImportShot(t, w.Tester, "caption")
	if _, err := w.app.settings.Update(func(s *app.Settings) { s.ImportAllowedDir = "/data" }); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	w.wantText("Brings in collections and history with their original times. Undo it at any time until the next import.")
}
