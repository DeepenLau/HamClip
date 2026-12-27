package ui

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/DeepenLau/HamClip/internal/app"
	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/storage"
	"github.com/DeepenLau/HamClip/internal/ui/i18n"
	"github.com/egoist/mygo/transfer"
	mygoui "github.com/egoist/mygo/ui"
)

const (
	cardCornerRadius         float32 = 20
	cardHeaderHeight         float32 = 42
	cardFooterHeight         float32 = 36
	cardBodyPadTop           float32 = 5
	cardBodyPadSide          float32 = 15
	cardMediaInset           float32 = 6
	cardMediaRadius          float32 = 14
	verticalCardHeight       float32 = 78
	verticalCardRadius       float32 = 16
	verticalHeaderHeight     float32 = 26
	verticalFocusRingWidth   float32 = 2.5
	splitListRowHeight       float32 = 40
	splitListRowRadius       float32 = 10
	splitPreviewHeaderHeight float32 = 38
	splitPreviewFooterHeight float32 = 42
	accordionSlimHeight      float32 = 38
	accordionSlimRadius      float32 = 11
	accordionHeaderHeight    float32 = 30
	accordionFooterHeight    float32 = 32
	accordionMediaHeight     float32 = 84
	cardAppIconMaxSide               = 48
	cardThumbMaxSide                 = 480
	cardFaviconMaxSide               = 32
	quickPasteSlots                  = 9
)

type cardRenderOptions struct {
	Index              int
	Side               float32
	Selected           bool
	Focused            bool
	HoverLive          bool
	SelectedCount      int
	ScrollIntoView     bool
	ReportBounds       bool
	NowMs              int64
	Lang               i18n.Lang
	Store              *storage.Store
	Files              *app.FileAccess
	Blobs              *storage.BlobStore
	Bitmaps            *BitmapCache
	Pinboards          []domain.Pinboard
	ActivePinboardID   *domain.PinboardID
	SelectedIDs        []domain.ClipItemID
	AllItemIDs         []domain.ClipItemID
	OnAction           func(domain.PanelAction)
	OnSelect           func(index int, toggleMod bool, rangeShift bool)
	OnActivate         func(index int)
	OnRename           func(index int, id domain.ClipItemID)
	OnBounds           func(id domain.ClipItemID, rect mygoui.Rect)
	PasteTarget        string
	DisableDirectPaste bool
	DisablePasteQueue  bool
	QuickPasteMod      app.ModifierChoice
	PlainMod           mygoui.Modifiers
	AlwaysPlain        bool
	ShareServices      func([]domain.ClipItemID) []shareMenuEntry
	OnQueueClips       func([]domain.ClipItemID)
	OnExtractText      func(domain.ClipItemID)
}

func effectiveCardLang(lang i18n.Lang) i18n.Lang {
	if lang == "" {
		return i18n.LangEn
	}
	return lang
}

// cardSurfaceColor is the card's opaque face; the panel's material never
// shows through a card.
func cardSurfaceColor(c *mygoui.Context, hovered bool) mygoui.Color {
	if c.Theme().Dark {
		if hovered {
			return mygoui.Hex("#252932")
		}
		return mygoui.Hex("#1d2026")
	}
	return mygoui.Hex("#ffffff")
}

func applyCardShadow(e mygoui.Element) {
	e.Shadow(0, 2, 9, 0, mygoui.RGBA(0, 0, 0, 0.12))
	e.Shadow(0, 0, 0, 0.5, mygoui.RGBA(0, 0, 0, 0.1))
}

func cardMutedColor(dark bool) mygoui.Color {
	if dark {
		return mygoui.Hex("#aeb6c1")
	}
	return mygoui.Hex("#565e69")
}

func cardTextColor(dark bool) mygoui.Color {
	if dark {
		return mygoui.Hex("#f3f5f8")
	}
	return mygoui.Hex("#16181d")
}

func renderClipCard(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	opts.Lang = effectiveCardLang(opts.Lang)
	theme := c.Theme()
	tones := cardToneSet(headerAccentHex(item), theme.Dark)

	side := opts.Side
	if side <= 0 {
		side = 256
	}

	card := mygoui.Column(c).
		Key("card-"+string(item.ID)).
		Size(side, side).
		Shrink(0).
		Radius(cardCornerRadius).
		Clip().
		Cursor(mygoui.CursorPointer).
		Label(cardAccessibilityLabel(opts.Lang, item)).
		Drag(item.ID).
		DragData(buildDragData(opts.Store, opts.Files, item)).
		Transition(mygoui.ElementTransition{Shadows: true, Colors: true, Duration: 160 * time.Millisecond})

	hovered := opts.HoverLive && card.Hovered() && !opts.Focused && !opts.Selected
	card.Background(cardSurfaceColor(c, hovered))

	switch {
	case opts.Focused:
		// The ring behind the card already lifts it off the panel.
	case opts.Selected:
		card.Shadow(0, 0, 0, focusRingWidth, theme.Accent)
	case hovered:
		card.Shadow(0, 0, 0, hoverRingWidth, tones.HoverRing)
		if theme.Dark {
			card.Shadow(0, 9, 20, 0, mygoui.RGBA(0, 0, 0, 0.5))
		} else {
			card.Shadow(0, 9, 20, 0, mygoui.RGBA(0, 0, 0, 0.2))
		}
	default:
		applyCardShadow(card)
	}

	if opts.ActivePinboardID != nil {
		if draggedID, over := mygoui.DragOver[domain.ClipItemID](card); over && draggedID != "" && draggedID != item.ID {
			card.NoShadow().Shadow(0, 0, 0, 2, theme.Accent)
		}
		if draggedID, ok := mygoui.Drop[domain.ClipItemID](card); ok && draggedID != "" && draggedID != item.ID {
			if ordered := reorderClipItemIDs(opts.AllItemIDs, draggedID, item.ID); len(ordered) > 0 && opts.OnAction != nil {
				opts.OnAction(domain.ActionReorderPinboardItems{
					PinboardID: *opts.ActivePinboardID,
					OrderedIDs: ordered,
				})
			}
		}
	}

	if opts.ScrollIntoView {
		card.ScrollIntoView()
	}

	if opts.ReportBounds && opts.OnBounds != nil {
		opts.OnBounds(item.ID, card.Bounds())
	}

	var titleClicked, pasteClicked bool
	card.Children(func() {
		titleClicked = renderCardHeader(c, item, opts, tones)
		renderCardBody(c, item, opts, side-cardHeaderHeight-cardFooterHeight-cardBodyPadTop)
		pasteClicked = renderCardFooter(c, item, opts, tones, hovered)
	})

	card.ContextMenu(func(m *mygoui.Menu) {
		buildCardContextMenu(m, item, opts)
	})

	if pasteClicked {
		dispatchCardPrimaryAction(opts)
		return
	}
	if titleClicked {
		if opts.OnRename != nil {
			opts.OnRename(opts.Index, item.ID)
		}
		return
	}
	if card.DoubleClicked() && opts.OnActivate != nil {
		opts.OnActivate(opts.Index)
		return
	}
	if card.Clicked() && opts.OnSelect != nil {
		mods := card.ClickModifiers()
		toggleMod := mods&mygoui.Cmd != 0
		rangeShift := mods&mygoui.Shift != 0
		opts.OnSelect(opts.Index, toggleMod, rangeShift)
	}
}

func renderVerticalClipCard(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	opts.Lang = effectiveCardLang(opts.Lang)
	theme := c.Theme()
	tones := cardToneSet(headerAccentHex(item), theme.Dark)

	card := mygoui.Column(c).
		Key("card-" + string(item.ID)).
		FillWidth().
		Height(verticalCardHeight).
		Shrink(0).
		Radius(verticalCardRadius).
		Clip().
		Cursor(mygoui.CursorPointer).
		Label(cardAccessibilityLabel(opts.Lang, item)).
		Drag(item.ID).
		DragData(buildDragData(opts.Store, opts.Files, item)).
		Transition(mygoui.ElementTransition{Shadows: true, Colors: true, Duration: 160 * time.Millisecond})

	hovered := opts.HoverLive && card.Hovered() && !opts.Focused && !opts.Selected
	card.Background(cardSurfaceColor(c, hovered))

	switch {
	case opts.Focused:
		// The sliding focus ring behind the card already lifts it off the panel.
	case opts.Selected:
		card.Shadow(0, 0, 0, verticalFocusRingWidth, theme.Accent)
	case hovered:
		card.Shadow(0, 0, 0, hoverRingWidth, tones.HoverRing)
		if theme.Dark {
			card.Shadow(0, 6, 16, 0, mygoui.RGBA(0, 0, 0, 0.45))
		} else {
			card.Shadow(0, 6, 16, 0, mygoui.RGBA(0, 0, 0, 0.16))
		}
	default:
		applyCardShadow(card)
	}

	if opts.ActivePinboardID != nil {
		if draggedID, over := mygoui.DragOver[domain.ClipItemID](card); over && draggedID != "" && draggedID != item.ID {
			card.NoShadow().Shadow(0, 0, 0, 2, theme.Accent)
		}
		if draggedID, ok := mygoui.Drop[domain.ClipItemID](card); ok && draggedID != "" && draggedID != item.ID {
			if ordered := reorderClipItemIDs(opts.AllItemIDs, draggedID, item.ID); len(ordered) > 0 && opts.OnAction != nil {
				opts.OnAction(domain.ActionReorderPinboardItems{
					PinboardID: *opts.ActivePinboardID,
					OrderedIDs: ordered,
				})
			}
		}
	}

	if opts.ScrollIntoView {
		card.ScrollIntoView()
	}
	if opts.ReportBounds && opts.OnBounds != nil {
		opts.OnBounds(item.ID, card.Bounds())
	}

	var titleClicked, pasteClicked bool
	card.Children(func() {
		titleClicked, pasteClicked = renderVerticalCardHeader(c, item, opts, tones, hovered)
		renderVerticalCardBody(c, item, opts)
	})

	card.ContextMenu(func(m *mygoui.Menu) {
		buildCardContextMenu(m, item, opts)
	})

	if pasteClicked {
		dispatchCardPrimaryAction(opts)
		return
	}
	if titleClicked {
		if opts.OnRename != nil {
			opts.OnRename(opts.Index, item.ID)
		}
		return
	}
	if card.DoubleClicked() && opts.OnActivate != nil {
		opts.OnActivate(opts.Index)
		return
	}
	if card.Clicked() && opts.OnSelect != nil {
		mods := card.ClickModifiers()
		toggleMod := mods&mygoui.Cmd != 0
		rangeShift := mods&mygoui.Shift != 0
		opts.OnSelect(opts.Index, toggleMod, rangeShift)
	}
}

