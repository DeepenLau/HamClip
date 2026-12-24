package ui

import (
	"strings"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/storage"
	"github.com/DeepenLau/OpenPaste/internal/ui/i18n"
	mygoui "github.com/egoist/mygo/ui"
)

const (
	previewWidth        = 640
	previewHeight       = 320
	previewImageMaxSide = 960
)

type previewViewHooks struct {
	Modal    domain.ModalState
	Item     domain.ClipCardSummary
	Settings app.Settings
	Blobs    *storage.BlobStore
	Bitmaps  *BitmapCache
	OnAction func(domain.PanelAction)

	OnExtractText func(domain.ClipItemID)
}

func renderPreviewView(c *mygoui.Context, hooks previewViewHooks) {
	applyAppearanceTheme(c, hooks.Settings.Appearance)
	lang := resolveViewLang(c, hooks.Settings.Locale)
	theme := c.Theme()

	dispatch := func(action domain.PanelAction) {
		if hooks.OnAction != nil {
			hooks.OnAction(action)
		}
	}

	c.Root().Background(mygoui.Transparent)
	root := mygoui.Column(c).Key("preview-root").Fill()
	if !c.Vibrancy() {
		root.Background(theme.Background).Radius(12).Border(1, theme.Border)
	}

	if c.Shortcut(mygoui.Cmd|mygoui.Shift, mygoui.KeyL) && !c.ShortcutRepeated() {
		dispatch(domain.ActionLockNow{})
	}

	editing := hooks.Modal.Kind == domain.ModalEditing
	var editArea mygoui.Element

	root.Children(func() {
		renderPreviewHeader(c, lang, hooks, dispatch)
		mygoui.Box(c).FillWidth().Height(1).Shrink(0).Background(theme.Border.Alpha(0.55))
		editArea = renderPreviewBody(c, lang, hooks, dispatch)
		mygoui.Box(c).FillWidth().Height(1).Shrink(0).Background(theme.Border.Alpha(0.55))
		renderPreviewFooter(c, lang, hooks)
	})

	if editing {
		// Claim both keys even mid-composition, so the input method keeps
		// them and the flyout does not close itself on Escape.
		composing := editArea.Composing()
		if c.Shortcut(mygoui.Cmd, mygoui.KeyEnter) && !c.ShortcutRepeated() && !composing {
			dispatch(domain.ActionConfirmModal{})
		}
		if c.Shortcut(0, mygoui.KeyEscape) && !c.ShortcutRepeated() && !composing {
			dispatch(domain.ActionEscape{})
		}
		return
	}

	if c.FocusTakesText() {
		return
	}
	if c.Shortcut(0, mygoui.KeyEscape) || c.Shortcut(0, mygoui.KeySpace) {
		if !c.ShortcutRepeated() {
			dispatch(domain.ActionEscape{})
		}
	}
	if c.Shortcut(mygoui.Cmd, mygoui.KeyE) && !c.ShortcutRepeated() {
		dispatch(domain.ActionBeginEdit{})
	}
	if c.Shortcut(0, mygoui.KeyEnter) && !c.ShortcutRepeated() {
		dispatch(domain.ActionEscape{})
		dispatch(domain.ActionPasteSelected{})
	}
	if c.Shortcut(0, mygoui.KeyLeft) {
		dispatch(domain.ActionStepPreview{Delta: -1})
	}
	if c.Shortcut(0, mygoui.KeyRight) {
		dispatch(domain.ActionStepPreview{Delta: 1})
	}
}

