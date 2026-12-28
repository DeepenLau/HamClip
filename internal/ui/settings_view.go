package ui

import (
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/DeepenLau/HamClip/internal/app"
	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/ui/i18n"
	mygoui "github.com/egoist/mygo/ui"
)

const (
	settingsWindowWidth  = 884
	settingsWindowHeight = 677

	settingsSidebarWidth float32 = 208
	settingsPageInset    float32 = 8
	settingsPageRadius   float32 = 19
	settingsPageWidth            = settingsWindowWidth - settingsSidebarWidth - settingsPageInset
	settingsRowHeight    float32 = 45
	// settingsTitleBarHeight is the strip of the sidebar that holds macOS's
	// window buttons and drags the window.
	settingsTitleBarHeight float32 = 56
)

// settingsHoverDwell is how long the pointer rests on a row before the
// preview turns to it, so that passing over rows does not flicker.
const settingsHoverDwell = 110 * time.Millisecond

type settingsViewState struct {
	Section int
	// Focus is the setting the preview shows.
	Focus settingID
	// Recording is the slot that takes the next key press.
	Recording shortcutSlot
	// PressedAway is set while the pointer presses something other than the
	// button that records. The release ends the recording: ending it on the
	// press would move what is pressed from under the pointer.
	PressedAway bool
	// Error says why a shortcut was refused.
	Error string
	Clear clearState
	// UndoAsking is set while undoing an import waits for a second click.
	UndoAsking bool

	AddingApp    bool
	AppQuery     string
	AppHighlight int
	AppList      mygoui.ListState

	// Hovered is the setting under the pointer since HoveredAt, and
	// Dwelled whether it has had the preview since.
	Hovered   settingID
	HoveredAt time.Time
	Dwelled   bool
	// KeyFocused is the setting that holds the keyboard focus.
	KeyFocused settingID

	UpdateChecking   bool
	UpdateInstalling bool
	// UpdateLoaded of UpdateSize bytes are downloaded. The size is 0 until
	// the download starts.
	UpdateLoaded, UpdateSize int64
	UpdateAvailableVersion   string
	// UpdateNotes is what the update says is new, shown while UpdateNotesOpen.
	UpdateNotes     string
	UpdateNotesOpen bool
	UpdateStatus    string
	UpdateError     string
}

// record moves the recorder to slot, slotNone to stop. onRecording hears of
// it only as recording begins and ends, so its calls always come in pairs.
func (st *settingsViewState) record(slot shortcutSlot, onRecording func(active bool)) {
	was, is := st.Recording != slotNone, slot != slotNone
	st.Recording, st.PressedAway = slot, false
	if was != is && onRecording != nil {
		onRecording(is)
	}
}

// reset leaves behind what belonged to the section or the visit before.
func (st *settingsViewState) reset(onRecording func(active bool)) {
	st.record(slotNone, onRecording)
	st.Focus, st.KeyFocused, st.Hovered = settingNone, settingNone, settingNone
	st.Error = ""
	st.Clear = clearIdle
	st.AddingApp = false
	st.UndoAsking = false
	st.UpdateNotesOpen = false
}

type settingsViewHooks struct {
	GOOS       string
	Version    string
	Settings   app.Settings
	DataDir    string
	SourceApps []domain.SourceApp
	// Installed is nil where the system's apps cannot be ignored by their
	// installed ID.
	Installed  *installedApps
	Bitmaps    *BitmapCache
	State      *settingsViewState
	ExtSection *SettingsSectionExtension
	Import     importHooks

	OnUpdateSettings func(mutate func(*app.Settings)) error
	OnApplyShortcut  func(slot shortcutSlot, acc string) error
	// OnRecording is told when the recorder starts and stops listening.
	OnRecording       func(active bool)
	OnClearHistory    func()
	OnOpenDataFolder  func()
	OnCheckForUpdates func()
	OnInstallUpdate   func()
	OnOpenOnboarding  func()
}

type settingsColors struct {
	Ink, Muted, SideMuted mygoui.Color
	Line                  mygoui.Color
	Well, WellStrong      mygoui.Color
	Drop, Edge            mygoui.Color
	On, OnBright, Off     mygoui.Color
	Bad, BadInk           mygoui.Color
	Popover               mygoui.Color
}