func renderVerticalCardHeader(
	c *mygoui.Context,
	item domain.ClipCardSummary,
	opts cardRenderOptions,
	tones cardTones,
	hovered bool,
) (titleClicked bool, pasteClicked bool) {
	header := mygoui.Row(c).
		Key("card-header-"+string(item.ID)).
		FillWidth().
		Height(verticalHeaderHeight).
		Shrink(0).
		Padding(0, 10, 0, 10).
		Gap(6).
		AlignItems(mygoui.Center).
		LinearGradient(mygoui.LinearGradient{
			From:  tones.HeaderFill,
			To:    tones.HeaderFill.Alpha(0),
			Angle: 180,
		})

	if item.SourceApp != nil && strings.TrimSpace(item.SourceApp.DisplayName) != "" {
		header.Tooltip(item.SourceApp.DisplayName)
	}

	header.Children(func() {
		if item.SourceApp != nil && item.SourceApp.IconPath != "" && opts.Bitmaps != nil {
			if bmp := opts.Bitmaps.Get(item.SourceApp.IconPath, cardAppIconMaxSide); bmp != nil {
				mygoui.Image(c, bmp).
					Size(15, 15).
					Shrink(0).
					Fit(mygoui.Contain).
					Radius(4).
					Clip()
			}
		}

		titleRow := mygoui.Row(c).
			Key("card-title-" + string(item.ID)).
			Shrink(1).
			MinWidth(0).
			Cursor(mygoui.CursorPointer).
			Tooltip(i18n.T(opts.Lang, i18n.KeyCardClickToRename)).
			Children(func() {
				mygoui.Text(c, cardHeaderNameLocalized(opts.Lang, item)).
					FontSize(12).
					FontWeight(600).
					TextColor(tones.HeaderText).
					SingleLine()
			})
		titleClicked = titleRow.Clicked()

		mygoui.Spacer(c)

		mygoui.Text(c, formatRelativeTimeLocalized(opts.Lang, item.UpdatedAtMs, opts.NowMs)).
			FontSize(11).
			Shrink(0).
			TextColor(tones.HeaderText.Alpha(0.82)).
			SingleLine()

		switch {
		case opts.Focused:
			label := cardPrimaryActionLabel(opts)
			btn := mygoui.ButtonBase(c).
				Key("card-paste-"+string(item.ID)).
				Height(20).
				Padding(0, 8).
				Radius(10).
				Shrink(0).
				Background(tones.ButtonFill).
				Cursor(mygoui.CursorPointer).
				Label(label).
				Transition(mygoui.ElementTransition{Colors: true, Duration: 140 * time.Millisecond}).
				Children(func() {
					mygoui.Text(c, label).
						FontSize(11).
						FontWeight(600).
						TextColor(tones.ButtonText).
						SingleLine()
				})
			if opts.HoverLive && btn.Hovered() {
				btn.Background(tones.ButtonHover)
			}
			pasteClicked = btn.Clicked()

		case opts.Index >= 0 && opts.Index < quickPasteSlots:
			shortcutColor := tones.HeaderText.Alpha(0.72)
			if hovered {
				shortcutColor = tones.HeaderText
			}
			mygoui.Text(c, quickPasteSlotLabel(opts.QuickPasteMod, opts.Index)).
				Shrink(0).
				FontSize(11).
				FontWeight(500).
				TextColor(shortcutColor).
				SingleLine()
		}
	})
	return titleClicked, pasteClicked
}

func renderVerticalCardBody(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	body := mygoui.Row(c).
		Grow(1).
		Shrink(1).
		FillWidth().
		Padding(2, 11, 7, 11).
		Gap(10).
		AlignItems(mygoui.Center).
		Clip()

	body.Children(func() {
		switch item.Kind {
		case domain.KindLink:
			renderVerticalLinkBody(c, item, opts)
		case domain.KindImage:
			renderVerticalImageBody(c, item, opts)
		case domain.KindFile:
			renderVerticalFileBody(c, item, opts)
		case domain.KindColor:
			renderVerticalColorBody(c, item, opts)
		default:
			renderVerticalTextBody(c, item, opts)
		}
	})
}

func renderVerticalTextBody(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	theme := c.Theme()
	preview := cardPreviewText(item)
	if preview == "" {
		label := i18n.T(opts.Lang, i18n.KeyCardEmptyText)
		if item.Kind == domain.KindRichText {
			label = i18n.T(opts.Lang, i18n.KeyCardFormattedContent)
		}
		mygoui.Text(c, label).FontSize(13).TextColor(cardMutedColor(theme.Dark)).SingleLine()
		return
	}
	t := mygoui.Text(c, preview).
		Grow(1).
		Shrink(1).
		MinWidth(0).
		FontSize(13).
		FixedLineHeight(18).
		TextColor(cardTextColor(theme.Dark)).
		MaxLines(2)
	if looksLikeCode(preview) {
		t.Font("monospace").FontSize(12.5)
	}
}

func renderVerticalLinkBody(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	theme := c.Theme()
	link := item.Metadata.Link
	if link == nil {
		renderVerticalTextBody(c, item, opts)
		return
	}

	var previewBmp *mygoui.Bitmap
	if link.PreviewImageHash != "" && opts.Blobs != nil && opts.Bitmaps != nil {
		previewBmp = opts.Bitmaps.Get(opts.Blobs.BlobPath(link.PreviewImageHash), cardThumbMaxSide)
	}
	var faviconBmp *mygoui.Bitmap
	if previewBmp == nil && link.FaviconHash != "" && opts.Blobs != nil && opts.Bitmaps != nil {
		faviconBmp = opts.Bitmaps.Get(opts.Blobs.BlobPath(link.FaviconHash), cardFaviconMaxSide)
	}

	if previewBmp != nil {
		mygoui.Image(c, previewBmp).
			Size(44, 38).
			Shrink(0).
			Fit(mygoui.Cover).
			Radius(8).
			Clip()
	} else if faviconBmp != nil {
		mygoui.Image(c, faviconBmp).
			Size(18, 18).
			Shrink(0).
			Fit(mygoui.Contain).
			Radius(4).
			Clip()
	}

	title := strings.TrimSpace(link.PageTitle)
	if title == "" {
		title = strings.TrimSpace(link.URL)
	}
	if title == "" {
		title = cardPreviewText(item)
	}
	sub := trimURLScheme(link.URL)
	if sub == "" {
		sub = strings.TrimSpace(link.Host)
	}

	mygoui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
		mygoui.Text(c, title).
			FontSize(13).
			FixedLineHeight(17).
			FontWeight(600).
			TextColor(cardTextColor(theme.Dark)).
			SingleLine()
		if sub != "" && sub != title {
			mygoui.Text(c, sub).
				FontSize(11.5).
				FixedLineHeight(15).
				TextColor(cardMutedColor(theme.Dark)).
				SingleLine()
		}
	})
}

func renderVerticalImageBody(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	theme := c.Theme()
	var bmp *mygoui.Bitmap
	if opts.Blobs != nil && opts.Bitmaps != nil {
		if item.Metadata.Image != nil && item.Metadata.Image.ThumbHash != "" {
			bmp = opts.Bitmaps.Get(opts.Blobs.ThumbPath(item.Metadata.Image.ThumbHash), cardThumbMaxSide)
		}
		if bmp == nil && item.ContentHash != "" && opts.Blobs.HasBlob(item.ContentHash) {
			bmp = opts.Bitmaps.Get(opts.Blobs.BlobPath(item.ContentHash), cardThumbMaxSide)
		}
	}

	if bmp != nil {
		mygoui.Box(c).Size(52, 40).Shrink(0).Radius(8).Clip().Children(func() {
			mygoui.Image(c, bmp).Fill().Fit(mygoui.Cover)
		})
	} else {
		mygoui.Box(c).
			Size(52, 40).
			Shrink(0).
			Radius(8).
			Center().
			Background(theme.SurfaceHover.Alpha(0.7)).
			Children(func() {
				mygoui.Text(c, cardKindLabelLocalized(opts.Lang, domain.KindImage)).
					FontSize(10.5).
					FontWeight(600).
					TextColor(cardMutedColor(theme.Dark)).
					SingleLine()
			})
	}

	primary := formatCardFooterLocalized(opts.Lang, item)
	secondary := ""
	if meta := item.Metadata.Image; meta != nil {
		if f := strings.ToUpper(strings.TrimSpace(meta.FormatLabel)); f != "" && f != primary {
			secondary = f
		}
		if meta.ByteSize > 0 {
			sizeStr := formatByteSize(int64(meta.ByteSize))
			if secondary != "" {
				secondary += " · " + sizeStr
			} else if sizeStr != primary {
				secondary = sizeStr
			}
		}
	}

	mygoui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
		mygoui.Text(c, primary).
			FontSize(13).
			FixedLineHeight(17).
			FontWeight(600).
			TextColor(cardTextColor(theme.Dark)).
			SingleLine()
		if secondary != "" {
			mygoui.Text(c, secondary).
				FontSize(11.5).
				FixedLineHeight(15).
				TextColor(cardMutedColor(theme.Dark)).
				SingleLine()
		}
	})
}

func renderVerticalFileBody(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	theme := c.Theme()
	meta := item.Metadata.File
	if meta == nil || len(meta.Paths) == 0 {
		renderVerticalTextBody(c, item, opts)
		return
	}

	primaryName := strings.TrimSpace(meta.PrimaryName)
	if primaryName == "" {
		primaryName = filepath.Base(meta.Paths[0])
	}
	glyph := fileIcon
	if meta.IsDirectory {
		glyph = folderIcon
	}

	mygoui.Box(c).
		Size(36, 36).
		Shrink(0).
		Radius(9).
		Center().
		Background(panelHoverFill(theme.Dark)).
		Children(func() {
			mygoui.Icon(c, glyph).Size(20, 20).TextColor(cardMutedColor(theme.Dark))
		})

	mygoui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
		mygoui.Text(c, primaryName).
			FontSize(13).
			FixedLineHeight(17).
			FontWeight(600).
			TextColor(cardTextColor(theme.Dark)).
			SingleLine()
		mygoui.Text(c, formatCardFooterLocalized(opts.Lang, item)).
			FontSize(11.5).
			FixedLineHeight(15).
			TextColor(cardMutedColor(theme.Dark)).
			SingleLine()
	})
}

func renderVerticalColorBody(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	theme := c.Theme()
	hexLabel := "#000000"
	swatchHex := domain.ColorHex("#000000")
	if item.Metadata.Color != nil && strings.TrimSpace(item.Metadata.Color.Hex) != "" {
		hexLabel = strings.ToUpper(strings.TrimSpace(item.Metadata.Color.Hex))
		if normalized, ok := normalizeHex6(hexLabel); ok {
			swatchHex = normalized
		}
	} else if parsed, ok := normalizeHex6(strings.TrimSpace(item.PreviewText)); ok {
		hexLabel = string(parsed)
		swatchHex = parsed
	}

	rim := mygoui.RGBA(0, 0, 0, 0.14)
	if theme.Dark {
		rim = mygoui.RGBA(255, 255, 255, 0.18)
	}
	mygoui.Box(c).
		Size(46, 36).
		Shrink(0).
		Radius(9).
		Background(mygoui.Hex(string(swatchHex))).
		Border(0.5, rim)

	mygoui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
		mygoui.Text(c, hexLabel).
			FontSize(14).
			FixedLineHeight(18).
			FontWeight(600).
			TextColor(cardTextColor(theme.Dark)).
			SingleLine()
		mygoui.Text(c, formatCardFooterLocalized(opts.Lang, item)).
			FontSize(11.5).
			FixedLineHeight(15).
			TextColor(cardMutedColor(theme.Dark)).
			SingleLine()
	})
}

func loadImageCardBitmap(item domain.ClipCardSummary, opts cardRenderOptions) *mygoui.Bitmap {
	if opts.Blobs == nil || opts.Bitmaps == nil {
		return nil
	}
	if item.Metadata.Image != nil && item.Metadata.Image.ThumbHash != "" {
		if bmp := opts.Bitmaps.Get(opts.Blobs.ThumbPath(item.Metadata.Image.ThumbHash), cardThumbMaxSide); bmp != nil {
			return bmp
		}
	}
	if item.ContentHash != "" && opts.Blobs.HasBlob(item.ContentHash) {
		return opts.Bitmaps.Get(opts.Blobs.BlobPath(item.ContentHash), cardThumbMaxSide)
	}
	return nil
}

