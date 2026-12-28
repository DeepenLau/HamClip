package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/platform"
	"github.com/DeepenLau/HamClip/internal/storage"
	"github.com/DeepenLau/HamClip/pkg/clipimport"
)

const (
	importBatchClips = 64
	importBatchBytes = 16 << 20
	// importSpaceFactor leaves room for the search index and thumbnails.
	importSpaceFactor   = 2
	importNotifyEvery   = 100 * time.Millisecond
	importCleanupBudget = 5 * time.Minute
	importWorkDirName   = "import-tmp"
)

var (
	ErrImportNoSpace = errors.New("app: not enough disk space to import")
	errImportClosing = errors.New("app: quitting")
)

type ImportPhase uint8

const (
	ImportIdle ImportPhase = iota
	ImportScanning
	// ImportReady waits for the user to start what the Plan describes.
	ImportReady
	ImportRunning
	ImportUndoing
	ImportDone
	ImportFailed
)

// Busy reports whether work goes on that the user has to wait for.
func (p ImportPhase) Busy() bool {
	return p == ImportScanning || p == ImportRunning || p == ImportUndoing
}

// ImportPlan is what an import would add at most.
type ImportPlan struct {
	Boards, Pinned int
	History        int
	// Expired counts those of the history older than it is kept.
	Expired int
	// LockedBoards counts the ones left out.
	LockedBoards int
	// Known counts the entries imported before.
	Known  int
	Oldest time.Time
	Bytes  int64
}

func (p ImportPlan) Total() int { return p.Pinned + p.History }

type ImportResult struct {
	storage.ImportCounts
	// Ignored counts the clips the privacy settings keep out, Unusable the
	// ones that could not be read.
	Ignored, Unusable int
}

type ImportState struct {
	Phase ImportPhase
	// Source is the one worked on, or the one of the import that Undoable is
	// about.
	Source string
	Plan   ImportPlan
	Done   int
	Total  int
	Result ImportResult
	Err    error
	// Undoable is whether the last import can be taken back.
	Undoable bool
}

type ImportServiceConfig struct {
	Store    *storage.Store
	Settings *SettingsStore
	DataDir  string
	Sources  []clipimport.Source
	// OnState hears of every change of State, OnStored of changed clips.
	OnState  func()
	OnStored func()
	Now      func() time.Time
	// FreeSpace defaults to that of the volume with the data.
	FreeSpace func(dir string) (int64, error)
}

// ImportService brings the history of other apps in. It does one thing at a
// time, in the background.
type ImportService struct {
	ImportServiceConfig

	mu     sync.Mutex
	state  ImportState
	closed bool
	cancel context.CancelCauseFunc
	work   sync.WaitGroup
	lib    *openLibrary
}

type openLibrary struct {
	clipimport.Library
	workDir string
	source  clipimport.Source
	pending []clipimport.Entry
	boards  map[string]*storage.ImportPinboard
	// expiry is the start of the history that is kept, zero for all of it.
	expiry time.Time
}

func (l *openLibrary) close() {
	if l == nil {
		return
	}
	if err := l.Close(); err != nil {
		log.Printf("hamclip: close import source: %v", err)
	}
	if err := os.RemoveAll(l.workDir); err != nil {
		log.Printf("hamclip: remove import files: %v", err)
	}
}

func NewImportService(cfg ImportServiceConfig) *ImportService {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.FreeSpace == nil {
		cfg.FreeSpace = platform.FreeDiskSpace
	}
	return &ImportService{ImportServiceConfig: cfg}
}

func (s *ImportService) State() ImportState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Located is a source whose data is on this computer.
type Located struct {
	clipimport.Source
	Dir string
}

func (s *ImportService) Locate() []Located {
	var found []Located
	for _, source := range s.Sources {
		if dir, ok := source.Locate(); ok {
			found = append(found, Located{source, dir})
		}
	}
	return found
}