func settingsColorsFor(dark bool) settingsColors {
	colors := settingsColors{Ink: cardTextColor(dark), Muted: cardMutedColor(dark), Well: panelHoverFill(dark)}
	if dark {
		colors.SideMuted = mygoui.Hex("#bcc4ce")
		colors.Line = mygoui.Hex("#ffffff1a")
		colors.WellStrong = mygoui.Hex("#ffffff20")
		colors.Drop, colors.Edge = mygoui.Hex("#ffffff2e"), mygoui.Hex("#ffffff33")
		colors.On, colors.OnBright, colors.Off = mygoui.Hex("#2ea87c"), mygoui.Hex("#6fe0b5"), mygoui.Hex("#ffffff33")
		colors.Bad, colors.BadInk = mygoui.Hex("#ff9a92"), mygoui.Hex("#2a0805")
		colors.Popover = mygoui.Hex("#262a31")
		return colors
	}
	colors.SideMuted = mygoui.Hex("#38414b")
	colors.Line = mygoui.Hex("#0f131817")
	colors.WellStrong = mygoui.Hex("#0f131817")
	colors.Drop, colors.Edge = mygoui.Hex("#ffffff"), mygoui.Hex("#0000002e")
	colors.On, colors.OnBright, colors.Off = mygoui.Hex("#13875f"), mygoui.Hex("#35bd8c"), mygoui.Hex("#0f131838")
	colors.Bad, colors.BadInk = mygoui.Hex("#b3261e"), mygoui.Hex("#ffffff")
	colors.Popover = mygoui.Hex("#fbfcfd")
	return colors
}

func settingsSlabColor(c *mygoui.Context, dark bool) mygoui.Color {
	if c.Vibrancy() && !dark {
		return mygoui.Hex("#eef3f8c4")
	}
	return panelSlabColor(c, dark)
}

// settingsView is one frame of the settings window.
type settingsView struct {
	c        *mygoui.Context
	hooks    settingsViewHooks
	st       *settingsViewState
	settings app.Settings
	lang     i18n.Lang
	dark     bool
	colors   settingsColors

	// hovered and focused are the settings that the frame finds under the
	// pointer and with the keyboard focus.
	hovered settingID
	focused settingID
}

func renderSettingsView(c *mygoui.Context, hooks settingsViewHooks) {
	applyAppearanceTheme(c, hooks.Settings.Appearance)
	dark := c.Theme().Dark
	v := &settingsView{
		c: c, hooks: hooks, st: hooks.State, settings: hooks.Settings,
		lang: resolveViewLang(c, hooks.Settings.Locale), dark: dark, colors: settingsColorsFor(dark),
	}
	sections := v.sections()
	if v.st.Section < 0 {
		v.st.Section = 0
	} else if v.st.Section >= len(sections) {
		v.st.Section = len(sections) - 1
	}
	c.Root().Background(settingsSlabColor(c, dark))
	mygoui.Row(c).Key("settings-root").Fill().AlignItems(mygoui.Stretch).ObserveInput(v.watchPress).Children(func() {
		v.sidebar()
		v.page()
	})
	v.updateDialog()
}

func (v *settingsView) watchPress(ev mygoui.InputEvent) {
	switch {
	case ev.Kind == mygoui.InputPointerDown:
		v.st.PressedAway = v.st.Recording != slotNone
	case ev.Kind == mygoui.InputPointerUp && v.st.PressedAway:
		v.st.Error = ""
		v.stopRecording()
	}
}

func (v *settingsView) update(mutate func(*app.Settings)) {
	// The app logs an error and puts the old value back, which the row then
	// shows.
	_ = v.hooks.OnUpdateSettings(mutate)
	v.c.AnimationFrame()
}

type settingsTabMatch struct{}

// updates reports whether the app updates itself, which a store does for it.
func (v *settingsView) updates() bool { return v.hooks.OnCheckForUpdates != nil }

func settingsSectionIndex(id string, ext *SettingsSectionExtension) int {
	for i, s := range settingsSections {
		if s.Key == id {
			return i
		}
	}
	if ext != nil && ext.ID == id {
		return len(settingsSections)
	}
	return -1
}

func (v *settingsView) sections() []settingsSection {
	if v.hooks.ExtSection == nil || v.hooks.ExtSection.Render == nil {
		return settingsSections
	}
	icon := v.hooks.ExtSection.Icon
	if icon == nil {
		icon = slidersIcon
	}
	all := make([]settingsSection, 0, len(settingsSections)+1)
	all = append(all, settingsSections...)
	all = append(all, settingsSection{
		Key:  v.hooks.ExtSection.ID,
		Icon: icon,
	})
	return all
}