func resolveColorCardValues(item domain.ClipCardSummary) (hexLabel string, swatchHex domain.ColorHex) {
	hexLabel = "#000000"
	swatchHex = "#000000"
	if item.Metadata.Color != nil && strings.TrimSpace(item.Metadata.Color.Hex) != "" {
		hexLabel = strings.ToUpper(strings.TrimSpace(item.Metadata.Color.Hex))
		if normalized, ok := normalizeHex6(hexLabel); ok {
			swatchHex = normalized
		}
		return hexLabel, swatchHex
	}
	if parsed, ok := normalizeHex6(strings.TrimSpace(item.PreviewText)); ok {
		return string(parsed), parsed
	}
	return hexLabel, swatchHex
}

func attachPinboardReorderDrop(el mygoui.Element, item domain.ClipCardSummary, opts cardRenderOptions, onOver func()) {
	if opts.ActivePinboardID == nil {
		return
	}
	if draggedID, over := mygoui.DragOver[domain.ClipItemID](el); over && draggedID != "" && draggedID != item.ID {
		if onOver != nil {
			onOver()
		}
	}
	if draggedID, ok := mygoui.Drop[domain.ClipItemID](el); ok && draggedID != "" && draggedID != item.ID {
		if ordered := reorderClipItemIDs(opts.AllItemIDs, draggedID, item.ID); len(ordered) > 0 && opts.OnAction != nil {
			opts.OnAction(domain.ActionReorderPinboardItems{
				PinboardID: *opts.ActivePinboardID,
				OrderedIDs: ordered,
			})
		}
	}
}

func cardPrimaryActionLabel(opts cardRenderOptions) string {
	if opts.DisableDirectPaste {
		if opts.SelectedCount > 1 {
			return i18n.Tf(opts.Lang, i18n.KeyCardCopyCount, opts.SelectedCount)
		}
		return i18n.T(opts.Lang, i18n.KeyCardCopyAction)
	}
	if opts.SelectedCount > 1 {
		return i18n.Tf(opts.Lang, i18n.KeyCardPasteCount, opts.SelectedCount)
	}
	return i18n.T(opts.Lang, i18n.KeyCardPasteAction)
}

func dispatchCardPrimaryAction(opts cardRenderOptions) {
	if opts.OnAction == nil {
		return
	}
	if opts.DisableDirectPaste {
		opts.OnAction(domain.ActionCopySelected{})
		return
	}
	opts.OnAction(domain.ActionPasteSelected{})
}

func renderCardPastePill(
	c *mygoui.Context,
	item domain.ClipCardSummary,
	opts cardRenderOptions,
	tones cardTones,
	height, padX, fontSize float32,
) bool {
	label := cardPrimaryActionLabel(opts)
	btn := mygoui.ButtonBase(c).
		Key("card-paste-"+string(item.ID)).
		Height(height).
		Padding(0, padX).
		Radius(height / 2).
		Shrink(0).
		Background(tones.ButtonFill).
		Cursor(mygoui.CursorPointer).
		Label(label).
		Transition(mygoui.ElementTransition{Colors: true, Duration: 140 * time.Millisecond}).
		Children(func() {
			mygoui.Text(c, label).
				FontSize(fontSize).
				FontWeight(600).
				TextColor(tones.ButtonText).
				SingleLine()
		})
	if opts.HoverLive && btn.Hovered() {
		btn.Background(tones.ButtonHover)
	}
	return btn.Clicked()
}

func renderCompactRowGlyph(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	theme := c.Theme()
	rim := mygoui.RGBA(0, 0, 0, 0.14)
	if theme.Dark {
		rim = mygoui.RGBA(255, 255, 255, 0.18)
	}

	switch item.Kind {
	case domain.KindColor:
		_, swatchHex := resolveColorCardValues(item)
		mygoui.Box(c).
			Size(16, 16).
			Shrink(0).
			Radius(5).
			Background(mygoui.Hex(string(swatchHex))).
			Border(0.5, rim)
		return

	case domain.KindImage:
		if bmp := loadImageCardBitmap(item, opts); bmp != nil {
			mygoui.Box(c).Size(20, 16).Shrink(0).Radius(4).Clip().Children(func() {
				mygoui.Image(c, bmp).Fill().Fit(mygoui.Cover)
			})
			return
		}
		tones := cardToneSet(headerAccentHex(item), theme.Dark)
		mygoui.Box(c).
			Size(20, 16).
			Shrink(0).
			Radius(4).
			Background(tones.HeaderFill).
			Border(0.5, tones.Ring.Alpha(0.6))
		return
	}

	if item.SourceApp != nil && item.SourceApp.IconPath != "" && opts.Bitmaps != nil {
		if bmp := opts.Bitmaps.Get(item.SourceApp.IconPath, cardAppIconMaxSide); bmp != nil {
			mygoui.Image(c, bmp).
				Size(16, 16).
				Shrink(0).
				Fit(mygoui.Contain).
				Radius(4).
				Clip()
			return
		}
	}

	if item.Kind == domain.KindFile {
		glyph := fileIcon
		if item.Metadata.File != nil && item.Metadata.File.IsDirectory {
			glyph = folderIcon
		}
		mygoui.Box(c).
			Size(16, 16).
			Shrink(0).
			Radius(4).
			Center().
			Background(panelHoverFill(theme.Dark)).
			Children(func() {
				mygoui.Icon(c, glyph).Size(12, 12).TextColor(cardMutedColor(theme.Dark))
			})
		return
	}

	accent := headerAccentHex(item)
	initial := "·"
	if name := strings.TrimSpace(cardHeaderNameLocalized(opts.Lang, item)); name != "" {
		r, _ := utf8.DecodeRuneInString(name)
		initial = strings.ToUpper(string(r))
	}
	mygoui.Box(c).
		Size(16, 16).
		Shrink(0).
		Radius(4).
		Center().
		Background(mygoui.Hex(string(accent))).
		AccessHidden(true).
		Children(func() {
			mygoui.Text(c, initial).
				FontSize(9.5).
				FontWeight(700).
				TextColor(mygoui.Hex(string(app.ReadableTextColorHex(accent)))).
				SingleLine()
		})
}

func compactRowSnippet(lang i18n.Lang, item domain.ClipCardSummary) string {
	switch item.Kind {
	case domain.KindLink:
		if item.Metadata.Link != nil {
			if title := strings.TrimSpace(item.Metadata.Link.PageTitle); title != "" {
				return title
			}
			if sub := trimURLScheme(item.Metadata.Link.URL); sub != "" {
				return sub
			}
			if host := strings.TrimSpace(item.Metadata.Link.Host); host != "" {
				return host
			}
		}
	case domain.KindFile:
		if meta := item.Metadata.File; meta != nil && len(meta.Paths) > 0 {
			name := strings.TrimSpace(meta.PrimaryName)
			if name == "" {
				name = filepath.Base(meta.Paths[0])
			}
			if len(meta.Paths) > 1 {
				return name + " " + i18n.Tf(lang, i18n.KeyCardMoreFiles, len(meta.Paths)-1)
			}
			return name
		}
	case domain.KindColor:
		hexLabel, _ := resolveColorCardValues(item)
		footer := formatCardFooterLocalized(lang, item)
		if footer != "" && footer != cardKindLabelLocalized(lang, domain.KindColor) {
			return hexLabel + " · " + footer
		}
		return hexLabel
	case domain.KindImage:
		if title := strings.TrimSpace(item.CustomTitle); title != "" {
			return title
		}
		return formatCardFooterLocalized(lang, item)
	}

	preview := cardPreviewText(item)
	if preview == "" {
		if item.Kind == domain.KindRichText {
			return i18n.T(lang, i18n.KeyCardFormattedContent)
		}
		return i18n.T(lang, i18n.KeyCardEmptyText)
	}
	return strings.Join(strings.Fields(preview), " ")
}

func renderSplitListRow(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	opts.Lang = effectiveCardLang(opts.Lang)
	theme := c.Theme()
	tones := cardToneSet(headerAccentHex(item), theme.Dark)

	row := mygoui.Row(c).
		Key("card-"+string(item.ID)).
		FillWidth().
		Height(splitListRowHeight).
		Shrink(0).
		Padding(0, 8).
		Gap(8).
		Radius(splitListRowRadius).
		AlignItems(mygoui.Center).
		Cursor(mygoui.CursorPointer).
		Label(cardAccessibilityLabel(opts.Lang, item)).
		Drag(item.ID).
		DragData(buildDragData(opts.Store, opts.Files, item)).
		Transition(mygoui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})

	hovered := opts.HoverLive && row.Hovered() && !opts.Focused
	textColor := cardTextColor(theme.Dark)
	shortcutColor := cardMutedColor(theme.Dark).Alpha(0.75)
	weight := 400

	switch {
	case opts.Focused:
		row.Background(tones.HeaderFill)
		textColor = tones.HeaderText
		shortcutColor = tones.HeaderText.Alpha(0.72)
		weight = 600
	case opts.Selected:
		row.Background(theme.Accent.Alpha(0.16)).Border(1, theme.Accent.Alpha(0.55))
	case hovered:
		row.Background(panelHoverFill(theme.Dark))
		shortcutColor = cardMutedColor(theme.Dark)
	}

	attachPinboardReorderDrop(row, item, opts, func() {
		row.Border(1.5, theme.Accent)
	})

	if opts.ScrollIntoView {
		row.ScrollIntoView()
	}
	if opts.ReportBounds && opts.OnBounds != nil {
		opts.OnBounds(item.ID, row.Bounds())
	}

	snippet := compactRowSnippet(opts.Lang, item)
	isCode := (item.Kind == domain.KindText || item.Kind == domain.KindRichText) && looksLikeCode(cardPreviewText(item))

	row.Children(func() {
		renderCompactRowGlyph(c, item, opts)
		t := mygoui.Text(c, snippet).
			Grow(1).
			Shrink(1).
			MinWidth(0).
			FontSize(12.5).
			FontWeight(weight).
			TextColor(textColor).
			SingleLine()
		if isCode {
			t.Font("monospace").FontSize(11.5)
		}
		if opts.Index >= 0 && opts.Index < quickPasteSlots {
			mygoui.Text(c, quickPasteSlotLabel(opts.QuickPasteMod, opts.Index)).
				Shrink(0).
				FontSize(10.5).
				FontWeight(500).
				TextColor(shortcutColor).
				SingleLine()
		}
	})

	row.ContextMenu(func(m *mygoui.Menu) {
		buildCardContextMenu(m, item, opts)
	})

	if row.DoubleClicked() && opts.OnActivate != nil {
		opts.OnActivate(opts.Index)
		return
	}
	if row.Clicked() && opts.OnSelect != nil {
		mods := row.ClickModifiers()
		opts.OnSelect(opts.Index, mods&mygoui.Cmd != 0, mods&mygoui.Shift != 0)
	}
}

