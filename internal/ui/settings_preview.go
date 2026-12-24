package ui

import (
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/ui/i18n"
	"github.com/egoist/mygo/plugins/glass"
	mygoui "github.com/egoist/mygo/ui"
)

// clearState is how far the user is with clearing the history.
type clearState uint8

const (
	clearIdle clearState = iota
	clearAsking
	clearDone
)

// previewInput is all a preview scene depends on.
type previewInput struct {
	Settings app.Settings
	Focus    settingID
	Clear    clearState
	Lang     i18n.Lang
	GOOS     string
	// DataDir is the data folder as shown to the user.
	DataDir string
	// Ignored is the app last added to the ignored ones, nil for none.
	Ignored *appFace
}

// previewScene is what the preview shows and says for one setting.
type previewScene struct {
	Caption string

	TrayIcon        bool
	TrayHighlighted bool
	PlainText       bool
	PanelShown      bool
	// Tab is the chosen tab of the panel: 0 is the history.
	Tab   int
	Cards []previewCard
	// Ghost is a copy that comes from an app or a kind of content the
	// focused setting is about.
	Ghost       *previewGhost
	LinkPreview bool
	// Keys are the keys to press for what the preview shows.
	Keys     []string
	KeysNote string
	// SharedView marks the picture as what others see on a shared screen.
	SharedView bool
	SoundPulse bool
}

type previewCard struct {
	Shown bool
	// Slot is the shortcut that pastes the card.
	Slot string
}

type previewGhost struct {
	Face     appFace
	Body     string
	Recorded bool
}

// previewClip is one of the clips in the preview's history.
type previewClip struct {
	App    i18n.Key
	Tile   *mygoui.SVG
	Accent domain.ColorHex
	Age    i18n.Key
	Days   int
	Tab    int
}

// previewClips each outlive one more retention choice than the next.
var previewClips = []previewClip{
	{App: i18n.KeySettingsDemoAppChat, Tile: chatTile, Accent: "#d8485f", Age: i18n.KeySettingsDemoAge0, Days: 0, Tab: 1},
	{App: i18n.KeySettingsDemoAppBrowser, Tile: browserTile, Accent: "#1b88e6", Age: i18n.KeySettingsDemoAge1, Days: 3},
	{App: i18n.KeySettingsDemoAppImages, Tile: imagesTile, Accent: "#4a6fe0", Age: i18n.KeySettingsDemoAge2, Days: 12},
	{App: i18n.KeySettingsDemoAppColor, Tile: colorTile, Accent: "#7a56cf", Age: i18n.KeySettingsDemoAge3, Days: 60, Tab: 3},
	{App: i18n.KeySettingsDemoAppNotes, Tile: notesTile, Accent: "#d99a00", Age: i18n.KeySettingsDemoAge4, Days: 700},
}

var previewTabs = []i18n.Key{
	i18n.KeySettingsDemoTabHistory,
	i18n.KeySettingsDemoTabReplies,
	i18n.KeySettingsDemoTabCommands,
	i18n.KeySettingsDemoTabColors,
}