func (v *settingsView) isExternalSection(section settingsSection) bool {
	return v.hooks.ExtSection != nil && section.Key == v.hooks.ExtSection.ID
}

func (v *settingsView) sectionTitle(section settingsSection) string {
	if v.isExternalSection(section) {
		if v.hooks.ExtSection.Title != nil {
			return v.hooks.ExtSection.Title(string(v.lang))
		}
		return section.Key
	}
	if section.Title == i18n.KeySettingsTabData && !v.updates() {
		return i18n.T(v.lang, i18n.KeySettingsTabDataOnly)
	}
	return i18n.T(v.lang, section.Title)
}

func (v *settingsView) sectionState(section settingsSection) string {
	if v.isExternalSection(section) {
		if v.hooks.ExtSection.State != nil {
			return v.hooks.ExtSection.State(string(v.lang))
		}
		return ""
	}
	if section.State == nil {
		return ""
	}
	return section.State(v.settings, v.lang, v.hooks.GOOS)
}

func (v *settingsView) sidebar() {
	c := v.c
	top := settingsTitleBarHeight
	if v.hooks.GOOS != "darwin" {
		top = 14
	}
	sections := v.sections()
	mygoui.Column(c).Key("settings-sidebar").Width(settingsSidebarWidth).FillHeight().Shrink(0).Padding(top, 4, 14, 10).Children(func() {
		if v.hooks.GOOS == "darwin" {
			mygoui.Box(c).Key("settings-drag").Absolute().Top(0).Left(0).Right(0).Height(settingsTitleBarHeight).DragWindow()
		}
		tabs := mygoui.TabsBase(c, &v.st.Section, len(sections))
		tabs.List.Column().Vertical().Gap(3).FillWidth().Label(i18n.T(v.lang, i18n.KeySettingsTitle)).Children(func() {
			for i, section := range sections {
				v.sidebarTab(tabs.Tab(i), section, i == v.st.Section)
			}
		})
		if tabs.List.Changed() {
			v.st.reset(v.hooks.OnRecording)
			if v.st.Section >= 0 && v.st.Section < len(sections) && v.isExternalSection(sections[v.st.Section]) && v.hooks.ExtSection.OnOpen != nil {
				v.hooks.ExtSection.OnOpen()
			}
			c.AnimationFrame()
		}
	})
}

func (v *settingsView) sidebarTab(tab mygoui.Element, section settingsSection, active bool) {
	c := v.c
	title, state := v.sectionTitle(section), v.sectionState(section)
	tab.FillWidth().Height(54).Padding(0, 12, 0, 11).Gap(11).Radius(15).AlignItems(mygoui.Center).
		Label(title).Description(state).FocusRingColor(v.colors.On)
	if !active && tab.Hovered() {
		tab.Background(v.colors.Well)
	}
	tab.Children(func() {
		iconColor, weight := v.colors.SideMuted, 500
		if active {
			iconColor, weight = v.colors.Ink, 600
			renderSlidingPill(c, settingsTabMatch{}, 15, panelActiveFill(v.dark))
		}
		mygoui.Icon(c, section.Icon).Size(19, 19).Shrink(0).TextColor(iconColor)
		mygoui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
			mygoui.Text(c, title).FontSize(14).FixedLineHeight(19).FontWeight(weight).TextColor(v.colors.Ink).SingleLine()
			mygoui.Text(c, state).FontSize(12).FixedLineHeight(16).TextColor(v.colors.SideMuted).SingleLine()
		})
	})
}

func (v *settingsView) page() {
	c := v.c
	edge := mygoui.RGBA(0, 0, 0, 0.12)
	if v.dark {
		edge = mygoui.RGBA(1, 1, 1, 0.14)
	}
	sections := v.sections()
	section := sections[v.st.Section]
	mygoui.Column(c).Key("settings-page").Grow(1).Shrink(1).Margin(settingsPageInset, settingsPageInset, settingsPageInset, 0).
		Radius(settingsPageRadius).Clip().Background(cardSurfaceColor(c, false)).
		Shadow(0, 2, 10, 0, mygoui.RGBA(0, 0, 0, 0.08)).Shadow(0, 0, 0, 0.5, edge).
		Children(func() {
			if v.isExternalSection(section) {
				v.hooks.ExtSection.Render(c, string(v.lang), v.dark)
				return
			}
			scene := buildPreviewScene(v.previewInput())
			renderPreview(c, scene, v.lang, settingsPageWidth)
			v.caption(scene.Caption)

			mygoui.Scroll(c).Key("settings-rows-" + section.Key).Grow(1).Shrink(1).FillWidth().Scrollbars(false).
				Role(mygoui.RoleTabPanel).Label(v.sectionTitle(section)).
				Children(func() {
					mygoui.Column(c).FillWidth().Padding(5, 8).Children(func() {
						for _, row := range section.Rows {
							if row.ID == settingAutoUpdates && !v.updates() {
								continue
							}
							if row.ID == settingImport {
								v.importRows()
								continue
							}
							if row.ID == settingVersion && v.st.UpdateInstalling {
								v.installingRow(row)
								continue
							}
							v.row(row)
						}
					})
				})
			v.followFocus()
		})
}

