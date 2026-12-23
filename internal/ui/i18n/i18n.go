package i18n

import (
	"fmt"
	"strings"
)

type Lang string

const (
	LangEn     Lang = "en"
	LangZhHans Lang = "zh-Hans"
)

type Key string

const (
	KeySearchPlaceholder    Key = "panel.search.placeholder"
	KeySearchLabel          Key = "panel.search.label"
	KeySearchClear          Key = "panel.search.clear"
	KeyFilterCount          Key = "panel.filter.count"
	KeyFilterToggleLabel    Key = "panel.filter.toggle_label"
	KeyClipboardHistory     Key = "panel.tab.history"
	KeyPaused               Key = "panel.paused"
	KeyResumeCaptureLabel   Key = "panel.paused.resume_label"
	KeyNewPinboard          Key = "panel.new_pinboard"
	KeyMoreOptions          Key = "panel.more_options"
	KeyMenuSettings         Key = "panel.menu.settings"
	KeyMenuPauseCapture     Key = "panel.menu.pause_capture"
	KeyMenuResumeCapture    Key = "panel.menu.resume_capture"
	KeyMenuClearHistory     Key = "panel.menu.clear_history"
	KeyMenuQuit             Key = "panel.menu.quit"
	KeyPinboardEdit         Key = "panel.pinboard.edit"
	KeyPinboardDelete       Key = "panel.pinboard.delete"
	KeyLoadMore             Key = "panel.load_more"
	KeyLoadingMore          Key = "panel.loading_more"

	KeyFilterTypeLabel      Key = "filter.type_label"
	KeyFilterDateLabel      Key = "filter.date_label"
	KeyFilterAppLabel       Key = "filter.app_label"
	KeyFilterSuggestLabel   Key = "filter.suggest_label"
	KeyFilterClear          Key = "filter.clear"
	KeyFilterClearAll       Key = "filter.clear_all"
	KeyDateAny              Key = "filter.date.any"
	KeyDateToday            Key = "filter.date.today"
	KeyDate7Days            Key = "filter.date.7d"
	KeyDate30Days           Key = "filter.date.30d"

	KeyNoticeHistoryCleared     Key = "notice.history_cleared"
	KeyNoticeAccessibilityFallb Key = "notice.accessibility_fallback"
	KeyNoticeAccessibilityReady Key = "notice.accessibility_ready"
	KeyGrantAccessibility       Key = "notice.grant_accessibility"
	KeyDismissNotice            Key = "notice.dismiss"
	KeyEmptyNoMatchTitle        Key = "empty.no_match.title"
	KeyEmptyNoMatchSubtitle     Key = "empty.no_match.subtitle"
	KeyEmptyPinboardTitle       Key = "empty.pinboard.title"
	KeyEmptyPinboardSubtitle    Key = "empty.pinboard.subtitle"
	KeyEmptyHistoryTitle        Key = "empty.history.title"
	KeyEmptyHistorySubtitle     Key = "empty.history.subtitle"

	KeyKindText             Key = "card.kind.text"
	KeyKindRichText         Key = "card.kind.rich_text"
	KeyKindLink             Key = "card.kind.link"
	KeyKindImage            Key = "card.kind.image"
	KeyKindFile             Key = "card.kind.file"
	KeyKindColor            Key = "card.kind.color"
	KeyKindClip             Key = "card.kind.clip"
	KeyCardClickToRename    Key = "card.click_to_rename"
	KeyCardEmptyText        Key = "card.empty_text"
	KeyCardFormattedContent Key = "card.formatted_content"
	KeyCardMoreFiles        Key = "card.more_files"
	KeyCardCharSingular     Key = "card.char.singular"
	KeyCardCharPlural       Key = "card.char.plural"
	KeyCardFileSingular     Key = "card.file.singular"
	KeyCardFilePlural       Key = "card.file.plural"
	KeyCardFolderSingular   Key = "card.folder.singular"
	KeyCardFileWithSize     Key = "card.file.with_size"
	KeyCardFileCountOnly    Key = "card.file.count_only"
	KeyTimeJustNow          Key = "card.time.just_now"
	KeyTimeMinutesAgo       Key = "card.time.minutes_ago"
	KeyTimeHoursAgo         Key = "card.time.hours_ago"
	KeyTimeDaysAgo          Key = "card.time.days_ago"
	KeyCardPasteAction      Key = "card.paste_action"
	KeyCardPasteCount       Key = "card.paste_count"
	KeyCardMenuPaste        Key = "card.menu.paste"
	KeyCardMenuPasteTo      Key = "card.menu.paste_to"
	KeyCardMenuPastePlain   Key = "card.menu.paste_plain"
	KeyCardMenuEdit         Key = "card.menu.edit"
	KeyCardMenuShare        Key = "card.menu.share"
	KeyCardMenuCopy         Key = "card.menu.copy"
	KeyCardMenuOpen         Key = "card.menu.open"
	KeyCardMenuPinTo        Key = "card.menu.pin_to"
	KeyCardMenuNewPinboard  Key = "card.menu.new_pinboard"
	KeyCardMenuUnpin        Key = "card.menu.unpin"
	KeyCardMenuRename       Key = "card.menu.rename"
	KeyCardMenuPreview      Key = "card.menu.preview"
	KeyCardMenuDelete       Key = "card.menu.delete"

	KeyPreviewClose    Key = "preview.close"
	KeyPreviewEdit     Key = "preview.edit"
	KeyPreviewRotateLeft  Key = "preview.rotate_left"
	KeyPreviewRotateRight Key = "preview.rotate_right"
	KeyPreviewLoading  Key = "preview.loading"
	KeyPreviewEmpty    Key = "preview.empty"
	KeyPreviewFailed   Key = "preview.failed"
	KeyPreviewStats    Key = "preview.stats"
	KeyPreviewRichHint Key = "preview.rich_hint"

	KeyModalClearHistoryTitle   Key = "modal.clear_history.title"
	KeyModalClearHistoryBody    Key = "modal.clear_history.body"
	KeyModalClearHistoryConfirm Key = "modal.clear_history.confirm"
	KeyModalDeletePBTitle       Key = "modal.delete_pb.title"
	KeyModalDeletePBBody        Key = "modal.delete_pb.body"
	KeyModalDeletePBConfirm     Key = "modal.delete_pb.confirm"
	KeyModalRenameClipTitle     Key = "modal.rename_clip.title"
	KeyModalRenameClipPlace     Key = "modal.rename_clip.placeholder"
	KeyModalCreateTextTitle     Key = "modal.create_text.title"
	KeyModalCreateTextPlace     Key = "modal.create_text.placeholder"
	KeyModalCreatePBTitle       Key = "modal.create_pb.title"
	KeyModalEditPBTitle         Key = "modal.edit_pb.title"
	KeyModalPBNamePlace         Key = "modal.pb.placeholder"
	KeyButtonCancel             Key = "button.cancel"
	KeyButtonSave               Key = "button.save"
	KeyButtonCreate             Key = "button.create"
	KeyButtonDelete             Key = "button.delete"
	KeyButtonApply              Key = "button.apply"
	KeyButtonReset              Key = "button.reset"
	KeyButtonClear              Key = "button.clear"
	KeyButtonAdd                Key = "button.add"
	KeyButtonRemove             Key = "button.remove"

	KeyTrayShow          Key = "tray.show"
	KeyTraySettings      Key = "tray.settings"
	KeyTrayOpenAtLogin   Key = "tray.open_at_login"
	KeyTrayTooltip       Key = "tray.tooltip"
	KeyTrayTooltipPaused Key = "tray.tooltip_paused"

	KeySettingsTitle                  Key = "settings.title"
	KeySettingsTabGeneral             Key = "settings.tab.general"
	KeySettingsTabShortcuts           Key = "settings.tab.shortcuts"
	KeySettingsTabPrivacy             Key = "settings.tab.privacy"
	KeySettingsTabData                Key = "settings.tab.data"
	KeySettingsOpenAtLogin            Key = "settings.general.open_at_login"
	KeySettingsOpenAtLoginDesc        Key = "settings.general.open_at_login_desc"
	KeySettingsShowTrayIcon           Key = "settings.general.show_tray_icon"
	KeySettingsShowTrayIconDesc       Key = "settings.general.show_tray_icon_desc"
	KeySettingsRetention              Key = "settings.general.retention"
	KeySettingsRetentionDesc          Key = "settings.general.retention_desc"
	KeySettingsRetention1Day          Key = "settings.general.retention.1_day"
	KeySettingsRetention1Week         Key = "settings.general.retention.1_week"
	KeySettingsRetention1Month        Key = "settings.general.retention.1_month"
	KeySettingsRetention1Year         Key = "settings.general.retention.1_year"
	KeySettingsRetentionForever       Key = "settings.general.retention.forever"
	KeySettingsSoundEffects           Key = "settings.general.sound"
	KeySettingsSoundEffectsDesc       Key = "settings.general.sound_desc"
	KeySettingsAppearance             Key = "settings.general.appearance"
	KeySettingsAppearanceSystem       Key = "settings.general.appearance.system"
	KeySettingsAppearanceLight        Key = "settings.general.appearance.light"
	KeySettingsAppearanceDark         Key = "settings.general.appearance.dark"
	KeySettingsLanguage               Key = "settings.general.language"
	KeySettingsLanguageAuto           Key = "settings.general.language.auto"
	KeySettingsLanguageZhHans         Key = "settings.general.language.zh_hans"
	KeySettingsLanguageEn             Key = "settings.general.language.en"
	KeySettingsAlwaysPlainText        Key = "settings.general.always_plain"
	KeySettingsAlwaysPlainTextDesc    Key = "settings.general.always_plain_desc"
	KeySettingsReopenBehavior         Key = "settings.general.reopen_behavior"
	KeySettingsReopenClose            Key = "settings.general.reopen.close"
	KeySettingsReopenNextPinboard     Key = "settings.general.reopen.next_pinboard"

	KeySettingsShortcutsGlobalTitle   Key = "settings.shortcuts.global_title"
	KeySettingsShortcutsNavTitle      Key = "settings.shortcuts.nav_title"
	KeySettingsShortcutsModTitle      Key = "settings.shortcuts.mod_title"
	KeySettingsToggleShortcut         Key = "settings.shortcuts.toggle"
	KeySettingsToggleShortcutPlace    Key = "settings.shortcuts.toggle_placeholder"
	KeySettingsPauseShortcut          Key = "settings.shortcuts.pause"
	KeySettingsPauseShortcutPlace     Key = "settings.shortcuts.pause_placeholder"
	KeySettingsPrevPinboardShortcut   Key = "settings.shortcuts.prev_pb"
	KeySettingsNextPinboardShortcut   Key = "settings.shortcuts.next_pb"
	KeySettingsPlainTextModifier      Key = "settings.shortcuts.plain_modifier"
	KeySettingsQuickPasteModifier     Key = "settings.shortcuts.quick_modifier"
	KeySettingsModShift               Key = "settings.shortcuts.mod.shift"
	KeySettingsModAlt                 Key = "settings.shortcuts.mod.alt"
	KeySettingsModCmdOrCtrl           Key = "settings.shortcuts.mod.cmd_or_ctrl"
	KeySettingsShortcutSaved          Key = "settings.shortcuts.saved"
	KeySettingsShortcutEmptyToggle    Key = "settings.shortcuts.error_empty_toggle"
	KeySettingsShortcutDuplicate      Key = "settings.shortcuts.error_duplicate"
	KeySettingsShortcutRegisterFailed Key = "settings.shortcuts.error_register"

	KeySettingsIgnoreConfidential     Key = "settings.privacy.ignore_confidential"
	KeySettingsIgnoreConfidentialDesc Key = "settings.privacy.ignore_confidential_desc"
	KeySettingsIgnoreTransient        Key = "settings.privacy.ignore_transient"
	KeySettingsIgnoreTransientDesc    Key = "settings.privacy.ignore_transient_desc"
	KeySettingsScreenSharing          Key = "settings.privacy.screen_sharing"
	KeySettingsScreenSharingDesc      Key = "settings.privacy.screen_sharing_desc"
	KeySettingsFetchLinkPreviews      Key = "settings.privacy.fetch_links"
	KeySettingsFetchLinkPreviewsDesc  Key = "settings.privacy.fetch_links_desc"
	KeySettingsIgnoredAppsTitle       Key = "settings.privacy.ignored_apps_title"
	KeySettingsIgnoredAppsDesc        Key = "settings.privacy.ignored_apps_desc"
	KeySettingsIgnoredAppsEmpty       Key = "settings.privacy.ignored_apps_empty"
	KeySettingsIgnoredAppsQuickAdd    Key = "settings.privacy.ignored_apps_quick_add"
	KeySettingsIgnoredAppsPlaceholder Key = "settings.privacy.ignored_apps_placeholder"
	KeySettingsIgnoredAppsInvalid     Key = "settings.privacy.ignored_apps_invalid"
	KeySettingsClearHistoryTitle      Key = "settings.privacy.clear_history_title"
	KeySettingsClearHistoryDesc       Key = "settings.privacy.clear_history_desc"
	KeySettingsClearHistoryBtn        Key = "settings.privacy.clear_history_btn"
	KeySettingsClearHistoryConfirm    Key = "settings.privacy.clear_history_confirm"

	KeySettingsDataDirTitle           Key = "settings.data.dir_title"
	KeySettingsDataDirDesc            Key = "settings.data.dir_desc"
	KeySettingsOpenDataFolder         Key = "settings.data.open_folder"
	KeySettingsAutoCheckUpdates       Key = "settings.data.auto_updates"
	KeySettingsAutoCheckUpdatesDesc   Key = "settings.data.auto_updates_desc"
	KeySettingsCheckUpdatesBtn        Key = "settings.data.check_updates_btn"
	KeySettingsCheckingUpdates        Key = "settings.data.checking_updates"
	KeySettingsUpdaterDisabled        Key = "settings.data.updater_disabled"
	KeySettingsUpToDate               Key = "settings.data.up_to_date"
	KeySettingsUpdateAvailable        Key = "settings.data.update_available"
	KeySettingsUpdateFailed           Key = "settings.data.update_failed"
	KeySettingsInstallUpdateBtn       Key = "settings.data.install_update_btn"
	KeySettingsInstallingUpdate       Key = "settings.data.installing_update"
	KeySettingsInstallFailed          Key = "settings.data.install_failed"
	KeySettingsWelcomeGuideTitle      Key = "settings.data.welcome_guide_title"
	KeySettingsWelcomeGuideDesc       Key = "settings.data.welcome_guide_desc"
	KeySettingsShowWelcomeGuide       Key = "settings.data.show_welcome_guide"

	KeyOnboardingTitle                Key = "onboarding.title"
	KeyOnboardingStepProgress         Key = "onboarding.step_progress"
	KeyOnboardingSkip                 Key = "onboarding.skip"
	KeyOnboardingBack                 Key = "onboarding.back"
	KeyOnboardingNext                 Key = "onboarding.next"
	KeyOnboardingFinish               Key = "onboarding.finish"
	KeyOnboardingMacWelcomeTitle      Key = "onboarding.mac.welcome.title"
	KeyOnboardingMacWelcomeBody       Key = "onboarding.mac.welcome.body"
	KeyOnboardingMacShortcutHint      Key = "onboarding.mac.welcome.shortcut_hint"
	KeyOnboardingMacAccessTitle       Key = "onboarding.mac.access.title"
	KeyOnboardingMacAccessBody        Key = "onboarding.mac.access.body"
	KeyOnboardingMacAccessGranted     Key = "onboarding.mac.access.granted"
	KeyOnboardingMacAccessNotGranted  Key = "onboarding.mac.access.not_granted"
	KeyOnboardingMacAccessGuideBtn    Key = "onboarding.mac.access.guide_btn"
	KeyOnboardingMacAccessFallback    Key = "onboarding.mac.access.fallback"
	KeyOnboardingMacClipboardTitle    Key = "onboarding.mac.clipboard.title"
	KeyOnboardingMacClipboardBody     Key = "onboarding.mac.clipboard.body"
	KeyOnboardingMacClipboardNote     Key = "onboarding.mac.clipboard.note"
	KeyOnboardingWinWelcomeTitle      Key = "onboarding.win.welcome.title"
	KeyOnboardingWinWelcomeBody       Key = "onboarding.win.welcome.body"
	KeyOnboardingWinShortcutHint      Key = "onboarding.win.welcome.shortcut_hint"
	KeyOnboardingWinSetupTitle        Key = "onboarding.win.setup.title"
	KeyOnboardingWinSetupBody         Key = "onboarding.win.setup.body"
	KeyOnboardingWinPrivacySummary    Key = "onboarding.win.setup.privacy_summary"
)

