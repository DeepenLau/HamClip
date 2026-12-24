package ui

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/storage"
	"github.com/DeepenLau/OpenPaste/internal/ui/i18n"
	mygoui "github.com/egoist/mygo/ui"
)

const (
	queueWindowWidth          = 300
	queueCornerRadius float32 = 22
	queueHeaderHeight float32 = 46
	queueRowHeight    float32 = 42
	queueFooterHeight float32 = 38
	queueThumbSide    float32 = 28
	queueMinRows              = 2
	queueMaxRows              = 8
)

func queueWindowHeight(entries int) int {
	rows := float32(max(queueMinRows, min(entries, queueMaxRows)))
	return int(queueHeaderHeight + rows*queueRowHeight + queueFooterHeight)
}

type pasteQueueHooks struct {
	GOOS     string
	Settings app.Settings
	Entries  []domain.QueuedClip
	Cards    map[domain.ClipItemID]domain.ClipCardSummary
	List     *mygoui.ListState
	Paused   bool
	CanPaste bool
	Blobs    *storage.BlobStore
	Bitmaps  *BitmapCache

	OnPaste   func(key int)
	OnRemove  func(key int)
	OnMove    func(rows []int, to int)
	OnAll     func()
	OnReverse func()
	OnClear   func()
	OnClose   func()
	OnGuide   func()
}

func queueMenuLabel(lang i18n.Lang, open bool) string {
	if open {
		return i18n.T(lang, i18n.KeyQueueClose)
	}
	return i18n.T(lang, i18n.KeyQueueOpen)
}

func renderPasteQueue(c *mygoui.Context, hooks pasteQueueHooks) {
	applyAppearanceTheme(c, hooks.Settings.Appearance)
	lang := resolveViewLang(c, hooks.Settings.Locale)
	dark := c.Theme().Dark
	c.Root().Radius(queueCornerRadius).Background(panelSlabColor(c, dark))

	mygoui.Column(c).Key("queue-root").Fill().Children(func() {
		renderQueueHeader(c, lang, hooks)
		if len(hooks.Entries) == 0 {
			_, muted := panelInk(dark)
			mygoui.Column(c).Key("queue-empty").Grow(1).FillWidth().Center().Padding(0, 24).Children(func() {
				mygoui.Text(c, i18n.T(lang, i18n.KeyQueueEmpty)).FontSize(13).TextColor(muted).TextAlign(mygoui.Center)
			})
		} else {
			renderQueueList(c, lang, hooks)
		}
		renderQueueFooter(c, lang, hooks)
	})
}

func renderQueueHeader(c *mygoui.Context, lang i18n.Lang, hooks pasteQueueHooks) {
	strong, muted := panelInk(c.Theme().Dark)
	button := func(key string, icon *mygoui.SVG, size float32, label string) mygoui.Element {
		btn := mygoui.ButtonBase(c).
			Key(key).
			Size(28, 28).
			Radius(14).
			Shrink(0).
			Center().
			Cursor(mygoui.CursorPointer).
			Label(label).
			Tooltip(label)
		if btn.Hovered() {
			btn.Background(panelHoverFill(c.Theme().Dark))
		}
		return btn.Children(func() { mygoui.Icon(c, icon).Size(size, size).TextColor(strong) })
	}

	mygoui.Row(c).
		Key("queue-header").
		FillWidth().
		Height(queueHeaderHeight).
		Shrink(0).
		Padding(0, 10, 0, 16).
		Gap(6).
		AlignItems(mygoui.Center).
		DragWindow().
		Children(func() {
			mygoui.Text(c, i18n.T(lang, i18n.KeyQueueTitle)).FontSize(14).FontWeight(600).TextColor(strong).SingleLine()
			if n := len(hooks.Entries); n > 0 {
				mygoui.Text(c, strconv.Itoa(n)).FontSize(13).TextColor(muted).SingleLine()
			}
			mygoui.Spacer(c)
			button("queue-more", moreIcon, 16, i18n.T(lang, i18n.KeyMoreOptions)).Menu(func(m *mygoui.Menu) {
				none := len(hooks.Entries) == 0
				all := i18n.T(lang, i18n.KeyQueuePasteAll) + "  " + tightShortcutText(domain.PasteAllShortcut(hooks.GOOS), hooks.GOOS)
				if m.Item(all).ID("queue-paste-all").Disabled(none).Chosen() {
					hooks.OnAll()
				}
				if m.Item(i18n.T(lang, i18n.KeyQueueReverse)).ID("queue-reverse").Disabled(len(hooks.Entries) < 2).Chosen() {
					hooks.OnReverse()
				}
				m.Separator()
				if m.Item(i18n.T(lang, i18n.KeyQueueClear)).ID("queue-clear").Disabled(none).Chosen() {
					hooks.OnClear()
				}
				if m.Item(i18n.T(lang, i18n.KeyQueueClose)).ID("queue-close").Chosen() {
					hooks.OnClose()
				}
			})
			if button("queue-close-btn", removeIcon, 10, i18n.T(lang, i18n.KeyQueueClose)).Clicked() {
				hooks.OnClose()
			}
		})
}

