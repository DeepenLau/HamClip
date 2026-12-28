// Package clipimport is what a reader of another app's clipboard history
// implements for HamClip to import from it.
package clipimport

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrWrongFolder is returned by Source.Open for a folder that does not
	// hold the source's data.
	ErrWrongFolder = errors.New("clipimport: not the folder of this source")
	// ErrUnsupportedVersion is returned by Source.Open for data laid out in a
	// way the reader does not know.
	ErrUnsupportedVersion = errors.New("clipimport: unsupported version of the source")
	// ErrUnusable is returned by Library.Load for an entry that cannot be
	// read. The import goes on without it.
	ErrUnusable = errors.New("clipimport: unusable entry")
)

type Source struct {
	// ID is stored with what is imported and must not change.
	ID string
	// Name is what the app calls the source.
	Name func(lang string) string
	// Locate finds the folder with the data. It must not read from it: the
	// user has not allowed that yet.
	Locate func() (dir string, ok bool)
	// Open reads the data in dir. The library may keep files in workDir until
	// it is closed. Whoever opened it removes the folder.
	Open func(ctx context.Context, dir, workDir string) (Library, error)
}

// Library is one state of the source's data. It is used by one goroutine at
// a time.
type Library interface {
	Boards() []Board
	// Entries lists everything there is without its content: pinned entries
	// in the order of their board, the others with the newest first.
	Entries() []Entry
	Load(ctx context.Context, key string) (Clip, error)
	Close() error
}

type Board struct {
	Key string
	// Name is not empty.
	Name string
	// ColorHex is #RRGGBB.
	ColorHex string
	// Locked boards are counted, but not imported.
	Locked bool
}

type Entry struct {
	// Key identifies the entry in its source for good.
	Key string
	// BoardKey is empty for an entry of the history.
	BoardKey string
	// CreatedAt is when it was first copied, CopiedAt when it was copied last.
	CreatedAt, CopiedAt time.Time
	StoredBytes         int64
}

type Clip struct {
	// Title is the one the user gave it, if any.
	Title string
	App   App
	Items []Item
	Link  Link
}

type App struct {
	// ID is a bundle identifier, or empty if unknown.
	ID      string
	Name    string
	IconPNG []byte
}

// Item is one item of the system clipboard.
type Item []Representation

type Representation struct {
	// Type is a uniform type identifier or a MIME type.
	Type string
	Data []byte
}

// Link is what the source knows about the page a clip links to.
type Link struct {
	Title       string
	Icon, Image []byte
}
