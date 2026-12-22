package ui

import (
	"slices"
	"strings"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/ui/i18n"
	mygoui "github.com/egoist/mygo/ui"
)

type settingsTab int

const (
	settingsTabGeneral settingsTab = iota
	settingsTabShortcuts
	settingsTabPrivacy
	settingsTabData
)

type settingsViewState struct {
	ActiveTab           settingsTab
	DraftsInitialized   bool
	ToggleShortcutDraft string
	PauseShortcutDraft  string
	PrevPinboardDraft   string
	NextPinboardDraft   string
	ShortcutError       string
	ShortcutSuccess     string
	IgnoredAppInput     string
	IgnoredAppError     string
	ConfirmClearHistory    bool
	UpdateChecking         bool
	UpdateInstalling       bool
	UpdateAvailableVersion string
	UpdateStatus           string
	UpdateError            string
}

func (s *settingsViewState) syncShortcutDrafts(cfg app.Settings) {
	s.DraftsInitialized = true
	s.ToggleShortcutDraft = cfg.ToggleShortcut
	s.PauseShortcutDraft = cfg.PauseShortcut
	s.PrevPinboardDraft = cfg.PrevPinboardShortcut
	s.NextPinboardDraft = cfg.NextPinboardShortcut
}

type settingsViewHooks struct {
	Settings          app.Settings
	SourceApps        []domain.SourceApp
	DataDir           string
	State             *settingsViewState
	OnUpdateSettings  func(mutate func(*app.Settings)) error
	OnApplyShortcuts  func(toggle, pause, prevPB, nextPB string) error
	OnClearHistory    func()
	OnOpenDataFolder  func()
	OnCheckForUpdates func()
	OnInstallUpdate   func()
	OnOpenOnboarding  func()
}

type segmentOption struct {
	Key   string
	Value string
	Label string
}

func renderSettingsView(c *mygoui.Context, hooks settingsViewHooks) {
	applyAppearanceTheme(c, hooks.Settings.Appearance)
	lang := resolveViewLang(c, hooks.Settings.Locale)
	theme := c.Theme()
	c.Root().Background(theme.Background)

	st := hooks.State
	if st == nil {
		st = &settingsViewState{}
	}
	if !st.DraftsInitialized {
		st.syncShortcutDrafts(hooks.Settings)
	}

	updateSetting := func(mutate func(*app.Settings)) {
		if hooks.OnUpdateSettings != nil {
			_ = hooks.OnUpdateSettings(mutate)
		}
	}

	mygoui.Column(c).Key("settings-root").Fill().Children(func() {
		renderSettingsTabBar(c, lang, st)

		mygoui.Scroll(c).Key("settings-scroll").Grow(1).FillWidth().Children(func() {
			mygoui.Column(c).FillWidth().Padding(18, 22, 24, 22).Gap(14).Children(func() {
				switch st.ActiveTab {
				case settingsTabGeneral:
					renderSettingsGeneralTab(c, lang, hooks.Settings, updateSetting)
				case settingsTabShortcuts:
					renderSettingsShortcutsTab(c, lang, hooks.Settings, st, hooks.OnApplyShortcuts, updateSetting)
				case settingsTabPrivacy:
					renderSettingsPrivacyTab(c, lang, hooks, st, updateSetting)
				case settingsTabData:
					renderSettingsDataTab(c, lang, hooks, st, updateSetting)
				}
			})
		})
	})
}

func renderSettingsTabBar(c *mygoui.Context, lang i18n.Lang, st *settingsViewState) {
	theme := c.Theme()
	tabs := []struct {
		tab   settingsTab
		key   string
		label string
	}{
		{tab: settingsTabGeneral, key: "settings-tab-general", label: i18n.T(lang, i18n.KeySettingsTabGeneral)},
		{tab: settingsTabShortcuts, key: "settings-tab-shortcuts", label: i18n.T(lang, i18n.KeySettingsTabShortcuts)},
		{tab: settingsTabPrivacy, key: "settings-tab-privacy", label: i18n.T(lang, i18n.KeySettingsTabPrivacy)},
		{tab: settingsTabData, key: "settings-tab-data", label: i18n.T(lang, i18n.KeySettingsTabData)},
	}

	mygoui.Row(c).
		Key("settings-tab-bar").
		FillWidth().
		Shrink(0).
		Padding(12, 22).
		Gap(8).
		Background(theme.Surface).
		BorderWidth(0, 0, 1, 0).
		BorderColor(theme.Border).
		AlignItems(mygoui.Center).
		Children(func() {
			for _, item := range tabs {
				t := item
				active := st.ActiveTab == t.tab
				bg := mygoui.Transparent
				fg := theme.TextMuted
				border := mygoui.Transparent
				if active {
					bg = theme.Accent.Alpha(0.16)
					fg = theme.Accent
					border = theme.Accent.Alpha(0.45)
				}

				btn := mygoui.ButtonBase(c).
					Key(t.key).
					Height(30).
					Padding(0, 14).
					Radius(8).
					Background(bg).
					Border(1, border).
					Cursor(mygoui.CursorPointer).
					Label(t.label).
					Children(func() {
						txt := mygoui.Text(c, t.label).FontSize(13).TextColor(fg)
						if active {
							txt.Bold()
						}
					})
				if btn.Clicked() {
					st.ActiveTab = t.tab
				}
			}
		})
}