func renderQueueList(c *mygoui.Context, lang i18n.Lang, hooks pasteQueueHooks) {
	hooks.List.Key = func(i int) any { return hooks.Entries[i].Key }
	hooks.List.Reorder = hooks.OnMove
	hooks.List.MoveAnimation = &previewMove
	mygoui.List(c.Key("queue-list"), hooks.List, len(hooks.Entries), func(i int) {
		renderQueueRow(c, lang, hooks, i)
	}).Grow(1).FillWidth().Padding(0, 8)
}

func renderQueueRow(c *mygoui.Context, lang i18n.Lang, hooks pasteQueueHooks, index int) {
	entry := hooks.Entries[index]
	card, known := hooks.Cards[entry.ItemID]
	dark := c.Theme().Dark
	strong, _ := panelInk(dark)
	text := ""
	if known {
		text = queueRowText(lang, card)
	}

	row := mygoui.Row(c).
		FillWidth().
		Height(queueRowHeight).
		Padding(0, 6, 0, 8).
		Gap(9).
		Radius(12).
		AlignItems(mygoui.Center).
		Label(text)
	hovered := row.Hovered()
	switch {
	case index == 0:
		row.Background(panelActiveFill(dark))
	case hovered:
		row.Background(panelHoverFill(dark))
	}
	removed := false
	row.Children(func() {
		if !known {
			return
		}
		mygoui.Box(c).Size(queueThumbSide, queueThumbSide).Shrink(0).Center().Children(func() {
			renderQueueThumb(c, card, hooks)
		})
		label := mygoui.Text(c, text).Grow(1).Shrink(1).FontSize(13).TextColor(strong).SingleLine()
		if index == 0 {
			label.FontWeight(600)
		}
		if hovered {
			remove := mygoui.ButtonBase(c).
				Key("queue-remove").
				Size(22, 22).
				Radius(11).
				Shrink(0).
				Center().
				Cursor(mygoui.CursorPointer).
				Label(i18n.T(lang, i18n.KeyQueueRemove)).
				Children(func() { mygoui.Icon(c, removeIcon).Size(9, 9).TextColor(strong) })
			if remove.Hovered() {
				remove.Background(panelHoverFill(dark))
			}
			removed = remove.Clicked()
		}
	})
	row.ContextMenu(func(m *mygoui.Menu) {
		if m.Item(i18n.T(lang, i18n.KeyQueuePasteNow)).ID("queue-paste-now").Chosen() {
			hooks.OnPaste(entry.Key)
		}
		if m.Item(i18n.T(lang, i18n.KeyQueueRemove)).ID("queue-remove").Chosen() {
			hooks.OnRemove(entry.Key)
		}
	})
	if removed {
		hooks.OnRemove(entry.Key)
	} else if row.DoubleClicked() {
		hooks.OnPaste(entry.Key)
	}
}