var catalog = map[Lang]map[Key]string{
	LangEn: {
		KeySearchPlaceholder:    "Search...",
		KeySearchLabel:          "Search clipboard history",
		KeySearchClear:          "Clear search",
		KeyFilterCount:          "Filter · %d",
		KeyFilterToggleLabel:    "Toggle filters",
		KeyClipboardHistory:     "Clipboard History",
		KeyPaused:               "Paused",
		KeyResumeCaptureLabel:   "Resume clipboard capture",
		KeyNewPinboard:          "New Pinboard",
		KeyMoreOptions:          "More options",
		KeyMenuSettings:         "Settings…",
		KeyMenuPauseCapture:     "Pause Capture",
		KeyMenuResumeCapture:    "Resume Capture",
		KeyMenuClearHistory:     "Clear History",
		KeyMenuQuit:             "Quit OpenPaste",
		KeyPinboardEdit:         "Edit Pinboard",
		KeyPinboardDelete:       "Delete Pinboard",
		KeyLoadMore:             "Load more",
		KeyLoadingMore:          "Loading…",

		KeyFilterTypeLabel:      "Type:",
		KeyFilterDateLabel:      "Date:",
		KeyFilterAppLabel:       "App:",
		KeyFilterSuggestLabel:   "Filter by:",
		KeyFilterClear:          "Clear",
		KeyFilterClearAll:       "Clear Search & Filters",
		KeyDateAny:              "Any Time",
		KeyDateToday:            "Today",
		KeyDate7Days:            "7 Days",
		KeyDate30Days:           "30 Days",

		KeyNoticeHistoryCleared:     "Clipboard history cleared.",
		KeyNoticeAccessibilityFallb: "Copied to clipboard. Enable Accessibility permission for direct paste.",
		KeyNoticeAccessibilityReady: "Accessibility enabled. Direct paste is ready.",
		KeyGrantAccessibility:       "Grant Accessibility",
		KeyDismissNotice:            "Dismiss notice",
		KeyEmptyNoMatchTitle:        "No matching clips",
		KeyEmptyNoMatchSubtitle:     "Try another keyword or clear the active filters.",
		KeyEmptyPinboardTitle:       "Pinboard is empty",
		KeyEmptyPinboardSubtitle:    "Drag cards onto this tab to save them permanently.",
		KeyEmptyHistoryTitle:        "No clipboard history yet",
		KeyEmptyHistorySubtitle:     "Copy text, links, images, files, or colors to see them here.",

		KeyKindText:             "Text",
		KeyKindRichText:         "Rich Text",
		KeyKindLink:             "Link",
		KeyKindImage:            "Image",
		KeyKindFile:             "File",
		KeyKindColor:            "Color",
		KeyKindClip:             "Clip",
		KeyCardClickToRename:    "Click to rename",
		KeyCardEmptyText:        "Empty text",
		KeyCardFormattedContent: "Formatted content",
		KeyCardMoreFiles:        "+%d more",
		KeyCardCharSingular:     "1 char",
		KeyCardCharPlural:       "%d chars",
		KeyCardFileSingular:     "file",
		KeyCardFilePlural:       "files",
		KeyCardFolderSingular:   "folder",
		KeyCardFileWithSize:     "%d %s · %s",
		KeyCardFileCountOnly:    "%d %s",
		KeyTimeJustNow:          "Just now",
		KeyTimeMinutesAgo:       "%dm ago",
		KeyTimeHoursAgo:         "%dh ago",
		KeyTimeDaysAgo:          "%dd ago",
		KeyCardPasteAction:      "Paste ↩",
		KeyCardPasteCount:       "Paste %d",
		KeyCardMenuPaste:        "Paste",
		KeyCardMenuPasteTo:      "Paste to %s",
		KeyCardMenuPastePlain:   "Paste as Plain Text",
		KeyCardMenuEdit:         "Edit",
		KeyCardMenuShare:        "Share",
		KeyCardMenuCopy:         "Copy",
		KeyCardMenuOpen:         "Open",
		KeyCardMenuPinTo:        "Pin",
		KeyCardMenuNewPinboard:  "New Pinboard...",
		KeyCardMenuUnpin:        "Remove from Pinboard",
		KeyCardMenuRename:       "Rename",
		KeyCardMenuPreview:      "Preview",
		KeyCardMenuDelete:       "Delete",

		KeyPreviewClose:    "Close preview",
		KeyPreviewEdit:     "Edit",
		KeyPreviewRotateLeft:  "Rotate Left",
		KeyPreviewRotateRight: "Rotate Right",
		KeyPreviewLoading:  "Loading…",
		KeyPreviewEmpty:    "No content to preview",
		KeyPreviewFailed:   "Couldn't load this clip",
		KeyPreviewStats:    "%d characters · %d words · %d lines",
		KeyPreviewRichHint: "Saving replaces the formatting with plain text.",

		KeyModalClearHistoryTitle:   "Clear Clipboard History?",
		KeyModalClearHistoryBody:    "Unpinned history items will be removed. Items saved in Pinboards are kept.",
		KeyModalClearHistoryConfirm: "Clear History",
		KeyModalDeletePBTitle:       "Delete Pinboard?",
		KeyModalDeletePBBody:        "Pinboard \"%s\" and its pinned entries will be removed.",
		KeyModalDeletePBConfirm:     "Delete",
		KeyModalRenameClipTitle:     "Rename Clip",
		KeyModalRenameClipPlace:     "Custom title",
		KeyModalCreateTextTitle:     "New Plain Text Item",
		KeyModalCreateTextPlace:     "Enter plain text...",
		KeyModalCreatePBTitle:       "New Pinboard",
		KeyModalEditPBTitle:         "Edit Pinboard",
		KeyModalPBNamePlace:         "Pinboard name",
		KeyButtonCancel:             "Cancel",
		KeyButtonSave:               "Save",
		KeyButtonCreate:             "Create",
		KeyButtonDelete:             "Delete",
		KeyButtonApply:              "Apply",
		KeyButtonReset:              "Reset",
		KeyButtonClear:              "Clear",
		KeyButtonAdd:                "Add",
		KeyButtonRemove:             "Remove",

		KeyTrayShow:          "Show OpenPaste",
		KeyTraySettings:      "Settings…",
		KeyTrayOpenAtLogin:   "Open at Login",
		KeyTrayTooltip:       "OpenPaste",
		KeyTrayTooltipPaused: "OpenPaste (Paused)",

		KeySettingsTitle:                  "OpenPaste Settings",
		KeySettingsTabGeneral:             "General",
		KeySettingsTabShortcuts:           "Shortcuts",
		KeySettingsTabPrivacy:             "Privacy",
		KeySettingsTabData:                "Data & Updates",
		KeySettingsOpenAtLogin:            "Open at Login",
		KeySettingsOpenAtLoginDesc:        "Automatically start OpenPaste in the background when you sign in.",
		KeySettingsShowTrayIcon:           "Show Menu Bar / Tray Icon",
		KeySettingsShowTrayIconDesc:       "Display quick controls in the system menu bar or notification area.",
		KeySettingsRetention:              "History Retention",
		KeySettingsRetentionDesc:          "Automatically prune older unpinned clips. Pinboard items are never removed.",
		KeySettingsRetention1Day:          "1 Day",
		KeySettingsRetention1Week:         "1 Week",
		KeySettingsRetention1Month:        "1 Month",
		KeySettingsRetention1Year:         "1 Year",
		KeySettingsRetentionForever:       "Forever",
		KeySettingsSoundEffects:           "Sound Effects",
		KeySettingsSoundEffectsDesc:       "Play subtle audio feedback when copying or pasting.",
		KeySettingsAppearance:             "Appearance",
		KeySettingsAppearanceSystem:       "System",
		KeySettingsAppearanceLight:        "Light",
		KeySettingsAppearanceDark:         "Dark",
		KeySettingsLanguage:               "Language",
		KeySettingsLanguageAuto:           "Auto",
		KeySettingsLanguageZhHans:         "简体中文",
		KeySettingsLanguageEn:             "English",
		KeySettingsAlwaysPlainText:        "Always Paste as Plain Text",
		KeySettingsAlwaysPlainTextDesc:    "Strip formatting on Return by default; hold the modifier key to keep rich formatting.",
		KeySettingsReopenBehavior:         "Re-press Summon Hotkey",
		KeySettingsReopenClose:            "Close Panel",
		KeySettingsReopenNextPinboard:     "Next Pinboard",

		KeySettingsShortcutsGlobalTitle:   "Global Shortcuts",
		KeySettingsShortcutsNavTitle:      "Pinboard Navigation",
		KeySettingsShortcutsModTitle:      "Paste Modifiers",
		KeySettingsToggleShortcut:         "Toggle Panel",
		KeySettingsToggleShortcutPlace:    "e.g. CmdOrCtrl+Shift+V",
		KeySettingsPauseShortcut:          "Pause / Resume Capture",
		KeySettingsPauseShortcutPlace:     "Optional (e.g. CmdOrCtrl+Alt+P)",
		KeySettingsPrevPinboardShortcut:   "Previous Pinboard",
		KeySettingsNextPinboardShortcut:   "Next Pinboard",
		KeySettingsPlainTextModifier:      "Plain Text Paste Modifier",
		KeySettingsQuickPasteModifier:     "Quick Paste Modifier (1–9)",
		KeySettingsModShift:               "Shift",
		KeySettingsModAlt:                 "Alt",
		KeySettingsModCmdOrCtrl:           "Cmd / Ctrl",
		KeySettingsShortcutSaved:          "Shortcuts updated.",
		KeySettingsShortcutEmptyToggle:    "Toggle Panel shortcut cannot be empty.",
		KeySettingsShortcutDuplicate:      "Toggle Panel and Pause Capture shortcuts must be different.",
		KeySettingsShortcutRegisterFailed: "Could not register shortcut \"%s\": %v",

		KeySettingsIgnoreConfidential:     "Ignore Confidential Content",
		KeySettingsIgnoreConfidentialDesc: "Skip password managers and concealed clipboard items automatically.",
		KeySettingsIgnoreTransient:        "Ignore Transient & Auto-Generated Content",
		KeySettingsIgnoreTransientDesc:    "Skip temporary clipboard entries created by background tools.",
		KeySettingsScreenSharing:          "Show Panel During Screen Sharing & Recording",
		KeySettingsScreenSharingDesc:      "When off, OpenPaste stays hidden from screen recordings and video calls.",
		KeySettingsFetchLinkPreviews:      "Fetch Link Previews",
		KeySettingsFetchLinkPreviewsDesc:  "Load page titles, icons, and preview images for links. Turn off for fully offline mode with zero network requests.",
		KeySettingsIgnoredAppsTitle:       "Ignored Applications",
		KeySettingsIgnoredAppsDesc:        "Copies made inside these applications will not be recorded.",
		KeySettingsIgnoredAppsEmpty:       "No ignored applications yet.",
		KeySettingsIgnoredAppsQuickAdd:    "Quick add from recent apps:",
		KeySettingsIgnoredAppsPlaceholder: "App ID (e.g. com.apple.keychainaccess or keepassxc.exe)",
		KeySettingsIgnoredAppsInvalid:     "Enter a valid application identifier.",
		KeySettingsClearHistoryTitle:      "Clear Clipboard History",
		KeySettingsClearHistoryDesc:       "Remove all unpinned history items. Items saved in Pinboards are preserved.",
		KeySettingsClearHistoryBtn:        "Clear Clipboard History…",
		KeySettingsClearHistoryConfirm:    "Confirm Clear History",

		KeySettingsDataDirTitle:           "Local Data Directory",
		KeySettingsDataDirDesc:            "All clipboard history, thumbnails, and settings stay strictly on your device.",
		KeySettingsOpenDataFolder:         "Open Data Folder",
		KeySettingsAutoCheckUpdates:       "Auto Check for Updates",
		KeySettingsAutoCheckUpdatesDesc:   "Periodically check GitHub Releases for signed OpenPaste updates.",
		KeySettingsCheckUpdatesBtn:        "Check for Updates",
		KeySettingsCheckingUpdates:        "Checking for updates…",
		KeySettingsUpdaterDisabled:        "Automatic updates are not configured in this build.",
		KeySettingsUpToDate:               "You are running the latest version.",
		KeySettingsUpdateAvailable:        "Update available: %s",
		KeySettingsUpdateFailed:           "Update check failed: %v",
		KeySettingsInstallUpdateBtn:       "Install & Relaunch",
		KeySettingsInstallingUpdate:       "Downloading & installing update…",
		KeySettingsInstallFailed:          "Update install failed: %v",
		KeySettingsWelcomeGuideTitle:      "Welcome Guide",
		KeySettingsWelcomeGuideDesc:       "Review the first-run setup and direct paste permissions anytime.",
		KeySettingsShowWelcomeGuide:       "Show Welcome Guide",

		KeyOnboardingTitle:               "Welcome to OpenPaste",
		KeyOnboardingStepProgress:        "Step %d of %d",
		KeyOnboardingSkip:                "Skip",
		KeyOnboardingBack:                "Back",
		KeyOnboardingNext:                "Next",
		KeyOnboardingFinish:              "Get Started",
		KeyOnboardingMacWelcomeTitle:     "Your Clipboard, Always Within Reach",
		KeyOnboardingMacWelcomeBody:      "OpenPaste keeps a local, searchable card strip of everything you copy—text, links, images, files, and colors—without stealing focus from your current app.",
		KeyOnboardingMacShortcutHint:     "Press ⌃⌘V anytime to summon the bottom panel",
		KeyOnboardingMacAccessTitle:      "Enable Direct Paste",
		KeyOnboardingMacAccessBody:       "Grant Accessibility permission so pressing Return pastes straight into your active app.",
		KeyOnboardingMacAccessGranted:    "Accessibility Permission Granted",
		KeyOnboardingMacAccessNotGranted: "Accessibility Permission Not Granted Yet",
		KeyOnboardingMacAccessGuideBtn:   "Open System Settings Guide",
		KeyOnboardingMacAccessFallback:   "You can skip this step—OpenPaste will copy selected clips to your clipboard instead.",
		KeyOnboardingMacClipboardTitle:   "Background Clipboard Access (macOS 15.4+)",
		KeyOnboardingMacClipboardBody:    "On macOS 15.4 and newer, macOS may ask to allow OpenPaste to read the clipboard in the background. Choose Always Allow so your clipboard history stays complete.",
		KeyOnboardingMacClipboardNote:    "All data stays 100% local on your Mac. Password managers and screen recordings are protected by default.",
		KeyOnboardingWinWelcomeTitle:     "Your Clipboard, Always Within Reach",
		KeyOnboardingWinWelcomeBody:      "OpenPaste keeps a local, searchable card strip of everything you copy—text, links, images, files, and colors—without interrupting your active window.",
		KeyOnboardingWinShortcutHint:     "Press Ctrl+Shift+V anytime (independent of Windows Win+V)",
		KeyOnboardingWinSetupTitle:       "Startup & Privacy Defaults",
		KeyOnboardingWinSetupBody:        "Choose whether OpenPaste launches when you sign in, and confirm your local privacy protections.",
		KeyOnboardingWinPrivacySummary:   "Confidential & transient clipboard entries are skipped automatically, and the panel stays hidden during screen sharing by default.",
	},

	LangZhHans: {
		KeySearchPlaceholder:    "搜索…",
		KeySearchLabel:          "搜索剪贴板历史",
		KeySearchClear:          "清除搜索",
		KeyFilterCount:          "筛选 · %d",
		KeyFilterToggleLabel:    "切换筛选栏",
		KeyClipboardHistory:     "剪贴板历史",
		KeyPaused:               "已暂停",
		KeyResumeCaptureLabel:   "恢复剪贴板采集",
		KeyNewPinboard:          "新建 Pinboard",
		KeyMoreOptions:          "更多选项",
		KeyMenuSettings:         "设置…",
		KeyMenuPauseCapture:     "暂停采集",
		KeyMenuResumeCapture:    "恢复采集",
		KeyMenuClearHistory:     "清空历史",
		KeyMenuQuit:             "退出 OpenPaste",
		KeyPinboardEdit:         "编辑 Pinboard",
		KeyPinboardDelete:       "删除 Pinboard",
		KeyLoadMore:             "加载更多",
		KeyLoadingMore:          "加载中…",

		KeyFilterTypeLabel:      "类型：",
		KeyFilterDateLabel:      "时间：",
		KeyFilterAppLabel:       "应用：",
		KeyFilterSuggestLabel:   "快捷筛选：",
		KeyFilterClear:          "清除",
		KeyFilterClearAll:       "清除搜索与筛选",
		KeyDateAny:              "全部时间",
		KeyDateToday:            "今天",
		KeyDate7Days:            "近 7 天",
		KeyDate30Days:           "近 30 天",

		KeyNoticeHistoryCleared:     "已清空剪贴板历史。",
		KeyNoticeAccessibilityFallb: "已复制到剪贴板。开启「辅助功能」权限即可直接粘贴。",
		KeyNoticeAccessibilityReady: "辅助功能已授权，直接粘贴已就绪。",
		KeyGrantAccessibility:       "开启辅助功能",
		KeyDismissNotice:            "关闭提示",
		KeyEmptyNoMatchTitle:        "没有匹配的条目",
		KeyEmptyNoMatchSubtitle:     "试试其他关键词或清除当前筛选条件。",
		KeyEmptyPinboardTitle:       "此 Pinboard 暂无条目",
		KeyEmptyPinboardSubtitle:    "将卡片拖到此标签即可永久固定保存。",
		KeyEmptyHistoryTitle:        "暂无剪贴板历史",
		KeyEmptyHistorySubtitle:     "复制文本、链接、图片、文件或颜色值后将显示在这里。",

		KeyKindText:             "文本",
		KeyKindRichText:         "富文本",
		KeyKindLink:             "链接",
		KeyKindImage:            "图片",
		KeyKindFile:             "文件",
		KeyKindColor:            "颜色",
		KeyKindClip:             "条目",
		KeyCardClickToRename:    "点击重命名",
		KeyCardEmptyText:        "空文本",
		KeyCardFormattedContent: "富文本内容",
		KeyCardMoreFiles:        "另有 %d 项",
		KeyCardCharSingular:     "1 字符",
		KeyCardCharPlural:       "%d 字符",
		KeyCardFileSingular:     "个文件",
		KeyCardFilePlural:       "个文件",
		KeyCardFolderSingular:   "个文件夹",
		KeyCardFileWithSize:     "%d %s · %s",
		KeyCardFileCountOnly:    "%d %s",
		KeyTimeJustNow:          "刚刚",
		KeyTimeMinutesAgo:       "%d 分钟前",
		KeyTimeHoursAgo:         "%d 小时前",
		KeyTimeDaysAgo:          "%d 天前",
		KeyCardPasteAction:      "粘贴 ↩",
		KeyCardPasteCount:       "粘贴 %d 条",
		KeyCardMenuPaste:        "粘贴",
		KeyCardMenuPasteTo:      "粘贴到 %s",
		KeyCardMenuPastePlain:   "以纯文本粘贴",
		KeyCardMenuEdit:         "编辑",
		KeyCardMenuShare:        "分享",
		KeyCardMenuCopy:         "复制",
		KeyCardMenuOpen:         "打开",
		KeyCardMenuPinTo:        "固定",
		KeyCardMenuNewPinboard:  "新建 Pinboard…",
		KeyCardMenuUnpin:        "从 Pinboard 移除",
		KeyCardMenuRename:       "重命名",
		KeyCardMenuPreview:      "预览",
		KeyCardMenuDelete:       "删除",

		KeyPreviewClose:    "关闭预览",
		KeyPreviewEdit:     "编辑",
		KeyPreviewRotateLeft:  "向左旋转",
		KeyPreviewRotateRight: "向右旋转",
		KeyPreviewLoading:  "载入中…",
		KeyPreviewEmpty:    "没有可预览的内容",
		KeyPreviewFailed:   "无法载入该条目",
		KeyPreviewStats:    "%d 个字符 · %d 单词 · %d 行",
		KeyPreviewRichHint: "保存后将丢弃原有格式，转为纯文本。",

		KeyModalClearHistoryTitle:   "清空剪贴板历史？",
		KeyModalClearHistoryBody:    "将移除所有未固定的历史条目，Pinboard 中保存的内容不受影响。",
		KeyModalClearHistoryConfirm: "清空历史",
		KeyModalDeletePBTitle:       "删除 Pinboard？",
		KeyModalDeletePBBody:        "将删除 Pinboard「%s」并移除其中的固定条目。",
		KeyModalDeletePBConfirm:     "删除",
		KeyModalRenameClipTitle:     "重命名条目",
		KeyModalRenameClipPlace:     "输入自定义标题",
		KeyModalCreateTextTitle:     "新建纯文本条目",
		KeyModalCreateTextPlace:     "输入纯文本内容…",
		KeyModalCreatePBTitle:       "新建 Pinboard",
		KeyModalEditPBTitle:         "编辑 Pinboard",
		KeyModalPBNamePlace:         "Pinboard 名称",
		KeyButtonCancel:             "取消",
		KeyButtonSave:               "保存",
		KeyButtonCreate:             "创建",
		KeyButtonDelete:             "删除",
		KeyButtonApply:              "应用",
		KeyButtonReset:              "重置",
		KeyButtonClear:              "清除",
		KeyButtonAdd:                "添加",
		KeyButtonRemove:             "移除",

		KeyTrayShow:          "显示 OpenPaste",
		KeyTraySettings:      "设置…",
		KeyTrayOpenAtLogin:   "开机启动",
		KeyTrayTooltip:       "OpenPaste",
		KeyTrayTooltipPaused: "OpenPaste（已暂停）",

		KeySettingsTitle:                  "OpenPaste 设置",
		KeySettingsTabGeneral:             "通用",
		KeySettingsTabShortcuts:           "快捷键",
		KeySettingsTabPrivacy:             "隐私",
		KeySettingsTabData:                "数据与更新",
		KeySettingsOpenAtLogin:            "开机启动",
		KeySettingsOpenAtLoginDesc:        "登录系统后自动在后台启动 OpenPaste。",
		KeySettingsShowTrayIcon:           "显示菜单栏 / 托盘图标",
		KeySettingsShowTrayIconDesc:       "在系统菜单栏或任务栏托盘区域显示快捷入口。",
		KeySettingsRetention:              "历史保留时长",
		KeySettingsRetentionDesc:          "自动清理超期的未固定历史记录，Pinboard 中的条目不受影响。",
		KeySettingsRetention1Day:          "1 天",
		KeySettingsRetention1Week:         "1 周",
		KeySettingsRetention1Month:        "1 个月",
		KeySettingsRetention1Year:         "1 年",
		KeySettingsRetentionForever:       "永久",
		KeySettingsSoundEffects:           "音效反馈",
		KeySettingsSoundEffectsDesc:       "复制或粘贴时播放轻微提示音。",
		KeySettingsAppearance:             "界面外观",
		KeySettingsAppearanceSystem:       "跟随系统",
		KeySettingsAppearanceLight:        "浅色",
		KeySettingsAppearanceDark:         "深色",
		KeySettingsLanguage:               "界面语言",
		KeySettingsLanguageAuto:           "自动",
		KeySettingsLanguageZhHans:         "简体中文",
		KeySettingsLanguageEn:             "English",
		KeySettingsAlwaysPlainText:        "始终粘贴为纯文本",
		KeySettingsAlwaysPlainTextDesc:    "默认按 Return 去格式粘贴，按住修饰键可保留原始格式。",
		KeySettingsReopenBehavior:         "面板已打开时再按呼出键",
		KeySettingsReopenClose:            "关闭面板",
		KeySettingsReopenNextPinboard:     "切换下一个 Pinboard",

		KeySettingsShortcutsGlobalTitle:   "全局快捷键",
		KeySettingsShortcutsNavTitle:      "Pinboard 切换",
		KeySettingsShortcutsModTitle:      "粘贴修饰键",
		KeySettingsToggleShortcut:         "呼出或隐藏面板",
		KeySettingsToggleShortcutPlace:    "例如 CmdOrCtrl+Shift+V",
		KeySettingsPauseShortcut:          "暂停 / 恢复采集",
		KeySettingsPauseShortcutPlace:     "可选（例如 CmdOrCtrl+Alt+P）",
		KeySettingsPrevPinboardShortcut:   "上一个 Pinboard",
		KeySettingsNextPinboardShortcut:   "下一个 Pinboard",
		KeySettingsPlainTextModifier:      "纯文本粘贴修饰键",
		KeySettingsQuickPasteModifier:     "Quick Paste 修饰键（1–9）",
		KeySettingsModShift:               "Shift",
		KeySettingsModAlt:                 "Alt",
		KeySettingsModCmdOrCtrl:           "Cmd / Ctrl",
		KeySettingsShortcutSaved:          "快捷键已更新。",
		KeySettingsShortcutEmptyToggle:    "呼出面板快捷键不能为空。",
		KeySettingsShortcutDuplicate:      "呼出面板与暂停采集快捷键不能相同。",
		KeySettingsShortcutRegisterFailed: "无法注册快捷键「%s」：%v",

		KeySettingsIgnoreConfidential:     "忽略机密内容",
		KeySettingsIgnoreConfidentialDesc: "自动跳过密码管理器及带机密标记的剪贴板写入。",
		KeySettingsIgnoreTransient:        "忽略临时与自动生成内容",
		KeySettingsIgnoreTransientDesc:    "自动跳过工具软件写入的临时剪贴板内容。",
		KeySettingsScreenSharing:          "屏幕共享和录屏时显示面板",
		KeySettingsScreenSharingDesc:      "关闭时，系统录屏与视频会议共享屏幕不会拍到剪贴板面板。",
		KeySettingsFetchLinkPreviews:      "抓取链接预览",
		KeySettingsFetchLinkPreviewsDesc:  "后台获取网页标题、图标与预览图；关闭后进入完全离线模式，零外网请求。",
		KeySettingsIgnoredAppsTitle:       "忽略应用列表",
		KeySettingsIgnoredAppsDesc:        "来自以下应用的复制内容不会被记录。",
		KeySettingsIgnoredAppsEmpty:       "暂未添加忽略应用。",
		KeySettingsIgnoredAppsQuickAdd:    "从最近使用的应用快捷添加：",
		KeySettingsIgnoredAppsPlaceholder: "应用标识（例如 com.apple.keychainaccess 或 keepassxc.exe）",
		KeySettingsIgnoredAppsInvalid:     "请输入有效的应用标识。",
		KeySettingsClearHistoryTitle:      "清空剪贴板历史",
		KeySettingsClearHistoryDesc:       "清除全部未固定历史记录，Pinboard 内条目会完整保留。",
		KeySettingsClearHistoryBtn:        "清空剪贴板历史…",
		KeySettingsClearHistoryConfirm:    "确认清空历史",

		KeySettingsDataDirTitle:           "本地数据目录",
		KeySettingsDataDirDesc:            "所有剪贴板历史、缩略图与设置均严格保存在本机。",
		KeySettingsOpenDataFolder:         "打开数据文件夹",
		KeySettingsAutoCheckUpdates:       "自动检查更新",
		KeySettingsAutoCheckUpdatesDesc:   "定期从 GitHub Releases 检查已签名的 OpenPaste 新版本。",
		KeySettingsCheckUpdatesBtn:        "检查更新",
		KeySettingsCheckingUpdates:        "正在检查更新…",
		KeySettingsUpdaterDisabled:        "当前构建未启用自动更新源。",
		KeySettingsUpToDate:               "当前已是最新版本。",
		KeySettingsUpdateAvailable:        "发现新版本：%s",
		KeySettingsUpdateFailed:           "检查更新失败：%v",
		KeySettingsInstallUpdateBtn:       "安装并重启",
		KeySettingsInstallingUpdate:       "正在下载并安装更新…",
		KeySettingsInstallFailed:          "安装更新失败：%v",
		KeySettingsWelcomeGuideTitle:      "欢迎引导",
		KeySettingsWelcomeGuideDesc:       "随时重新查看首次使用说明与直接粘贴权限引导。",
		KeySettingsShowWelcomeGuide:       "显示欢迎引导",

		KeyOnboardingTitle:               "欢迎使用 OpenPaste",
		KeyOnboardingStepProgress:        "第 %d 步，共 %d 步",
		KeyOnboardingSkip:                "跳过",
		KeyOnboardingBack:                "上一步",
		KeyOnboardingNext:                "下一步",
		KeyOnboardingFinish:              "开始使用",
		KeyOnboardingMacWelcomeTitle:     "你的剪贴板，随时触手可及",
		KeyOnboardingMacWelcomeBody:      "OpenPaste 在本地记录你复制的文本、链接、图片、文件与颜色，通过底部卡片面板快速检索与粘贴，不打断当前工作窗口。",
		KeyOnboardingMacShortcutHint:     "随时按 ⌃⌘V 呼出底部剪贴板面板",
		KeyOnboardingMacAccessTitle:      "开启直接粘贴",
		KeyOnboardingMacAccessBody:       "授予「辅助功能」权限后，按 Return 即可将选中条目直接粘贴到当前光标位置。",
		KeyOnboardingMacAccessGranted:    "已授予辅助功能权限",
		KeyOnboardingMacAccessNotGranted: "尚未授予辅助功能权限",
		KeyOnboardingMacAccessGuideBtn:   "打开系统设置引导",
		KeyOnboardingMacAccessFallback:   "你也可以先跳过此步——未授权时会自动降级为复制到剪贴板。",
		KeyOnboardingMacClipboardTitle:   "后台剪贴板访问（macOS 15.4+）",
		KeyOnboardingMacClipboardBody:    "在 macOS 15.4 及以上系统中，系统可能会弹窗询问是否允许 OpenPaste 后台读取剪贴板，请选择「始终允许」以保持记录完整。",
		KeyOnboardingMacClipboardNote:    "全部数据 100% 存储在本地，默认保护密码管理器内容且录屏不可见。",
		KeyOnboardingWinWelcomeTitle:     "你的剪贴板，随时触手可及",
		KeyOnboardingWinWelcomeBody:      "OpenPaste 在本地记录你复制的文本、链接、图片、文件与颜色，通过底部卡片面板快速检索与粘贴，不抢占当前窗口焦点。",
		KeyOnboardingWinShortcutHint:     "随时按 Ctrl+Shift+V 呼出（与系统 Win+V 互不冲突）",
		KeyOnboardingWinSetupTitle:       "启动项与隐私默认规则",
		KeyOnboardingWinSetupBody:        "选择是否随系统开机启动，并确认默认的本地隐私保护规则。",
		KeyOnboardingWinPrivacySummary:   "默认自动跳过机密与临时剪贴板内容，并在屏幕共享与录屏时隐藏面板。",
	},
}

func Resolve(choice string, systemLocale string) Lang {
	if lang, ok := parseLangTag(choice); ok {
		return lang
	}
	if lang, ok := parseLangTag(systemLocale); ok {
		return lang
	}
	return LangEn
}

func parseLangTag(raw string) (Lang, bool) {
	norm := strings.ToLower(strings.TrimSpace(raw))
	if norm == "" || norm == "auto" {
		return "", false
	}
	if norm == "zh" || strings.HasPrefix(norm, "zh-") || strings.HasPrefix(norm, "zh_") {
		return LangZhHans, true
	}
	if norm == "en" || strings.HasPrefix(norm, "en-") || strings.HasPrefix(norm, "en_") {
		return LangEn, true
	}
	return "", false
}

func T(lang Lang, key Key) string {
	if table, ok := catalog[lang]; ok {
		if val, found := table[key]; found {
			return val
		}
	}
	if val, found := catalog[LangEn][key]; found {
		return val
	}
	return string(key)
}

func Tf(lang Lang, key Key, args ...any) string {
	return fmt.Sprintf(T(lang, key), args...)
}