func (v *settingsView) previewInput() previewInput {
	in := previewInput{
		Settings: v.settings, Focus: v.st.Focus, Clear: v.st.Clear,
		Lang: v.lang, GOOS: v.hooks.GOOS, DataDir: homeRelativePath(v.hooks.DataDir),
	}
	if n := len(v.settings.IgnoredApps); n > 0 {
		face := v.appFace(v.settings.IgnoredApps[n-1])
		in.Ignored = &face
	}
	return in
}

func (v *settingsView) caption(text string) {
	c, color, role := v.c, v.colors.Muted, mygoui.RoleStatus
	if v.st.Error != "" {
		text, color, role = v.st.Error, v.colors.Bad, mygoui.RoleAlert
	}
	mygoui.Row(c).Key("settings-caption").FillWidth().Height(40).Shrink(0).Padding(0, 24).Center().
		BorderWidth(0, 0, 1, 0).BorderColor(v.colors.Line).
		Children(func() {
			mygoui.Text(c, text).Role(role).FontSize(13).FixedLineHeight(17).TextColor(color).TextAlign(mygoui.Center).MaxLines(2)
		})
}

// holds reports whether the row controls the setting id: one row records
// both of the Pinboard shortcuts.
func (r settingsRow) holds(id settingID) bool {
	return r.ID == id || r.ID == settingNextPinboard && id == settingPrevPinboard
}

func (v *settingsView) row(row settingsRow) {
	c, title := v.c, settingsRowTitle(row, v.lang, v.hooks.GOOS)
	line := mygoui.Row(c).Key("setting-"+string(row.ID)).FillWidth().Shrink(0).MinHeight(settingsRowHeight).Padding(0, 14).Gap(14).Radius(12).
		Justify(mygoui.SpaceBetween).AlignItems(mygoui.Center)
	titleHeight := float32(20)
	if row.ID == settingIgnoredApps {
		line.MinHeight(2*settingsRowHeight).AlignItems(mygoui.Start).Padding(7, 14)
		titleHeight = 32
	}
	if row.holds(v.st.Focus) {
		line.Background(v.colors.Well)
	}
	line.Children(func() {
		mygoui.Text(c, title).Shrink(0).FontSize(14).FixedLineHeight(titleHeight).TextColor(v.colors.Ink).SingleLine()
		row.Control(v, row, title)
	})
	v.track(line, row.ID)
}

// track turns the preview to id once the user attends to e. An element
// inside another is tracked first and wins.
func (v *settingsView) track(e mygoui.Element, id settingID) {
	e.ObserveInput(func(ev mygoui.InputEvent) {
		if ev.Kind == mygoui.InputPointerDown {
			v.attend(id)
		}
	})
	if v.hovered == settingNone && e.Hovered() {
		v.hovered = id
	}
	if v.focused == settingNone && e.FocusWithin() {
		v.focused = id
	}
}

// attend is a press on a row, or the keyboard focus coming to it.
func (v *settingsView) attend(id settingID) {
	if id != v.st.Focus {
		v.st.Error = ""
	}
	v.show(id)
}

func (v *settingsView) show(id settingID) {
	if id == v.st.Focus {
		return
	}
	v.st.Focus = id
	if v.st.Clear == clearDone {
		v.st.Clear = clearIdle
	}
	v.c.AnimationFrame()
}

// followFocus moves the preview to where the frame found the keyboard
// focus, or to where the pointer has rested.
func (v *settingsView) followFocus() {
	st := v.st
	if v.focused != st.KeyFocused {
		st.KeyFocused = v.focused
		if v.focused != settingNone {
			v.attend(v.focused)
		}
	}
	if v.hovered != st.Hovered {
		st.Hovered, st.HoveredAt, st.Dwelled = v.hovered, v.c.Now(), false
	}
	if st.Recording != slotNone {
		st.Dwelled = true
	}
	if v.hovered == settingNone || st.Dwelled {
		return
	}
	if rest := settingsHoverDwell - v.c.Now().Sub(st.HoveredAt); rest > 0 {
		v.c.After(rest)
		return
	}
	st.Dwelled = true
	v.show(v.hovered)
}