// start runs work in the background, unless something else is going on. The
// state that work returns is the one to rest in.
func (s *ImportService) start(phase ImportPhase, source string, work func(ctx context.Context) ImportState) bool {
	s.mu.Lock()
	if s.closed || s.state.Phase.Busy() {
		s.mu.Unlock()
		return false
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	s.cancel = cancel
	s.state = ImportState{Phase: phase, Source: source, Plan: s.state.Plan}
	s.work.Add(1)
	s.mu.Unlock()
	s.OnState()

	go func() {
		defer s.work.Done()
		defer cancel(nil)
		next := work(ctx)
		if next.Err != nil {
			log.Printf("hamclip: import: %v", next.Err)
		}
		if last, err := s.Store.LastImport(context.WithoutCancel(ctx)); err == nil {
			next.Undoable = true
			if next.Source == "" {
				next.Source = last.Source
			}
		}
		s.mu.Lock()
		s.state = next
		s.mu.Unlock()
		s.OnState()
	}()
	return true
}

// Recover takes back an import that the last run of the app did not finish.
func (s *ImportService) Recover() {
	s.start(ImportUndoing, "", func(ctx context.Context) ImportState {
		if err := os.RemoveAll(filepath.Join(s.DataDir, importWorkDirName)); err != nil {
			log.Printf("hamclip: remove import files: %v", err)
		}
		undone, err := s.Store.UndoUnfinishedImports(ctx)
		if err != nil {
			log.Printf("hamclip: undo unfinished import: %v", err)
		}
		if undone > 0 {
			s.OnStored()
		}
		return ImportState{}
	})
}

// Scan opens a source and works out what there is to import.
func (s *ImportService) Scan(source clipimport.Source, dir string) bool {
	return s.start(ImportScanning, source.ID, func(ctx context.Context) ImportState {
		s.closeLibrary()
		lib, err := s.open(ctx, source, dir)
		if ctx.Err() != nil {
			lib.close()
			return ImportState{}
		}
		if err != nil {
			return ImportState{Phase: ImportFailed, Source: source.ID, Err: err}
		}
		plan, err := s.plan(ctx, lib)
		if err != nil {
			lib.close()
			return ImportState{Phase: ImportFailed, Source: source.ID, Err: err}
		}
		s.mu.Lock()
		s.lib = lib
		s.mu.Unlock()
		return ImportState{Phase: ImportReady, Source: source.ID, Plan: plan}
	})
}

func (s *ImportService) open(ctx context.Context, source clipimport.Source, dir string) (*openLibrary, error) {
	root := filepath.Join(s.DataDir, importWorkDirName)
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	workDir, err := os.MkdirTemp(root, "")
	if err != nil {
		return nil, err
	}
	lib, err := source.Open(ctx, dir, workDir)
	if err != nil {
		_ = os.RemoveAll(workDir)
		return nil, err
	}
	return &openLibrary{Library: lib, workDir: workDir, source: source}, nil
}

func (s *ImportService) plan(ctx context.Context, lib *openLibrary) (ImportPlan, error) {
	known, err := s.Store.ImportedKeys(ctx, lib.source.ID)
	if err != nil {
		return ImportPlan{}, err
	}
	if period, limited := s.Settings.Get().Retention.Duration(); limited {
		lib.expiry = s.Now().Add(-period)
	}

	var plan ImportPlan
	lib.boards = map[string]*storage.ImportPinboard{}
	for _, board := range lib.Boards() {
		if board.Locked {
			plan.LockedBoards++
			continue
		}
		lib.boards[board.Key] = &storage.ImportPinboard{Key: board.Key, Name: board.Name, ColorHex: domain.ColorHex(board.ColorHex)}
	}

	boards := map[string]bool{}
	for _, entry := range lib.Entries() {
		if entry.BoardKey != "" && lib.boards[entry.BoardKey] == nil {
			continue
		}
		if _, ok := known[entry.Key]; ok {
			plan.Known++
			continue
		}
		lib.pending = append(lib.pending, entry)
		plan.Bytes += entry.StoredBytes
		if plan.Oldest.IsZero() || entry.CopiedAt.Before(plan.Oldest) {
			plan.Oldest = entry.CopiedAt
		}
		if entry.BoardKey != "" {
			boards[entry.BoardKey] = true
			plan.Pinned++
			continue
		}
		plan.History++
		if lib.expired(entry) {
			plan.Expired++
		}
	}
	plan.Boards = len(boards)
	return plan, nil
}

func (l *openLibrary) expired(entry clipimport.Entry) bool {
	return entry.BoardKey == "" && entry.CopiedAt.Before(l.expiry)
}

// Import adds what Scan found. With keepAll the history is kept for ever from
// now on. Otherwise what is older than it is kept stays out.
func (s *ImportService) Import(keepAll bool) bool {
	s.mu.Lock()
	lib, ready := s.lib, s.state.Phase == ImportReady
	source, expired := s.state.Source, s.state.Plan.Expired
	s.mu.Unlock()
	if !ready || lib == nil {
		return false
	}
	return s.start(ImportRunning, source, func(ctx context.Context) ImportState {
		defer s.closeLibrary()
		entries := lib.pending
		restore := func() {}
		if expired > 0 && keepAll {
			var err error
			if restore, err = s.keepForever(); err != nil {
				return ImportState{Phase: ImportFailed, Source: source, Err: err}
			}
		} else if expired > 0 {
			entries = nil
			for _, entry := range lib.pending {
				if !lib.expired(entry) {
					entries = append(entries, entry)
				}
			}
		}

		result, err := s.importEntries(ctx, lib, entries)
		if err != nil {
			restore()
			s.OnStored()
			if ctx.Err() != nil {
				return ImportState{}
			}
			return ImportState{Phase: ImportFailed, Source: source, Err: err}
		}
		s.OnStored()
		return ImportState{Phase: ImportDone, Source: source, Result: result}
	})
}

// keepForever returns how to go back, which leaves alone what the user has
// chosen since.
func (s *ImportService) keepForever() (restore func(), err error) {
	before := s.Settings.Get().Retention
	if _, err := s.Settings.Update(func(set *Settings) { set.Retention = RetentionForever }); err != nil {
		return nil, err
	}
	return func() {
		if _, err := s.Settings.Update(func(set *Settings) {
			if set.Retention == RetentionForever {
				set.Retention = before
			}
		}); err != nil {
			log.Printf("hamclip: restore how long the history is kept: %v", err)
		}
	}, nil
}

// importRun is one import under way.
type importRun struct {
	store     *storage.Store
	rules     domain.PrivacyRules
	startedAt time.Time
	boards    map[string]*storage.ImportPinboard
	apps      map[domain.AppID]domain.SourceApp
}

// importEntries stores the entries or, if that fails or ctx ends, nothing.
func (s *ImportService) importEntries(ctx context.Context, lib *openLibrary, entries []clipimport.Entry) (ImportResult, error) {
	var needed int64
	for _, entry := range entries {
		needed += entry.StoredBytes
	}
	if free, err := s.FreeSpace(s.DataDir); err != nil {
		return ImportResult{}, err
	} else if free < needed*importSpaceFactor {
		return ImportResult{}, ErrImportNoSpace
	}
	known, err := s.Store.ListSourceApps(ctx)
	if err != nil {
		return ImportResult{}, err
	}
	run := &importRun{
		store: s.Store, rules: s.Settings.PrivacyRules(), startedAt: s.Now(),
		boards: lib.boards, apps: map[domain.AppID]domain.SourceApp{},
	}
	for _, app := range known {
		run.apps[app.AppID] = app
	}

	batch, err := s.Store.BeginImport(ctx, lib.source.ID, run.startedAt.UnixMilli())
	if err != nil {
		return ImportResult{}, err
	}
	result, err := s.importBatches(ctx, run, lib, batch, entries)
	if err == nil {
		err = s.Store.FinishImport(ctx, batch, s.Now().UnixMilli())
	}
	if err == nil {
		return result, nil
	}
	if errors.Is(context.Cause(ctx), errImportClosing) {
		return ImportResult{}, err // the next launch takes it back
	}
	s.update(func(st *ImportState) { st.Phase = ImportUndoing })
	undoCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), importCleanupBudget)
	defer cancel()
	if undoErr := s.Store.UndoImport(undoCtx, batch.ID); undoErr != nil {
		return ImportResult{}, fmt.Errorf("%w; undo: %w", err, undoErr)
	}
	return ImportResult{}, err
}

