package storage

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/DeepenLau/OpenPaste/internal/domain"
)

type BlobStore struct {
	blobsDir    string
	thumbsDir   string
	appIconsDir string
}

func NewBlobStore(dataDir string) *BlobStore {
	return &BlobStore{
		blobsDir:    filepath.Join(dataDir, "blobs"),
		thumbsDir:   filepath.Join(dataDir, "thumbs"),
		appIconsDir: filepath.Join(dataDir, "app-icons"),
	}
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
	if err := writeFileAtomic(bs.BlobPath(hash), data, false); err != nil {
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
	return writeFileAtomic(bs.ThumbPath(parsed), jpgData, false)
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

	removedBlobs, err := sweepBlobDir(s.blobs.blobsDir, "", referencedBlobs)
	if err != nil {
		return 0, err
	}
	removedThumbs, err := sweepBlobDir(s.blobs.thumbsDir, ".jpg", referencedThumbs)
	if err != nil {
		return removedBlobs, err
	}
	return removedBlobs + removedThumbs, nil
}

func sweepBlobDir(root string, suffix string, referenced map[string]struct{}) (int, error) {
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
				if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
				removed++
				return nil
			}
			key = strings.TrimSuffix(name, suffix)
		}
		if _, ok := referenced[key]; !ok {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			removed++
		}
		return nil
	})
	return removed, err
}