func renderPreviewHeader(
	c *mygoui.Context,
	lang i18n.Lang,
	hooks previewViewHooks,
	dispatch func(domain.PanelAction),
) {
	theme := c.Theme()
	editing := hooks.Modal.Kind == domain.ModalEditing

	mygoui.Row(c).
		Key("preview-header").
		FillWidth().
		Shrink(0).
		Padding(8, 12).
		Gap(8).
		AlignItems(mygoui.Center).
		Children(func() {
			closeBtn := mygoui.ButtonBase(c).
				Key("preview-close").
				Size(20, 20).
				Radius(10).
				Shrink(0).
				Background(theme.TextMuted.Alpha(0.18)).
				Cursor(mygoui.CursorPointer).
				Label(i18n.T(lang, i18n.KeyPreviewClose)).
				Tooltip(i18n.T(lang, i18n.KeyPreviewClose)).
				Children(func() {
					mygoui.Text(c, "×").FontSize(13).TextColor(theme.TextMuted)
				})
			if closeBtn.Clicked() {
				dispatch(domain.ActionPreviewWindowClosed{})
			}

			mygoui.Text(c, cardHeaderTitleLocalized(lang, hooks.Item)).
				Grow(1).
				Shrink(1).
				FontSize(13).
				Bold().
				TextColor(theme.Text).
				SingleLine()

			if editing {
				if hooks.Item.Kind == domain.KindImage {
					for _, turn := range []struct {
						key   string
						label i18n.Key
						turns int
					}{
						{"preview-rotate-left", i18n.KeyPreviewRotateLeft, -1},
						{"preview-rotate-right", i18n.KeyPreviewRotateRight, 1},
					} {
						if mygoui.Button(c, i18n.T(lang, turn.label)).
							Key(turn.key).
							Height(24).
							Padding(0, 10).
							FontSize(12).
							Shrink(0).
							Clicked() {
							dispatch(domain.ActionRotateDraft{QuarterTurns: turn.turns})
						}
					}
				}
				if mygoui.Button(c, i18n.T(lang, i18n.KeyButtonCancel)).
					Key("preview-cancel").
					Height(24).
					Padding(0, 10).
					FontSize(12).
					Shrink(0).
					Clicked() {
					dispatch(domain.ActionEscape{})
				}
				if mygoui.PrimaryButton(c, i18n.T(lang, i18n.KeyButtonSave)).
					Key("preview-save").
					Height(24).
					Padding(0, 10).
					FontSize(12).
					Shrink(0).
					Clicked() {
					dispatch(domain.ActionConfirmModal{})
				}
				return
			}

			if hooks.Item.Kind == domain.KindImage && hooks.OnExtractText != nil {
				if mygoui.Button(c, i18n.T(lang, i18n.KeyCardMenuExtractText)).
					Key("preview-extract-text").
					Height(24).
					Padding(0, 12).
					FontSize(12).
					Shrink(0).
					Clicked() {
					hooks.OnExtractText(hooks.Item.ID)
				}
			}
			if hooks.Modal.CanEdit() {
				if mygoui.Button(c, i18n.T(lang, i18n.KeyPreviewEdit)).
					Key("preview-edit").
					Height(24).
					Padding(0, 12).
					FontSize(12).
					Shrink(0).
					Clicked() {
					dispatch(domain.ActionBeginEdit{})
				}
			}
		})
}

func renderPreviewBody(
	c *mygoui.Context,
	lang i18n.Lang,
	hooks previewViewHooks,
	dispatch func(domain.PanelAction),
) mygoui.Element {
	if hooks.Modal.Kind == domain.ModalEditing && hooks.Item.Kind != domain.KindImage {
		draft := hooks.Modal.DraftText
		var area mygoui.Element
		mygoui.Column(c).Grow(1).FillWidth().Padding(10, 12).Children(func() {
			area = mygoui.TextArea(c.Key("preview-editor"), &draft).
				AutoFocus().
				Grow(1).
				FillWidth()
		})
		if area.Changed() {
			dispatch(domain.ActionUpdateModalDraft{Text: draft})
		}
		return area
	}

	body := mygoui.Column(c).
		Key("preview-body").
		Grow(1).
		Shrink(1).
		FillWidth().
		Clip()

	body.Children(func() {
		switch hooks.Item.Kind {
		case domain.KindImage:
			renderPreviewImage(c, lang, hooks)
		case domain.KindFile:
			renderPreviewFiles(c, lang, hooks)
		default:
			renderPreviewText(c, lang, hooks)
		}
	})
	return mygoui.Element{}
}

func renderPreviewText(c *mygoui.Context, lang i18n.Lang, hooks previewViewHooks) {
	theme := c.Theme()
	if hooks.Modal.PreviewStatus != domain.PreviewReady {
		mygoui.Column(c).Fill().Center().Children(func() {
			mygoui.Text(c, previewPendingText(lang, hooks.Modal.PreviewStatus)).FontSize(12.5).TextColor(theme.TextMuted)
		})
		return
	}
	text := hooks.Modal.PreviewText
	if strings.TrimSpace(text) == "" {
		mygoui.Column(c).Fill().Center().Children(func() {
			mygoui.Text(c, i18n.T(lang, i18n.KeyPreviewEmpty)).FontSize(12.5).TextColor(theme.TextMuted)
		})
		return
	}
	mygoui.Scroll(c).Key("preview-scroll").Grow(1).FillWidth().Children(func() {
		mygoui.Column(c).FillWidth().Padding(10, 12).Selectable().Children(func() {
			mygoui.Text(c, text).
				FillWidth().
				FontSize(12.5).
				LineHeight(1.5).
				TextColor(theme.Text)
		})
	})
}

