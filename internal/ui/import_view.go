package ui

import (
	"errors"
	"strings"
	"time"

	"github.com/DeepenLau/HamClip/internal/app"
	"github.com/DeepenLau/HamClip/internal/ui/i18n"
	"github.com/DeepenLau/HamClip/pkg/clipimport"
	mygoui "github.com/egoist/mygo/ui"
)

type importHooks struct {
	State app.ImportState
	// Sources are those with data on this computer.
	Sources []app.Located
	// Allowed is whether new clips may be added at all.
	Allowed   bool
	OnChoose  func(source app.Located)
	OnImport  func(keepAll bool)
	OnCancel  func()
	OnUndo    func()
	OnDismiss func()
}

// importRows is one row for each source, which unfolds while it is used.
func (v *settingsView) importRows() {
	for _, source := range v.hooks.Import.Sources {
		v.importRow(source)
	}
}

func (v *settingsView) importRow(source app.Located) {
	c, name := v.c, source.Name(string(v.lang))
	state := v.hooks.Import.State
	if state.Source != source.ID {
		state = app.ImportState{}
	}
	detail, bad := importDetail(v.lang, name, v.settings.Retention, state)

	row := mygoui.Column(c).Key("setting-import-"+source.ID).FillWidth().Shrink(0).Padding(0, 14).Radius(12)
	if v.st.Focus == settingImport || detail != "" {
		row.Background(v.colors.Well)
	}
	row.Children(func() {
		mygoui.Row(c).FillWidth().MinHeight(settingsRowHeight).Gap(14).Justify(mygoui.SpaceBetween).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, i18n.Tf(v.lang, i18n.KeySettingsImport, name)).Shrink(0).FontSize(14).FixedLineHeight(20).TextColor(v.colors.Ink).SingleLine()
			mygoui.Row(c).Key("actions").Shrink(0).Gap(6).Children(func() { v.importActions(source, state) })
		})
		if detail == "" {
			return
		}
		color, role := v.colors.Muted, mygoui.RoleStatus
		if bad {
			color, role = v.colors.Bad, mygoui.RoleAlert
		}
		mygoui.Text(c, detail).Role(role).FillWidth().Padding(0, 0, 12, 0).FontSize(13).FixedLineHeight(19).TextColor(color)
	})
	v.track(row, settingImport)
}

func (v *settingsView) importActions(source app.Located, state app.ImportState) {
	hooks, st := v.hooks.Import, v.st
	button := func(key string, label i18n.Key, style settingsButtonStyle, action func()) {
		if v.button(key, i18n.T(v.lang, label), style, false).Clicked() {
			st.UndoAsking = false
			action()
			v.c.AnimationFrame()
		}
	}
	if st.UndoAsking && state.Undoable && !state.Phase.Busy() {
		button("undo-cancel", i18n.KeyButtonCancel, buttonPlain, func() {})
		button("undo-confirm", i18n.KeySettingsImportUndoConfirm, buttonDestructive, hooks.OnUndo)
		return
	}
	undo := func() {
		if v.button("undo", i18n.T(v.lang, i18n.KeySettingsImportUndo), buttonPlain, false).Clicked() {
			st.UndoAsking = true
			v.c.AnimationFrame()
		}
	}

	switch state.Phase {
	case app.ImportIdle:
		if state.Undoable {
			undo()
		}
		// Another source may be busy, and only one works at a time.
		if v.button("choose", i18n.T(v.lang, i18n.KeySettingsImportChoose), buttonPlain, !hooks.Allowed || hooks.State.Phase.Busy()).Clicked() {
			hooks.OnChoose(source)
		}
	case app.ImportScanning, app.ImportRunning:
		button("cancel", i18n.KeyButtonCancel, buttonPlain, hooks.OnCancel)
	case app.ImportReady:
		button("dismiss", i18n.KeyButtonCancel, buttonPlain, hooks.OnDismiss)
		switch {
		case state.Plan.Total() == 0:
		case state.Plan.Expired > 0:
			if state.Plan.Expired < state.Plan.Total() {
				button("recent", i18n.KeySettingsImportRecent, buttonPlain, func() { hooks.OnImport(false) })
			}
			button("all", i18n.KeySettingsImportAll, buttonPrimary, func() { hooks.OnImport(true) })
		default:
			button("start", i18n.KeySettingsImportStart, buttonPrimary, func() { hooks.OnImport(false) })
		}
	case app.ImportDone:
		if state.Undoable && state.Result.Created+state.Result.Merged > 0 {
			undo()
		}
		button("dismiss", i18n.KeySettingsImportClose, buttonPlain, hooks.OnDismiss)
	case app.ImportFailed:
		button("dismiss", i18n.KeySettingsImportClose, buttonPlain, hooks.OnDismiss)
		if hooks.Allowed && !errors.Is(state.Err, app.ErrImportNoSpace) {
			button("choose", i18n.KeySettingsImportChooseAgain, buttonPlain, func() { hooks.OnChoose(source) })
		}
	}
}