func renderSettingsGeneralTab(
	c *mygoui.Context,
	lang i18n.Lang,
	cfg app.Settings,
	update func(func(*app.Settings)),
) {
	renderSettingsCard(c, func() {
		renderSettingsSwitchRow(
			c,
			"switch-open-at-login",
			i18n.T(lang, i18n.KeySettingsOpenAtLogin),
			i18n.T(lang, i18n.KeySettingsOpenAtLoginDesc),
			cfg.OpenAtLogin,
			func(val bool) {
				update(func(s *app.Settings) { s.OpenAtLogin = val })
			},
		)
		renderSettingsDivider(c)
		renderSettingsSwitchRow(
			c,
			"switch-show-tray",
			i18n.T(lang, i18n.KeySettingsShowTrayIcon),
			i18n.T(lang, i18n.KeySettingsShowTrayIconDesc),
			cfg.ShowTrayIcon,
			func(val bool) {
				update(func(s *app.Settings) { s.ShowTrayIcon = val })
			},
		)
		renderSettingsDivider(c)
		renderSettingsSwitchRow(
			c,
			"switch-sound",
			i18n.T(lang, i18n.KeySettingsSoundEffects),
			i18n.T(lang, i18n.KeySettingsSoundEffectsDesc),
			cfg.SoundEnabled,
			func(val bool) {
				update(func(s *app.Settings) { s.SoundEnabled = val })
			},
		)
	})

	renderSettingsCard(c, func() {
		renderSettingsSegmentRow(
			c,
			i18n.T(lang, i18n.KeySettingsRetention),
			i18n.T(lang, i18n.KeySettingsRetentionDesc),
			[]segmentOption{
				{Key: "retention-1_day", Value: string(app.Retention1Day), Label: i18n.T(lang, i18n.KeySettingsRetention1Day)},
				{Key: "retention-1_week", Value: string(app.Retention1Week), Label: i18n.T(lang, i18n.KeySettingsRetention1Week)},
				{Key: "retention-1_month", Value: string(app.Retention1Month), Label: i18n.T(lang, i18n.KeySettingsRetention1Month)},
				{Key: "retention-1_year", Value: string(app.Retention1Year), Label: i18n.T(lang, i18n.KeySettingsRetention1Year)},
				{Key: "retention-forever", Value: string(app.RetentionForever), Label: i18n.T(lang, i18n.KeySettingsRetentionForever)},
			},
			string(cfg.Retention),
			func(v string) {
				update(func(s *app.Settings) { s.Retention = app.RetentionPolicy(v) })
			},
		)
		renderSettingsDivider(c)
		renderSettingsSegmentRow(
			c,
			i18n.T(lang, i18n.KeySettingsAppearance),
			"",
			[]segmentOption{
				{Key: "appearance-system", Value: string(app.AppearanceSystem), Label: i18n.T(lang, i18n.KeySettingsAppearanceSystem)},
				{Key: "appearance-light", Value: string(app.AppearanceLight), Label: i18n.T(lang, i18n.KeySettingsAppearanceLight)},
				{Key: "appearance-dark", Value: string(app.AppearanceDark), Label: i18n.T(lang, i18n.KeySettingsAppearanceDark)},
			},
			string(cfg.Appearance),
			func(v string) {
				update(func(s *app.Settings) { s.Appearance = app.AppearanceMode(v) })
			},
		)
		renderSettingsDivider(c)
		renderSettingsSegmentRow(
			c,
			i18n.T(lang, i18n.KeySettingsLanguage),
			"",
			[]segmentOption{
				{Key: "locale-auto", Value: string(app.LocaleAuto), Label: i18n.T(lang, i18n.KeySettingsLanguageAuto)},
				{Key: "locale-zh-Hans", Value: string(app.LocaleZhHans), Label: i18n.T(lang, i18n.KeySettingsLanguageZhHans)},
				{Key: "locale-en", Value: string(app.LocaleEn), Label: i18n.T(lang, i18n.KeySettingsLanguageEn)},
			},
			string(cfg.Locale),
			func(v string) {
				update(func(s *app.Settings) { s.Locale = app.LocaleChoice(v) })
			},
		)
	})

	renderSettingsCard(c, func() {
		renderSettingsSwitchRow(
			c,
			"switch-always-plain",
			i18n.T(lang, i18n.KeySettingsAlwaysPlainText),
			i18n.T(lang, i18n.KeySettingsAlwaysPlainTextDesc),
			cfg.AlwaysPastePlainText,
			func(val bool) {
				update(func(s *app.Settings) { s.AlwaysPastePlainText = val })
			},
		)
		renderSettingsDivider(c)
		renderSettingsSegmentRow(
			c,
			i18n.T(lang, i18n.KeySettingsReopenBehavior),
			"",
			[]segmentOption{
				{Key: "reopen-close", Value: string(app.ReopenClose), Label: i18n.T(lang, i18n.KeySettingsReopenClose)},
				{Key: "reopen-next_pinboard", Value: string(app.ReopenNextPinboard), Label: i18n.T(lang, i18n.KeySettingsReopenNextPinboard)},
			},
			string(cfg.ReopenBehavior),
			func(v string) {
				update(func(s *app.Settings) { s.ReopenBehavior = app.ReopenAction(v) })
			},
		)
	})
}