func (s *ImportService) importBatches(ctx context.Context, run *importRun, lib *openLibrary, batch storage.ImportBatch, entries []clipimport.Entry) (ImportResult, error) {
	var result ImportResult
	var notified time.Time
	for next := 0; next < len(entries); {
		read, err := s.importBatch(ctx, run, lib, batch, entries[next:], &result)
		if err != nil {
			return ImportResult{}, err
		}
		next += read
		s.mu.Lock()
		s.state.Done, s.state.Total = next, len(entries)
		s.mu.Unlock()
		if now := time.Now(); now.Sub(notified) >= importNotifyEvery {
			notified = now
			s.OnState()
		}
	}
	return result, nil
}

// importBatch stores as many of the entries as go together, and says how many
// it has dealt with.
func (s *ImportService) importBatch(ctx context.Context, run *importRun, lib *openLibrary, batch storage.ImportBatch, entries []clipimport.Entry, result *ImportResult) (int, error) {
	defer s.Store.Blobs().Hold()()
	var clips []storage.ImportClipInput
	read, size := 0, 0
	for _, entry := range entries {
		if len(clips) == importBatchClips || size >= importBatchBytes {
			break
		}
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		read++
		clip, err := lib.Load(ctx, entry.Key)
		var in storage.ImportClipInput
		if err == nil {
			in, err = run.importInput(entry, clip)
		}
		switch {
		case errors.Is(err, clipimport.ErrUnusable):
			result.Unusable++
		case errors.Is(err, errImportIgnored):
			result.Ignored++
		case err != nil:
			return 0, err
		default:
			clips = append(clips, in)
			for _, rep := range in.Clip.Representations {
				size += len(rep.Data)
			}
		}
	}
	counts, err := s.Store.ImportClips(ctx, batch, clips)
	result.Created += counts.Created
	result.Merged += counts.Merged
	return read, err
}

