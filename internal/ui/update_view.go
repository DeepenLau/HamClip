package ui

import (
	"strings"

	"github.com/DeepenLau/HamClip/internal/ui/i18n"
	mygoui "github.com/egoist/mygo/ui"
)

const updateDialogWidth = 460

// updateDialog shows what is new before the user installs it.
func (v *settingsView) updateDialog() {
	c, st := v.c, v.st
	if st.UpdateAvailableVersion == "" || st.UpdateInstalling {
		st.UpdateNotesOpen = false
	}
	mygoui.DialogBase(c, &st.UpdateNotesOpen, func(backdrop, panel mygoui.Element) {
		title := i18n.Tf(v.lang, i18n.KeySettingsUpdateNotesTitle, st.UpdateAvailableVersion)
		backdrop.Background(mygoui.RGBA(0, 0, 0, 0.32))
		panel.Label(title).Width(updateDialogWidth).Padding(22, 0, 18, 0).Gap(14).Radius(settingsPageRadius).
			Background(v.colors.Popover).Shadow(0, 12, 40, 0, mygoui.RGBA(0, 0, 0, 0.24)).Shadow(0, 0, 0, 0.5, v.colors.Edge)

		mygoui.Text(c, title).Padding(0, 24).FontSize(17).FontWeight(600).FixedLineHeight(24).TextColor(v.colors.Ink)
		mygoui.Scroll(c).Key("notes").FillWidth().MaxHeight(300).Children(func() {
			mygoui.Column(c).FillWidth().Padding(0, 24).Gap(8).Children(func() {
				notes := updateNotes(st.UpdateNotes, v.lang)
				if len(notes) == 0 {
					mygoui.Text(c, i18n.T(v.lang, i18n.KeySettingsUpdateNotesNone)).FontSize(14).FixedLineHeight(21).TextColor(v.colors.Muted)
				}
				for _, note := range notes {
					mygoui.Row(c).FillWidth().Gap(10).AlignItems(mygoui.Start).Children(func() {
						mygoui.Box(c).Size(5, 5).Shrink(0).Margin(8, 0, 0, 0).Radius(2.5).Background(v.colors.On)
						mygoui.Text(c, note).Grow(1).Shrink(1).MinWidth(0).FontSize(14).FixedLineHeight(21).TextColor(v.colors.Ink)
					})
				}
			})
		})
		mygoui.Row(c).FillWidth().Padding(4, 24, 0, 24).Gap(8).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, i18n.Tf(v.lang, i18n.KeySettingsUpdateNotesNow, v.hooks.Version)).Grow(1).FontSize(13).TextColor(v.colors.Muted).SingleLine()
			if v.button("later", i18n.T(v.lang, i18n.KeySettingsUpdateNotesLater), buttonPlain, false).Clicked() {
				st.UpdateNotesOpen = false
				c.AnimationFrame()
			}
			if v.button("install", i18n.T(v.lang, i18n.KeySettingsInstallUpdateBtn), buttonPrimary, false).AutoFocus().Clicked() {
				st.UpdateNotesOpen = false
				v.hooks.OnInstallUpdate()
				c.AnimationFrame()
			}
		})
	})
}

// updateNotes returns the points of a release's notes in lang. The notes are
// Markdown, in which a comment with a language, as <!-- zh-Hans -->, starts
// the points in it and any other comment ends them. Without the language it
// takes English, and without any it takes everything. They are not signed, so
// they are shown as plain text, without links or pictures.
func updateNotes(markdown string, lang i18n.Lang) []string {
	const all = ""
	points := map[string][]string{}
	section, started := all, false
	for line := range strings.Lines(markdown) {
		line = strings.TrimSpace(line)
		if comment, ok := strings.CutPrefix(line, "<!--"); ok {
			comment, _, _ = strings.Cut(comment, "-->")
			section, started = strings.TrimSpace(comment), true
			continue
		}
		point := strings.TrimSpace(strings.TrimLeft(line, "-*+"))
		if point == "" || strings.HasPrefix(line, "#") {
			continue
		}
		point = strings.NewReplacer("**", "", "`", "").Replace(point)
		points[section] = append(points[section], point)
	}
	for _, name := range []string{string(lang), string(i18n.LangEn)} {
		if len(points[name]) > 0 {
			return points[name]
		}
	}
	if started {
		return nil
	}
	return points[all]
}
