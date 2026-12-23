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
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/storage"
	"github.com/DeepenLau/OpenPaste/internal/ui/i18n"
	"github.com/egoist/mygo/transfer"
	mygoui "github.com/egoist/mygo/ui"
)

const (
	cardWidth          float32 = 240
	cardCornerRadius   float32 = 12
	cardAppIconMaxSide         = 48
	cardThumbMaxSide           = 480
	cardFaviconMaxSide         = 32
	quickPasteSlots            = 9
)

type cardRenderOptions struct {
	Index            int
	Selected         bool
	Focused          bool
	ScrollIntoView   bool
	ReportBounds     bool
	NowMs            int64
	Lang             i18n.Lang
	Store            *storage.Store
	Blobs            *storage.BlobStore
	Bitmaps          *BitmapCache
	Pinboards        []domain.Pinboard
	ActivePinboardID *domain.PinboardID
	SelectedIDs      []domain.ClipItemID
	AllItemIDs       []domain.ClipItemID
	OnAction         func(domain.PanelAction)
	OnSelect         func(index int, toggleMod bool, rangeShift bool)
	OnActivate       func(index int)
	OnRename         func(index int, id domain.ClipItemID)
	OnBounds         func(id domain.ClipItemID, rect mygoui.Rect)
	PasteTarget      string
	PlainMod         mygoui.Modifiers
	AlwaysPlain      bool
	ShareServices    func([]domain.ClipItemID) []shareMenuEntry
}

func effectiveCardLang(lang i18n.Lang) i18n.Lang {
	if lang == "" {
		return i18n.LangEn
	}
	return lang
}