func switchControl(field func(*app.Settings) *bool) func(*settingsView, settingsRow, string) {
	return func(v *settingsView, row settingsRow, title string) {
		c, on := v.c, *field(&v.settings)
		sw := mygoui.SwitchBase(c.Key("switch"), &on).Size(40, 24).Radius(12).Label(title).FocusRingColor(v.colors.On)
		if sw.Changed() {
			v.update(func(s *app.Settings) { *field(s) = on })
		}
		fill := v.colors.Off
		if on {
			fill = v.colors.On
		}
		sw.Background(sw.AnimateColor("fill", fill, mygoui.Animation{Duration: 180 * time.Millisecond}))
		sw.Children(func() {
			knob := mygoui.Box(c).Absolute().Top(2).Size(20, 20).Radius(10).Background(mygoui.Hex("#ffffff")).Shadow(0, 1, 3, 0, mygoui.RGBA(0, 0, 0, 0.27))
			knob.Left(2 + 16*knob.AnimateTo("on", unit(on), tabPillSpring))
		})
	}
}

type choicePillMatch struct{ Setting settingID }

func choiceControl[T ~string](choices []settingChoice, field func(*app.Settings) *T) func(*settingsView, settingsRow, string) {
	return choiceControlSet(
		choices,
		func(s app.Settings) T { return *field(&s) },
		func(s *app.Settings, v T) { *field(s) = v },
	)
}

func choiceControlSet[T ~string](choices []settingChoice, get func(app.Settings) T, set func(*app.Settings, T)) func(*settingsView, settingsRow, string) {
	return func(v *settingsView, row settingsRow, title string) {
		c := v.c
		current := string(get(v.settings))
		selected := slices.IndexFunc(choices, func(o settingChoice) bool { return o.Value == current })
		segments := mygoui.SegmentedBase(c.Key("choice"), &selected, len(choices))
		segments.Track.Height(32).Padding(3).Radius(16).Background(v.colors.Well).AlignItems(mygoui.Center).Label(title)
		clicked := -1
		segments.Track.Children(func() {
			for i, choice := range choices {
				text := choice.text(v.lang, v.hooks.GOOS)
				segment := segments.Segment(i).Height(26).Padding(0, 11).Radius(13).Label(i18n.Tf(v.lang, i18n.KeySettingsLabelled, title, text)).FocusRingColor(v.colors.On)
				if segment.Clicked() {
					clicked = i
				}
				color, weight := v.colors.Muted, 400
				if i == selected {
					color, weight = v.colors.Ink, 600
				} else if segment.Hovered() {
					color = v.colors.Ink
					segment.Background(v.colors.Well)
				}
				segment.Children(func() {
					if i == selected {
						renderSlidingPill(c, choicePillMatch{row.ID}, 13, v.colors.Drop)
					}
					mygoui.Text(c, text).FontSize(13).FontWeight(weight).TextColor(color).SingleLine()
				})
			}
		})
		if segments.Track.Changed() {
			v.update(func(s *app.Settings) { set(s, T(choices[selected].Value)) })
		} else if clicked >= 0 {
			chosen := T(choices[clicked].Value)
			before := v.settings.Clone()
			after := before.Clone()
			set(&after, chosen)
			if !reflect.DeepEqual(before, after) {
				v.update(func(s *app.Settings) { set(s, chosen) })
			}
		}
	}
}

func shortcutControl(slots ...shortcutSlot) func(*settingsView, settingsRow, string) {
	return func(v *settingsView, _ settingsRow, _ string) {
		mygoui.Row(v.c).Key("shortcuts").Shrink(0).Gap(14).MarginRight(-5).AlignItems(mygoui.Center).Children(func() {
			for _, slot := range slots {
				v.shortcutRecorder(slot)
			}
		})
	}
}