func renderSettingsShortcutsTab(
	c *mygoui.Context,
	lang i18n.Lang,
	cfg app.Settings,
	st *settingsViewState,
	onApplyShortcuts func(toggle, pause, prevPB, nextPB string) error,
	update func(func(*app.Settings)),
) {
	theme := c.Theme()

	applyShortcuts := func(toggle, pause, prevPB, nextPB string) {
		toggle = strings.TrimSpace(toggle)
		pause = strings.TrimSpace(pause)
		prevPB = strings.TrimSpace(prevPB)
		nextPB = strings.TrimSpace(nextPB)

		if toggle == "" {
			st.ShortcutError = i18n.T(lang, i18n.KeySettingsShortcutEmptyToggle)
			st.ShortcutSuccess = ""
			return
		}
		if pause != "" && strings.EqualFold(toggle, pause) {
			st.ShortcutError = i18n.T(lang, i18n.KeySettingsShortcutDuplicate)
			st.ShortcutSuccess = ""
			return
		}
		if prevPB == "" {
			prevPB = app.DefaultPrevPinboardShortcut
		}
		if nextPB == "" {
			nextPB = app.DefaultNextPinboardShortcut
		}

		var err error
		if onApplyShortcuts != nil {
			err = onApplyShortcuts(toggle, pause, prevPB, nextPB)
		} else {
			update(func(s *app.Settings) {
				s.ToggleShortcut = toggle
				s.PauseShortcut = pause
				s.PrevPinboardShortcut = prevPB
				s.NextPinboardShortcut = nextPB
			})
		}
		if err != nil {
			st.ShortcutError = err.Error()
			st.ShortcutSuccess = ""
			return
		}

		st.ToggleShortcutDraft = toggle
		st.PauseShortcutDraft = pause
		st.PrevPinboardDraft = prevPB
		st.NextPinboardDraft = nextPB
		st.ShortcutError = ""
		st.ShortcutSuccess = i18n.T(lang, i18n.KeySettingsShortcutSaved)
	}

	if st.ShortcutError != "" {
		mygoui.Box(c).
			Key("shortcut-error-banner").
			FillWidth().
			Padding(8, 12).
			Radius(8).
			Background(mygoui.Hex("#DC2626").Alpha(0.14)).
			Border(1, mygoui.Hex("#DC2626").Alpha(0.45)).
			Children(func() {
				mygoui.Text(c, st.ShortcutError).FontSize(12).TextColor(mygoui.Hex("#DC2626"))
			})
	} else if st.ShortcutSuccess != "" {
		mygoui.Box(c).
			Key("shortcut-success-banner").
			FillWidth().
			Padding(8, 12).
			Radius(8).
			Background(theme.Accent.Alpha(0.12)).
			Border(1, theme.Accent.Alpha(0.35)).
			Children(func() {
				mygoui.Text(c, st.ShortcutSuccess).FontSize(12).TextColor(theme.Accent)
			})
	}

	renderSettingsCard(c, func() {
		mygoui.Text(c, i18n.T(lang, i18n.KeySettingsShortcutsGlobalTitle)).FontSize(12).Bold().TextColor(theme.TextMuted)

		mygoui.Column(c).FillWidth().Gap(6).Children(func() {
			mygoui.Text(c, i18n.T(lang, i18n.KeySettingsToggleShortcut)).FontSize(13).Bold().TextColor(theme.Text)
			mygoui.Row(c).FillWidth().Gap(8).AlignItems(mygoui.Center).Children(func() {
				inp := mygoui.TextInput(c.Key("shortcut-toggle-input"), &st.ToggleShortcutDraft).
					Grow(1).
					Placeholder(i18n.T(lang, i18n.KeySettingsToggleShortcutPlace)).
					Label(i18n.T(lang, i18n.KeySettingsToggleShortcut))
				if inp.Submitted() {
					applyShortcuts(st.ToggleShortcutDraft, st.PauseShortcutDraft, st.PrevPinboardDraft, st.NextPinboardDraft)
				}
				if mygoui.PrimaryButton(c, i18n.T(lang, i18n.KeyButtonApply)).
					Key("shortcut-toggle-apply").
					Label(i18n.T(lang, i18n.KeySettingsToggleShortcut) + " " + i18n.T(lang, i18n.KeyButtonApply)).
					Clicked() {
					applyShortcuts(st.ToggleShortcutDraft, st.PauseShortcutDraft, st.PrevPinboardDraft, st.NextPinboardDraft)
				}
				if mygoui.Button(c, i18n.T(lang, i18n.KeyButtonReset)).
					Key("shortcut-toggle-reset").
					Label(i18n.T(lang, i18n.KeySettingsToggleShortcut) + " " + i18n.T(lang, i18n.KeyButtonReset)).
					Clicked() {
					applyShortcuts(domain.DefaultToggleShortcut, st.PauseShortcutDraft, st.PrevPinboardDraft, st.NextPinboardDraft)
				}
			})
		})

		renderSettingsDivider(c)

		mygoui.Column(c).FillWidth().Gap(6).Children(func() {
			mygoui.Text(c, i18n.T(lang, i18n.KeySettingsPauseShortcut)).FontSize(13).Bold().TextColor(theme.Text)
			mygoui.Row(c).FillWidth().Gap(8).AlignItems(mygoui.Center).Children(func() {
				inp := mygoui.TextInput(c.Key("shortcut-pause-input"), &st.PauseShortcutDraft).
					Grow(1).
					Placeholder(i18n.T(lang, i18n.KeySettingsPauseShortcutPlace)).
					Label(i18n.T(lang, i18n.KeySettingsPauseShortcut))
				if inp.Submitted() {
					applyShortcuts(st.ToggleShortcutDraft, st.PauseShortcutDraft, st.PrevPinboardDraft, st.NextPinboardDraft)
				}
				if mygoui.PrimaryButton(c, i18n.T(lang, i18n.KeyButtonApply)).
					Key("shortcut-pause-apply").
					Label(i18n.T(lang, i18n.KeySettingsPauseShortcut) + " " + i18n.T(lang, i18n.KeyButtonApply)).
					Clicked() {
					applyShortcuts(st.ToggleShortcutDraft, st.PauseShortcutDraft, st.PrevPinboardDraft, st.NextPinboardDraft)
				}
				if mygoui.Button(c, i18n.T(lang, i18n.KeyButtonClear)).
					Key("shortcut-pause-clear").
					Label(i18n.T(lang, i18n.KeySettingsPauseShortcut) + " " + i18n.T(lang, i18n.KeyButtonClear)).
					Clicked() {
					applyShortcuts(st.ToggleShortcutDraft, "", st.PrevPinboardDraft, st.NextPinboardDraft)
				}
			})
		})
	})

	renderSettingsCard(c, func() {
		mygoui.Text(c, i18n.T(lang, i18n.KeySettingsShortcutsNavTitle)).FontSize(12).Bold().TextColor(theme.TextMuted)

		mygoui.Row(c).FillWidth().Gap(12).AlignItems(mygoui.Center).Children(func() {
			mygoui.Column(c).Grow(1).Gap(4).Children(func() {
				mygoui.Text(c, i18n.T(lang, i18n.KeySettingsPrevPinboardShortcut)).FontSize(12.5).Bold().TextColor(theme.Text)
				inp := mygoui.TextInput(c.Key("shortcut-prev-pb-input"), &st.PrevPinboardDraft).
					FillWidth().
					Label(i18n.T(lang, i18n.KeySettingsPrevPinboardShortcut))
				if inp.Submitted() {
					applyShortcuts(st.ToggleShortcutDraft, st.PauseShortcutDraft, st.PrevPinboardDraft, st.NextPinboardDraft)
				}
			})
			mygoui.Column(c).Grow(1).Gap(4).Children(func() {
				mygoui.Text(c, i18n.T(lang, i18n.KeySettingsNextPinboardShortcut)).FontSize(12.5).Bold().TextColor(theme.Text)
				inp := mygoui.TextInput(c.Key("shortcut-next-pb-input"), &st.NextPinboardDraft).
					FillWidth().
					Label(i18n.T(lang, i18n.KeySettingsNextPinboardShortcut))
				if inp.Submitted() {
					applyShortcuts(st.ToggleShortcutDraft, st.PauseShortcutDraft, st.PrevPinboardDraft, st.NextPinboardDraft)
				}
			})
		})

		mygoui.Row(c).FillWidth().Justify(mygoui.End).Gap(8).Children(func() {
			if mygoui.Button(c, i18n.T(lang, i18n.KeyButtonReset)).
				Key("shortcut-nav-reset").
				Label(i18n.T(lang, i18n.KeySettingsShortcutsNavTitle) + " " + i18n.T(lang, i18n.KeyButtonReset)).
				Clicked() {
				applyShortcuts(st.ToggleShortcutDraft, st.PauseShortcutDraft, app.DefaultPrevPinboardShortcut, app.DefaultNextPinboardShortcut)
			}
			if mygoui.PrimaryButton(c, i18n.T(lang, i18n.KeyButtonApply)).
				Key("shortcut-nav-apply").
				Label(i18n.T(lang, i18n.KeySettingsShortcutsNavTitle) + " " + i18n.T(lang, i18n.KeyButtonApply)).
				Clicked() {
				applyShortcuts(st.ToggleShortcutDraft, st.PauseShortcutDraft, st.PrevPinboardDraft, st.NextPinboardDraft)
			}
		})
	})

	renderSettingsCard(c, func() {
		mygoui.Text(c, i18n.T(lang, i18n.KeySettingsShortcutsModTitle)).FontSize(12).Bold().TextColor(theme.TextMuted)

		renderSettingsSegmentRow(
			c,
			i18n.T(lang, i18n.KeySettingsPlainTextModifier),
			"",
			[]segmentOption{
				{Key: "plain-mod-shift", Value: string(app.ModShift), Label: i18n.T(lang, i18n.KeySettingsModShift)},
				{Key: "plain-mod-alt", Value: string(app.ModAlt), Label: i18n.T(lang, i18n.KeySettingsModAlt)},
				{Key: "plain-mod-cmd_or_ctrl", Value: string(app.ModCmdOrCtrl), Label: i18n.T(lang, i18n.KeySettingsModCmdOrCtrl)},
			},
			string(cfg.PlainTextModifier),
			func(v string) {
				update(func(s *app.Settings) { s.PlainTextModifier = app.ModifierChoice(v) })
			},
		)

		renderSettingsDivider(c)

		renderSettingsSegmentRow(
			c,
			i18n.T(lang, i18n.KeySettingsQuickPasteModifier),
			"",
			[]segmentOption{
				{Key: "quick-mod-cmd_or_ctrl", Value: string(app.ModCmdOrCtrl), Label: i18n.T(lang, i18n.KeySettingsModCmdOrCtrl)},
				{Key: "quick-mod-alt", Value: string(app.ModAlt), Label: i18n.T(lang, i18n.KeySettingsModAlt)},
			},
			string(cfg.QuickPasteModifier),
			func(v string) {
				update(func(s *app.Settings) { s.QuickPasteModifier = app.ModifierChoice(v) })
			},
		)
	})
}