func buildPreviewScene(in previewInput) previewScene {
	s := in.Settings
	scene := previewScene{
		Caption:         previewCaption(in),
		TrayIcon:        s.ShowTrayIcon,
		TrayHighlighted: s.ShowTrayIcon && (in.Focus == settingTrayIcon || in.Focus == settingOpenAtLogin),
		PlainText:       s.AlwaysPastePlainText,
		PanelShown:      true,
		LinkPreview:     s.FetchLinkPreviews,
	}

	switch in.Focus {
	case settingSound:
		scene.SoundPulse = s.SoundEnabled
	case settingPasteDirectly, settingAlwaysPlain:
		scene.Keys = modifierlessKeycaps("Enter", in.GOOS)
	case settingToggleShortcut:
		scene.Keys = shortcutKeycaps(s.ToggleShortcut, in.GOOS)
	case settingReopen:
		scene.Keys = shortcutKeycaps(s.ToggleShortcut, in.GOOS)
		scene.KeysNote = i18n.T(in.Lang, i18n.KeySettingsDemoPressAgain)
		if s.ReopenBehavior == app.ReopenNextPinboard {
			scene.Tab = 1
		} else {
			scene.PanelShown = false
		}
	case settingPrevPinboard:
		scene.Keys = shortcutKeycaps(s.PrevPinboardShortcut, in.GOOS)
		scene.Tab = len(previewTabs) - 1
	case settingNextPinboard:
		scene.Keys = shortcutKeycaps(s.NextPinboardShortcut, in.GOOS)
		scene.Tab = 1
	case settingPlainModifier:
		scene.Keys = modifierKeycaps(s.PlainTextModifier, "Enter", in.GOOS)
		scene.PlainText = !s.AlwaysPastePlainText
	case settingQuickModifier:
		scene.Keys = modifierKeycaps(s.QuickPasteModifier, "1", in.GOOS)
	case settingPauseShortcut:
		if scene.Keys = shortcutKeycaps(s.PauseShortcut, in.GOOS); len(scene.Keys) > 0 {
			scene.KeysNote = i18n.T(in.Lang, i18n.KeySettingsDemoPaused)
		}
	case settingQueueShortcut:
		scene.Keys = shortcutKeycaps(s.PasteQueueShortcut, in.GOOS)
		scene.PanelShown = false
	case settingScreenSharing:
		scene.SharedView = true
		scene.PanelShown = s.ShowDuringScreenSharing
	case settingConfidential:
		scene.Ghost = &previewGhost{
			Face:     appFace{Name: i18n.T(in.Lang, i18n.KeySettingsDemoAppPasswords), Tile: passwordTile},
			Body:     "••••••••",
			Recorded: !s.IgnoreConfidential,
		}
	case settingTransient:
		scene.Ghost = &previewGhost{
			Face:     appFace{Name: i18n.T(in.Lang, i18n.KeySettingsDemoAppTool), Tile: toolTile},
			Body:     "tmp-8841",
			Recorded: !s.IgnoreTransient,
		}
	case settingIgnoredApps:
		if in.Ignored != nil {
			scene.Ghost = &previewGhost{Face: *in.Ignored, Body: i18n.T(in.Lang, i18n.KeySettingsDemoIgnoredText)}
		}
	}

	kept, bounded := s.Retention.Duration()
	cleared := in.Focus == settingClearHistory && in.Clear == clearDone
	slot := 0
	for _, clip := range previewClips {
		var card previewCard
		if scene.Tab > 0 {
			card.Shown = clip.Tab == scene.Tab
		} else {
			expired := bounded && time.Duration(clip.Days)*24*time.Hour > kept
			card.Shown = !expired && !cleared
		}
		if card.Shown {
			card.Slot = quickPasteSlotLabel(s.QuickPasteModifier, slot)
			slot++
		}
		scene.Cards = append(scene.Cards, card)
	}
	return scene
}