func renderSplitPreviewPane(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	opts.Lang = effectiveCardLang(opts.Lang)
	theme := c.Theme()
	tones := cardToneSet(headerAccentHex(item), theme.Dark)

	card := mygoui.Column(c).
		Key("split-preview-card").
		Fill().
		Radius(verticalCardRadius).
		Clip().
		Background(cardSurfaceColor(c, false)).
		Cursor(mygoui.CursorPointer)
	applyCardShadow(card)

	var titleClicked, pasteClicked bool
	card.Children(func() {
		header := mygoui.Row(c).
			Key("split-preview-header-"+string(item.ID)).
			FillWidth().
			Height(splitPreviewHeaderHeight).
			Shrink(0).
			Padding(0, 12).
			Gap(7).
			AlignItems(mygoui.Center).
			LinearGradient(mygoui.LinearGradient{
				From:  tones.HeaderFill,
				To:    tones.HeaderFill.Alpha(0),
				Angle: 180,
			})
		if item.SourceApp != nil && strings.TrimSpace(item.SourceApp.DisplayName) != "" {
			header.Tooltip(item.SourceApp.DisplayName)
		}
		header.Children(func() {
			if item.SourceApp != nil && item.SourceApp.IconPath != "" && opts.Bitmaps != nil {
				if bmp := opts.Bitmaps.Get(item.SourceApp.IconPath, cardAppIconMaxSide); bmp != nil {
					mygoui.Image(c, bmp).
						Size(17, 17).
						Shrink(0).
						Fit(mygoui.Contain).
						Radius(4.5).
						Clip()
				}
			}
			titleRow := mygoui.Row(c).
				Key("split-preview-title-" + string(item.ID)).
				Shrink(1).
				MinWidth(0).
				Cursor(mygoui.CursorPointer).
				Tooltip(i18n.T(opts.Lang, i18n.KeyCardClickToRename)).
				Children(func() {
					mygoui.Text(c, cardHeaderNameLocalized(opts.Lang, item)).
						FontSize(12.5).
						FontWeight(600).
						TextColor(tones.HeaderText).
						SingleLine()
				})
			titleClicked = titleRow.Clicked()

			mygoui.Spacer(c)

			mygoui.Text(c, formatRelativeTimeLocalized(opts.Lang, item.UpdatedAtMs, opts.NowMs)).
				FontSize(11.5).
				Shrink(0).
				TextColor(tones.HeaderText.Alpha(0.82)).
				SingleLine()
		})

		renderSplitPreviewBody(c, item, opts)

		divider := mygoui.RGBA(0, 0, 0, 0.08)
		if theme.Dark {
			divider = mygoui.RGBA(255, 255, 255, 0.08)
		}
		mygoui.Row(c).
			Key("split-preview-footer").
			FillWidth().
			Height(splitPreviewFooterHeight).
			Shrink(0).
			Padding(0, 12).
			Gap(8).
			AlignItems(mygoui.Center).
			BorderWidth(1, 0, 0, 0).
			BorderColor(divider).
			Children(func() {
				mygoui.Text(c, formatCardFooterLocalized(opts.Lang, item)).
					Shrink(1).
					MinWidth(0).
					FontSize(11.5).
					TextColor(cardMutedColor(theme.Dark)).
					SingleLine()
				mygoui.Spacer(c)
				pasteClicked = renderCardPastePill(c, item, opts, tones, 26, 12, 12)
			})
	})

	card.ContextMenu(func(m *mygoui.Menu) {
		buildCardContextMenu(m, item, opts)
	})

	if pasteClicked {
		dispatchCardPrimaryAction(opts)
		return
	}
	if titleClicked {
		if opts.OnRename != nil {
			opts.OnRename(opts.Index, item.ID)
		}
		return
	}
	if card.DoubleClicked() && opts.OnActivate != nil {
		opts.OnActivate(opts.Index)
	}
}

func renderSplitPreviewBody(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	theme := c.Theme()

	switch item.Kind {
	case domain.KindColor:
		hexLabel, swatchHex := resolveColorCardValues(item)
		textColorHex := app.ReadableTextColorHex(swatchHex)
		mygoui.Column(c).Grow(1).Shrink(1).FillWidth().Padding(8, 12, 10, 12).Children(func() {
			mygoui.Column(c).
				Grow(1).
				FillWidth().
				Center().
				Radius(12).
				Background(mygoui.Hex(string(swatchHex))).
				Children(func() {
					mygoui.Text(c, hexLabel).
						FontSize(20).
						Bold().
						TextColor(mygoui.Hex(string(textColorHex)))
				})
		})

	case domain.KindImage:
		mygoui.Column(c).Grow(1).Shrink(1).FillWidth().Padding(8, 12, 10, 12).Children(func() {
			if bmp := loadImageCardBitmap(item, opts); bmp != nil {
				mygoui.Box(c).Grow(1).FillWidth().Radius(12).Clip().Children(func() {
					mygoui.Image(c, bmp).Fill().Fit(mygoui.Cover)
				})
				return
			}
			label := cardKindLabelLocalized(opts.Lang, domain.KindImage)
			if item.Metadata.Image != nil && strings.TrimSpace(item.Metadata.Image.FormatLabel) != "" {
				label = strings.ToUpper(strings.TrimSpace(item.Metadata.Image.FormatLabel))
			}
			mygoui.Column(c).
				Grow(1).
				FillWidth().
				Center().
				Gap(4).
				Radius(12).
				Background(theme.SurfaceHover.Alpha(0.6)).
				Children(func() {
					mygoui.Text(c, label).FontSize(14).FontWeight(600).TextColor(cardMutedColor(theme.Dark))
					if item.Metadata.Image != nil && item.Metadata.Image.PixelWidth > 0 && item.Metadata.Image.PixelHeight > 0 {
						dims := fmt.Sprintf("%d × %d", item.Metadata.Image.PixelWidth, item.Metadata.Image.PixelHeight)
						mygoui.Text(c, dims).FontSize(12).TextColor(cardMutedColor(theme.Dark))
					}
				})
		})

	case domain.KindLink:
		link := item.Metadata.Link
		if link == nil {
			renderSplitPreviewTextBody(c, item, opts)
			return
		}
		var previewBmp, faviconBmp *mygoui.Bitmap
		if opts.Blobs != nil && opts.Bitmaps != nil {
			if link.PreviewImageHash != "" {
				previewBmp = opts.Bitmaps.Get(opts.Blobs.BlobPath(link.PreviewImageHash), cardThumbMaxSide)
			}
			if link.FaviconHash != "" {
				faviconBmp = opts.Bitmaps.Get(opts.Blobs.BlobPath(link.FaviconHash), cardFaviconMaxSide)
			}
		}
		title := strings.TrimSpace(link.PageTitle)
		if title == "" {
			title = strings.TrimSpace(link.URL)
		}
		if title == "" {
			title = cardPreviewText(item)
		}
		urlText := strings.TrimSpace(link.URL)
		if urlText == "" {
			urlText = strings.TrimSpace(link.Host)
		}

		mygoui.Column(c).Grow(1).Shrink(1).FillWidth().Padding(8, 13, 10, 13).Gap(8).Clip().Children(func() {
			if previewBmp != nil {
				mygoui.Image(c, previewBmp).
					FillWidth().
					Height(112).
					Shrink(0).
					Fit(mygoui.Cover).
					Radius(10).
					Clip()
			}
			mygoui.Row(c).FillWidth().Gap(6).AlignItems(mygoui.Start).Children(func() {
				if faviconBmp != nil {
					mygoui.Image(c, faviconBmp).
						Size(16, 16).
						MarginTop(3).
						Fit(mygoui.Contain).
						Radius(3).
						Shrink(0).
						Clip()
				}
				mygoui.Text(c, title).
					Grow(1).
					Shrink(1).
					MinWidth(0).
					FontSize(15).
					FixedLineHeight(21).
					FontWeight(600).
					TextColor(cardTextColor(theme.Dark)).
					MaxLines(4)
			})
			if urlText != "" && urlText != title {
				mygoui.Text(c, urlText).
					FontSize(12).
					FixedLineHeight(17).
					TextColor(cardMutedColor(theme.Dark)).
					MaxLines(3)
			}
		})

	case domain.KindFile:
		meta := item.Metadata.File
		if meta == nil || len(meta.Paths) == 0 {
			renderSplitPreviewTextBody(c, item, opts)
			return
		}
		primaryName := strings.TrimSpace(meta.PrimaryName)
		if primaryName == "" {
			primaryName = filepath.Base(meta.Paths[0])
		}
		glyph := fileIcon
		if meta.IsDirectory {
			glyph = folderIcon
		}
		mygoui.Column(c).Grow(1).Shrink(1).FillWidth().Padding(14, 13, 10, 13).Gap(8).Clip().Children(func() {
			mygoui.Box(c).
				Size(48, 48).
				Shrink(0).
				Radius(12).
				Center().
				Background(panelHoverFill(theme.Dark)).
				Children(func() {
					mygoui.Icon(c, glyph).Size(28, 28).TextColor(cardMutedColor(theme.Dark))
				})
			mygoui.Text(c, primaryName).
				FontSize(15).
				FixedLineHeight(21).
				FontWeight(600).
				TextColor(cardTextColor(theme.Dark)).
				MaxLines(3)
			if len(meta.Paths) > 1 {
				mygoui.Text(c, i18n.Tf(opts.Lang, i18n.KeyCardMoreFiles, len(meta.Paths)-1)).
					FontSize(12.5).
					TextColor(cardMutedColor(theme.Dark)).
					SingleLine()
			}
		})

	default:
		renderSplitPreviewTextBody(c, item, opts)
	}
}

func renderSplitPreviewTextBody(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	theme := c.Theme()
	preview := cardPreviewText(item)
	if preview == "" {
		label := i18n.T(opts.Lang, i18n.KeyCardEmptyText)
		if item.Kind == domain.KindRichText {
			label = i18n.T(opts.Lang, i18n.KeyCardFormattedContent)
		}
		mygoui.Column(c).Grow(1).Shrink(1).FillWidth().Padding(10, 13).Children(func() {
			mygoui.Text(c, label).FontSize(13.5).TextColor(cardMutedColor(theme.Dark))
		})
		return
	}

	mygoui.Scroll(c).
		Key("split-preview-scroll-" + string(item.ID)).
		Scrollbars(false).
		Grow(1).
		Shrink(1).
		FillWidth().
		Children(func() {
			mygoui.Column(c).FillWidth().Padding(8, 13, 10, 13).Children(func() {
				t := mygoui.Text(c, preview).
					FillWidth().
					TextColor(cardTextColor(theme.Dark))
				switch {
				case looksLikeCode(preview):
					t.Font("monospace").FontSize(12).FixedLineHeight(18.5)
				case !strings.Contains(preview, "\n") && textDisplayWidth(preview) <= 36:
					t.FontSize(15.5).FixedLineHeight(22).FontWeight(600)
				default:
					t.FontSize(13.5).FixedLineHeight(20)
				}
			})
		})
}

func renderAccordionSlimRow(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	opts.Lang = effectiveCardLang(opts.Lang)
	theme := c.Theme()
	strong, muted := panelInk(theme.Dark)

	row := mygoui.Row(c).
		Key("card-slim-"+string(item.ID)).
		FillWidth().
		Height(accordionSlimHeight).
		Shrink(0).
		Padding(0, 9).
		Gap(7).
		Radius(accordionSlimRadius).
		AlignItems(mygoui.Center).
		Cursor(mygoui.CursorPointer).
		Label(cardAccessibilityLabel(opts.Lang, item)).
		Drag(item.ID).
		DragData(buildDragData(opts.Store, opts.Files, item)).
		Transition(mygoui.ElementTransition{Colors: true, Duration: 140 * time.Millisecond})

	hovered := opts.HoverLive && row.Hovered()
	switch {
	case opts.Selected:
		row.Background(cardSurfaceColor(c, false)).Shadow(0, 0, 0, 2, theme.Accent)
	case hovered:
		row.Background(cardSurfaceColor(c, theme.Dark))
	default:
		if theme.Dark {
			row.Background(mygoui.RGBA(255, 255, 255, 0.07))
		} else {
			row.Background(mygoui.RGBA(255, 255, 255, 0.48))
		}
	}

	attachPinboardReorderDrop(row, item, opts, func() {
		row.Shadow(0, 0, 0, 2, theme.Accent)
	})

	snippet := compactRowSnippet(opts.Lang, item)
	isCode := (item.Kind == domain.KindText || item.Kind == domain.KindRichText) && looksLikeCode(cardPreviewText(item))

	row.Children(func() {
		renderCompactRowGlyph(c, item, opts)
		t := mygoui.Text(c, snippet).
			Grow(1).
			Shrink(1).
			MinWidth(0).
			FontSize(12.5).
			TextColor(strong).
			SingleLine()
		if isCode {
			t.Font("monospace").FontSize(11.5)
		}
		mygoui.Text(c, formatRelativeTimeLocalized(opts.Lang, item.UpdatedAtMs, opts.NowMs)).
			Shrink(0).
			FontSize(10.5).
			TextColor(muted.Alpha(0.78)).
			SingleLine()
		if opts.Index >= 0 && opts.Index < quickPasteSlots {
			mygoui.Text(c, quickPasteSlotLabel(opts.QuickPasteMod, opts.Index)).
				Shrink(0).
				FontSize(10.5).
				FontWeight(500).
				TextColor(muted.Alpha(0.72)).
				SingleLine()
		}
	})

	row.ContextMenu(func(m *mygoui.Menu) {
		buildCardContextMenu(m, item, opts)
	})

	if row.DoubleClicked() && opts.OnActivate != nil {
		opts.OnActivate(opts.Index)
		return
	}
	if row.Clicked() && opts.OnSelect != nil {
		mods := row.ClickModifiers()
		opts.OnSelect(opts.Index, mods&mygoui.Cmd != 0, mods&mygoui.Shift != 0)
	}
}