func (v *settingsView) shortcutRecorder(slot shortcutSlot) {
	c, spec := v.c, shortcutSlots[slot]
	name, current := i18n.T(v.lang, spec.Name), *spec.Field(&v.settings)
	keycaps := shortcutKeycaps(current, v.hooks.GOOS)
	recording := v.st.Recording == slot

	box := mygoui.Row(c).Key(string(spec.Setting)).Gap(2).AlignItems(mygoui.Center)
	box.Children(func() {
		if !recording && !slices.Equal(keycaps, shortcutKeycaps(spec.Default, v.hooks.GOOS)) {
			icon, size, action := undoIcon, float32(14), i18n.KeyButtonReset
			if spec.Default == "" {
				icon, size, action = removeIcon, 10, i18n.KeyButtonClear
			}
			if v.miniButton("reset", icon, size, 26, i18n.Tf(v.lang, i18n.KeySettingsLabelled, name, i18n.T(v.lang, action))).Clicked() {
				v.st.Error = ""
				v.assignShortcut(slot, spec.Default)
			}
		}

		text := i18n.T(v.lang, i18n.KeySettingsShortcutUnset)
		if recording {
			text = i18n.T(v.lang, i18n.KeySettingsShortcutRecording)
		} else if len(keycaps) > 0 {
			text = keycapText(keycaps, v.hooks.GOOS)
		}
		button := mygoui.ButtonBase(c).Key("keys").Height(32).Padding(0, 5).Radius(11).Gap(4).AlignItems(mygoui.Center).
			Label(i18n.Tf(v.lang, i18n.KeySettingsShortcutLabel, name, text)).FocusRingColor(v.colors.On)
		button.Children(func() {
			if recording || len(keycaps) == 0 {
				color := v.colors.Muted
				if recording {
					color = v.colors.Ink
				}
				mygoui.Text(c, text).FontSize(13).TextColor(color).Padding(0, 7).SingleLine()
				return
			}
			for i, keycap := range keycaps {
				renderKeycap(c.Key(i), keycap, 14, 26, 7, v.colors)
			}
		})

		if recording {
			button.Background(v.colors.WellStrong)
			button.HandleInput(func(ev mygoui.InputEvent) bool { return v.recordInput(slot, ev) })
			button.ObserveInput(func(ev mygoui.InputEvent) {
				if ev.Kind == mygoui.InputPointerDown {
					v.st.PressedAway = false
				}
			})
			if button.Clicked() || button.FocusLeft() && !v.st.PressedAway || !c.WindowActive() {
				v.st.Error = ""
				v.stopRecording()
			}
			return
		}
		if button.Hovered() {
			button.Background(v.colors.Well)
		}
		if button.Clicked() {
			v.st.Error = ""
			v.st.record(slot, v.hooks.OnRecording)
			button.Focus()
			c.AnimationFrame()
		}
	})
	v.track(box, spec.Setting)
}

func (v *settingsView) stopRecording() {
	v.st.record(slotNone, v.hooks.OnRecording)
	v.c.AnimationFrame()
}

var modifierCodes = []mygoui.KeyCode{
	mygoui.CodeControlLeft, mygoui.CodeControlRight, mygoui.CodeShiftLeft, mygoui.CodeShiftRight,
	mygoui.CodeAltLeft, mygoui.CodeAltRight, mygoui.CodeSuperLeft, mygoui.CodeSuperRight, mygoui.CodeCapsLock,
}

// recordInput takes the keyboard's input while slot records, whatever it
// is, so that no key does anything else.
func (v *settingsView) recordInput(slot shortcutSlot, ev mygoui.InputEvent) bool {
	switch ev.Kind {
	case mygoui.InputKeyDown:
	case mygoui.InputKeyUp, mygoui.InputText, mygoui.InputCompose, mygoui.InputCommand:
		return true
	default:
		return false
	}
	if v.st.Recording != slot || ev.Repeat || slices.Contains(modifierCodes, ev.Code) {
		return true
	}
	if ev.Key == mygoui.KeyEscape {
		v.st.Error = ""
		v.stopRecording()
		return true
	}
	acc, ok := acceleratorFromInput(ev)
	if !ok {
		v.st.Error = i18n.T(v.lang, i18n.KeySettingsShortcutBadKey)
		return true
	}
	if message := v.shortcutProblem(acc); message != "" {
		v.st.Error = message
		return true
	}
	v.assignShortcut(slot, acc.String())
	return true
}

func (v *settingsView) shortcutProblem(acc domain.Accelerator) string {
	goos := v.hooks.GOOS
	needed := domain.PrimaryAcceleratorMod(goos) | domain.AccelCtrl | domain.AccelAlt
	if acc.Mods&needed == 0 && !isFunctionKey(acc.Key) {
		separator := "、"
		if v.lang == i18n.LangEn {
			separator = ", "
		}
		caps := domain.Accelerator{Mods: needed}.Keycaps(goos)
		return i18n.Tf(v.lang, i18n.KeySettingsShortcutNeedsModifier, strings.Join(caps, separator))
	}
	if reservedShortcut(acc, goos) {
		return i18n.Tf(v.lang, i18n.KeySettingsShortcutReserved, keycapText(acc.Keycaps(goos), goos))
	}
	return ""
}

