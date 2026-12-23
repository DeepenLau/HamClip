package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/DeepenLau/OpenPaste/internal/storage"
)

// MoveDataDir moves the whole data directory from from to to, in one rename.
// It runs at every launch, so it does nothing once to holds the database, and
// nothing when from holds none. Anything else leaves from where it is and
// reports why, because losing the history is worse than staying in the open
// folder for one more launch.
func MoveDataDir(from, to string) error {
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	if from == "" || to == "" {
		return fmt.Errorf("app: move data dir %q -> %q: empty path", from, to)
	}
	if hasDataDB(to) || !hasDataDB(from) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}

	entries, err := os.ReadDir(to)
	switch {
	case err == nil && len(entries) > 0:
		return fmt.Errorf("app: move data dir: %q holds no database and is not empty", to)
	case err == nil:
		if err := os.Remove(to); err != nil {
			return err
		}
	case !errors.Is(err, os.ErrNotExist):
		return err
	}

	return os.Rename(from, to)
}

func hasDataDB(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, storage.DBFileName))
	return err == nil && !info.IsDir()
}