func previewCaption(in previewInput) string {
	s, mac := in.Settings, in.GOOS == "darwin"
	onOff := func(value bool, on, off i18n.Key) string {
		if value {
			return i18n.T(in.Lang, on)
		}
		return i18n.T(in.Lang, off)
	}
	enter := keycapText(modifierlessKeycaps("Enter", in.GOOS), in.GOOS)
	plainEnter := keycapText(modifierKeycaps(s.PlainTextModifier, "Enter", in.GOOS), in.GOOS)

	switch in.Focus {
	case settingOpenAtLogin:
		return onOff(s.OpenAtLogin, i18n.KeySettingsCapLoginOn, i18n.KeySettingsCapLoginOff)
	case settingTrayIcon:
		if mac {
			return onOff(s.ShowTrayIcon, i18n.KeySettingsCapMenuBarOn, i18n.KeySettingsCapMenuBarOff)
		}
		return onOff(s.ShowTrayIcon, i18n.KeySettingsCapTaskbarOn, i18n.KeySettingsCapTaskbarOff)
	case settingSound:
		return onOff(s.SoundEnabled, i18n.KeySettingsCapSoundOn, i18n.KeySettingsCapSoundOff)
	case settingPasteDirectly:
		if s.PasteDirectly {
			return i18n.Tf(in.Lang, i18n.KeySettingsCapDirectOn, enter)
		}
		return i18n.Tf(in.Lang, i18n.KeySettingsCapDirectOff, enter, shortcutText(domain.PasteShortcut, in.GOOS))
	case settingAlwaysPlain:
		if s.AlwaysPastePlainText {
			return i18n.Tf(in.Lang, i18n.KeySettingsCapPlainOn, enter, modifierKeycaps(s.PlainTextModifier, "Enter", in.GOOS)[0])
		}
		return i18n.Tf(in.Lang, i18n.KeySettingsCapPlainOff, enter)
	case settingAppearance:
		switch s.Appearance {
		case app.AppearanceLight:
			return i18n.T(in.Lang, i18n.KeySettingsCapLookLight)
		case app.AppearanceDark:
			return i18n.T(in.Lang, i18n.KeySettingsCapLookDark)
		}
		return i18n.T(in.Lang, i18n.KeySettingsCapLookSystem)
	case settingLanguage:
		return i18n.T(in.Lang, i18n.KeySettingsCapLanguage)
	case settingToggleShortcut:
		return i18n.T(in.Lang, i18n.KeySettingsCapToggle)
	case settingReopen:
		return onOff(s.ReopenBehavior == app.ReopenNextPinboard, i18n.KeySettingsCapReopenNext, i18n.KeySettingsCapReopenClose)
	case settingPrevPinboard:
		return i18n.T(in.Lang, i18n.KeySettingsCapPrevPinboard)
	case settingNextPinboard:
		return i18n.T(in.Lang, i18n.KeySettingsCapNextPinboard)
	case settingPlainModifier:
		if s.AlwaysPastePlainText {
			return i18n.Tf(in.Lang, i18n.KeySettingsCapPlainModInverted, plainEnter)
		}
		return i18n.Tf(in.Lang, i18n.KeySettingsCapPlainMod, plainEnter)
	case settingQuickModifier:
		return i18n.Tf(in.Lang, i18n.KeySettingsCapQuickMod, modifierKeycaps(s.QuickPasteModifier, "1", in.GOOS)[0])
	case settingPauseShortcut:
		return onOff(s.PauseShortcut != "", i18n.KeySettingsCapPauseSet, i18n.KeySettingsCapPauseUnset)
	case settingQueueShortcut:
		return i18n.Tf(in.Lang, i18n.KeySettingsCapQueue, shortcutText(domain.PasteShortcut, in.GOOS))
	case settingScreenSharing:
		return onOff(s.ShowDuringScreenSharing, i18n.KeySettingsCapSharingOn, i18n.KeySettingsCapSharingOff)
	case settingConfidential:
		return onOff(s.IgnoreConfidential, i18n.KeySettingsCapConfidentialOn, i18n.KeySettingsCapConfidentialOff)
	case settingTransient:
		return onOff(s.IgnoreTransient, i18n.KeySettingsCapTransientOn, i18n.KeySettingsCapTransientOff)
	case settingLinkPreviews:
		return onOff(s.FetchLinkPreviews, i18n.KeySettingsCapLinksOn, i18n.KeySettingsCapLinksOff)
	case settingIgnoredApps:
		return onOff(len(s.IgnoredApps) > 0, i18n.KeySettingsCapAppsSome, i18n.KeySettingsCapAppsNone)
	case settingRetention:
		if s.Retention == app.RetentionForever {
			return i18n.T(in.Lang, i18n.KeySettingsCapKeepForever)
		}
		return i18n.Tf(in.Lang, i18n.KeySettingsCapKeep, retentionPeriod(s.Retention, in.Lang))
	case settingClearHistory:
		return onOff(in.Clear == clearDone, i18n.KeySettingsCapClearDone, i18n.KeySettingsCapClear)
	case settingDataFolder:
		return i18n.Tf(in.Lang, i18n.KeySettingsCapFolder, in.DataDir)
	case settingAutoUpdates:
		return onOff(s.AutoCheckUpdates, i18n.KeySettingsCapUpdatesOn, i18n.KeySettingsCapUpdatesOff)
	case settingVersion:
		return i18n.T(in.Lang, i18n.KeySettingsCapVersion)
	case settingGuide:
		return i18n.T(in.Lang, i18n.KeySettingsCapGuide)
	}
	return i18n.T(in.Lang, i18n.KeySettingsCapIdle)
}

func modifierlessKeycaps(key, goos string) []string {
	return domain.Accelerator{Key: key}.Keycaps(goos)
}

// homeRelativePath shortens a path in the user's home folder to start
// with ~.
func homeRelativePath(path string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	rest, ok := strings.CutPrefix(path, home+string(filepath.Separator))
	if !ok {
		return path
	}
	return "~" + string(filepath.Separator) + rest
}

const (
	settingsPreviewHeight float32 = 290
	previewPanelHeight    float32 = 170
	previewPanelInset     float32 = 6
	previewPanelRadius    float32 = 17
	previewCardSide       float32 = 118
	previewCardGap        float32 = 8
	previewCardRadius     float32 = 13
	previewHeaderHeight   float32 = 26
)

