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
			path, err := s.exportImage(item, exportDir)
			if err != nil {
				return nil, err
			}
			out = append(out, platform.ShareItem{File: path})
		case domain.KindFile:
			for _, path := range s.extractFilePaths(item) {
				if _, err := os.Stat(path); err == nil {
					out = append(out, platform.ShareItem{File: path})
				}
			}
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

func (s *PasteService) exportImage(item domain.ClipItem, exportDir string) (string, error) {
	rep, ok := ImageRepresentation(item)
	if !ok {
		return "", ErrNoImageData
	}
	data, err := s.store.ReadRepresentationData(rep)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(exportDir, 0o700); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(exportDir, "image-")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, shareFileName(item.CustomTitle)+imageExtension(rep.Format))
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
