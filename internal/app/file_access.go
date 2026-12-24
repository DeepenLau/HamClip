package app

import (
	"context"
	"log"
	"os"
	"sync"

	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/storage"
)

// maxOpenFileClips bounds the clips whose files are held open: the system
// has room for a limited number of them per process.
const maxOpenFileClips = 256

type FileBookmarker interface {
	Needed() bool
	Create(path string) ([]byte, error)
	Open(bookmark []byte) (release func(), renewed []byte, err error)
}

// FileAccess lets a sandboxed app read the files of a clip after a restart.
// Everywhere else its methods do nothing. A nil *FileAccess does nothing too.
type FileAccess struct {
	store     *storage.Store
	bookmarks FileBookmarker

	mu   sync.Mutex
	held map[domain.ClipItemID][]func()
	// order has the held clips, the least recently opened first.
	order []domain.ClipItemID
}

func NewFileAccess(store *storage.Store, bookmarks FileBookmarker) *FileAccess {
	if store == nil || bookmarks == nil || !bookmarks.Needed() {
		return nil
	}
	return &FileAccess{store: store, bookmarks: bookmarks, held: map[domain.ClipItemID][]func(){}}
}

// Remember stores the access that copying the files has just given.
func (f *FileAccess) Remember(ctx context.Context, id domain.ClipItemID, paths []string) {
	if f == nil {
		return
	}
	var made []storage.FileBookmark
	for _, path := range paths {
		data, err := f.bookmarks.Create(path)
		if err != nil {
			log.Printf("openpaste: a copied file will not be readable after a restart: %v", err)
			continue
		}
		made = append(made, storage.FileBookmark{Path: path, Data: data})
	}
	if len(made) == 0 {
		return
	}
	if err := f.store.PutFileBookmarks(ctx, id, made); err != nil {
		log.Printf("openpaste: store access to copied files: %v", err)
	}
}

// Restore makes the clip's files readable. They stay so after it returns,
// since other apps ask for pasted and dragged files later on.
func (f *FileAccess) Restore(ctx context.Context, id domain.ClipItemID) {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.held[id]; ok {
		return
	}
	stored, err := f.store.FileBookmarks(ctx, id)
	if err != nil {
		log.Printf("openpaste: read access to copied files: %v", err)
		return
	}
	var releases []func()
	var renewed []storage.FileBookmark
	for _, b := range stored {
		if _, err := os.Stat(b.Path); os.IsNotExist(err) {
			continue
		}
		release, data, err := f.bookmarks.Open(b.Data)
		if err != nil {
			log.Printf("openpaste: a copied file cannot be read anymore: %v", err)
			continue
		}
		releases = append(releases, release)
		if len(data) > 0 {
			renewed = append(renewed, storage.FileBookmark{Path: b.Path, Data: data})
		}
	}
	if len(renewed) > 0 {
		if err := f.store.PutFileBookmarks(ctx, id, renewed); err != nil {
			log.Printf("openpaste: renew access to copied files: %v", err)
		}
	}
	// A clip without readable files is held too, so as not to look again.
	f.held[id] = releases
	f.order = append(f.order, id)
	if len(f.order) > maxOpenFileClips {
		oldest := f.order[0]
		f.order = f.order[1:]
		for _, release := range f.held[oldest] {
			release()
		}
		delete(f.held, oldest)
	}
}