// renderQueueThumb shows what the clip looks like, or else where it is from.
func renderQueueThumb(c *mygoui.Context, card domain.ClipCardSummary, hooks pasteQueueHooks) {
	picture := func(path string, side float32) bool {
		if path == "" || hooks.Bitmaps == nil {
			return false
		}
		bmp := hooks.Bitmaps.Get(path, cardAppIconMaxSide)
		if bmp == nil {
			return false
		}
		mygoui.Image(c, bmp).Size(side, side).Fit(mygoui.Cover).Radius(6).Clip()
		return true
	}
	switch card.Kind {
	case domain.KindImage:
		if meta := card.Metadata.Image; meta != nil && meta.ThumbHash != "" && hooks.Blobs != nil &&
			picture(hooks.Blobs.ThumbPath(meta.ThumbHash), queueThumbSide) {
			return
		}
	case domain.KindColor:
		if meta := card.Metadata.Color; meta != nil {
			if hex, ok := normalizeHex6(meta.Hex); ok {
				mygoui.Box(c).Size(20, 20).Radius(6).Background(mygoui.Hex(string(hex)))
				return
			}
		}
	}
	if card.SourceApp != nil && picture(card.SourceApp.IconPath, 20) {
		return
	}
	glyph := fileIcon
	if card.Metadata.File != nil && card.Metadata.File.IsDirectory {
		glyph = folderIcon
	}
	_, muted := panelInk(c.Theme().Dark)
	mygoui.Icon(c, glyph).Size(20, 20).TextColor(muted)
}

// queueRowText says in one line what a clip is.
func queueRowText(lang i18n.Lang, card domain.ClipCardSummary) string {
	if title := strings.TrimSpace(card.CustomTitle); title != "" {
		return title
	}
	kind := cardKindLabelLocalized(lang, card.Kind)
	switch card.Kind {
	case domain.KindImage:
		if about := formatCardFooterLocalized(lang, card); about != kind {
			return kind + " " + about
		}
		return kind
	case domain.KindFile:
		meta := card.Metadata.File
		if meta == nil || len(meta.Paths) == 0 {
			return kind
		}
		name := filepath.Base(meta.Paths[0])
		if len(meta.Paths) > 1 {
			name += " " + i18n.Tf(lang, i18n.KeyCardMoreFiles, len(meta.Paths)-1)
		}
		return name
	case domain.KindLink:
		if meta := card.Metadata.Link; meta != nil && strings.TrimSpace(meta.PageTitle) != "" {
			return strings.TrimSpace(meta.PageTitle)
		}
		return trimURLScheme(card.PreviewText)
	}
	if text := strings.Join(strings.Fields(card.PreviewText), " "); text != "" {
		return text
	}
	return kind
}

func renderQueueFooter(c *mygoui.Context, lang i18n.Lang, hooks pasteQueueHooks) {
	theme := c.Theme()
	_, muted := panelInk(theme.Dark)
	mygoui.Row(c).
		Key("queue-footer").
		FillWidth().
		Height(queueFooterHeight).
		Shrink(0).
		Padding(0, 10, 0, 16).
		Gap(8).
		AlignItems(mygoui.Center).
		Children(func() {
			hint := i18n.Tf(lang, i18n.KeyQueueHintPaste, tightShortcutText(domain.PasteShortcut, hooks.GOOS))
			switch {
			case !hooks.CanPaste:
				hint = i18n.T(lang, i18n.KeyQueueHintAccess)
			case hooks.Paused:
				hint = i18n.T(lang, i18n.KeyQueueHintPaused)
			}
			mygoui.Text(c, hint).Grow(1).Shrink(1).FontSize(12).TextColor(muted).SingleLine()
			if !hooks.CanPaste {
				grant := mygoui.PrimaryButton(c, i18n.T(lang, i18n.KeyGrantAccessibility)).
					Key("queue-grant").Height(24).Padding(0, 10).Radius(12).FontSize(12).Shrink(0)
				if grant.Clicked() {
					hooks.OnGuide()
				}
			}
		})
}