func renderClipCard(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	opts.Lang = effectiveCardLang(opts.Lang)
	theme := c.Theme()
	bgHex := headerAccentHex(item)
	fgHex := app.ReadableTextColorHex(bgHex)
	headerBG := mygoui.Hex(string(bgHex))
	headerFG := mygoui.Hex(string(fgHex))
	headerMuted := headerFG.Alpha(0.78)

	cardBG := theme.Surface
	if c.Vibrancy() {
		if theme.Dark {
			cardBG = mygoui.RGB(30, 32, 38)
		} else {
			cardBG = mygoui.RGB(255, 255, 255)
		}
	}

	borderWidth := float32(1)
	borderColor := theme.Border
	if opts.Focused {
		borderWidth = 2
		borderColor = theme.Accent
	} else if opts.Selected {
		borderWidth = 2
		borderColor = theme.Accent.Alpha(0.75)
	}

	card := mygoui.Column(c).
		Key("card-"+string(item.ID)).
		Width(cardWidth).
		Shrink(0).
		FillHeight().
		Radius(cardCornerRadius).
		Background(cardBG).
		Border(borderWidth, borderColor).
		Clip().
		Cursor(mygoui.CursorPointer).
		Drag(item.ID).
		DragData(buildDragData(opts.Store, item))

	if opts.ActivePinboardID != nil {
		if draggedID, over := mygoui.DragOver[domain.ClipItemID](card); over && draggedID != "" && draggedID != item.ID {
			card.Border(2, theme.Accent)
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

	if opts.Focused {
		card.Shadow(0, 6, 18, 0, theme.Accent.Alpha(0.24))
	} else {
		card.Shadow(0, 2, 8, 0, mygoui.RGBA(0, 0, 0, 0.12))
	}

	if opts.ScrollIntoView {
		card.ScrollIntoView()
	}

	if opts.ReportBounds && opts.OnBounds != nil {
		opts.OnBounds(item.ID, card.Bounds())
	}

	var titleClicked bool
	card.Children(func() {
		titleClicked = renderCardHeader(c, item, opts, headerBG, headerFG, headerMuted)
		renderCardBody(c, item, opts)
		renderCardFooter(c, item, opts.Lang)
	})

	card.ContextMenu(func(m *mygoui.Menu) {
		buildCardContextMenu(m, item, opts)
	})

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
	if opts.PasteTarget != "" {
		pasteLabel = i18n.Tf(lang, i18n.KeyCardMenuPasteTo, opts.PasteTarget)
	}
	if m.Item(pasteLabel).ID("paste").Shortcut(0, mygoui.KeyEnter).Chosen() {
		ensureSelected()
		dispatch(domain.ActionPasteSelected{PlainTextModifier: false})
	}
	pastePlain := m.Item(i18n.T(lang, i18n.KeyCardMenuPastePlain)).ID("paste-plain")
	if !opts.AlwaysPlain {
		// With "always paste as plain text" on, the modifier means the
		// opposite, so the item neither shows nor sends it.
		pastePlain.Shortcut(opts.PlainMod, mygoui.KeyEnter)
	}
	if pastePlain.Chosen() {
		ensureSelected()
		dispatch(domain.ActionPasteSelected{PlainTextModifier: !opts.AlwaysPlain})
	}
	if m.Item(i18n.T(lang, i18n.KeyCardMenuCopy)).ID("copy").Shortcut(mygoui.Cmd, mygoui.KeyC).Chosen() {
		ensureSelected()
		dispatch(domain.ActionCopySelected{})
	}

	m.Separator()
	if m.Item(i18n.T(lang, i18n.KeyCardMenuEdit)).ID("edit").Shortcut(mygoui.Cmd, mygoui.KeyE).Disabled(!item.Kind.Editable()).Chosen() {
		dispatch(domain.ActionSelectIndex{Index: opts.Index})
		dispatch(domain.ActionBeginPreview{ClipID: item.ID, Edit: true})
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
	if opts.ActivePinboardID != nil {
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
	headerBG mygoui.Color,
	headerFG mygoui.Color,
	headerMuted mygoui.Color,
) bool {
	header := mygoui.Row(c).
		FillWidth().
		Padding(9, 12).
		Gap(8).
		AlignItems(mygoui.Center).
		Background(headerBG)

	if item.SourceApp != nil && strings.TrimSpace(item.SourceApp.DisplayName) != "" {
		header.Tooltip(item.SourceApp.DisplayName)
	}

	var titleClicked bool
	header.Children(func() {
		mygoui.Column(c).Grow(1).Shrink(1).Gap(1).Children(func() {
			titleRow := mygoui.Row(c).
				Key("card-title-" + string(item.ID)).
				Cursor(mygoui.CursorPointer).
				Tooltip(i18n.T(opts.Lang, i18n.KeyCardClickToRename)).
				Children(func() {
					mygoui.Text(c, cardHeaderTitleLocalized(opts.Lang, item)).
						FontSize(13).
						Bold().
						TextColor(headerFG).
						SingleLine()
				})
			titleClicked = titleRow.Clicked()

			mygoui.Text(c, formatRelativeTimeLocalized(opts.Lang, item.UpdatedAtMs, opts.NowMs)).
				FontSize(11).
				TextColor(headerMuted).
				SingleLine()
		})

		mygoui.Row(c).AlignItems(mygoui.Center).Gap(6).Shrink(0).Children(func() {
			if item.SourceApp != nil && item.SourceApp.IconPath != "" && opts.Bitmaps != nil {
				if bmp := opts.Bitmaps.Get(item.SourceApp.IconPath, cardAppIconMaxSide); bmp != nil {
					mygoui.Image(c, bmp).
						Size(20, 20).
						Fit(mygoui.Contain).
						Radius(4).
						Clip()
				}
			}

			if opts.Index >= 0 && opts.Index < quickPasteSlots {
				mygoui.Box(c).
					Size(18, 18).
					Radius(5).
					Background(headerFG.Alpha(0.18)).
					Center().
					Children(func() {
						mygoui.Text(c, strconv.Itoa(opts.Index+1)).
							FontSize(10).
							Bold().
							TextColor(headerFG)
					})
			}
		})
	})
	return titleClicked
}

func renderCardBody(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	body := mygoui.Column(c).
		Grow(1).
		Shrink(1).
		FillWidth().
		Padding(10, 12).
		Gap(6).
		Clip()

	body.Children(func() {
		switch item.Kind {
		case domain.KindRichText:
			renderRichTextBody(c, item, opts.Lang)
		case domain.KindLink:
			renderLinkBody(c, item, opts)
		case domain.KindImage:
			renderImageBody(c, item, opts)
		case domain.KindFile:
			renderFileBody(c, item, opts.Lang)
		case domain.KindColor:
			renderColorBody(c, item)
		default:
			renderPlainTextBody(c, item, opts.Lang)
		}
	})
}

func renderPlainTextBody(c *mygoui.Context, item domain.ClipCardSummary, lang i18n.Lang) {
	theme := c.Theme()
	preview := cardPreviewText(item)
	if preview == "" {
		mygoui.Text(c, i18n.T(lang, i18n.KeyCardEmptyText)).FontSize(12).TextColor(theme.TextMuted)
		return
	}
	mygoui.Text(c, preview).
		FontSize(12.5).
		LineHeight(1.42).
		TextColor(theme.Text).
		MaxLines(8)
}

func renderRichTextBody(c *mygoui.Context, item domain.ClipCardSummary, lang i18n.Lang) {
	theme := c.Theme()
	formatLabel := "RICH"
	if item.Metadata.RichText != nil && strings.TrimSpace(item.Metadata.RichText.FormatLabel) != "" {
		formatLabel = strings.ToUpper(strings.TrimSpace(item.Metadata.RichText.FormatLabel))
	}

	mygoui.Row(c).AlignItems(mygoui.Center).Gap(6).Children(func() {
		mygoui.Box(c).
			Padding(2, 6).
			Radius(4).
			Background(theme.Accent.Alpha(0.14)).
			Children(func() {
				mygoui.Text(c, formatLabel).
					FontSize(10).
					Bold().
					TextColor(theme.Accent)
			})
	})

	preview := cardPreviewText(item)
	if preview == "" {
		mygoui.Text(c, i18n.T(lang, i18n.KeyCardFormattedContent)).FontSize(12).TextColor(theme.TextMuted)
		return
	}
	mygoui.Text(c, preview).
		FontSize(12.5).
		LineHeight(1.38).
		TextColor(theme.Text).
		MaxLines(6)
}

func renderLinkBody(c *mygoui.Context, item domain.ClipCardSummary, opts cardRenderOptions) {
	theme := c.Theme()
	link := item.Metadata.Link
	if link == nil {
		renderPlainTextBody(c, item, opts.Lang)
		return
	}

	var previewBmp *mygoui.Bitmap
	if link.PreviewImageHash != "" && opts.Blobs != nil && opts.Bitmaps != nil {
		previewBmp = opts.Bitmaps.Get(opts.Blobs.BlobPath(link.PreviewImageHash), cardThumbMaxSide)
	}
	if previewBmp != nil {
		mygoui.Image(c, previewBmp).
			FillWidth().
			Height(76).
			Fit(mygoui.Cover).
			Radius(6).
			Clip()
	}

	title := strings.TrimSpace(link.PageTitle)
	if title == "" {
		title = strings.TrimSpace(link.URL)
	}
	if title == "" {
		title = cardPreviewText(item)
	}

	var faviconBmp *mygoui.Bitmap
	if link.FaviconHash != "" && opts.Blobs != nil && opts.Bitmaps != nil {
		faviconBmp = opts.Bitmaps.Get(opts.Blobs.BlobPath(link.FaviconHash), cardFaviconMaxSide)
	}

	mygoui.Row(c).FillWidth().Gap(6).AlignItems(mygoui.Start).Children(func() {
		if faviconBmp != nil {
			mygoui.Image(c, faviconBmp).
				Size(16, 16).
				Fit(mygoui.Contain).
				Radius(3).
				Shrink(0).
				Clip()
		}
		maxLines := 3
		if previewBmp != nil {
			maxLines = 2
		}
		mygoui.Text(c, title).
			Grow(1).
			Shrink(1).
			FontSize(12.5).
			Bold().
			LineHeight(1.32).
			TextColor(theme.Text).
			MaxLines(maxLines)
	})

	sub := strings.TrimSpace(link.Host)
	if sub == "" {
		sub = strings.TrimSpace(link.URL)
	}
	if sub != "" && sub != title {
		mygoui.Text(c, sub).
			FontSize(11).
			TextColor(theme.TextMuted).
			SingleLine()
	}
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
			Center().
			Radius(6).
			Clip().
			Children(func() {
				mygoui.Image(c, bmp).
					Fill().
					Fit(mygoui.Contain)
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
		Radius(6).
		Background(theme.SurfaceHover.Alpha(0.6)).
		Children(func() {
			mygoui.Text(c, label).FontSize(13).Bold().TextColor(theme.TextMuted)
			if item.Metadata.Image != nil && item.Metadata.Image.PixelWidth > 0 && item.Metadata.Image.PixelHeight > 0 {
				dims := fmt.Sprintf("%d × %d", item.Metadata.Image.PixelWidth, item.Metadata.Image.PixelHeight)
				mygoui.Text(c, dims).FontSize(11).TextColor(theme.TextMuted)
			}
		})
}

func renderFileBody(c *mygoui.Context, item domain.ClipCardSummary, lang i18n.Lang) {
	theme := c.Theme()
	meta := item.Metadata.File
	if meta == nil || len(meta.Paths) == 0 {
		renderPlainTextBody(c, item, lang)
		return
	}

	primaryName := strings.TrimSpace(meta.PrimaryName)
	if primaryName == "" {
		primaryName = filepath.Base(meta.Paths[0])
	}

	badgeLabel := fileKindBadge(primaryName, meta.IsDirectory)
	badgeColor := theme.Accent
	if meta.IsDirectory {
		badgeColor = mygoui.Hex("#D97706")
	}

	mygoui.Row(c).AlignItems(mygoui.Center).Gap(6).Children(func() {
		mygoui.Box(c).
			Padding(3, 7).
			Radius(5).
			Background(badgeColor.Alpha(0.16)).
			Children(func() {
				mygoui.Text(c, badgeLabel).
					FontSize(10.5).
					Bold().
					TextColor(badgeColor)
			})

		if len(meta.Paths) > 1 {
			mygoui.Box(c).
				Padding(3, 7).
				Radius(5).
				Background(theme.SurfaceHover).
				Children(func() {
					mygoui.Text(c, i18n.Tf(lang, i18n.KeyCardMoreFiles, len(meta.Paths)-1)).
						FontSize(10.5).
						TextColor(theme.TextMuted)
				})
		}
	})

	mygoui.Text(c, primaryName).
		FontSize(13.5).
		Bold().
		LineHeight(1.3).
		TextColor(theme.Text).
		MaxLines(2)

	mygoui.Text(c, meta.Paths[0]).
		FontSize(11).
		TextColor(theme.TextMuted).
		MaxLines(2)
}

func renderColorBody(c *mygoui.Context, item domain.ClipCardSummary) {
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

	textColorHex := app.ReadableTextColorHex(swatchHex)

	mygoui.Column(c).
		Grow(1).
		FillWidth().
		Center().
		Radius(8).
		Background(mygoui.Hex(string(swatchHex))).
		Border(1, theme.Border.Alpha(0.6)).
		Children(func() {
			mygoui.Text(c, hexLabel).
				FontSize(16).
				Bold().
				TextColor(mygoui.Hex(string(textColorHex)))
		})
}

func renderCardFooter(c *mygoui.Context, item domain.ClipCardSummary, lang i18n.Lang) {
	theme := c.Theme()
	footerText := formatCardFooterLocalized(lang, item)
	mygoui.Row(c).
		FillWidth().
		Padding(6, 12, 8, 12).
		BorderWidth(1, 0, 0, 0).
		BorderColor(theme.Border.Alpha(0.55)).
		AlignItems(mygoui.Center).
		Children(func() {
			mygoui.Text(c, footerText).
				FontSize(11).
				TextColor(theme.TextMuted).
				SingleLine()
		})
}

func cardHeaderTitle(item domain.ClipCardSummary) string {
	return cardHeaderTitleLocalized(i18n.LangEn, item)
}

func cardHeaderTitleLocalized(lang i18n.Lang, item domain.ClipCardSummary) string {
	if title := strings.TrimSpace(item.CustomTitle); title != "" {
		return title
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
	return s
}

func fileKindBadge(primaryName string, isDir bool) string {
	if isDir {
		return "FOLDER"
	}
	ext := strings.TrimPrefix(strings.ToUpper(filepath.Ext(primaryName)), ".")
	if ext != "" && len(ext) <= 6 {
		return ext
	}
	return "FILE"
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

func buildDragData(store *storage.Store, item domain.ClipCardSummary) transfer.Data {
	switch item.Kind {
	case domain.KindFile:
		if item.Metadata.File != nil && len(item.Metadata.File.Paths) > 0 {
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