func renderAccordionExpandedCard(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	opts.Lang = effectiveCardLang(opts.Lang)
	theme := c.Theme()
	tones := cardToneSet(headerAccentHex(item), theme.Dark)

	card := mygoui.Column(c).
		Key("card-open-"+string(item.ID)).
		FillWidth().
		Shrink(0).
		Margin(2, 0).
		Radius(verticalCardRadius).
		Clip().
		Background(cardSurfaceColor(c, false)).
		Cursor(mygoui.CursorPointer).
		Label(cardAccessibilityLabel(opts.Lang, item)).
		Drag(item.ID).
		DragData(buildDragData(opts.Store, opts.Files, item)).
		Shadow(0, 0, 0, verticalFocusRingWidth, tones.Ring)

	if theme.Dark {
		card.Shadow(0, 8, 22, 0, mygoui.RGBA(0, 0, 0, 0.44))
	} else {
		card.Shadow(0, 8, 20, 0, mygoui.RGBA(0, 0, 0, 0.18))
	}

	attachPinboardReorderDrop(card, item, opts, func() {
		card.NoShadow().Shadow(0, 0, 0, 2, theme.Accent)
	})

	if opts.ScrollIntoView {
		card.ScrollIntoView()
	}
	if opts.ReportBounds && opts.OnBounds != nil {
		opts.OnBounds(item.ID, card.Bounds())
	}

	var titleClicked, pasteClicked bool
	card.Children(func() {
		header := mygoui.Row(c).
			Key("card-header-"+string(item.ID)).
			FillWidth().
			Height(accordionHeaderHeight).
			Shrink(0).
			Padding(0, 10).
			Gap(6).
			AlignItems(mygoui.Center).
			LinearGradient(mygoui.LinearGradient{
				From:  tones.HeaderFill,
				To:    tones.HeaderFill.Alpha(0),
				Angle: 180,
			})
		if item.SourceApp != nil && strings.TrimSpace(item.SourceApp.DisplayName) != "" {
			header.Tooltip(item.SourceApp.DisplayName)
		}
		header.Children(func() {
			if item.SourceApp != nil && item.SourceApp.IconPath != "" && opts.Bitmaps != nil {
				if bmp := opts.Bitmaps.Get(item.SourceApp.IconPath, cardAppIconMaxSide); bmp != nil {
					mygoui.Image(c, bmp).
						Size(15, 15).
						Shrink(0).
						Fit(mygoui.Contain).
						Radius(4).
						Clip()
				}
			}
			titleRow := mygoui.Row(c).
				Key("card-title-" + string(item.ID)).
				Shrink(1).
				MinWidth(0).
				Cursor(mygoui.CursorPointer).
				Tooltip(i18n.T(opts.Lang, i18n.KeyCardClickToRename)).
				Children(func() {
					mygoui.Text(c, cardHeaderNameLocalized(opts.Lang, item)).
						FontSize(12).
						FontWeight(600).
						TextColor(tones.HeaderText).
						SingleLine()
				})
			titleClicked = titleRow.Clicked()

			mygoui.Spacer(c)

			mygoui.Text(c, formatRelativeTimeLocalized(opts.Lang, item.UpdatedAtMs, opts.NowMs)).
				FontSize(11).
				Shrink(0).
				TextColor(tones.HeaderText.Alpha(0.82)).
				SingleLine()
		})

		renderAccordionExpandedBody(c, item, opts)

		mygoui.Row(c).
			FillWidth().
			Height(accordionFooterHeight).
			Shrink(0).
			Padding(0, 10, 4, 10).
			Gap(8).
			AlignItems(mygoui.Center).
			Children(func() {
				mygoui.Text(c, formatCardFooterLocalized(opts.Lang, item)).
					Shrink(1).
					MinWidth(0).
					FontSize(11).
					TextColor(cardMutedColor(theme.Dark)).
					SingleLine()
				mygoui.Spacer(c)
				pasteClicked = renderCardPastePill(c, item, opts, tones, 22, 10, 11)
			})
	})

	card.ContextMenu(func(m *mygoui.Menu) {
		buildCardContextMenu(m, item, opts)
	})

	if pasteClicked {
		dispatchCardPrimaryAction(opts)
		return
	}
	if titleClicked {
		if opts.OnRename != nil {
			opts.OnRename(opts.Index, item.ID)
		}
		return
	}
	if card.DoubleClicked() && opts.OnActivate != nil {
		opts.OnActivate(opts.Index)
		return
	}
	if card.Clicked() && opts.OnSelect != nil {
		mods := card.ClickModifiers()
		opts.OnSelect(opts.Index, mods&mygoui.Cmd != 0, mods&mygoui.Shift != 0)
	}
}

func renderAccordionExpandedBody(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	theme := c.Theme()

	switch item.Kind {
	case domain.KindColor:
		hexLabel, swatchHex := resolveColorCardValues(item)
		textColorHex := app.ReadableTextColorHex(swatchHex)
		mygoui.Column(c).FillWidth().Padding(4, 10, 6, 10).Children(func() {
			mygoui.Column(c).
				FillWidth().
				Height(accordionMediaHeight).
				Center().
				Radius(10).
				Background(mygoui.Hex(string(swatchHex))).
				Children(func() {
					mygoui.Text(c, hexLabel).
						FontSize(17).
						Bold().
						TextColor(mygoui.Hex(string(textColorHex)))
				})
		})

	case domain.KindImage:
		mygoui.Column(c).FillWidth().Padding(4, 10, 6, 10).Children(func() {
			if bmp := loadImageCardBitmap(item, opts); bmp != nil {
				mygoui.Box(c).FillWidth().Height(accordionMediaHeight).Radius(10).Clip().Children(func() {
					mygoui.Image(c, bmp).Fill().Fit(mygoui.Cover)
				})
				return
			}
			label := cardKindLabelLocalized(opts.Lang, domain.KindImage)
			if item.Metadata.Image != nil && strings.TrimSpace(item.Metadata.Image.FormatLabel) != "" {
				label = strings.ToUpper(strings.TrimSpace(item.Metadata.Image.FormatLabel))
			}
			mygoui.Column(c).
				FillWidth().
				Height(accordionMediaHeight).
				Center().
				Gap(3).
				Radius(10).
				Background(theme.SurfaceHover.Alpha(0.6)).
				Children(func() {
					mygoui.Text(c, label).FontSize(13).FontWeight(600).TextColor(cardMutedColor(theme.Dark))
					if item.Metadata.Image != nil && item.Metadata.Image.PixelWidth > 0 && item.Metadata.Image.PixelHeight > 0 {
						dims := fmt.Sprintf("%d × %d", item.Metadata.Image.PixelWidth, item.Metadata.Image.PixelHeight)
						mygoui.Text(c, dims).FontSize(11.5).TextColor(cardMutedColor(theme.Dark))
					}
				})
		})

	case domain.KindLink:
		link := item.Metadata.Link
		if link == nil {
			renderAccordionExpandedTextBody(c, item, opts)
			return
		}
		var previewBmp, faviconBmp *mygoui.Bitmap
		if opts.Blobs != nil && opts.Bitmaps != nil {
			if link.PreviewImageHash != "" {
				previewBmp = opts.Bitmaps.Get(opts.Blobs.BlobPath(link.PreviewImageHash), cardThumbMaxSide)
			}
			if link.FaviconHash != "" {
				faviconBmp = opts.Bitmaps.Get(opts.Blobs.BlobPath(link.FaviconHash), cardFaviconMaxSide)
			}
		}
		title := strings.TrimSpace(link.PageTitle)
		if title == "" {
			title = strings.TrimSpace(link.URL)
		}
		if title == "" {
			title = cardPreviewText(item)
		}
		sub := trimURLScheme(link.URL)
		if sub == "" {
			sub = strings.TrimSpace(link.Host)
		}
		mygoui.Column(c).FillWidth().Padding(4, 11, 6, 11).Gap(5).Clip().Children(func() {
			if previewBmp != nil {
				mygoui.Image(c, previewBmp).
					FillWidth().
					Height(68).
					Shrink(0).
					Fit(mygoui.Cover).
					Radius(8).
					Clip()
			}
			mygoui.Row(c).FillWidth().Gap(5).AlignItems(mygoui.Start).Children(func() {
				if faviconBmp != nil {
					mygoui.Image(c, faviconBmp).
						Size(14, 14).
						MarginTop(3).
						Fit(mygoui.Contain).
						Radius(3).
						Shrink(0).
						Clip()
				}
				mygoui.Text(c, title).
					Grow(1).
					Shrink(1).
					MinWidth(0).
					FontSize(13.5).
					FixedLineHeight(19).
					FontWeight(600).
					TextColor(cardTextColor(theme.Dark)).
					MaxLines(2)
			})
			if sub != "" && sub != title {
				mygoui.Text(c, sub).
					FontSize(11.5).
					FixedLineHeight(15).
					TextColor(cardMutedColor(theme.Dark)).
					SingleLine()
			}
		})

	case domain.KindFile:
		meta := item.Metadata.File
		if meta == nil || len(meta.Paths) == 0 {
			renderAccordionExpandedTextBody(c, item, opts)
			return
		}
		primaryName := strings.TrimSpace(meta.PrimaryName)
		if primaryName == "" {
			primaryName = filepath.Base(meta.Paths[0])
		}
		glyph := fileIcon
		if meta.IsDirectory {
			glyph = folderIcon
		}
		mygoui.Row(c).FillWidth().Padding(6, 11, 8, 11).Gap(10).AlignItems(mygoui.Center).Children(func() {
			mygoui.Box(c).
				Size(38, 38).
				Shrink(0).
				Radius(9).
				Center().
				Background(panelHoverFill(theme.Dark)).
				Children(func() {
					mygoui.Icon(c, glyph).Size(22, 22).TextColor(cardMutedColor(theme.Dark))
				})
			mygoui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				mygoui.Text(c, primaryName).
					FontSize(13.5).
					FixedLineHeight(18).
					FontWeight(600).
					TextColor(cardTextColor(theme.Dark)).
					MaxLines(2)
				if len(meta.Paths) > 1 {
					mygoui.Text(c, i18n.Tf(opts.Lang, i18n.KeyCardMoreFiles, len(meta.Paths)-1)).
						FontSize(11.5).
						TextColor(cardMutedColor(theme.Dark)).
						SingleLine()
				}
			})
		})

	default:
		renderAccordionExpandedTextBody(c, item, opts)
	}
}