func (s *ImportService) update(change func(*ImportState)) {
	s.mu.Lock()
	change(&s.state)
	s.mu.Unlock()
	s.OnState()
}

// Undo takes the last import back.
func (s *ImportService) Undo() bool {
	return s.start(ImportUndoing, "", func(ctx context.Context) ImportState {
		s.closeLibrary()
		last, err := s.Store.LastImport(ctx)
		if err == nil {
			err = s.Store.UndoImport(ctx, last.ID)
		}
		s.OnStored()
		if err != nil && ctx.Err() == nil {
			return ImportState{Phase: ImportFailed, Err: err}
		}
		return ImportState{}
	})
}

// Cancel stops a scan or an import and takes back what it has added.
func (s *ImportService) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Phase == ImportScanning || s.state.Phase == ImportRunning {
		s.cancel(context.Canceled)
	}
}

// Dismiss leaves a plan, a result or an error behind.
func (s *ImportService) Dismiss() {
	s.mu.Lock()
	if s.state.Phase == ImportIdle || s.state.Phase.Busy() {
		s.mu.Unlock()
		return
	}
	s.state = ImportState{Source: s.state.Source, Undoable: s.state.Undoable}
	s.mu.Unlock()
	s.closeLibrary()
	s.OnState()
}

func (s *ImportService) closeLibrary() {
	s.mu.Lock()
	lib := s.lib
	s.lib = nil
	s.mu.Unlock()
	lib.close()
}

// Close stops what is going on and waits for it.
func (s *ImportService) Close() {
	s.mu.Lock()
	s.closed = true
	if s.cancel != nil {
		s.cancel(errImportClosing)
	}
	s.mu.Unlock()
	s.work.Wait()
	s.closeLibrary()
}