func renderSettingsPrivacyTab(
	c *mygoui.Context,
	lang i18n.Lang,
	hooks settingsViewHooks,
	st *settingsViewState,
	update func(func(*app.Settings)),
) {
	theme := c.Theme()
	cfg := hooks.Settings

	renderSettingsCard(c, func() {
		renderSettingsSwitchRow(
			c,
			"switch-ignore-confidential",
			i18n.T(lang, i18n.KeySettingsIgnoreConfidential),
			i18n.T(lang, i18n.KeySettingsIgnoreConfidentialDesc),
			cfg.IgnoreConfidential,
			func(val bool) {
				update(func(s *app.Settings) { s.IgnoreConfidential = val })
			},
		)
		renderSettingsDivider(c)
		renderSettingsSwitchRow(
			c,
			"switch-ignore-transient",
			i18n.T(lang, i18n.KeySettingsIgnoreTransient),
			i18n.T(lang, i18n.KeySettingsIgnoreTransientDesc),
			cfg.IgnoreTransient,
			func(val bool) {
				update(func(s *app.Settings) { s.IgnoreTransient = val })
			},
		)
		renderSettingsDivider(c)
		renderSettingsSwitchRow(
			c,
			"switch-screen-sharing",
			i18n.T(lang, i18n.KeySettingsScreenSharing),
			i18n.T(lang, i18n.KeySettingsScreenSharingDesc),
			cfg.ShowDuringScreenSharing,
			func(val bool) {
				update(func(s *app.Settings) { s.ShowDuringScreenSharing = val })
			},
		)
		renderSettingsDivider(c)
		renderSettingsSwitchRow(
			c,
			"switch-link-previews",
			i18n.T(lang, i18n.KeySettingsFetchLinkPreviews),
			i18n.T(lang, i18n.KeySettingsFetchLinkPreviewsDesc),
			cfg.FetchLinkPreviews,
			func(val bool) {
				update(func(s *app.Settings) { s.FetchLinkPreviews = val })
			},
		)
	})

	renderSettingsCard(c, func() {
		mygoui.Text(c, i18n.T(lang, i18n.KeySettingsIgnoredAppsTitle)).FontSize(13).Bold().TextColor(theme.Text)
		mygoui.Text(c, i18n.T(lang, i18n.KeySettingsIgnoredAppsDesc)).FontSize(11.5).TextColor(theme.TextMuted)

		addIgnoredApp := func(raw string) {
			parsed, err := domain.ParseAppID(raw)
			if err != nil {
				st.IgnoredAppError = i18n.T(lang, i18n.KeySettingsIgnoredAppsInvalid)
				return
			}
			st.IgnoredAppError = ""
			st.IgnoredAppInput = ""
			update(func(s *app.Settings) {
				s.IgnoredApps = append(s.IgnoredApps, parsed)
			})
		}

		if len(cfg.IgnoredApps) == 0 {
			mygoui.Text(c, i18n.T(lang, i18n.KeySettingsIgnoredAppsEmpty)).FontSize(12).TextColor(theme.TextMuted)
		} else {
			mygoui.Column(c).FillWidth().Gap(6).Children(func() {
				for _, id := range cfg.IgnoredApps {
					appID := id
					mygoui.Row(c).
						Key("ignored-row-"+string(appID)).
						FillWidth().
						Padding(6, 10).
						Radius(7).
						Background(theme.Background).
						Border(1, theme.Border).
						AlignItems(mygoui.Center).
						Children(func() {
							mygoui.Text(c, string(appID)).Grow(1).FontSize(12.5).TextColor(theme.Text)
							removeBtn := mygoui.Button(c, i18n.T(lang, i18n.KeyButtonRemove)).
								Key("remove-ignored-" + string(appID)).
								Label(i18n.T(lang, i18n.KeyButtonRemove) + " " + string(appID))
							if removeBtn.Clicked() {
								update(func(s *app.Settings) {
									s.IgnoredApps = slices.DeleteFunc(s.IgnoredApps, func(existing domain.AppID) bool {
										return strings.EqualFold(string(existing), string(appID))
									})
								})
							}
						})
				}
			})
		}

		var quickCandidates []domain.SourceApp
		for _, sa := range hooks.SourceApps {
			already := slices.ContainsFunc(cfg.IgnoredApps, func(existing domain.AppID) bool {
				return strings.EqualFold(string(existing), string(sa.AppID))
			})
			if !already {
				quickCandidates = append(quickCandidates, sa)
			}
		}
		if len(quickCandidates) > 0 {
			mygoui.Column(c).FillWidth().Gap(6).Children(func() {
				mygoui.Text(c, i18n.T(lang, i18n.KeySettingsIgnoredAppsQuickAdd)).FontSize(11.5).TextColor(theme.TextMuted)
				mygoui.ScrollHorizontal(c).FillWidth().Children(func() {
					mygoui.Row(c).Gap(6).AlignItems(mygoui.Center).Children(func() {
						for _, sa := range quickCandidates {
							cand := sa
							name := strings.TrimSpace(cand.DisplayName)
							if name == "" {
								name = string(cand.AppID)
							}
							btn := mygoui.ButtonBase(c).
								Key("quick-ignore-"+string(cand.AppID)).
								Height(24).
								Padding(0, 10).
								Radius(12).
								Background(theme.Background).
								Border(1, theme.Border).
								Cursor(mygoui.CursorPointer).
								Label("+ "+name).
								Children(func() {
									mygoui.Text(c, "+ "+name).FontSize(11.5).TextColor(theme.Text)
								})
							if btn.Clicked() {
								addIgnoredApp(string(cand.AppID))
							}
						}
					})
				})
			})
		}

		mygoui.Row(c).FillWidth().Gap(8).AlignItems(mygoui.Center).Children(func() {
			inp := mygoui.TextInput(c.Key("ignored-app-input"), &st.IgnoredAppInput).
				Grow(1).
				Placeholder(i18n.T(lang, i18n.KeySettingsIgnoredAppsPlaceholder)).
				Label(i18n.T(lang, i18n.KeySettingsIgnoredAppsTitle))
			if inp.Submitted() {
				addIgnoredApp(st.IgnoredAppInput)
			}
			if mygoui.PrimaryButton(c, i18n.T(lang, i18n.KeyButtonAdd)).
				Key("ignored-app-add").
				Clicked() {
				addIgnoredApp(st.IgnoredAppInput)
			}
		})
		if st.IgnoredAppError != "" {
			mygoui.Text(c, st.IgnoredAppError).FontSize(11.5).TextColor(mygoui.Hex("#DC2626"))
		}
	})

	renderSettingsCard(c, func() {
		mygoui.Row(c).FillWidth().AlignItems(mygoui.Center).Gap(12).Children(func() {
			mygoui.Column(c).Grow(1).Gap(2).Children(func() {
				mygoui.Text(c, i18n.T(lang, i18n.KeySettingsClearHistoryTitle)).FontSize(13).Bold().TextColor(theme.Text)
				mygoui.Text(c, i18n.T(lang, i18n.KeySettingsClearHistoryDesc)).FontSize(11.5).TextColor(theme.TextMuted)
			})
			if !st.ConfirmClearHistory {
				if mygoui.Button(c, i18n.T(lang, i18n.KeySettingsClearHistoryBtn)).
					Key("settings-clear-history-btn").
					Clicked() {
					st.ConfirmClearHistory = true
				}
			}
		})
		if st.ConfirmClearHistory {
			mygoui.Row(c).FillWidth().Justify(mygoui.End).Gap(8).Children(func() {
				if mygoui.Button(c, i18n.T(lang, i18n.KeyButtonCancel)).
					Key("settings-clear-history-cancel").
					Clicked() {
					st.ConfirmClearHistory = false
				}
				if mygoui.PrimaryButton(c, i18n.T(lang, i18n.KeySettingsClearHistoryConfirm)).
					Key("settings-clear-history-confirm").
					Background(mygoui.Hex("#DC2626")).
					Clicked() {
					st.ConfirmClearHistory = false
					if hooks.OnClearHistory != nil {
						hooks.OnClearHistory()
					}
				}
			})
		}
	})
}

