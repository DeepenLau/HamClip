package ui

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/platform"
	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"
)

type shareMenuEntry struct {
	Title string
	Icon  mygoui.MenuIcon
}

// resolveShareExportDir keeps the files handed to other apps out of the data
// directory: that one is the app's own group container, which the app a file
// is shared with cannot read.
func resolveShareExportDir() string {
	cache, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		log.Printf("openpaste: cache dir: %v", err)
		cache = os.TempDir()
	}
	return shareExportDir(cache)
}

func shareExportDir(cacheDir string) string {
	return filepath.Join(cacheDir, "share")
}

// clearShareExports runs at startup rather than after a share, because the
// receiving app may still be reading the file. It also drops the folder the
// versions that exported into the data directory left behind.
func clearShareExports(shareDir, dataDir string) {
	for _, dir := range []string{shareDir, filepath.Join(dataDir, "share")} {
		if err := os.RemoveAll(dir); err != nil {
			log.Printf("openpaste: clear shared files: %v", err)
		}
	}
}

func (a *openPasteApp) shareServices(ids []domain.ClipItemID) []shareMenuEntry {
	if a.store == nil || a.pasteService == nil {
		return nil
	}
	var probe []platform.ShareItem
	for _, item := range a.state.Items {
		if slices.Contains(ids, item.ID) {
			probe = append(probe, shareProbeItems(item, a.store.Blobs().ThumbPath)...)
		}
	}
	services, err := platform.ShareServices(probe)
	if err == nil && len(services) == 0 {
		// The system offers nothing for a file this app cannot read, so ask
		// again with what would really be shared.
		ctx, cancel := context.WithTimeout(a.bgCtx, startupShutdownTimeout)
		probe, err = a.pasteService.ShareItems(ctx, ids, a.shareDir)
		cancel()
		if errors.Is(err, app.ErrNothingToShare) {
			return nil
		}
		if err == nil {
			services, err = platform.ShareServices(probe)
		}
	}
	if err != nil {
		log.Printf("openpaste: list sharing services: %v", err)
		return nil
	}
	out := make([]shareMenuEntry, 0, len(services))
	for _, service := range services {
		out = append(out, shareMenuEntry{Title: service.Title, Icon: a.shareIcon(service)})
	}
	return out
}

func (a *openPasteApp) shareIcon(service platform.ShareService) mygoui.MenuIcon {
	if icon, ok := a.shareIcons[service.Title]; ok {
		return icon
	}
	if a.shareIcons == nil {
		a.shareIcons = map[string]mygoui.MenuIcon{}
	}
	var icon mygoui.MenuIcon
	if made, err := mygo.NewMenuIcon(service.IconPNG, false); err == nil {
		icon = made
	}
	a.shareIcons[service.Title] = icon
	return icon
}

// shareProbeItems stands in for the item when asking which services apply,
// without loading its content. An image's thumbnail is a file the system
// recognizes as one.
func shareProbeItems(item domain.ClipCardSummary, thumbPath func(domain.BlobHash) string) []platform.ShareItem {
	meta := item.Metadata
	switch item.Kind {
	case domain.KindImage:
		if meta.Image != nil && meta.Image.ThumbHash != "" {
			return []platform.ShareItem{{File: thumbPath(meta.Image.ThumbHash)}}
		}
		return nil
	case domain.KindFile:
		if meta.File == nil {
			return nil
		}
		var out []platform.ShareItem
		for _, path := range meta.File.Paths {
			if _, err := os.Stat(path); err == nil {
				out = append(out, platform.ShareItem{File: path})
			}
		}
		return out
	case domain.KindLink:
		if meta.Link != nil && meta.Link.URL != "" {
			return []platform.ShareItem{{URL: meta.Link.URL}}
		}
	}
	if item.PreviewText == "" {
		return nil
	}
	return []platform.ShareItem{{Text: item.PreviewText}}
}

func (a *openPasteApp) handleShareEffect(e domain.EffectShareItems) {
	if a.pasteService == nil {
		return
	}
	ids := append([]domain.ClipItemID(nil), e.ItemIDs...)
	go func() {
		ctx, cancel := context.WithTimeout(a.bgCtx, startupShutdownTimeout)
		items, err := a.pasteService.ShareItems(ctx, ids, a.shareDir)
		cancel()
		if err == nil {
			mygo.RunOnMain(func() {
				err = platform.Share(e.Service, items)
			})
		}
		if err != nil && a.bgCtx.Err() == nil {
			log.Printf("openpaste: share %d items failed: %v", len(ids), err)
		}
	}()
}