var (
	previewMove = mygoui.Animation{Duration: 380 * time.Millisecond}
	previewFade = mygoui.Animation{Duration: 250 * time.Millisecond, NonMotion: true}
)

type previewTabMatch struct{}

// renderPreview draws a scene. It decides nothing about it.
func renderPreview(c *mygoui.Context, scene previewScene, lang i18n.Lang, width float32) {
	dark := c.Theme().Dark
	mygoui.Box(c).
		Key("settings-preview").
		Size(width, settingsPreviewHeight).
		Shrink(0).
		Clip().
		IgnoreInput(true).
		AccessHidden(true).
		Children(func() {
			mygoui.Image(c, previewWallpaper).Absolute().Top(0).Left(0).Size(width, width*290/668)
			renderPreviewMenuBar(c, scene, lang, dark)
			renderPreviewDocument(c, scene, lang, dark)
			renderPreviewPanel(c, scene, lang, dark, width-2*previewPanelInset)
			renderPreviewKeys(c, scene, dark)
			renderPreviewSharedView(c, scene, lang)
		})
}

func renderPreviewMenuBar(c *mygoui.Context, scene previewScene, lang i18n.Lang, dark bool) {
	fill, ink := mygoui.Hex("#ffffff8f"), cardTextColor(false)
	if dark {
		fill, ink = mygoui.Hex("#0e1217a8"), cardTextColor(true)
	}
	mygoui.Row(c).
		Key("preview-menu-bar").
		Absolute().Top(0).Left(0).Right(0).
		Height(22).
		Padding(0, 10).
		Gap(7).
		Justify(mygoui.End).
		AlignItems(mygoui.Center).
		Background(fill).
		Children(func() {
			icon := mygoui.Box(c).Key("preview-tray-icon").Size(21, 19).Center().Radius(5)
			icon.Opacity(icon.AnimateTo("shown", unit(scene.TrayIcon), previewFade))
			glyphColor := ink
			if scene.TrayHighlighted {
				icon.Background(mygoui.Hex("#ffffffb8")).Shadow(0, 0, 0, 1, mygoui.Hex("#00000033"))
				glyphColor = cardTextColor(false)
			}
			icon.Children(func() {
				mygoui.Icon(c, previewAppIcon).Size(14, 14).TextColor(glyphColor)
			})
			mygoui.Text(c, i18n.T(lang, i18n.KeySettingsDemoClock)).FontSize(12).TextColor(ink).SingleLine()
		})
}

func renderPreviewDocument(c *mygoui.Context, scene previewScene, lang i18n.Lang, dark bool) {
	ink := cardTextColor(dark)
	strong := mygoui.Span{Text: i18n.T(lang, i18n.KeySettingsDemoDocStrong), Color: mygoui.Hex("#c02d5b"), Weight: 700}
	if dark {
		strong.Color = mygoui.Hex("#ff8fb0")
	}
	if scene.PlainText {
		strong.Color, strong.Weight = ink, 0
	}
	mygoui.Column(c).
		Key("preview-document").
		Absolute().Left(44).Top(34).
		Size(372, 200).
		Padding(14, 20).
		Gap(5).
		Radius(12).
		Background(cardSurfaceColor(c, false)).
		Shadow(0, 10, 30, 0, mygoui.RGBA(0, 0, 0, 0.24)).
		Children(func() {
			mygoui.Text(c, i18n.T(lang, i18n.KeySettingsDemoDocTitle)).FontSize(12).FixedLineHeight(20).TextColor(cardMutedColor(dark))
			mygoui.RichText(c,
				mygoui.Span{Text: i18n.T(lang, i18n.KeySettingsDemoDocBefore), Color: ink},
				strong,
				mygoui.Span{Text: i18n.T(lang, i18n.KeySettingsDemoDocAfter), Color: ink},
			).FontSize(16).FixedLineHeight(24)
		})
}