func previewPendingText(lang i18n.Lang, status domain.PreviewStatus) string {
	if status == domain.PreviewFailed {
		return i18n.T(lang, i18n.KeyPreviewFailed)
	}
	return i18n.T(lang, i18n.KeyPreviewLoading)
}

func renderPreviewImage(c *mygoui.Context, lang i18n.Lang, hooks previewViewHooks) {
	theme := c.Theme()
	item := hooks.Item

	var bmp *mygoui.Bitmap
	if hooks.Blobs != nil && hooks.Bitmaps != nil {
		if hooks.Modal.PreviewImagePath != "" {
			bmp = hooks.Bitmaps.Get(hooks.Modal.PreviewImagePath, previewImageMaxSide)
		}
		if bmp == nil && item.Metadata.Image != nil && item.Metadata.Image.ThumbHash != "" {
			bmp = hooks.Bitmaps.Get(hooks.Blobs.ThumbPath(item.Metadata.Image.ThumbHash), previewImageMaxSide)
		}
	}
	if bmp == nil {
		mygoui.Column(c).Fill().Center().Children(func() {
			mygoui.Text(c, i18n.T(lang, i18n.KeyPreviewEmpty)).FontSize(12.5).TextColor(theme.TextMuted)
		})
		return
	}
	mygoui.Box(c).Grow(1).FillWidth().Padding(10, 12).Clip().Children(func() {
		frame := mygoui.Box(c).Fill().Center()
		frame.Children(func() {
			img := mygoui.Image(c, bmp).Fill().Fit(mygoui.Contain)
			if turns := hooks.Modal.DraftTurns; turns != 0 {
				scale := float32(1)
				if turns%2 == 1 {
					// The frame's box, since the image's own is reported turned.
					w, h := bmp.Size()
					scale = sidewaysScale(frame.Bounds(), float32(w), float32(h))
				}
				img.Rotate(float32(turns)*90).Scale(scale, scale)
			}
		})
	})
}

// sidewaysScale is how much an image already fitted into box must be
// scaled to still fit once it lies on its side.
func sidewaysScale(box mygoui.Rect, w, h float32) float32 {
	if box.W <= 0 || box.H <= 0 || w <= 0 || h <= 0 {
		return 1
	}
	return min(box.W/h, box.H/w) / min(box.W/w, box.H/h)
}

func renderPreviewFiles(c *mygoui.Context, lang i18n.Lang, hooks previewViewHooks) {
	theme := c.Theme()
	meta := hooks.Item.Metadata.File
	if meta == nil || len(meta.Paths) == 0 {
		renderPreviewText(c, lang, hooks)
		return
	}
	mygoui.Scroll(c).Key("preview-scroll").Grow(1).FillWidth().Children(func() {
		mygoui.Column(c).FillWidth().Padding(10, 12).Gap(4).Selectable().Children(func() {
			for _, path := range meta.Paths {
				mygoui.Text(c, path).
					FillWidth().
					FontSize(12.5).
					LineHeight(1.45).
					TextColor(theme.Text)
			}
		})
	})
}

func renderPreviewFooter(c *mygoui.Context, lang i18n.Lang, hooks previewViewHooks) {
	theme := c.Theme()
	mygoui.Row(c).
		Key("preview-footer").
		FillWidth().
		Shrink(0).
		Padding(6, 12).
		Gap(10).
		AlignItems(mygoui.Center).
		Children(func() {
			mygoui.Text(c, previewFooterText(lang, hooks)).
				Grow(1).
				Shrink(1).
				FontSize(11).
				TextColor(theme.TextMuted).
				SingleLine()
			if hooks.Modal.Kind == domain.ModalEditing && hooks.Item.Kind == domain.KindRichText {
				mygoui.Text(c, i18n.T(lang, i18n.KeyPreviewRichHint)).
					Shrink(0).
					FontSize(11).
					TextColor(theme.Warning)
			}
		})
}

func previewFooterText(lang i18n.Lang, hooks previewViewHooks) string {
	switch hooks.Item.Kind {
	case domain.KindImage, domain.KindFile:
		return formatCardFooterLocalized(lang, hooks.Item)
	}
	text := hooks.Modal.PreviewText
	if hooks.Modal.Kind == domain.ModalEditing {
		text = hooks.Modal.DraftText
	} else if hooks.Modal.PreviewStatus != domain.PreviewReady {
		return ""
	}
	stats := domain.CountTextStats(text)
	return i18n.Tf(lang, i18n.KeyPreviewStats, stats.Chars, stats.Words, stats.Lines)
}
