package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/platform"
	"github.com/DeepenLau/OpenPaste/internal/storage"
)

var ErrNothingToShare = errors.New("app: nothing to share")

const maxShareNameRunes = 80

// ShareItems loads what the system's sharing services receive. Images are
// written below exportDir first, since stored blobs have no file extension
// and the services tell the type by it.
func (s *PasteService) ShareItems(ctx context.Context, ids []domain.ClipItemID, exportDir string) ([]platform.ShareItem, error) {
	var out []platform.ShareItem
	for _, id := range ids {
		item, err := s.store.GetClipItem(ctx, id)
		if errors.Is(err, storage.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		switch item.Kind {
		case domain.KindImage:
			path, err := s.exportImage(item, item.CustomTitle, exportDir)
			if err != nil {
				return nil, err
			}
			out = append(out, platform.ShareItem{File: path})
		case domain.KindFile:
			files, err := s.shareFiles(item, exportDir)
			if err != nil {
				return nil, err
			}
			out = append(out, files...)
		case domain.KindLink:
			if url := extractLinkURL(item); url != "" {
				out = append(out, platform.ShareItem{URL: url})
			}
		default:
			if text := extractItemPlainText(item); text != "" {
				out = append(out, platform.ShareItem{Text: text})
			}
		}
	}
	if len(out) == 0 {
		return nil, ErrNothingToShare
	}
	return out, nil
}

// shareFiles leaves out files the app cannot open. An image file may be gone
// or belong to another app's container, which macOS lets others see but not
// read; the copy captured with it is shared instead.
func (s *PasteService) shareFiles(item domain.ClipItem, exportDir string) ([]platform.ShareItem, error) {
	paths := s.extractFilePaths(item)
	var out []platform.ShareItem
	for _, path := range paths {
		if f, err := os.Open(path); err == nil {
			_ = f.Close()
			out = append(out, platform.ShareItem{File: path})
		}
	}
	if len(out) > 0 || len(paths) != 1 || !isImageFileName(paths[0]) {
		return out, nil
	}
	if _, ok := ImageRepresentation(item); !ok {
		return nil, nil
	}
	name := filepath.Base(paths[0])
	path, err := s.exportImage(item, strings.TrimSuffix(name, filepath.Ext(name)), exportDir)
	if err != nil {
		return nil, err
	}
	return []platform.ShareItem{{File: path}}, nil
}

func isImageFileName(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".tif", ".tiff", ".webp", ".bmp", ".heic":
		return true
	default:
		return false
	}
}

// exportImage names the folder by content, so asking again reuses the file
// instead of piling up copies.
func (s *PasteService) exportImage(item domain.ClipItem, title string, exportDir string) (string, error) {
	rep, ok := ImageRepresentation(item)
	if !ok {
		return "", ErrNoImageData
	}
	data, err := s.store.ReadRepresentationData(rep)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(exportDir, domain.HashBytes(data).String())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, shareFileName(title)+imageExtension(rep.Format))
	if info, err := os.Stat(path); err == nil && info.Size() == int64(len(data)) {
		return path, nil
	}
	return path, os.WriteFile(path, data, 0o600)
}

func shareFileName(title string) string {
	name := strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, strings.TrimSpace(title))
	name = strings.TrimLeft(name, ".")
	if runes := []rune(name); len(runes) > maxShareNameRunes {
		name = string(runes[:maxShareNameRunes])
	}
	if strings.TrimSpace(name) == "" {
		return "OpenPaste"
	}
	return name
}

func imageExtension(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/tiff":
		return ".tiff"
	case "image/webp":
		return ".webp"
	case "image/bmp":
		return ".bmp"
	default:
		return ".png"
	}
}