func renderPreviewPanel(c *mygoui.Context, scene previewScene, lang i18n.Lang, dark bool, width float32) {
	fill, rim := mygoui.Hex("#eef3f8b8"), mygoui.Hex("#ffffffd9")
	if dark {
		fill, rim = mygoui.Hex("#12161cd4"), mygoui.Hex("#ffffff38")
	}
	panel := mygoui.Box(c).
		Key("preview-panel").
		Absolute().Left(previewPanelInset).Bottom(previewPanelInset).
		Size(width, previewPanelHeight).
		Radius(previewPanelRadius).
		Clip()
	hidden := panel.AnimateTo("hidden", unit(!scene.PanelShown), previewMove)
	if hidden >= 1 {
		return
	}
	panel.Translate(0, hidden*previewPanelHeight*1.1).Opacity(1-hidden).
		Shadow(0, 8, 28, 0, mygoui.RGBA(0, 0, 0, 0.3)).
		Material(glass.Blur{Radius: 18})
	panel.Children(func() {
		mygoui.Column(c).Fill().Radius(previewPanelRadius).Background(fill).Border(0.5, rim).Children(func() {
			renderPreviewBar(c, scene, lang, dark)
			renderPreviewCards(c, scene, lang, dark)
		})
	})
}

func renderPreviewBar(c *mygoui.Context, scene previewScene, lang i18n.Lang, dark bool) {
	strong, muted := cardTextColor(dark), cardMutedColor(dark)
	capsule := mygoui.Hex("#ffffff9e")
	if dark {
		capsule = mygoui.Hex("#ffffff17")
	}
	mygoui.Row(c).FillWidth().Height(39).Shrink(0).Gap(7).Justify(mygoui.Center).AlignItems(mygoui.Center).Children(func() {
		mygoui.Row(c).Size(112, 26).Padding(0, 11).Radius(13).Background(capsule).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, i18n.T(lang, i18n.KeySettingsDemoSearch)).FontSize(12).TextColor(muted).SingleLine()
		})
		mygoui.Row(c).Height(26).Padding(3).Radius(13).Background(capsule).AlignItems(mygoui.Center).Children(func() {
			for i, tab := range previewTabs {
				mygoui.Row(c).Key("preview-tab-"+string(tab)).Height(20).Padding(0, 9).AlignItems(mygoui.Center).Children(func() {
					label := mygoui.Text(c, i18n.T(lang, tab)).FontSize(12).TextColor(strong).SingleLine()
					if i == scene.Tab {
						renderSlidingPill(c, previewTabMatch{}, 10, settingsColorsFor(dark).Drop)
						label.FontWeight(600)
					}
				})
			}
		})
	})
}

// renderSlidingPill fills the element around it, and slides there from the
// element that had the pill of the same match.
func renderSlidingPill(c *mygoui.Context, match any, radius float32, fill mygoui.Color) {
	mygoui.Box(c).
		Key("sliding-pill").
		Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Radius(radius).
		Background(fill).
		Shadow(0, 1, 3, 0, mygoui.RGBA(0, 0, 0, 0.15)).
		ZIndex(-1).
		IgnoreInput(true).
		Transition(mygoui.ElementTransition{Match: match, Animation: &tabPillSpring})
}

func renderPreviewCards(c *mygoui.Context, scene previewScene, lang i18n.Lang, dark bool) {
	mygoui.Row(c).Key("preview-cards").AlignItems(mygoui.Start).FillWidth().Height(120).Padding(0, 13).Children(func() {
		empty := scene.Ghost == nil
		renderPreviewSlot(c, "preview-ghost", scene.Ghost != nil, func() {
			if scene.Ghost != nil {
				renderPreviewGhost(c, *scene.Ghost, lang, dark)
			}
		})
		for i, card := range scene.Cards {
			clip := previewClips[i]
			empty = empty && !card.Shown
			renderPreviewSlot(c, "preview-clip-"+string(clip.App), card.Shown, func() {
				renderPreviewClip(c, clip, card, scene, lang, dark, i == 0)
			})
		}
		if empty {
			mygoui.Row(c).Key("preview-empty").Absolute().Top(0).Left(0).Right(0).Height(98).Center().Children(func() {
				mygoui.Text(c, i18n.T(lang, i18n.KeySettingsDemoNoHistory)).FontSize(14).TextColor(cardTextColor(dark))
			})
		}
	})
}

// renderPreviewSlot makes room for a card, or closes it.
func renderPreviewSlot(c *mygoui.Context, key string, shown bool, card func()) {
	slot := mygoui.Box(c).Key(key).Shrink(0)
	open := slot.AnimateTo("open", unit(shown), previewMove)
	slot.Width(open * (previewCardSide + previewCardGap))
	if open <= 0 {
		return
	}
	slot.Opacity(open).Scale(0.7+0.3*open, 0.7+0.3*open).Children(card)
}