func renderSettingsDataTab(
	c *mygoui.Context,
	lang i18n.Lang,
	hooks settingsViewHooks,
	st *settingsViewState,
	update func(func(*app.Settings)),
) {
	theme := c.Theme()
	cfg := hooks.Settings

	renderSettingsCard(c, func() {
		mygoui.Text(c, i18n.T(lang, i18n.KeySettingsDataDirTitle)).FontSize(13).Bold().TextColor(theme.Text)
		mygoui.Text(c, i18n.T(lang, i18n.KeySettingsDataDirDesc)).FontSize(11.5).TextColor(theme.TextMuted)

		dataDirText := strings.TrimSpace(hooks.DataDir)
		if dataDirText == "" {
			dataDirText = "—"
		}
		mygoui.Box(c).
			Key("settings-data-dir-path").
			FillWidth().
			Padding(8, 10).
			Radius(7).
			Background(theme.Background).
			Border(1, theme.Border).
			Children(func() {
				mygoui.Text(c, dataDirText).FontSize(12).TextColor(theme.Text)
			})

		mygoui.Row(c).FillWidth().Justify(mygoui.End).Children(func() {
			if mygoui.Button(c, i18n.T(lang, i18n.KeySettingsOpenDataFolder)).
				Key("open-data-folder-btn").
				Clicked() && hooks.OnOpenDataFolder != nil {
				hooks.OnOpenDataFolder()
			}
		})
	})

	renderSettingsCard(c, func() {
		renderSettingsSwitchRow(
			c,
			"switch-auto-updates",
			i18n.T(lang, i18n.KeySettingsAutoCheckUpdates),
			i18n.T(lang, i18n.KeySettingsAutoCheckUpdatesDesc),
			cfg.AutoCheckUpdates,
			func(val bool) {
				update(func(s *app.Settings) { s.AutoCheckUpdates = val })
			},
		)
		renderSettingsDivider(c)
		mygoui.Row(c).FillWidth().AlignItems(mygoui.Center).Gap(10).Children(func() {
			statusText := st.UpdateStatus
			statusColor := theme.TextMuted
			if st.UpdateInstalling {
				statusText = i18n.T(lang, i18n.KeySettingsInstallingUpdate)
			} else if st.UpdateChecking {
				statusText = i18n.T(lang, i18n.KeySettingsCheckingUpdates)
			} else if st.UpdateError != "" {
				statusText = st.UpdateError
				statusColor = mygoui.Hex("#DC2626")
			}
			mygoui.Text(c, statusText).Grow(1).FontSize(12).TextColor(statusColor)

			busy := st.UpdateChecking || st.UpdateInstalling
			if st.UpdateAvailableVersion != "" {
				installBtn := mygoui.PrimaryButton(c, i18n.T(lang, i18n.KeySettingsInstallUpdateBtn)).
					Key("install-update-btn").
					Disabled(busy)
				if installBtn.Clicked() && !busy && hooks.OnInstallUpdate != nil {
					hooks.OnInstallUpdate()
				}
			}

			btn := mygoui.Button(c, i18n.T(lang, i18n.KeySettingsCheckUpdatesBtn)).
				Key("check-updates-btn").
				Disabled(busy)
			if btn.Clicked() && !busy && hooks.OnCheckForUpdates != nil {
				hooks.OnCheckForUpdates()
			}
		})
	})

	renderSettingsCard(c, func() {
		mygoui.Row(c).FillWidth().AlignItems(mygoui.Center).Gap(12).Children(func() {
			mygoui.Column(c).Grow(1).Gap(2).Children(func() {
				mygoui.Text(c, i18n.T(lang, i18n.KeySettingsWelcomeGuideTitle)).FontSize(13).Bold().TextColor(theme.Text)
				mygoui.Text(c, i18n.T(lang, i18n.KeySettingsWelcomeGuideDesc)).FontSize(11.5).TextColor(theme.TextMuted)
			})
			if mygoui.Button(c, i18n.T(lang, i18n.KeySettingsShowWelcomeGuide)).
				Key("show-welcome-guide-btn").
				Clicked() && hooks.OnOpenOnboarding != nil {
				hooks.OnOpenOnboarding()
			}
		})
	})
}