func renderAccordionExpandedTextBody(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	theme := c.Theme()
	preview := cardPreviewText(item)
	mygoui.Column(c).FillWidth().Padding(4, 11, 8, 11).Clip().Children(func() {
		if preview == "" {
			label := i18n.T(opts.Lang, i18n.KeyCardEmptyText)
			if item.Kind == domain.KindRichText {
				label = i18n.T(opts.Lang, i18n.KeyCardFormattedContent)
			}
			mygoui.Text(c, label).FontSize(13).TextColor(cardMutedColor(theme.Dark)).SingleLine()
			return
		}
		t := mygoui.Text(c, preview).
			FillWidth().
			TextColor(cardTextColor(theme.Dark)).
			MaxLines(4)
		if looksLikeCode(preview) {
			t.Font("monospace").FontSize(12).FixedLineHeight(17.5)
		} else {
			t.FontSize(13).FixedLineHeight(19)
		}
	})
}

func buildCardContextMenu(m *mygoui.Menu, item domain.ClipCardSummary, opts cardRenderOptions) {
	lang := effectiveCardLang(opts.Lang)
	dispatch := func(a domain.PanelAction) {
		if opts.OnAction != nil {
			opts.OnAction(a)
		}
	}
	ensureSelected := func() {
		if !opts.Selected {
			dispatch(domain.ActionSelectIndex{Index: opts.Index})
		}
	}

	menuIDs := []domain.ClipItemID{item.ID}
	if opts.Selected && len(opts.SelectedIDs) > 0 {
		menuIDs = append([]domain.ClipItemID(nil), opts.SelectedIDs...)
	}

	pasteLabel := i18n.T(lang, i18n.KeyCardMenuPaste)
	if !opts.DisableDirectPaste && opts.PasteTarget != "" {
		pasteLabel = i18n.Tf(lang, i18n.KeyCardMenuPasteTo, opts.PasteTarget)
	}
	pasteItem := m.Item(pasteLabel).ID("paste").Disabled(opts.DisableDirectPaste)
	if !opts.DisableDirectPaste {
		pasteItem.Shortcut(0, mygoui.KeyEnter)
	}
	if pasteItem.Chosen() {
		ensureSelected()
		dispatch(domain.ActionPasteSelected{PlainTextModifier: false})
	}
	pastePlain := m.Item(i18n.T(lang, i18n.KeyCardMenuPastePlain)).ID("paste-plain").Disabled(opts.DisableDirectPaste)
	if !opts.AlwaysPlain && !opts.DisableDirectPaste {
		// With "always paste as plain text" on, the modifier means the
		// opposite, so the item neither shows nor sends it.
		pastePlain.Shortcut(opts.PlainMod, mygoui.KeyEnter)
	}
	if pastePlain.Chosen() {
		ensureSelected()
		dispatch(domain.ActionPasteSelected{PlainTextModifier: !opts.AlwaysPlain})
	}
	copyItem := m.Item(i18n.T(lang, i18n.KeyCardMenuCopy)).ID("copy")
	if opts.DisableDirectPaste {
		copyItem.Shortcut(0, mygoui.KeyEnter)
	} else {
		copyItem.Shortcut(mygoui.Cmd, mygoui.KeyC)
	}
	if copyItem.Chosen() {
		ensureSelected()
		dispatch(domain.ActionCopySelected{})
	}
	if m.Item(i18n.T(lang, i18n.KeyQueueAdd)).ID("queue").Disabled(opts.DisablePasteQueue).Chosen() && opts.OnQueueClips != nil {
		opts.OnQueueClips(menuIDs)
	}

	m.Separator()
	if m.Item(i18n.T(lang, i18n.KeyCardMenuEdit)).ID("edit").Shortcut(mygoui.Cmd, mygoui.KeyE).Disabled(!item.Kind.Editable()).Chosen() {
		dispatch(domain.ActionSelectIndex{Index: opts.Index})
		dispatch(domain.ActionBeginPreview{ClipID: item.ID, Edit: true})
	}
	if item.Kind == domain.KindImage && opts.OnExtractText != nil {
		if m.Item(i18n.T(lang, i18n.KeyCardMenuExtractText)).ID("extract-text").Chosen() {
			opts.OnExtractText(item.ID)
		}
	}
	if m.Item(i18n.T(lang, i18n.KeyCardMenuRename)).ID("rename").Shortcut(mygoui.Cmd, mygoui.KeyR).Chosen() {
		dispatch(domain.ActionSelectIndex{Index: opts.Index})
		dispatch(domain.ActionBeginRename{ClipID: item.ID})
	}
	if m.Item(i18n.T(lang, i18n.KeyCardMenuDelete)).ID("delete").Shortcut(0, mygoui.KeyBackspace).Chosen() {
		ensureSelected()
		dispatch(domain.ActionDeleteSelected{})
	}

	m.Separator()
	m.Submenu(i18n.T(lang, i18n.KeyCardMenuPinTo), func(sub *mygoui.Menu) {
		if len(opts.Pinboards) == 0 {
			if sub.Item(i18n.T(lang, i18n.KeyCardMenuNewPinboard)).Chosen() {
				dispatch(domain.ActionBeginCreatePinboard{})
			}
			return
		}
		for _, pb := range opts.Pinboards {
			if sub.Item(pb.Name).ID("pin:" + string(pb.ID)).Chosen() {
				dispatch(domain.ActionPinItemsToPinboard{
					PinboardID: pb.ID,
					ItemIDs:    menuIDs,
				})
			}
		}
	})
	// Out of a locked pinboard, a clip would turn up in the history.
	if opts.ActivePinboardID != nil && !slices.ContainsFunc(opts.Pinboards, func(pb domain.Pinboard) bool {
		return pb.ID == *opts.ActivePinboardID && pb.Locked
	}) {
		if m.Item(i18n.T(lang, i18n.KeyCardMenuUnpin)).ID("unpin").Chosen() {
			dispatch(domain.ActionUnpinItem{
				PinboardID: *opts.ActivePinboardID,
				ItemID:     item.ID,
			})
		}
	}

	m.Separator()
	if m.Item(i18n.T(lang, i18n.KeyCardMenuPreview)).ID("preview").Shortcut(0, mygoui.KeySpace).Chosen() {
		dispatch(domain.ActionSelectIndex{Index: opts.Index})
		dispatch(domain.ActionBeginPreview{ClipID: item.ID})
	}
	if item.Kind == domain.KindLink || item.Kind == domain.KindFile {
		if m.Item(i18n.T(lang, i18n.KeyCardMenuOpen)).ID("open").Shortcut(mygoui.Cmd, mygoui.KeyO).Chosen() {
			ensureSelected()
			dispatch(domain.ActionOpenSelected{})
		}
	}
	if opts.ShareServices != nil {
		services := opts.ShareServices(menuIDs)
		m.Submenu(i18n.T(lang, i18n.KeyCardMenuShare), func(sub *mygoui.Menu) {
			for _, service := range services {
				if sub.Item(service.Title).ID("share:" + service.Title).Icon(service.Icon).Chosen() {
					ensureSelected()
					dispatch(domain.ActionShareSelected{Service: service.Title})
				}
			}
		}).Disabled(len(services) == 0)
	}
}

func renderCardHeader(
	c *mygoui.Context,
	item domain.ClipCardSummary,
	opts cardRenderOptions,
	tones cardTones,
) bool {
	header := mygoui.Row(c).
		Key("card-header-"+string(item.ID)).
		FillWidth().
		Height(cardHeaderHeight).
		Shrink(0).
		Padding(0, 14, 0, 11).
		Gap(8).
		AlignItems(mygoui.Center).
		LinearGradient(mygoui.LinearGradient{
			From:  tones.HeaderFill,
			To:    tones.HeaderFill.Alpha(0),
			Angle: 180,
		})

	if item.SourceApp != nil && strings.TrimSpace(item.SourceApp.DisplayName) != "" {
		header.Tooltip(item.SourceApp.DisplayName)
	}

	var titleClicked bool
	header.Children(func() {
		if item.SourceApp != nil && item.SourceApp.IconPath != "" && opts.Bitmaps != nil {
			if bmp := opts.Bitmaps.Get(item.SourceApp.IconPath, cardAppIconMaxSide); bmp != nil {
				mygoui.Image(c, bmp).
					Size(20, 20).
					Shrink(0).
					Fit(mygoui.Contain).
					Radius(5).
					Clip()
			}
		}

		titleRow := mygoui.Row(c).
			Key("card-title-" + string(item.ID)).
			Shrink(1).
			Cursor(mygoui.CursorPointer).
			Tooltip(i18n.T(opts.Lang, i18n.KeyCardClickToRename)).
			Children(func() {
				mygoui.Text(c, cardHeaderNameLocalized(opts.Lang, item)).
					FontSize(13).
					FontWeight(600).
					TextColor(tones.HeaderText).
					SingleLine()
			})
		titleClicked = titleRow.Clicked()

		mygoui.Spacer(c)

		mygoui.Text(c, formatRelativeTimeLocalized(opts.Lang, item.UpdatedAtMs, opts.NowMs)).
			FontSize(12).
			Shrink(0).
			TextColor(tones.HeaderText).
			SingleLine()
	})
	return titleClicked
}

// cardTextStyle is how a card draws its body text: the design scales a
// short snippet up and a long one down.
type cardTextStyle struct {
	size       float32
	lineHeight float32
	weight     int
	mono       bool
}

func cardBodyTextStyle(item domain.ClipCardSummary, preview string) cardTextStyle {
	base := cardTextStyle{size: 14, lineHeight: 20, weight: 400}
	textual := item.Kind == domain.KindText || item.Kind == domain.KindRichText
	if !textual {
		return base
	}
	base.mono = looksLikeCode(preview)
	if strings.Contains(preview, "\n") {
		return base
	}
	switch width := textDisplayWidth(preview); {
	case width <= 30 && !base.mono:
		return cardTextStyle{size: 22, lineHeight: 29, weight: 600}
	case width <= 60:
		medium := cardTextStyle{size: 17, lineHeight: 24, weight: 500, mono: base.mono}
		if base.mono {
			medium.size = 15
		}
		return medium
	default:
		return base
	}
}