func renderPreviewClip(c *mygoui.Context, clip previewClip, card previewCard, scene previewScene, lang i18n.Lang, dark, selected bool) {
	tones := cardToneSet(clip.Accent, dark)
	box := previewCardBox(c, "card").Background(cardSurfaceColor(c, false))
	if selected {
		pulse := box.AnimateTo("sound", unit(scene.SoundPulse), mygoui.Animation{Duration: 700 * time.Millisecond})
		if scene.SoundPulse && pulse < 1 {
			box.Shadow(0, 0, 0, 2.5+20*pulse, settingsColorsFor(dark).On.Alpha(0.7*(1-pulse)))
		}
		box.Shadow(0, 0, 0, 2.5, tones.Ring)
	} else {
		applyCardShadow(box)
	}
	box.Children(func() {
		renderPreviewCardHeader(c, appFace{Name: i18n.T(lang, clip.App), Tile: clip.Tile}, i18n.T(lang, clip.Age), tones.HeaderText, tones.HeaderFill)
		footer := renderPreviewClipBody(c, clip, scene, lang, dark)
		renderPreviewCardFooter(c, footer, card.Slot, dark)
	})
}

func renderPreviewClipBody(c *mygoui.Context, clip previewClip, scene previewScene, lang i18n.Lang, dark bool) (footer string) {
	body := mygoui.Column(c).FillWidth().Grow(1).Shrink(1).Clip()
	text := func(value string, size, line float32) {
		mygoui.Text(c, value).FontSize(size).FixedLineHeight(line).FontWeight(600).TextColor(cardTextColor(dark)).MaxLines(3)
	}
	switch clip.App {
	case i18n.KeySettingsDemoAppChat:
		value := i18n.T(lang, i18n.KeySettingsDemoChatText)
		body.Padding(2, 9, 0, 9).Children(func() { text(value, 14, 18) })
		return i18n.Tf(lang, i18n.KeySettingsDemoCharacters, utf8.RuneCountInString(value))

	case i18n.KeySettingsDemoAppBrowser:
		body.Padding(2, 4, 0, 4).Children(func() {
			picture := mygoui.Box(c).Key("picture").FillWidth().Radius(7).Clip()
			shown := picture.AnimateTo("shown", unit(scene.LinkPreview), previewMove)
			picture.Height(38 * shown).Opacity(shown).MarginBottom(3 * shown).Children(func() {
				mygoui.Image(c, previewCoast).Size(110, 38.7)
			})
			mygoui.Box(c).Padding(0, 5).Children(func() {
				if scene.LinkPreview {
					text(i18n.T(lang, i18n.KeySettingsDemoLinkTitle), 12.5, 15)
				} else {
					text("coast.example/walks", 12.5, 15)
				}
			})
		})
		return "coast.example"

	case i18n.KeySettingsDemoAppImages:
		body.Padding(0, 4).Children(func() {
			mygoui.Box(c).Size(110, 65).Radius(9).Clip().Children(func() {
				mygoui.Image(c, previewPicture).Size(110, 65)
			})
		})
		return "960 × 640"

	case i18n.KeySettingsDemoAppColor:
		body.Padding(0, 4).Children(func() {
			mygoui.Box(c).Size(110, 65).Radius(9).Center().Background(mygoui.Hex("#12B981")).Children(func() {
				mygoui.Text(c, "#12B981").FontSize(13).FontWeight(600).TextColor(mygoui.Hex("#06281c"))
			})
		})
		return "18, 185, 129"

	default:
		value := "5555-0142"
		body.Padding(2, 9, 0, 9).Children(func() { text(value, 14, 18) })
		return i18n.Tf(lang, i18n.KeySettingsDemoCharacters, utf8.RuneCountInString(value))
	}
}