func isFunctionKey(key string) bool {
	return len(key) > 1 && key[0] == 'F' && key[1] >= '1' && key[1] <= '9'
}

// reservedShortcut reports the combinations that close, hide or quit the
// app in front. As a global shortcut one would take that from every app.
func reservedShortcut(acc domain.Accelerator, goos string) bool {
	if goos == "darwin" {
		return acc.Mods == domain.AccelSuper && slices.Contains([]string{"Q", "W", "H", "M"}, acc.Key)
	}
	return acc.Mods == domain.AccelAlt && acc.Key == "F4"
}

// assignShortcut gives slot the shortcut raw, empty for none. A shortcut
// that another slot holds is refused and leaves the recorder as it is.
func (v *settingsView) assignShortcut(slot shortcutSlot, raw string) {
	goos := v.hooks.GOOS
	if acc, err := domain.ParseAccelerator(raw, goos); err == nil {
		if other, taken := shortcutConflict(v.settings, slot, acc, goos); taken {
			v.st.Error = i18n.Tf(v.lang, i18n.KeySettingsShortcutConflict, keycapText(acc.Keycaps(goos), goos), i18n.T(v.lang, shortcutSlots[other].Name))
			return
		}
	}
	v.st.Error = ""
	v.stopRecording()
	if err := v.hooks.OnApplyShortcut(slot, raw); err != nil {
		v.st.Error = i18n.Tf(v.lang, i18n.KeySettingsShortcutFailed, shortcutText(raw, goos), err)
	}
}

func renderKeycap(c *mygoui.Context, text string, fontSize, height, radius float32, colors settingsColors) {
	mygoui.Box(c).Height(height).MinWidth(height).Padding(0, 7).Shrink(0).Center().Radius(radius).Background(colors.Drop).
		Shadow(0, 1.5, 0, 0, mygoui.RGBA(0, 0, 0, 0.16)).Shadow(0, 0, 0, 0.5, colors.Edge).
		Children(func() {
			mygoui.Text(c, text).FontSize(fontSize).FontWeight(500).TextColor(colors.Ink).SingleLine()
		})
}

func (v *settingsView) miniButton(key string, icon *mygoui.SVG, iconSize, size float32, label string) mygoui.Element {
	c := v.c
	button := mygoui.ButtonBase(c).Key(key).Size(size, size).Shrink(0).Center().Radius(size / 2).Label(label).Tooltip(label).FocusRingColor(v.colors.On)
	color := v.colors.Muted
	if button.Hovered() {
		color = v.colors.Ink
		button.Background(v.colors.WellStrong)
	}
	return button.Children(func() { mygoui.Icon(c, icon).Size(iconSize, iconSize).TextColor(color) })
}

type settingsButtonStyle uint8

const (
	buttonPlain settingsButtonStyle = iota
	buttonPrimary
	buttonDestructive
)

func (v *settingsView) button(key, label string, style settingsButtonStyle, disabled bool) mygoui.Element {
	c := v.c
	button := mygoui.ButtonBase(c).Key(key).Height(30).Padding(0, 14).Shrink(0).Center().Radius(15).Label(label).
		Disabled(disabled).DimDisabled(false).FocusRingColor(v.colors.On)
	fill, ink := v.colors.Well, v.colors.Ink
	switch {
	case disabled:
		ink = v.colors.Muted
	case style == buttonPrimary:
		fill, ink = v.colors.On, mygoui.Hex("#ffffff")
		if v.dark {
			ink = mygoui.Hex("#03150e")
		}
	case style == buttonDestructive:
		fill, ink = v.colors.Bad, v.colors.BadInk
	case button.Hovered():
		fill = v.colors.WellStrong
	}
	return button.Background(fill).Children(func() {
		mygoui.Text(c, label).FontSize(13).FontWeight(500).TextColor(ink).SingleLine()
	})
}

func buttonControl(label i18n.Key, action func(settingsViewHooks) func()) func(*settingsView, settingsRow, string) {
	return func(v *settingsView, _ settingsRow, _ string) {
		if v.button("button", i18n.T(v.lang, label), buttonPlain, false).Clicked() {
			action(v.hooks)()
		}
	}
}

