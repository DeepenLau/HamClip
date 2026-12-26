package ui

import (
	"context"
	"log"
	"math"
	"strings"

	"github.com/DeepenLau/HamClip/internal/app"
	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/storage"
	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"
)

const previewEdgeMargin = 24

func (a *hamClipApp) previewWindow() *mygo.Window {
	a.panelMu.RLock()
	defer a.panelMu.RUnlock()
	if a.closed {
		return nil
	}
	return a.previewWin
}

func (a *hamClipApp) previewTargetItem() (domain.ClipCardSummary, bool) {
	id := a.state.Modal.TargetClipID
	for _, item := range a.state.Items {
		if item.ID == id {
			return item, true
		}
	}
	return domain.ClipCardSummary{}, false
}

func (a *hamClipApp) previewView(c *mygoui.Context) {
	item, _ := a.previewTargetItem()
	var blobs *storage.BlobStore
	if a.store != nil {
		blobs = a.store.Blobs()
	}
	renderPreviewView(c, previewViewHooks{
		Modal:    a.state.Modal,
		Item:     item,
		Settings: a.settings.Get(),
		Blobs:    blobs,
		Bitmaps:  a.bitmaps,
		OnAction: a.dispatch,

		OnExtractText: a.extractImageText,
	})
}

// syncPreviewWindow opens, moves or closes the popover to match the modal
// state. It is the single place either happens.
func (a *hamClipApp) syncPreviewWindow() {
	if !a.state.Modal.ShowsPreview() {
		a.closePreviewWindow()
		return
	}
	panel := a.window()
	if panel == nil {
		return
	}
	vertical := a.currentPanelMode().IsVertical()
	if win := a.previewWindow(); win != nil {
		if a.previewVertical != vertical {
			a.closePreviewWindow()
		} else {
			a.applyPreviewAnchor(win)
			win.Invalidate()
			return
		}
	}

	width, height := a.previewSize()
	a.appliedAnchor = a.previewAnchor()
	a.previewVertical = vertical
	placement := mygo.PlacementTop
	if vertical {
		placement = mygo.PlacementRight
	}
	win := mygo.NewFlyout(mygo.FlyoutOptions{
		Parent:    panel,
		Anchor:    a.appliedAnchor,
		Placement: placement,
		Popover:   true,
		Focusable: true,
		Width:     width,
		Height:    height,
		Content:   mygoui.View(a.previewView),
	})
	win.SetContentProtection(!a.settings.Get().ShowDuringScreenSharing)
	win.OnClose(func(*mygo.CloseEvent) {
		a.onPreviewWindowClosed()
	})

	a.panelMu.Lock()
	a.previewWin = win
	a.panelMu.Unlock()
}

func (a *hamClipApp) closePreviewWindow() {
	win := a.previewWindow()
	if win == nil {
		return
	}
	a.panelMu.Lock()
	a.previewWin = nil
	a.panelMu.Unlock()
	a.previewClosing = true
	win.Close()
	a.previewClosing = false
}

// onPreviewWindowClosed runs when the popover closes on its own: an outside
// click, the app deactivating, or the parent going away. It never prevents
// the close, because refusing AppKit's popoverShouldClose breaks
// outside-click dismissal permanently.
func (a *hamClipApp) onPreviewWindowClosed() {
	if a.previewClosing {
		return
	}
	a.previewClosing = true
	a.panelMu.Lock()
	a.previewWin = nil
	a.panelMu.Unlock()
	a.dispatch(domain.ActionPreviewWindowClosed{})
	a.previewClosing = false

	panel := a.window()
	if panel == nil {
		return
	}
	panel.Update(func() {
		if !a.state.Visible || a.state.Modal.Active() || a.panelFocused {
			return
		}
		a.dispatch(domain.ActionHide{})
	})
}

func (a *hamClipApp) previewSize() (int, int) {
	width := previewWidth
	height := previewHeight
	if a.currentPanelMode().IsVertical() {
		if a.lastWorkArea.Width > 0 {
			rightSpace := (a.lastWorkArea.X + a.lastWorkArea.Width) - (a.panelBounds.X + a.panelBounds.Width)
			leftSpace := a.panelBounds.X - a.lastWorkArea.X
			if sideSpace := max(rightSpace, leftSpace); sideSpace > 0 {
				width = min(width, max(260, sideSpace-2*previewEdgeMargin))
			}
		}
		if a.lastWorkArea.Height > 0 {
			height = min(height, max(200, a.lastWorkArea.Height-2*previewEdgeMargin))
		}
		return width, height
	}
	if a.panelWidth > 0 {
		width = min(width, max(240, a.panelWidth-2*previewEdgeMargin))
	}
	if a.lastWorkArea.Height > 0 {
		height = min(height, max(180, a.lastWorkArea.Height-a.panelHeight-2*previewEdgeMargin))
	}
	return width, height
}