func renderPreviewGhost(c *mygoui.Context, ghost previewGhost, lang i18n.Lang, dark bool) {
	ink, muted := cardTextColor(dark), cardMutedColor(dark)
	box := previewCardBox(c, "ghost")
	footer := i18n.T(lang, i18n.KeySettingsDemoNotRecorded)
	headerInk, headerFill := ink, mygoui.Transparent
	if ghost.Recorded {
		tones := cardToneSet("#6b7785", dark)
		headerInk, headerFill = tones.HeaderText, tones.HeaderFill
		footer = i18n.T(lang, i18n.KeySettingsDemoRecorded)
		box.Background(cardSurfaceColor(c, false))
		applyCardShadow(box)
	} else {
		box.Border(1.5, muted)
	}
	box.Children(func() {
		renderPreviewCardHeader(c, ghost.Face, "", headerInk, headerFill)
		mygoui.Column(c).FillWidth().Grow(1).Shrink(1).Padding(2, 9, 0, 9).Children(func() {
			mygoui.Text(c, ghost.Body).FontSize(14).FixedLineHeight(18).FontWeight(600).TextColor(ink).MaxLines(3)
		})
		renderPreviewCardFooter(c, footer, "", dark)
	})
}

func previewCardBox(c *mygoui.Context, key string) mygoui.Element {
	return mygoui.Column(c).
		Key(key).
		Absolute().Left(0).Top(0).
		Size(previewCardSide, previewCardSide).
		Radius(previewCardRadius).
		Clip()
}

func renderPreviewCardHeader(c *mygoui.Context, face appFace, age string, ink, fill mygoui.Color) {
	mygoui.Row(c).
		FillWidth().
		Height(previewHeaderHeight).
		Shrink(0).
		Padding(0, 8, 0, 7).
		Gap(5).
		AlignItems(mygoui.Center).
		LinearGradient(mygoui.LinearGradient{From: fill, To: fill.Alpha(0), Angle: 180}).
		Children(func() {
			face.render(c, 15)
			mygoui.Text(c, face.Name).Grow(1).Shrink(1).FontSize(12).FontWeight(500).TextColor(ink).SingleLine()
			if age != "" {
				mygoui.Text(c, age).Shrink(0).FontSize(12).TextColor(ink).SingleLine()
			}
		})
}

func renderPreviewCardFooter(c *mygoui.Context, note, slot string, dark bool) {
	muted := cardMutedColor(dark)
	mygoui.Row(c).FillWidth().Shrink(0).Padding(2, 7, 5, 7).Gap(4).AlignItems(mygoui.Center).Children(func() {
		mygoui.Text(c, note).Grow(1).Shrink(1).FontSize(12).FixedLineHeight(20).TextColor(muted).SingleLine()
		if slot != "" {
			mygoui.Text(c, slot).Shrink(0).FontSize(12).FixedLineHeight(20).TextColor(muted).SingleLine()
		}
	})
}

func renderPreviewKeys(c *mygoui.Context, scene previewScene, dark bool) {
	if len(scene.Keys) == 0 {
		return
	}
	colors := settingsColorsFor(dark)
	mygoui.Row(c).
		Key("preview-keys").
		Absolute().Right(18).Top(33).
		Padding(9, 11).
		Gap(6).
		Radius(16).
		AlignItems(mygoui.Center).
		Background(colors.Popover).
		Shadow(0, 8, 24, 0, mygoui.RGBA(0, 0, 0, 0.24)).
		Transition(mygoui.ElementTransition{Enter: &mygoui.Motion{Opacity: 0, Scale: 1}, Duration: 200 * time.Millisecond}).
		Children(func() {
			for _, keycap := range scene.Keys {
				renderKeycap(c, keycap, 17, 30, 8, colors)
			}
			if scene.KeysNote != "" {
				mygoui.Text(c, scene.KeysNote).FontSize(13).TextColor(cardTextColor(dark)).SingleLine()
			}
		})
}

func renderPreviewSharedView(c *mygoui.Context, scene previewScene, lang i18n.Lang) {
	frame := mygoui.Box(c).
		Key("preview-shared").
		Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Radius(settingsPageRadius, settingsPageRadius, 0, 0).
		Border(3, mygoui.Hex("#d5382c"))
	shown := frame.AnimateTo("shown", unit(scene.SharedView), previewFade)
	if shown <= 0 {
		frame.Border(0, mygoui.Transparent)
		return
	}
	frame.Opacity(shown).Children(func() {
		mygoui.Row(c).Absolute().Right(11).Top(31).Height(26).Padding(0, 12).Radius(13).AlignItems(mygoui.Center).Background(mygoui.Hex("#b3261e")).Children(func() {
			mygoui.Text(c, i18n.T(lang, i18n.KeySettingsDemoSharedView)).FontSize(13).FontWeight(600).TextColor(mygoui.Hex("#ffffff")).SingleLine()
		})
	})
}

func unit(on bool) float32 {
	if on {
		return 1
	}
	return 0
}