func renderSettingsCard(c *mygoui.Context, body func()) {
	theme := c.Theme()
	mygoui.Column(c).
		FillWidth().
		Padding(14, 16).
		Gap(10).
		Radius(10).
		Background(theme.Surface).
		Border(1, theme.Border).
		Children(body)
}

func renderSettingsDivider(c *mygoui.Context) {
	theme := c.Theme()
	mygoui.Box(c).FillWidth().Height(1).Background(theme.Border.Alpha(0.6))
}

func renderSettingsSwitchRow(
	c *mygoui.Context,
	key string,
	title string,
	desc string,
	value bool,
	onChange func(bool),
) {
	theme := c.Theme()
	v := value
	mygoui.Row(c).FillWidth().AlignItems(mygoui.Center).Gap(14).Children(func() {
		labelCol := mygoui.Column(c).
			Key(key + "-label").
			Grow(1).
			Shrink(1).
			Gap(2).
			Cursor(mygoui.CursorPointer)
		labelCol.Children(func() {
			mygoui.Text(c, title).FontSize(13).Bold().TextColor(theme.Text)
			if desc != "" {
				mygoui.Text(c, desc).FontSize(11.5).TextColor(theme.TextMuted)
			}
		})
		sw := mygoui.Switch(c.Key(key), &v).Label(title)
		if sw.Changed() && onChange != nil {
			onChange(v)
		} else if labelCol.Clicked() && onChange != nil {
			onChange(!v)
		}
	})
}

