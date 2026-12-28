package storage

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/DeepenLau/HamClip/internal/domain"
)

type BlobStore struct {
	blobsDir    string
	thumbsDir   string
	appIconsDir string

	mu    sync.Mutex
	holds int
	// fresh holds the paths written during the current holds, which the
	// database may not refer to yet.
	fresh map[string]struct{}
}

func NewBlobStore(dataDir string) *BlobStore {
	return &BlobStore{
		blobsDir:    filepath.Join(dataDir, "blobs"),
		thumbsDir:   filepath.Join(dataDir, "thumbs"),
		appIconsDir: filepath.Join(dataDir, "app-icons"),
	}
}

// Hold keeps every blob and thumbnail written from now on safe from the sweep
// until release, which must follow the commit of the row that refers to them.
// Holds may overlap and nest, and never wait for each other or for a sweep.
func (bs *BlobStore) Hold() (release func()) {
	bs.mu.Lock()
	bs.holds++
	bs.mu.Unlock()
	return sync.OnceFunc(func() {
		bs.mu.Lock()
		defer bs.mu.Unlock()
		bs.holds--
		if bs.holds == 0 {
			bs.fresh = nil
		}
	})
}

// put writes a file named by its content. The path is recorded before looking
// for the file, so a sweep either sees the record or has already removed it.
func (bs *BlobStore) put(path string, data []byte) error {
	bs.mu.Lock()
	if bs.holds > 0 {
		if bs.fresh == nil {
			bs.fresh = make(map[string]struct{})
		}
		bs.fresh[path] = struct{}{}
	}
	bs.mu.Unlock()
	return writeFileAtomic(path, data, false)
}

// removeUnlessFresh reports whether it removed the file.
func (bs *BlobStore) removeUnlessFresh(path string) (bool, error) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if _, ok := bs.fresh[path]; ok {
		return false, nil
	}
	if err := os.Remove(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (bs *BlobStore) ensureDirs() error {
	for _, dir := range []string{bs.blobsDir, bs.thumbsDir, bs.appIconsDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}

func (bs *BlobStore) BlobPath(hash domain.BlobHash) string {
	return filepath.Join(bs.blobsDir, hash.Prefix(), hash.String())
}

func (bs *BlobStore) ThumbPath(hash domain.BlobHash) string {
	return filepath.Join(bs.thumbsDir, hash.Prefix(), hash.String()+".jpg")
}

func (bs *BlobStore) PutBlob(data []byte) (domain.BlobHash, error) {
	hash := domain.HashBytes(data)
	if err := bs.put(bs.BlobPath(hash), data); err != nil {
		return "", err
	}
	return hash, nil
}

func (bs *BlobStore) GetBlob(hash domain.BlobHash) ([]byte, error) {
	parsed, err := domain.ParseBlobHash(string(hash))
	if err != nil {
		return nil, ErrInvalidInput
	}
	data, err := os.ReadFile(bs.BlobPath(parsed))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return data, nil
}

func (bs *BlobStore) HasBlob(hash domain.BlobHash) bool {
	parsed, err := domain.ParseBlobHash(string(hash))
	if err != nil {
		return false
	}
	info, err := os.Stat(bs.BlobPath(parsed))
	return err == nil && !info.IsDir()
}

func (bs *BlobStore) PutThumb(hash domain.BlobHash, jpgData []byte) error {
	parsed, err := domain.ParseBlobHash(string(hash))
	if err != nil {
		return ErrInvalidInput
	}
	return bs.put(bs.ThumbPath(parsed), jpgData)
}

func (bs *BlobStore) HasThumb(hash domain.BlobHash) bool {
	parsed, err := domain.ParseBlobHash(string(hash))
	if err != nil {
		return false
	}
	info, err := os.Stat(bs.ThumbPath(parsed))
	return err == nil && !info.IsDir()
}

// AppIconPath rebuilds a stored icon path under this store's icon directory.
// The database keeps absolute paths, which stop resolving once the data
// directory moves, so every read goes through here.
func (bs *BlobStore) AppIconPath(stored string) string {
	trimmed := strings.TrimSpace(stored)
	if trimmed == "" {
		return ""
	}
	return filepath.Join(bs.appIconsDir, filepath.Base(trimmed))
}

func (bs *BlobStore) PutAppIcon(key string, pngData []byte) (string, error) {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return "", ErrInvalidInput
	}
	keyHash := domain.HashBytes([]byte(trimmed))
	dst := filepath.Join(bs.appIconsDir, keyHash.String()+".png")
	if err := writeFileAtomic(dst, pngData, true); err != nil {
		return "", err
	}
	return dst, nil
}

func writeFileAtomic(dst string, data []byte, overwrite bool) error {
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if !overwrite {
		if _, err := os.Stat(dst); err == nil {
			return nil
		}
	}

	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	if err := os.Rename(tmpPath, dst); err != nil {
		if !overwrite {
			if _, statErr := os.Stat(dst); statErr == nil {
				return nil
			}
		}
		return err
	}

	cleanup = false
	return nil
}

func (s *Store) GCOrphanBlobs(ctx context.Context) (int, error) {
	// Held before the references are read: a clip committed after that is
	// missing from them, but its files are on record.
	defer s.blobs.Hold()()

	rows, err := s.writer.QueryContext(ctx, `SELECT DISTINCT blob_hash, kind FROM blob_refs`)
	if err != nil {
		return 0, err
	}

	referencedBlobs := make(map[string]struct{})
	referencedThumbs := make(map[string]struct{})
	for rows.Next() {
		var hash, kind string
		if err := rows.Scan(&hash, &kind); err != nil {
			_ = rows.Close()
			return 0, err
		}
		switch domain.BlobRefKind(kind) {
		case domain.BlobRefThumb:
			referencedThumbs[hash] = struct{}{}
		case domain.BlobRefRep, domain.BlobRefLinkPreview, domain.BlobRefFavicon:
			referencedBlobs[hash] = struct{}{}
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}

	removedBlobs, err := s.blobs.sweepDir(s.blobs.blobsDir, "", referencedBlobs)
	if err != nil {
		return 0, err
	}
	removedThumbs, err := s.blobs.sweepDir(s.blobs.thumbsDir, ".jpg", referencedThumbs)
	if err != nil {
		return removedBlobs, err
	}
	return removedBlobs + removedThumbs, nil
}

func (bs *BlobStore) sweepDir(root string, suffix string, referenced map[string]struct{}) (int, error) {
	if _, err := os.Stat(root); errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}

	removed := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".tmp-") {
			return nil
		}
		key := name
		if suffix != "" {
			if !strings.HasSuffix(name, suffix) {
				ok, err := bs.removeUnlessFresh(path)
				if err != nil {
					return err
				}
				if ok {
					removed++
				}
				return nil
			}
			key = strings.TrimSuffix(name, suffix)
		}
		if _, ok := referenced[key]; !ok {
			ok, err := bs.removeUnlessFresh(path)
			if err != nil {
				return err
			}
			if ok {
				removed++
			}
		}
		return nil
	})
	return removed, err
}