// textDisplayWidth counts a wide character as two columns, as the design
// prototype does when it picks a body size.
func textDisplayWidth(s string) int {
	n := 0
	for _, r := range s {
		if r > 0x2e80 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func maxLinesFor(height, lineHeight float32) int {
	if lineHeight <= 0 {
		return 1
	}
	return max(1, int(height/lineHeight))
}

func renderCardBody(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions, bodyHeight float32) {
	body := mygoui.Column(c).
		Grow(1).
		Shrink(1).
		FillWidth().
		Clip()

	switch item.Kind {
	case domain.KindImage, domain.KindColor:
		body.Padding(0, cardMediaInset)
	default:
		body.Padding(cardBodyPadTop, cardBodyPadSide, 0, cardBodyPadSide)
	}

	body.Children(func() {
		switch item.Kind {
		case domain.KindLink:
			renderLinkBody(c, item, opts, bodyHeight)
		case domain.KindImage:
			renderImageBody(c, item, opts)
		case domain.KindFile:
			renderFileBody(c, item, opts, bodyHeight)
		case domain.KindColor:
			renderColorBody(c, item)
		default:
			renderPlainTextBody(c, item, opts, bodyHeight)
		}
	})
}

func renderPlainTextBody(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions, bodyHeight float32) {
	theme := c.Theme()
	preview := cardPreviewText(item)
	if preview == "" {
		label := i18n.T(opts.Lang, i18n.KeyCardEmptyText)
		if item.Kind == domain.KindRichText {
			label = i18n.T(opts.Lang, i18n.KeyCardFormattedContent)
		}
		mygoui.Text(c, label).FontSize(14).TextColor(cardMutedColor(theme.Dark))
		return
	}

	style := cardBodyTextStyle(item, preview)
	t := mygoui.Text(c, preview).
		FontSize(style.size).
		FixedLineHeight(style.lineHeight).
		FontWeight(style.weight).
		TextColor(cardTextColor(theme.Dark)).
		MaxLines(maxLinesFor(bodyHeight, style.lineHeight))
	if style.mono {
		t.Font("monospace")
	}
}

func renderLinkBody(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions, bodyHeight float32) {
	theme := c.Theme()
	link := item.Metadata.Link
	if link == nil {
		renderPlainTextBody(c, item, opts, bodyHeight)
		return
	}

	var previewBmp *mygoui.Bitmap
	if link.PreviewImageHash != "" && opts.Blobs != nil && opts.Bitmaps != nil {
		previewBmp = opts.Bitmaps.Get(opts.Blobs.BlobPath(link.PreviewImageHash), cardThumbMaxSide)
	}

	remaining := bodyHeight
	if previewBmp != nil {
		imageHeight := min(float32(96), max(float32(48), bodyHeight*0.38))
		mygoui.Image(c, previewBmp).
			FillWidth().
			Height(imageHeight).
			Shrink(0).
			Fit(mygoui.Cover).
			Radius(10).
			Clip()
		remaining -= imageHeight + 8
	}

	title := strings.TrimSpace(link.PageTitle)
	if title == "" {
		title = strings.TrimSpace(link.URL)
	}
	if title == "" {
		title = cardPreviewText(item)
	}

	sub := trimURLScheme(link.URL)
	if sub == "" {
		sub = strings.TrimSpace(link.Host)
	}
	showSub := sub != "" && sub != title
	if showSub {
		remaining -= 22
	}

	var faviconBmp *mygoui.Bitmap
	if link.FaviconHash != "" && opts.Blobs != nil && opts.Bitmaps != nil {
		faviconBmp = opts.Bitmaps.Get(opts.Blobs.BlobPath(link.FaviconHash), cardFaviconMaxSide)
	}

	mygoui.Row(c).FillWidth().Gap(6).AlignItems(mygoui.Start).Children(func() {
		if faviconBmp != nil {
			mygoui.Image(c, faviconBmp).
				Size(16, 16).
				MarginTop(4).
				Fit(mygoui.Contain).
				Radius(3).
				Shrink(0).
				Clip()
		}
		mygoui.Text(c, title).
			Grow(1).
			Shrink(1).
			FontSize(17).
			FixedLineHeight(24).
			FontWeight(600).
			TextColor(cardTextColor(theme.Dark)).
			MaxLines(maxLinesFor(remaining, 24))
	})

	if showSub {
		mygoui.Text(c, sub).
			MarginTop(4).
			FontSize(13).
			TextColor(cardMutedColor(theme.Dark)).
			SingleLine()
	}
}

// trimURLScheme drops the scheme so a link card's second line reads as
// the site and path alone.
func trimURLScheme(raw string) string {
	s := strings.TrimSpace(raw)
	for _, prefix := range []string{"https://", "http://"} {
		if strings.HasPrefix(strings.ToLower(s), prefix) {
			return strings.TrimSuffix(s[len(prefix):], "/")
		}
	}
	return strings.TrimSuffix(s, "/")
}

func renderImageBody(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	theme := c.Theme()
	var bmp *mygoui.Bitmap
	if opts.Blobs != nil && opts.Bitmaps != nil {
		if item.Metadata.Image != nil && item.Metadata.Image.ThumbHash != "" {
			bmp = opts.Bitmaps.Get(opts.Blobs.ThumbPath(item.Metadata.Image.ThumbHash), cardThumbMaxSide)
		}
		if bmp == nil && item.ContentHash != "" {
			if opts.Blobs.HasBlob(item.ContentHash) {
				bmp = opts.Bitmaps.Get(opts.Blobs.BlobPath(item.ContentHash), cardThumbMaxSide)
			}
		}
	}

	if bmp != nil {
		mygoui.Box(c).
			Grow(1).
			FillWidth().
			Radius(cardMediaRadius).
			Clip().
			Children(func() {
				mygoui.Image(c, bmp).Fill().Fit(mygoui.Cover)
			})
		return
	}

	label := cardKindLabelLocalized(opts.Lang, domain.KindImage)
	if item.Metadata.Image != nil && strings.TrimSpace(item.Metadata.Image.FormatLabel) != "" {
		label = strings.ToUpper(strings.TrimSpace(item.Metadata.Image.FormatLabel))
	}
	mygoui.Column(c).
		Grow(1).
		FillWidth().
		Center().
		Gap(4).
		Radius(cardMediaRadius).
		Background(theme.SurfaceHover.Alpha(0.6)).
		Children(func() {
			mygoui.Text(c, label).FontSize(14).FontWeight(600).TextColor(cardMutedColor(theme.Dark))
			if item.Metadata.Image != nil && item.Metadata.Image.PixelWidth > 0 && item.Metadata.Image.PixelHeight > 0 {
				dims := fmt.Sprintf("%d × %d", item.Metadata.Image.PixelWidth, item.Metadata.Image.PixelHeight)
				mygoui.Text(c, dims).FontSize(12).TextColor(cardMutedColor(theme.Dark))
			}
		})
}

func renderFileBody(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions, bodyHeight float32) {
	theme := c.Theme()
	meta := item.Metadata.File
	if meta == nil || len(meta.Paths) == 0 {
		renderPlainTextBody(c, item, opts, bodyHeight)
		return
	}

	primaryName := strings.TrimSpace(meta.PrimaryName)
	if primaryName == "" {
		primaryName = filepath.Base(meta.Paths[0])
	}

	glyph := fileIcon
	if meta.IsDirectory {
		glyph = folderIcon
	}
	mygoui.Icon(c, glyph).
		Size(44, 44).
		Margin(2, 0, 10, 0).
		Shrink(0).
		TextColor(cardMutedColor(theme.Dark))

	mygoui.Text(c, primaryName).
		FontSize(17).
		FixedLineHeight(24).
		FontWeight(600).
		TextColor(cardTextColor(theme.Dark)).
		MaxLines(maxLinesFor(bodyHeight-56-24, 24))

	if len(meta.Paths) > 1 {
		mygoui.Text(c, i18n.Tf(opts.Lang, i18n.KeyCardMoreFiles, len(meta.Paths)-1)).
			MarginTop(4).
			FontSize(13).
			TextColor(cardMutedColor(theme.Dark)).
			SingleLine()
	}
}

func renderColorBody(c *mygoui.Context, item domain.ClipCardSummary) {
	hexLabel := "#000000"
	swatchHex := domain.ColorHex("#000000")
	if item.Metadata.Color != nil && strings.TrimSpace(item.Metadata.Color.Hex) != "" {
		hexLabel = strings.ToUpper(strings.TrimSpace(item.Metadata.Color.Hex))
		if normalized, ok := normalizeHex6(hexLabel); ok {
			swatchHex = normalized
		}
	} else if parsed, ok := normalizeHex6(strings.TrimSpace(item.PreviewText)); ok {
		hexLabel = string(parsed)
		swatchHex = parsed
	}

	textColorHex := app.ReadableTextColorHex(swatchHex)

	mygoui.Column(c).
		Grow(1).
		FillWidth().
		Center().
		Radius(cardMediaRadius).
		Background(mygoui.Hex(string(swatchHex))).
		Children(func() {
			mygoui.Text(c, hexLabel).
				FontSize(19).
				Bold().
				TextColor(mygoui.Hex(string(textColorHex)))
		})
}

// renderCardFooter draws the meta line and, on the focused card, the
// paste button that takes the place of its quick-paste shortcut. It
// reports whether that button was clicked.
func renderCardFooter(
	c *mygoui.Context,
	item domain.ClipCardSummary,
	opts cardRenderOptions,
	tones cardTones,
	hovered bool,
) bool {
	theme := c.Theme()
	muted := cardMutedColor(theme.Dark)
	var pasteClicked bool

	mygoui.Row(c).
		FillWidth().
		Height(cardFooterHeight).
		Shrink(0).
		Padding(0, 15, 4, 15).
		Gap(8).
		AlignItems(mygoui.Center).
		Children(func() {
			mygoui.Text(c, formatCardFooterLocalized(opts.Lang, item)).
				Shrink(1).
				FontSize(12).
				TextColor(muted).
				SingleLine()

			mygoui.Spacer(c)

			switch {
			case opts.Focused:
				label := cardPrimaryActionLabel(opts)
				btn := mygoui.ButtonBase(c).
					Key("card-paste-"+string(item.ID)).
					Height(24).
					Padding(0, 10).
					Radius(12).
					Shrink(0).
					MarginRight(-6).
					Background(tones.ButtonFill).
					Cursor(mygoui.CursorPointer).
					Label(label).
					Transition(mygoui.ElementTransition{Colors: true, Duration: 140 * time.Millisecond}).
					Children(func() {
						mygoui.Text(c, label).
							FontSize(12).
							FontWeight(600).
							TextColor(tones.ButtonText).
							SingleLine()
					})
				if opts.HoverLive && btn.Hovered() {
					btn.Background(tones.ButtonHover)
				}
				pasteClicked = btn.Clicked()

			case opts.Index >= 0 && opts.Index < quickPasteSlots:
				shortcutColor := muted
				if hovered {
					shortcutColor = cardTextColor(theme.Dark)
				}
				mygoui.Text(c, quickPasteSlotLabel(opts.QuickPasteMod, opts.Index)).
					Shrink(0).
					FontSize(12).
					TextColor(shortcutColor).
					SingleLine()
			}
		})

	return pasteClicked
}

// quickPasteSlotLabel spells the quick-paste shortcut of one of the first
// nine cards, from the configured modifier and the platform.
func quickPasteSlotLabel(choice app.ModifierChoice, index int) string {
	if index < 0 || index >= quickPasteSlots {
		return ""
	}
	return quickPasteModifierLabel(choice) + strconv.Itoa(index+1)
}

func quickPasteModifierLabel(choice app.ModifierChoice) string {
	if runtime.GOOS == "darwin" {
		switch choice {
		case app.ModShift:
			return "⇧"
		case app.ModAlt:
			return "⌥"
		default:
			return "⌘"
		}
	}
	switch choice {
	case app.ModShift:
		return "Shift+"
	case app.ModAlt:
		return "Alt+"
	default:
		return "Ctrl+"
	}
}

func cardAccessibilityLabel(lang i18n.Lang, item domain.ClipCardSummary) string {
	return cardHeaderNameLocalized(lang, item) + ", " + formatCardFooterLocalized(lang, item)
}

// cardHeaderTitleLocalized names a clip outside the card strip, where the
// source app is shown on its own.
func cardHeaderTitleLocalized(lang i18n.Lang, item domain.ClipCardSummary) string {
	if title := strings.TrimSpace(item.CustomTitle); title != "" {
		return title
	}
	return cardKindLabelLocalized(lang, item.Kind)
}

// cardHeaderNameLocalized names a card: its own title, else the app it
// came from, else what kind of clip it is.
func cardHeaderNameLocalized(lang i18n.Lang, item domain.ClipCardSummary) string {
	if title := strings.TrimSpace(item.CustomTitle); title != "" {
		return title
	}
	if item.Kind != domain.KindColor && item.SourceApp != nil {
		if name := strings.TrimSpace(item.SourceApp.DisplayName); name != "" {
			return name
		}
	}
	return cardKindLabelLocalized(lang, item.Kind)
}

func cardKindLabel(kind domain.ClipKind) string {
	return cardKindLabelLocalized(i18n.LangEn, kind)
}

func cardKindLabelLocalized(lang i18n.Lang, kind domain.ClipKind) string {
	switch kind {
	case domain.KindText:
		return i18n.T(lang, i18n.KeyKindText)
	case domain.KindRichText:
		return i18n.T(lang, i18n.KeyKindRichText)
	case domain.KindLink:
		return i18n.T(lang, i18n.KeyKindLink)
	case domain.KindImage:
		return i18n.T(lang, i18n.KeyKindImage)
	case domain.KindFile:
		return i18n.T(lang, i18n.KeyKindFile)
	case domain.KindColor:
		return i18n.T(lang, i18n.KeyKindColor)
	default:
		return i18n.T(lang, i18n.KeyKindClip)
	}
}

func headerAccentHex(item domain.ClipCardSummary) domain.ColorHex {
	if item.SourceApp != nil {
		if parsed, err := domain.ParseColorHex(string(item.SourceApp.AccentHex)); err == nil {
			return parsed
		}
	}
	switch item.Kind {
	case domain.KindText:
		return "#475569"
	case domain.KindRichText:
		return "#7C3AED"
	case domain.KindLink:
		return "#2563EB"
	case domain.KindImage:
		return "#059669"
	case domain.KindFile:
		return "#D97706"
	case domain.KindColor:
		if item.Metadata.Color != nil {
			if normalized, ok := normalizeHex6(item.Metadata.Color.Hex); ok {
				return normalized
			}
		}
		return "#DB2777"
	default:
		return app.DefaultAccentHex
	}
}

func normalizeHex6(raw string) (domain.ColorHex, bool) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) == 9 && trimmed[0] == '#' {
		trimmed = trimmed[:7]
	}
	parsed, err := domain.ParseColorHex(trimmed)
	if err != nil {
		return "", false
	}
	return parsed, true
}