func (v *settingsView) clearHistoryControl(_ settingsRow, _ string) {
	c, st := v.c, v.st
	next := st.Clear
	mygoui.Row(c).Key("clear").Shrink(0).Gap(6).Children(func() {
		switch st.Clear {
		case clearIdle:
			if v.button("ask", i18n.T(v.lang, i18n.KeySettingsClearHistoryAsk), buttonPlain, false).Clicked() {
				next = clearAsking
			}
		case clearAsking:
			// The keyboard focus was on the button these two replace.
			if v.button("cancel", i18n.T(v.lang, i18n.KeyButtonCancel), buttonPlain, false).AutoFocus().Clicked() {
				next = clearIdle
			}
			if v.button("confirm", i18n.T(v.lang, i18n.KeySettingsClearHistoryConfirm), buttonDestructive, false).Clicked() {
				next = clearDone
				v.hooks.OnClearHistory()
			}
		case clearDone:
			v.button("done", i18n.T(v.lang, i18n.KeySettingsClearHistoryDone), buttonPlain, true)
		}
	})
	if next != st.Clear {
		st.Clear = next
		c.AnimationFrame()
	}
}

// installingRow is the version's row, unfolded to show how far the update is.
func (v *settingsView) installingRow(row settingsRow) {
	c, st := v.c, v.st
	title := i18n.T(v.lang, i18n.KeySettingsInstallingUpdate)
	loaded, size, detail := st.UpdateLoaded, st.UpdateSize, title
	switch {
	case size > 0 && loaded >= size:
		// Checking and unpacking has no measure.
		loaded, size, detail = 0, 0, i18n.T(v.lang, i18n.KeySettingsUpdateFinishing)
	case size > 0:
		detail = i18n.Tf(v.lang, i18n.KeySettingsUpdateDownloaded, formatByteSize(loaded), formatByteSize(size))
	}

	unfolded := mygoui.Column(c).Key("setting-"+string(row.ID)+"-installing").FillWidth().Shrink(0).Padding(0, 14).Radius(12)
	if row.holds(st.Focus) {
		unfolded.Background(v.colors.Well)
	}
	unfolded.Children(func() {
		mygoui.Row(c).FillWidth().MinHeight(settingsRowHeight).Gap(14).Justify(mygoui.SpaceBetween).AlignItems(mygoui.Center).Children(func() {
			name := settingsRowTitle(row, v.lang, v.hooks.GOOS)
			mygoui.Text(c, name).Shrink(0).FontSize(14).FixedLineHeight(20).TextColor(v.colors.Ink).SingleLine()
			row.Control(v, row, name)
		})
		v.progress(title, detail, loaded, size, v.colors.OnBright)
	})
	v.track(unfolded, row.ID)
}

func (v *settingsView) versionControl(_ settingsRow, _ string) {
	c, st := v.c, v.st
	text, color := st.UpdateStatus, v.colors.Muted
	switch {
	case st.UpdateInstalling:
		text = "" // installingRow says it under the row
	case st.UpdateChecking:
		text = i18n.T(v.lang, i18n.KeySettingsCheckingUpdates)
	case st.UpdateError != "":
		text, color = st.UpdateError, v.colors.Bad
	case st.UpdateAvailableVersion != "":
		text = i18n.Tf(v.lang, i18n.KeySettingsUpdateAvailable, st.UpdateAvailableVersion)
	}
	if text != "" {
		text = " · " + text
	}
	busy := st.UpdateChecking || st.UpdateInstalling
	mygoui.Row(c).Key("version").Grow(1).Shrink(1).MinWidth(0).Gap(8).Justify(mygoui.End).AlignItems(mygoui.Center).Children(func() {
		status := mygoui.Text(c, v.hooks.Version+text).Role(mygoui.RoleStatus).Grow(1).Shrink(1).MinWidth(0).FontSize(13).FixedLineHeight(17).
			TextColor(color).TextAlign(mygoui.End).MaxLines(2)
		if status.Truncated() {
			status.Tooltip(v.hooks.Version + text)
		}
		if st.UpdateAvailableVersion != "" {
			if v.button("install", i18n.T(v.lang, i18n.KeySettingsViewUpdateBtn), buttonPrimary, busy).Clicked() {
				st.UpdateNotesOpen = true
				c.AnimationFrame()
			}
		}
		if v.updates() && v.button("check", i18n.T(v.lang, i18n.KeySettingsCheckUpdatesBtn), buttonPlain, busy).Clicked() {
			v.hooks.OnCheckForUpdates()
		}
	})
}
