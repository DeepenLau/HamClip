package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"syscall"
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
	importSpaceFactor = 2
	importNotifyEvery = 100 * time.Millisecond
	importWorkDirName = "import-tmp"
)

var (
	ErrImportNoSpace = errors.New("app: not enough disk space to import")
	// ErrImportNotUndone means that clips of an import are still there.
	ErrImportNotUndone = errors.New("app: import not undone")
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

	// life ends when the app quits.
	life context.Context
	end  context.CancelFunc
	work sync.WaitGroup

	mu     sync.Mutex
	state  ImportState
	cancel context.CancelFunc
	lib    *openLibrary
}

type openLibrary struct {
	clipimport.Library
	workDir string
	source  clipimport.Source
	pending []clipimport.Entry
	boards  map[string]*storage.ImportPinboard
	// expiry is the start of the history that is kept by retention, zero for
	// all of it.
	retention RetentionPolicy
	expiry    time.Time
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
	life, end := context.WithCancel(context.Background())
	return &ImportService{ImportServiceConfig: cfg, life: life, end: end}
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
	if s.life.Err() != nil || s.state.Phase.Busy() {
		s.mu.Unlock()
		return false
	}
	ctx, cancel := context.WithCancel(s.life)
	s.cancel = cancel
	s.state = ImportState{Phase: phase, Source: source, Plan: s.state.Plan}
	s.work.Add(1)
	s.mu.Unlock()
	s.OnState()

	go func() {
		defer s.work.Done()
		defer cancel()
		next := work(ctx)
		if errors.Is(next.Err, syscall.ENOSPC) {
			next.Err = fmt.Errorf("%w: %w", ErrImportNoSpace, next.Err)
		}
		if next.Err != nil {
			log.Printf("hamclip: import: %v", next.Err)
		}
		if last, err := s.Store.LastImport(s.life); err == nil {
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
		if err := s.undoUnfinished(ctx); err != nil && ctx.Err() == nil {
			log.Printf("hamclip: %v", err) // the next scan tries again
		}
		return ImportState{}
	})
}

// undoUnfinished takes back every import that did not finish, and how long the
// history is kept with it. Until that works nothing else may build on the
// clips, since they are bound to go.
func (s *ImportService) undoUnfinished(ctx context.Context) error {
	batches, err := s.Store.UnfinishedImports(ctx)
	if len(batches) > 0 {
		defer s.OnStored()
	}
	for _, batch := range batches {
		if err = s.restoreRetention(batch); err == nil {
			err = s.Store.UndoImport(ctx, batch.ID)
		}
		if err != nil {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrImportNotUndone, err)
	}
	return nil
}

// restoreRetention leaves alone what the user has chosen since.
func (s *ImportService) restoreRetention(batch storage.ImportBatch) error {
	if batch.PrevRetention == "" || s.Settings.Get().Retention != RetentionForever {
		return nil
	}
	_, err := s.Settings.Update(func(set *Settings) { set.Retention = RetentionPolicy(batch.PrevRetention) })
	return err
}

// Scan opens a source and works out what there is to import.
func (s *ImportService) Scan(source clipimport.Source, dir string) bool {
	return s.start(ImportScanning, source.ID, func(ctx context.Context) ImportState {
		s.closeLibrary()
		if err := s.undoUnfinished(ctx); err != nil && ctx.Err() == nil {
			return ImportState{Phase: ImportFailed, Source: source.ID, Err: err}
		}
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
	}
	plan.Boards = len(boards)
	plan.Expired = s.countExpired(lib)
	return plan, nil
}

// countExpired counts what is older than the history is kept as of now.
func (s *ImportService) countExpired(lib *openLibrary) (n int) {
	lib.retention, lib.expiry = s.Settings.Get().Retention, time.Time{}
	if period, limited := lib.retention.Duration(); limited {
		lib.expiry = s.Now().Add(-period)
	}
	for _, entry := range lib.pending {
		if lib.expired(entry) {
			n++
		}
	}
	return n
}

func (l *openLibrary) expired(entry clipimport.Entry) bool {
	return entry.BoardKey == "" && entry.CopiedAt.Before(l.expiry)
}

// Import adds what Scan found. With keepAll the history is kept for ever from
// now on. Otherwise what is older than it is kept stays out. If the settings
// have changed how much that is, it only updates the plan.
func (s *ImportService) Import(keepAll bool) bool {
	s.mu.Lock()
	lib, ready := s.lib, s.state.Phase == ImportReady
	source, expired := s.state.Source, s.state.Plan.Expired
	s.mu.Unlock()
	if !ready || lib == nil {
		return false
	}
	if s.Settings.Get().Retention != lib.retention {
		if now := s.countExpired(lib); now != expired {
			s.update(func(st *ImportState) { st.Plan.Expired = now })
			return false
		}
	}
	return s.start(ImportRunning, source, func(ctx context.Context) ImportState {
		defer s.closeLibrary()
		entries := lib.pending
		if expired > 0 && !keepAll {
			entries = nil
			for _, entry := range lib.pending {
				if !lib.expired(entry) {
					entries = append(entries, entry)
				}
			}
		}

		result, err := s.importEntries(ctx, lib, entries, expired > 0 && keepAll)
		if err != nil {
			if ctx.Err() != nil && (s.life.Err() != nil || !errors.Is(err, ErrImportNotUndone)) {
				return ImportState{}
			}
			return ImportState{Phase: ImportFailed, Source: source, Err: err}
		}
		s.OnStored()
		return ImportState{Phase: ImportDone, Source: source, Result: result}
	})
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
// With keepForever the history is kept for ever from then on.
func (s *ImportService) importEntries(ctx context.Context, lib *openLibrary, entries []clipimport.Entry, keepForever bool) (ImportResult, error) {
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

	prevRetention := ""
	if keepForever {
		prevRetention = string(s.Settings.Get().Retention)
	}
	batch, err := s.Store.BeginImport(ctx, lib.source.ID, run.startedAt.UnixMilli(), prevRetention)
	if err == nil && keepForever {
		_, err = s.Settings.Update(func(set *Settings) { set.Retention = RetentionForever })
	}
	var result ImportResult
	if err == nil {
		result, err = s.importBatches(ctx, run, lib, batch, entries)
	}
	if err == nil {
		err = s.Store.FinishImport(ctx, batch, s.Now().UnixMilli())
	}
	if err == nil {
		return result, nil
	}
	if s.life.Err() != nil {
		return ImportResult{}, err // the next launch takes it back
	}
	s.update(func(st *ImportState) { st.Phase = ImportUndoing })
	return ImportResult{}, errors.Join(err, s.undoUnfinished(s.life))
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
	return s.start(ImportUndoing, s.State().Source, func(ctx context.Context) ImportState {
		s.closeLibrary()
		err := s.undoUnfinished(ctx)
		if err == nil {
			var last storage.ImportBatch
			if last, err = s.Store.LastImport(ctx); err == nil {
				err = s.Store.UndoImport(ctx, last.ID)
			}
		}
		s.OnStored()
		if err != nil && ctx.Err() == nil {
			return ImportState{Phase: ImportFailed, Err: fmt.Errorf("%w: %w", ErrImportNotUndone, err)}
		}
		return ImportState{}
	})
}

// Cancel stops a scan or an import and takes back what it has added.
func (s *ImportService) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Phase == ImportScanning || s.state.Phase == ImportRunning {
		s.cancel()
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
	s.end()
	s.mu.Unlock()
	s.work.Wait()
	s.closeLibrary()
}