func cardPreviewText(item domain.ClipCardSummary) string {
	s := strings.TrimSpace(item.PreviewText)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\t", "  ")
	return s
}

func formatRelativeTime(timestampMs int64, nowMs int64) string {
	return formatRelativeTimeLocalized(i18n.LangEn, timestampMs, nowMs)
}

func formatRelativeTimeLocalized(lang i18n.Lang, timestampMs int64, nowMs int64) string {
	if timestampMs <= 0 {
		return i18n.T(lang, i18n.KeyTimeJustNow)
	}
	diffMs := nowMs - timestampMs
	if diffMs < int64(time.Minute/time.Millisecond) {
		return i18n.T(lang, i18n.KeyTimeJustNow)
	}
	diff := time.Duration(diffMs) * time.Millisecond
	switch {
	case diff < time.Hour:
		return i18n.Tf(lang, i18n.KeyTimeMinutesAgo, int(diff/time.Minute))
	case diff < 24*time.Hour:
		return i18n.Tf(lang, i18n.KeyTimeHoursAgo, int(diff/time.Hour))
	default:
		days := int(diff / (24 * time.Hour))
		return i18n.Tf(lang, i18n.KeyTimeDaysAgo, days)
	}
}

func formatByteSize(bytes int64) string {
	if bytes <= 0 {
		return "0 B"
	}
	const (
		kb = 1024.0
		mb = kb * 1024.0
		gb = mb * 1024.0
	)
	f := float64(bytes)
	switch {
	case bytes < 1024:
		return fmt.Sprintf("%d B", bytes)
	case f < mb:
		return trimDecimalFormat(f/kb, "KB")
	case f < gb:
		return trimDecimalFormat(f/mb, "MB")
	default:
		return trimDecimalFormat(f/gb, "GB")
	}
}

func trimDecimalFormat(val float64, unit string) string {
	if val >= 100 {
		return fmt.Sprintf("%.0f %s", val, unit)
	}
	s := fmt.Sprintf("%.1f", val)
	s = strings.TrimSuffix(s, ".0")
	return s + " " + unit
}

func formatCardFooter(item domain.ClipCardSummary) string {
	return formatCardFooterLocalized(i18n.LangEn, item)
}

func formatCardFooterLocalized(lang i18n.Lang, item domain.ClipCardSummary) string {
	switch item.Kind {
	case domain.KindText:
		count := utf8.RuneCountInString(item.PreviewText)
		if item.Metadata.Text != nil && item.Metadata.Text.CharCount > 0 {
			count = item.Metadata.Text.CharCount
		}
		if count == 1 {
			return i18n.T(lang, i18n.KeyCardCharSingular)
		}
		return i18n.Tf(lang, i18n.KeyCardCharPlural, count)

	case domain.KindRichText:
		count := utf8.RuneCountInString(item.PreviewText)
		if item.Metadata.RichText != nil && item.Metadata.RichText.CharCount > 0 {
			count = item.Metadata.RichText.CharCount
		}
		if count == 1 {
			return i18n.T(lang, i18n.KeyCardCharSingular)
		}
		return i18n.Tf(lang, i18n.KeyCardCharPlural, count)

	case domain.KindImage:
		if meta := item.Metadata.Image; meta != nil {
			if meta.PixelWidth > 0 && meta.PixelHeight > 0 {
				return fmt.Sprintf("%d × %d", meta.PixelWidth, meta.PixelHeight)
			}
			if meta.ByteSize > 0 {
				return formatByteSize(int64(meta.ByteSize))
			}
			if strings.TrimSpace(meta.FormatLabel) != "" {
				return strings.ToUpper(strings.TrimSpace(meta.FormatLabel))
			}
		}
		return cardKindLabelLocalized(lang, domain.KindImage)

	case domain.KindFile:
		if meta := item.Metadata.File; meta != nil && len(meta.Paths) > 0 {
			n := len(meta.Paths)
			noun := i18n.T(lang, i18n.KeyCardFilePlural)
			if n == 1 {
				if meta.IsDirectory {
					noun = i18n.T(lang, i18n.KeyCardFolderSingular)
				} else {
					noun = i18n.T(lang, i18n.KeyCardFileSingular)
				}
			}
			if meta.TotalBytes > 0 {
				return i18n.Tf(lang, i18n.KeyCardFileWithSize, n, noun, formatByteSize(meta.TotalBytes))
			}
			return i18n.Tf(lang, i18n.KeyCardFileCountOnly, n, noun)
		}
		return cardKindLabelLocalized(lang, domain.KindFile)

	case domain.KindLink:
		if meta := item.Metadata.Link; meta != nil {
			if host := strings.TrimSpace(meta.Host); host != "" {
				return host
			}
			if raw := strings.TrimSpace(meta.URL); raw != "" {
				return raw
			}
		}
		return cardKindLabelLocalized(lang, domain.KindLink)

	case domain.KindColor:
		if meta := item.Metadata.Color; meta != nil {
			r := colorChannelByte(meta.Red)
			g := colorChannelByte(meta.Green)
			b := colorChannelByte(meta.Blue)
			if meta.Alpha > 0 && meta.Alpha < 0.999 {
				return fmt.Sprintf("RGBA(%d, %d, %d, %.2f)", r, g, b, meta.Alpha)
			}
			return fmt.Sprintf("RGB(%d, %d, %d)", r, g, b)
		}
		return cardKindLabelLocalized(lang, domain.KindColor)

	default:
		return cardKindLabelLocalized(lang, item.Kind)
	}
}

func reorderClipItemIDs(all []domain.ClipItemID, draggedID domain.ClipItemID, targetID domain.ClipItemID) []domain.ClipItemID {
	return reorderComparableIDs(all, draggedID, targetID)
}

func colorChannelByte(v float64) int {
	n := int(math.Round(v * 255.0))
	if n < 0 {
		return 0
	}
	if n > 255 {
		return 255
	}
	return n
}

func buildDragData(store *storage.Store, files *app.FileAccess, item domain.ClipCardSummary) transfer.Data {
	switch item.Kind {
	case domain.KindFile:
		if item.Metadata.File != nil && len(item.Metadata.File.Paths) > 0 {
			if files != nil {
				// Ready by the time a drag can start.
				go files.Restore(context.Background(), item.ID)
			}
			if data, err := transfer.FileData(item.Metadata.File.Paths...); err == nil {
				return data
			}
			return transfer.TextData(strings.Join(item.Metadata.File.Paths, "\n"))
		}

	case domain.KindLink:
		if item.Metadata.Link != nil && strings.TrimSpace(item.Metadata.Link.URL) != "" {
			if data, err := transfer.URLData(item.Metadata.Link.URL); err == nil {
				return data
			}
			return transfer.TextData(item.Metadata.Link.URL)
		}

	case domain.KindColor:
		if item.Metadata.Color != nil && strings.TrimSpace(item.Metadata.Color.Hex) != "" {
			return transfer.TextData(item.Metadata.Color.Hex)
		}
		return transfer.TextData(item.PreviewText)

	case domain.KindImage:
		if store != nil {
			itemID := item.ID
			return transfer.New(transfer.NewItem(transfer.Lazy(transfer.PNG, func() ([]byte, error) {
				return loadImagePNGForDrag(store, itemID)
			})))
		}
		return transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, nil)))

	case domain.KindRichText:
		if store != nil {
			itemID := item.ID
			fallback := item.PreviewText
			return transfer.New(transfer.NewItem(
				transfer.Lazy(transfer.HTML, func() ([]byte, error) {
					return loadHTMLForDrag(store, itemID)
				}),
				transfer.Lazy(transfer.Text, func() ([]byte, error) {
					return loadPlainTextForDrag(store, itemID, fallback)
				}),
			))
		}
		return transfer.TextData(item.PreviewText)
	}

	if store != nil {
		itemID := item.ID
		fallback := item.PreviewText
		return transfer.New(transfer.NewItem(transfer.Lazy(transfer.Text, func() ([]byte, error) {
			return loadPlainTextForDrag(store, itemID, fallback)
		})))
	}
	return transfer.TextData(item.PreviewText)
}

func loadPlainTextForDrag(store *storage.Store, id domain.ClipItemID, fallback string) ([]byte, error) {
	full, err := store.GetClipItem(context.Background(), id)
	if err != nil {
		if fallback != "" {
			return []byte(fallback), nil
		}
		return nil, transfer.ErrFormat
	}
	if full.PlainText != "" {
		return []byte(full.PlainText), nil
	}
	if full.PreviewText != "" {
		return []byte(full.PreviewText), nil
	}
	return []byte(fallback), nil
}

func loadHTMLForDrag(store *storage.Store, id domain.ClipItemID) ([]byte, error) {
	full, err := store.GetClipItem(context.Background(), id)
	if err != nil {
		return nil, transfer.ErrFormat
	}
	for _, rep := range full.Representations {
		if strings.EqualFold(rep.Format, string(transfer.HTML)) {
			data, readErr := store.ReadRepresentationData(rep)
			if readErr == nil && len(data) > 0 {
				return data, nil
			}
		}
	}
	return nil, transfer.ErrFormat
}

func loadImagePNGForDrag(store *storage.Store, id domain.ClipItemID) ([]byte, error) {
	full, err := store.GetClipItem(context.Background(), id)
	if err != nil {
		return nil, transfer.ErrFormat
	}
	var fallbackRep *domain.Representation
	for i := range full.Representations {
		rep := &full.Representations[i]
		lower := strings.ToLower(rep.Format)
		if lower == "image/png" || lower == "public.png" {
			data, readErr := store.ReadRepresentationData(*rep)
			if readErr == nil && len(data) > 0 {
				return data, nil
			}
		}
		if fallbackRep == nil && strings.HasPrefix(lower, "image/") {
			fallbackRep = rep
		}
	}
	if fallbackRep != nil {
		data, readErr := store.ReadRepresentationData(*fallbackRep)
		if readErr == nil && len(data) > 0 {
			if bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G'}) {
				return data, nil
			}
			if decoded, _, decErr := image.Decode(bytes.NewReader(data)); decErr == nil {
				var buf bytes.Buffer
				if encErr := png.Encode(&buf, decoded); encErr == nil {
					return buf.Bytes(), nil
				}
			}
			return nil, transfer.ErrFormat
		}
	}
	return nil, transfer.ErrFormat
}