// previewAnchor is the target card's box in the panel's content area,
// clamped to the panel so a card scrolled half out of view still anchors
// the popover inside it.
func (a *hamClipApp) previewAnchor() mygo.Rectangle {
	panelH := a.panelBounds.Height
	if panelH <= 0 {
		panelH = a.panelHeight
	}
	rect := a.focusedCardRect
	if a.focusedCardID != a.state.Modal.TargetClipID || rect.W <= 0 {
		if a.currentPanelMode().IsVertical() {
			return mygo.Rectangle{
				X:      0,
				Y:      max(0, panelH/2-1),
				Width:  max(1, a.panelWidth),
				Height: 1,
			}
		}
		return mygo.Rectangle{
			X:      max(0, a.panelWidth/2-1),
			Y:      0,
			Width:  1,
			Height: 1,
		}
	}

	x := int(math.Round(float64(rect.X)))
	y := int(math.Round(float64(rect.Y)))
	w := int(math.Round(float64(rect.W)))
	h := int(math.Round(float64(rect.H)))
	if a.currentPanelMode().Spec().HasInlinePreview {
		// The popover opens beside the panel, clear of the inline preview.
		x, w = 0, a.panelWidth
	}
	if x < 0 {
		w += x
		x = 0
	}
	if a.panelWidth > 0 && x+w > a.panelWidth {
		w = a.panelWidth - x
	}
	if y < 0 {
		h += y
		y = 0
	}
	if panelH > 0 && y+h > panelH {
		h = panelH - y
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return mygo.Rectangle{
		X:      x,
		Y:      y,
		Width:  w,
		Height: h,
	}
}

func (a *hamClipApp) applyPreviewAnchor(win *mygo.Window) {
	anchor := a.previewAnchor()
	if anchor == a.appliedAnchor {
		return
	}
	a.appliedAnchor = anchor
	win.SetAnchor(anchor)
}

// noteFocusedCardBounds keeps the popover's arrow on its card as the strip
// scrolls or a new capture shifts the cards.
func (a *hamClipApp) noteFocusedCardBounds(id domain.ClipItemID, rect mygoui.Rect) {
	if a.focusedCardID == id && a.focusedCardRect == rect {
		return
	}
	a.focusedCardID = id
	a.focusedCardRect = rect
	if win := a.previewWindow(); win != nil && a.state.Modal.TargetClipID == id {
		a.applyPreviewAnchor(win)
	}
}

func (a *hamClipApp) handleLoadPreviewEffect(e domain.EffectLoadPreview) {
	if a.store == nil {
		return
	}
	itemID := e.ItemID
	go func() {
		ctx, cancel := context.WithTimeout(a.bgCtx, startupShutdownTimeout)
		item, err := a.store.GetClipItem(ctx, itemID)
		cancel()
		if err != nil && a.bgCtx.Err() == nil {
			log.Printf("hamclip: load preview for %s failed: %v", itemID, err)
		}

		win := a.window()
		if win == nil {
			return
		}
		win.Update(func() {
			if err != nil {
				a.dispatch(domain.ActionPreviewFailed{ItemID: itemID})
				return
			}
			a.dispatch(domain.ActionPreviewLoaded{
				ItemID:    itemID,
				Text:      previewTextForItem(item),
				ImagePath: previewImagePath(a.store.Blobs(), item),
			})
		})
	}()
}

// previewImagePath is the stored original, or the thumbnail for an image
// small enough to live in the database.
func previewImagePath(blobs *storage.BlobStore, item domain.ClipItem) string {
	if item.Kind != domain.KindImage || blobs == nil {
		return ""
	}
	if rep, ok := app.ImageRepresentation(item); ok && rep.BlobHash != "" && blobs.HasBlob(rep.BlobHash) {
		return blobs.BlobPath(rep.BlobHash)
	}
	if item.Metadata.Image != nil && item.Metadata.Image.ThumbHash != "" {
		return blobs.ThumbPath(item.Metadata.Image.ThumbHash)
	}
	return ""
}

func previewTextForItem(item domain.ClipItem) string {
	if item.PlainText != "" {
		return item.PlainText
	}
	if item.Metadata.Link != nil && item.Metadata.Link.URL != "" {
		return item.Metadata.Link.URL
	}
	if item.Metadata.Color != nil && item.Metadata.Color.Hex != "" {
		return item.Metadata.Color.Hex
	}
	if item.Metadata.File != nil && len(item.Metadata.File.Paths) > 0 {
		return strings.Join(item.Metadata.File.Paths, "\n")
	}
	return item.PreviewText
}

func (a *hamClipApp) handleUpdateClipTextEffect(e domain.EffectUpdateClipText) {
	if a.pasteService == nil {
		return
	}
	itemID := e.ItemID
	text := e.Text
	a.runStoreMutation("update clip text", func(ctx context.Context) error {
		return a.pasteService.UpdateTextItem(ctx, itemID, text)
	}, true, false)
}

// handleRotateImageEffect reloads the preview even after a failure, so a
// popover still open goes back to showing what is stored.
func (a *hamClipApp) handleRotateImageEffect(e domain.EffectRotateImage) {
	if a.pasteService == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(a.bgCtx, startupShutdownTimeout)
		err := a.pasteService.RotateImageItem(ctx, e.ItemID, e.QuarterTurns)
		cancel()
		if err != nil && a.bgCtx.Err() == nil {
			log.Printf("hamclip: rotate image %s failed: %v", e.ItemID, err)
		}
		win := a.window()
		if win == nil {
			return
		}
		win.Update(func() {
			a.refreshLoadedClipsAsync()
			a.handleLoadPreviewEffect(domain.EffectLoadPreview{ItemID: e.ItemID})
		})
	}()
}