// importDetail is the text that unfolds under the row, if there is any.
func importDetail(lang i18n.Lang, name string, retention app.RetentionPolicy, state app.ImportState) (text string, bad bool) {
	var parts []string
	say := func(when bool, key i18n.Key, args ...any) {
		if when {
			parts = append(parts, i18n.Tf(lang, key, args...))
		}
	}
	switch state.Phase {
	case app.ImportScanning:
		say(true, i18n.KeySettingsImportScanning, name)
	case app.ImportReady:
		plan := state.Plan
		found := plan.Total() > 0
		say(!found, i18n.KeySettingsImportNothing)
		say(plan.Pinned > 0, i18n.KeySettingsImportPlanBoards, plan.Boards, plan.Pinned)
		say(plan.History > 0, i18n.KeySettingsImportPlanHistory, plan.History)
		say(found, i18n.KeySettingsImportPlanSize, plan.Oldest.Local().Format(time.DateOnly), formatByteSize(plan.Bytes))
		say(plan.Known > 0, i18n.KeySettingsImportPlanKnown, plan.Known)
		say(plan.LockedBoards > 0, i18n.KeySettingsImportPlanLocked, plan.LockedBoards)
		say(plan.Expired > 0, i18n.KeySettingsImportPlanExpired, plan.Expired, retentionPeriod(retention, lang))
		say(found, i18n.KeySettingsImportPlanSync, name)
	case app.ImportRunning:
		say(state.Total > 0, i18n.KeySettingsImportProgress, state.Done, state.Total)
		say(state.Total == 0, i18n.KeySettingsImportStarting)
	case app.ImportUndoing:
		say(true, i18n.KeySettingsImportUndoing)
	case app.ImportDone:
		result := state.Result
		say(true, i18n.KeySettingsImportDone, result.Created, result.Merged)
		say(result.Ignored > 0, i18n.KeySettingsImportIgnored, result.Ignored)
		say(result.Unusable > 0, i18n.KeySettingsImportUnusable, result.Unusable)
	case app.ImportFailed:
		bad = true
		switch {
		case errors.Is(state.Err, clipimport.ErrWrongFolder):
			say(true, i18n.KeySettingsImportWrongFolder, name)
		case errors.Is(state.Err, clipimport.ErrUnsupportedVersion):
			say(true, i18n.KeySettingsImportUnsupported, name)
		case errors.Is(state.Err, app.ErrImportNotUndone):
			say(true, i18n.KeySettingsImportNotUndone)
		case errors.Is(state.Err, app.ErrImportNoSpace):
			say(true, i18n.KeySettingsImportNoSpace)
		default:
			say(true, i18n.KeySettingsImportFailed)
		}
	}
	separator := ""
	if lang == i18n.LangEn {
		separator = " "
	}
	return strings.Join(parts, separator), bad
}