func renderSettingsSegmentRow(
	c *mygoui.Context,
	title string,
	desc string,
	options []segmentOption,
	activeValue string,
	onSelect func(string),
) {
	theme := c.Theme()
	mygoui.Column(c).FillWidth().Gap(8).Children(func() {
		mygoui.Column(c).FillWidth().Gap(2).Children(func() {
			mygoui.Text(c, title).FontSize(13).Bold().TextColor(theme.Text)
			if desc != "" {
				mygoui.Text(c, desc).FontSize(11.5).TextColor(theme.TextMuted)
			}
		})
		mygoui.Row(c).Gap(6).AlignItems(mygoui.Center).Children(func() {
			for _, opt := range options {
				o := opt
				active := o.Value == activeValue
				bg := theme.Background
				fg := theme.TextMuted
				border := theme.Border
				if active {
					bg = theme.Accent.Alpha(0.16)
					fg = theme.Accent
					border = theme.Accent.Alpha(0.55)
				}
				btn := mygoui.ButtonBase(c).
					Key(o.Key).
					Height(28).
					Padding(0, 12).
					Radius(7).
					Background(bg).
					Border(1, border).
					Cursor(mygoui.CursorPointer).
					Label(title + ": " + o.Label).
					Children(func() {
						txt := mygoui.Text(c, o.Label).FontSize(12).TextColor(fg)
						if active {
							txt.Bold()
						}
					})
				if btn.Clicked() && !active && onSelect != nil {
					onSelect(o.Value)
				}
			}
		})
	})
}
