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
	KeySearchPlaceholder  Key = "panel.search.placeholder"
	KeySearchLabel        Key = "panel.search.label"
	KeySearchClear        Key = "panel.search.clear"
	KeyFilterCount        Key = "panel.filter.count"
	KeyFilterToggleLabel  Key = "panel.filter.toggle_label"
	KeyClipboardHistory   Key = "panel.tab.history"
	KeyPaused             Key = "panel.paused"
	KeyResumeCaptureLabel Key = "panel.paused.resume_label"
	KeyNewPinboard        Key = "panel.new_pinboard"
	KeyMoreOptions        Key = "panel.more_options"
	KeySwitchToVertical   Key = "panel.layout.to_vertical"
	KeySwitchToHorizontal Key = "panel.layout.to_horizontal"
	KeyMenuVerticalStyle  Key = "panel.menu.vertical_style"
	KeyMenuSettings       Key = "panel.menu.settings"
	KeyMenuPauseCapture   Key = "panel.menu.pause_capture"
	KeyMenuResumeCapture  Key = "panel.menu.resume_capture"
	KeyMenuClearHistory   Key = "panel.menu.clear_history"
	KeyMenuQuit           Key = "panel.menu.quit"
	KeyPinboardEdit       Key = "panel.pinboard.edit"
	KeyPinboardDelete     Key = "panel.pinboard.delete"
	KeyLoadMore           Key = "panel.load_more"
	KeyLoadingMore        Key = "panel.loading_more"

	KeyFilterTypeLabel    Key = "filter.type_label"
	KeyFilterDateLabel    Key = "filter.date_label"
	KeyFilterAppLabel     Key = "filter.app_label"
	KeyFilterSuggestLabel Key = "filter.suggest_label"
	KeyFilterClear        Key = "filter.clear"
	KeyFilterClearAll     Key = "filter.clear_all"
	KeyDateAny            Key = "filter.date.any"
	KeyDateToday          Key = "filter.date.today"
	KeyDate7Days          Key = "filter.date.7d"
	KeyDate30Days         Key = "filter.date.30d"

	KeyNoticeHistoryCleared     Key = "notice.history_cleared"
	KeyNoticeReadingImage       Key = "notice.reading_image"
	KeyNoticeTextExtracted      Key = "notice.text_extracted"
	KeyNoticeNoImageText        Key = "notice.no_image_text"
	KeyNoticeCannotReadImages   Key = "notice.cannot_read_images"
	KeyNoticeAccessibilityFallb Key = "notice.accessibility_fallback"
	KeyNoticeAccessibilityReady Key = "notice.accessibility_ready"
	KeyGrantAccessibility       Key = "notice.grant_accessibility"
	KeyNoticeCopyOnly           Key = "notice.copy_only"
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
	KeyCardCopyAction       Key = "card.copy_action"
	KeyCardCopyCount        Key = "card.copy_count"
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
	KeyCardMenuExtractText  Key = "card.menu.extract_text"
	KeyCardMenuPreview      Key = "card.menu.preview"
	KeyCardMenuDelete       Key = "card.menu.delete"

	KeyPreviewClose       Key = "preview.close"
	KeyPreviewEdit        Key = "preview.edit"
	KeyPreviewRotateLeft  Key = "preview.rotate_left"
	KeyPreviewRotateRight Key = "preview.rotate_right"
	KeyPreviewLoading     Key = "preview.loading"
	KeyPreviewEmpty       Key = "preview.empty"
	KeyPreviewFailed      Key = "preview.failed"
	KeyPreviewStats       Key = "preview.stats"
	KeyPreviewRichHint    Key = "preview.rich_hint"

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
	KeyButtonReset              Key = "button.reset"
	KeyButtonClear              Key = "button.clear"
	KeyButtonAdd                Key = "button.add"

	KeyTrayShow                Key = "tray.show"
	KeyTraySettings            Key = "tray.settings"
	KeyTrayOpenAtLogin         Key = "tray.open_at_login"
	KeyTrayTooltip             Key = "tray.tooltip"
	KeyTrayTooltipPaused       Key = "tray.tooltip_paused"
	KeyTrayUpdateAvailable     Key = "tray.update_available"
	KeyTrayUpdateInstalling    Key = "tray.update_installing"
	KeyTrayUpdateInstallFailed Key = "tray.update_install_failed"

	KeyNotifyUpdateAvailableTitle Key = "notify.update_available.title"
	KeyNotifyUpdateAvailableBody  Key = "notify.update_available.body"

	KeySettingsTitle               Key = "settings.title"
	KeySettingsTabGeneral          Key = "settings.tab.general"
	KeySettingsTabLayout           Key = "settings.tab.layout"
	KeySettingsTabShortcuts        Key = "settings.tab.shortcuts"
	KeySettingsTabPrivacy          Key = "settings.tab.privacy"
	KeySettingsTabData             Key = "settings.tab.data"
	KeySettingsTabDataOnly         Key = "settings.tab.data_only"
	KeySettingsStateGeneral        Key = "settings.state.general"
	KeySettingsStateLayoutVertical Key = "settings.state.layout_vertical"
	KeySettingsStateAutoLanguage   Key = "settings.state.auto_language"
	KeySettingsStateShortcuts      Key = "settings.state.shortcuts"
	KeySettingsStateIgnored        Key = "settings.state.ignored"
	KeySettingsStateIgnoredNone    Key = "settings.state.ignored_none"
	KeySettingsStateKeep           Key = "settings.state.keep"
	KeySettingsStateKeepForever    Key = "settings.state.keep_forever"

	KeySettingsOpenAtLogin      Key = "settings.general.open_at_login"
	KeySettingsMenuBarIcon      Key = "settings.general.menu_bar_icon"
	KeySettingsTaskbarIcon      Key = "settings.general.taskbar_icon"
	KeySettingsSoundEffects     Key = "settings.general.sound"
	KeySettingsPasteDirectly    Key = "settings.general.paste_directly"
	KeySettingsAlwaysPlainText  Key = "settings.general.always_plain"
	KeySettingsAppearance       Key = "settings.general.appearance"
	KeySettingsAppearanceSystem Key = "settings.general.appearance.system"
	KeySettingsAppearanceLight  Key = "settings.general.appearance.light"
	KeySettingsAppearanceDark   Key = "settings.general.appearance.dark"
	KeySettingsPanelLayout      Key = "settings.general.panel_layout"
	KeySettingsLayoutHorizontal Key = "settings.general.panel_layout.horizontal"
	KeySettingsLayoutVertical   Key = "settings.general.panel_layout.vertical"
	KeySettingsVerticalStyle    Key = "settings.general.vertical_style"
	KeySettingsVStyleCards      Key = "settings.general.vertical_style.cards"
	KeySettingsVStyleSplit      Key = "settings.general.vertical_style.split"
	KeySettingsVStyleAccordion  Key = "settings.general.vertical_style.accordion"
	KeySettingsLanguage         Key = "settings.general.language"
	KeySettingsLanguageAuto     Key = "settings.general.language.auto"
	KeySettingsLanguageZhHans   Key = "settings.general.language.zh_hans"
	KeySettingsLanguageEn       Key = "settings.general.language.en"

	KeySettingsToggleShortcut        Key = "settings.shortcuts.toggle"
	KeySettingsReopenBehavior        Key = "settings.shortcuts.reopen"
	KeySettingsReopenClose           Key = "settings.shortcuts.reopen.close"
	KeySettingsReopenNextPinboard    Key = "settings.shortcuts.reopen.next_pinboard"
	KeySettingsPinboardShortcuts     Key = "settings.shortcuts.pinboards"
	KeySettingsPlainTextModifier     Key = "settings.shortcuts.plain_modifier"
	KeySettingsQuickPasteModifier    Key = "settings.shortcuts.quick_modifier"
	KeySettingsPauseShortcut         Key = "settings.shortcuts.pause"
	KeySettingsSlotToggle            Key = "settings.shortcuts.slot.toggle"
	KeySettingsSlotPause             Key = "settings.shortcuts.slot.pause"
	KeySettingsSlotPrev              Key = "settings.shortcuts.slot.prev"
	KeySettingsSlotNext              Key = "settings.shortcuts.slot.next"
	KeySettingsShortcutLabel         Key = "settings.shortcuts.label"
	KeySettingsLabelled              Key = "settings.labelled"
	KeySettingsShortcutUnset         Key = "settings.shortcuts.unset"
	KeySettingsShortcutRecording     Key = "settings.shortcuts.recording"
	KeySettingsShortcutNeedsModifier Key = "settings.shortcuts.error_modifier"
	KeySettingsShortcutBadKey        Key = "settings.shortcuts.error_key"
	KeySettingsShortcutReserved      Key = "settings.shortcuts.error_reserved"
	KeySettingsShortcutConflict      Key = "settings.shortcuts.error_conflict"
	KeySettingsShortcutFailed        Key = "settings.shortcuts.error_failed"

	KeySettingsScreenSharing       Key = "settings.privacy.screen_sharing"
	KeySettingsIgnoreConfidential  Key = "settings.privacy.ignore_confidential"
	KeySettingsIgnoreTransient     Key = "settings.privacy.ignore_transient"
	KeySettingsFetchLinkPreviews   Key = "settings.privacy.fetch_links"
	KeySettingsIgnoredApps         Key = "settings.privacy.ignored_apps"
	KeySettingsIgnoredAppAdd       Key = "settings.privacy.ignored_apps.add"
	KeySettingsIgnoredAppRemove    Key = "settings.privacy.ignored_apps.remove"
	KeySettingsIgnoredAppSearch    Key = "settings.privacy.ignored_apps.search"
	KeySettingsIgnoredAppRecent    Key = "settings.privacy.ignored_apps.recent"
	KeySettingsIgnoredAppInstalled Key = "settings.privacy.ignored_apps.installed"
	KeySettingsIgnoredAppAsTyped   Key = "settings.privacy.ignored_apps.as_typed"
	KeySettingsIgnoredAppNoMatch   Key = "settings.privacy.ignored_apps.no_match"

	KeySettingsRetention           Key = "settings.data.retention"
	KeySettingsRetention1Day       Key = "settings.data.retention.1_day"
	KeySettingsRetention1Week      Key = "settings.data.retention.1_week"
	KeySettingsRetention1Month     Key = "settings.data.retention.1_month"
	KeySettingsRetention1Year      Key = "settings.data.retention.1_year"
	KeySettingsRetentionForever    Key = "settings.data.retention.forever"
	KeySettingsClearHistory        Key = "settings.data.clear_history"
	KeySettingsClearHistoryAsk     Key = "settings.data.clear_history.ask"
	KeySettingsClearHistoryConfirm Key = "settings.data.clear_history.confirm"
	KeySettingsClearHistoryDone    Key = "settings.data.clear_history.done"
	KeySettingsDataFolder          Key = "settings.data.folder"
	KeySettingsOpenDataFolder      Key = "settings.data.open_folder"
	KeySettingsAutoCheckUpdates    Key = "settings.data.auto_updates"
	KeySettingsVersion             Key = "settings.data.version"
	KeySettingsCheckUpdatesBtn     Key = "settings.data.check_updates_btn"
	KeySettingsCheckingUpdates     Key = "settings.data.checking_updates"
	KeySettingsUpdaterDisabled     Key = "settings.data.updater_disabled"
	KeySettingsUpToDate            Key = "settings.data.up_to_date"
	KeySettingsUpdateAvailable     Key = "settings.data.update_available"
	KeySettingsUpdateFailed        Key = "settings.data.update_failed"
	KeySettingsViewUpdateBtn       Key = "settings.data.view_update_btn"
	KeySettingsInstallUpdateBtn    Key = "settings.data.install_update_btn"
	KeySettingsUpdateNotesTitle    Key = "settings.data.update_notes.title"
	KeySettingsUpdateNotesNone     Key = "settings.data.update_notes.none"
	KeySettingsUpdateNotesNow      Key = "settings.data.update_notes.now"
	KeySettingsUpdateNotesLater    Key = "settings.data.update_notes.later"
	KeySettingsInstallingUpdate    Key = "settings.data.installing_update"
	KeySettingsUpdateDownloaded    Key = "settings.data.update_downloaded"
	KeySettingsUpdateFinishing     Key = "settings.data.update_finishing"
	KeySettingsInstallFailed       Key = "settings.data.install_failed"
	KeySettingsWelcomeGuide        Key = "settings.data.welcome_guide"
	KeySettingsOpenWelcomeGuide    Key = "settings.data.open_welcome_guide"
	KeySettingsImport              Key = "settings.data.import"
	KeySettingsImportChoose        Key = "settings.data.import.choose"
	KeySettingsImportChooseAgain   Key = "settings.data.import.choose_again"
	KeySettingsImportStart         Key = "settings.data.import.start"
	KeySettingsImportAll           Key = "settings.data.import.all"
	KeySettingsImportRecent        Key = "settings.data.import.recent"
	KeySettingsImportClose         Key = "settings.data.import.close"
	KeySettingsImportUndo          Key = "settings.data.import.undo"
	KeySettingsImportUndoConfirm   Key = "settings.data.import.undo.confirm"
	KeySettingsImportScanning      Key = "settings.data.import.scanning"
	KeySettingsImportNothing       Key = "settings.data.import.nothing"
	KeySettingsImportPlanBoards    Key = "settings.data.import.plan.boards"
	KeySettingsImportPlanHistory   Key = "settings.data.import.plan.history"
	KeySettingsImportPlanSize      Key = "settings.data.import.plan.size"
	KeySettingsImportPlanKnown     Key = "settings.data.import.plan.known"
	KeySettingsImportPlanLocked    Key = "settings.data.import.plan.locked"
	KeySettingsImportPlanExpired   Key = "settings.data.import.plan.expired"
	KeySettingsImportPlanSync      Key = "settings.data.import.plan.sync"
	KeySettingsImportStarting      Key = "settings.data.import.starting"
	KeySettingsImportProgress      Key = "settings.data.import.progress"
	KeySettingsImportUndoing       Key = "settings.data.import.undoing"
	KeySettingsImportDone          Key = "settings.data.import.done"
	KeySettingsImportIgnored       Key = "settings.data.import.ignored"
	KeySettingsImportUnusable      Key = "settings.data.import.unusable"
	KeySettingsImportWrongFolder   Key = "settings.data.import.wrong_folder"
	KeySettingsImportUnsupported   Key = "settings.data.import.unsupported"
	KeySettingsImportNoSpace       Key = "settings.data.import.no_space"
	KeySettingsImportFailed        Key = "settings.data.import.failed"
	KeySettingsImportNotUndone     Key = "settings.data.import.not_undone"
	KeySettingsImportPanelMessage  Key = "settings.data.import.panel.message"
	KeySettingsImportPanelButton   Key = "settings.data.import.panel.button"
	KeySettingsCapImport           Key = "settings.cap.import"
	KeySettingsCapImportAsks       Key = "settings.cap.import.asks"
	KeyOnboardingImportTitle       Key = "onboarding.import.title"
	KeyOnboardingImportBody        Key = "onboarding.import.body"
	KeyOnboardingImportButton      Key = "onboarding.import.button"
	KeyOnboardingImportNote        Key = "onboarding.import.note"

	KeySettingsCapIdle             Key = "settings.cap.idle"
	KeySettingsCapLoginOn          Key = "settings.cap.login_on"
	KeySettingsCapLoginOff         Key = "settings.cap.login_off"
	KeySettingsCapMenuBarOn        Key = "settings.cap.menu_bar_on"
	KeySettingsCapMenuBarOff       Key = "settings.cap.menu_bar_off"
	KeySettingsCapTaskbarOn        Key = "settings.cap.taskbar_on"
	KeySettingsCapTaskbarOff       Key = "settings.cap.taskbar_off"
	KeySettingsCapSoundOn          Key = "settings.cap.sound_on"
	KeySettingsCapSoundOff         Key = "settings.cap.sound_off"
	KeySettingsCapDirectOn         Key = "settings.cap.direct_on"
	KeySettingsCapDirectOff        Key = "settings.cap.direct_off"
	KeySettingsCapPlainOn          Key = "settings.cap.plain_on"
	KeySettingsCapPlainOff         Key = "settings.cap.plain_off"
	KeySettingsCapLookSystem       Key = "settings.cap.look_system"
	KeySettingsCapLookLight        Key = "settings.cap.look_light"
	KeySettingsCapLookDark         Key = "settings.cap.look_dark"
	KeySettingsCapLayoutHorizontal Key = "settings.cap.layout_horizontal"
	KeySettingsCapLayoutVertical   Key = "settings.cap.layout_vertical"
	KeySettingsCapLayoutPointer    Key = "settings.cap.layout_pointer"
	KeySettingsCapVStyleCards      Key = "settings.cap.vstyle_cards"
	KeySettingsCapVStyleSplit      Key = "settings.cap.vstyle_split"
	KeySettingsCapVStyleAccordion  Key = "settings.cap.vstyle_accordion"
	KeySettingsCapLanguage         Key = "settings.cap.language"
	KeySettingsCapToggle           Key = "settings.cap.toggle"
	KeySettingsCapReopenClose      Key = "settings.cap.reopen_close"
	KeySettingsCapReopenNext       Key = "settings.cap.reopen_next"
	KeySettingsCapPrevPinboard     Key = "settings.cap.prev_pinboard"
	KeySettingsCapNextPinboard     Key = "settings.cap.next_pinboard"
	KeySettingsCapPlainMod         Key = "settings.cap.plain_mod"
	KeySettingsCapPlainModInverted Key = "settings.cap.plain_mod_inverted"
	KeySettingsCapQuickMod         Key = "settings.cap.quick_mod"
	KeySettingsCapPauseSet         Key = "settings.cap.pause_set"
	KeySettingsCapPauseUnset       Key = "settings.cap.pause_unset"
	KeySettingsCapSharingOn        Key = "settings.cap.sharing_on"
	KeySettingsCapSharingOff       Key = "settings.cap.sharing_off"
	KeySettingsCapConfidentialOn   Key = "settings.cap.confidential_on"
	KeySettingsCapConfidentialOff  Key = "settings.cap.confidential_off"
	KeySettingsCapTransientOn      Key = "settings.cap.transient_on"
	KeySettingsCapTransientOff     Key = "settings.cap.transient_off"
	KeySettingsCapLinksOn          Key = "settings.cap.links_on"
	KeySettingsCapLinksOff         Key = "settings.cap.links_off"
	KeySettingsCapAppsSome         Key = "settings.cap.apps_some"
	KeySettingsCapAppsNone         Key = "settings.cap.apps_none"
	KeySettingsCapKeep             Key = "settings.cap.keep"
	KeySettingsCapKeepForever      Key = "settings.cap.keep_forever"
	KeySettingsCapClear            Key = "settings.cap.clear"
	KeySettingsCapClearDone        Key = "settings.cap.clear_done"
	KeySettingsCapFolder           Key = "settings.cap.folder"
	KeySettingsCapUpdatesOn        Key = "settings.cap.updates_on"
	KeySettingsCapUpdatesOff       Key = "settings.cap.updates_off"
	KeySettingsCapVersion          Key = "settings.cap.version"
	KeySettingsCapGuide            Key = "settings.cap.guide"

	KeySettingsDemoClock        Key = "settings.demo.clock"
	KeySettingsDemoDocTitle     Key = "settings.demo.doc_title"
	KeySettingsDemoDocBefore    Key = "settings.demo.doc_before"
	KeySettingsDemoDocStrong    Key = "settings.demo.doc_strong"
	KeySettingsDemoDocAfter     Key = "settings.demo.doc_after"
	KeySettingsDemoSearch       Key = "settings.demo.search"
	KeySettingsDemoTabHistory   Key = "settings.demo.tab_history"
	KeySettingsDemoTabReplies   Key = "settings.demo.tab_replies"
	KeySettingsDemoTabCommands  Key = "settings.demo.tab_commands"
	KeySettingsDemoTabColors    Key = "settings.demo.tab_colors"
	KeySettingsDemoAppChat      Key = "settings.demo.app_chat"
	KeySettingsDemoAppBrowser   Key = "settings.demo.app_browser"
	KeySettingsDemoAppImages    Key = "settings.demo.app_images"
	KeySettingsDemoAppColor     Key = "settings.demo.app_color"
	KeySettingsDemoAppNotes     Key = "settings.demo.app_notes"
	KeySettingsDemoAppPasswords Key = "settings.demo.app_passwords"
	KeySettingsDemoAppTool      Key = "settings.demo.app_tool"
	KeySettingsDemoAge0         Key = "settings.demo.age_0"
	KeySettingsDemoAge1         Key = "settings.demo.age_1"
	KeySettingsDemoAge2         Key = "settings.demo.age_2"
	KeySettingsDemoAge3         Key = "settings.demo.age_3"
	KeySettingsDemoAge4         Key = "settings.demo.age_4"
	KeySettingsDemoChatText     Key = "settings.demo.chat_text"
	KeySettingsDemoLinkTitle    Key = "settings.demo.link_title"
	KeySettingsDemoCharacters   Key = "settings.demo.characters"
	KeySettingsDemoIgnoredText  Key = "settings.demo.ignored_text"
	KeySettingsDemoNotRecorded  Key = "settings.demo.not_recorded"
	KeySettingsDemoRecorded     Key = "settings.demo.recorded"
	KeySettingsDemoNoHistory    Key = "settings.demo.no_history"
	KeySettingsDemoSharedView   Key = "settings.demo.shared_view"
	KeySettingsDemoPressAgain   Key = "settings.demo.press_again"
	KeySettingsDemoPaused       Key = "settings.demo.paused"

	KeySettingsQueueShortcut Key = "settings.shortcuts.queue"
	KeySettingsSlotQueue     Key = "settings.shortcuts.slot_queue"
	KeySettingsCapQueue      Key = "settings.cap.queue"
	KeyQueueTitle            Key = "queue.title"
	KeyQueueOpen             Key = "queue.open"
	KeyQueueClose            Key = "queue.close"
	KeyQueueAdd              Key = "queue.add"

	KeyLockPinboard       Key = "lock.pinboard"
	KeyLockRemove         Key = "lock.remove"
	KeyLockNow            Key = "lock.now"
	KeyLockTitle          Key = "lock.title"
	KeyLockSubtitle       Key = "lock.subtitle"
	KeyLockUnlock         Key = "lock.unlock"
	KeyLockReason         Key = "lock.reason"
	KeyLockDone           Key = "lock.done"
	KeyLockUnsupported    Key = "lock.unsupported"
	KeyLockUnsupportedMac Key = "lock.unsupported_mac"
	KeyLockDeleteBody     Key = "lock.delete_body"
	KeyLockPinTitle       Key = "lock.pin_title"
	KeyLockPinBody        Key = "lock.pin_body"
	KeyLockPinCopy        Key = "lock.pin_copy"
	KeyLockPinMove        Key = "lock.pin_move"
	KeyLockTabHidden      Key = "lock.tab_hidden"
	KeyLockTabShown       Key = "lock.tab_shown"
	KeyQueuePasteAll      Key = "queue.paste_all"
	KeyQueueReverse       Key = "queue.reverse"
	KeyQueueClear         Key = "queue.clear"
	KeyQueuePasteNow      Key = "queue.paste_now"
	KeyQueueRemove        Key = "queue.remove"
	KeyQueueEmpty         Key = "queue.empty"
	KeyQueueHintPaste     Key = "queue.hint.paste"
	KeyQueueHintPaused    Key = "queue.hint.paused"
	KeyQueueHintAccess    Key = "queue.hint.access"

	KeyOnboardingTitle               Key = "onboarding.title"
	KeyOnboardingStepProgress        Key = "onboarding.step_progress"
	KeyOnboardingSkip                Key = "onboarding.skip"
	KeyOnboardingBack                Key = "onboarding.back"
	KeyOnboardingNext                Key = "onboarding.next"
	KeyOnboardingFinish              Key = "onboarding.finish"
	KeyOnboardingMacWelcomeTitle     Key = "onboarding.mac.welcome.title"
	KeyOnboardingMacWelcomeBody      Key = "onboarding.mac.welcome.body"
	KeyOnboardingMacShortcutHint     Key = "onboarding.mac.welcome.shortcut_hint"
	KeyOnboardingMacAccessTitle      Key = "onboarding.mac.access.title"
	KeyOnboardingMacAccessBody       Key = "onboarding.mac.access.body"
	KeyOnboardingMacAccessGranted    Key = "onboarding.mac.access.granted"
	KeyOnboardingMacAccessNotGranted Key = "onboarding.mac.access.not_granted"
	KeyOnboardingMacAccessGuideBtn   Key = "onboarding.mac.access.guide_btn"
	KeyOnboardingMacAccessSteps      Key = "onboarding.mac.access.steps"
	KeyOnboardingMacAccessFallback   Key = "onboarding.mac.access.fallback"
	KeyOnboardingMacAccessStale      Key = "onboarding.mac.access.stale"
	KeyOnboardingMacClipboardTitle   Key = "onboarding.mac.clipboard.title"
	KeyOnboardingMacClipboardBody    Key = "onboarding.mac.clipboard.body"
	KeyOnboardingMacClipboardNote    Key = "onboarding.mac.clipboard.note"
	KeyOnboardingWinWelcomeTitle     Key = "onboarding.win.welcome.title"
	KeyOnboardingWinWelcomeBody      Key = "onboarding.win.welcome.body"
	KeyOnboardingWinShortcutHint     Key = "onboarding.win.welcome.shortcut_hint"
	KeyOnboardingWinSetupTitle       Key = "onboarding.win.setup.title"
	KeyOnboardingWinSetupBody        Key = "onboarding.win.setup.body"
	KeyOnboardingWinPrivacySummary   Key = "onboarding.win.setup.privacy_summary"
)

var catalog = map[Lang]map[Key]string{
	LangEn: {
		KeySearchPlaceholder:  "Search...",
		KeySearchLabel:        "Search clipboard history",
		KeySearchClear:        "Clear search",
		KeyFilterCount:        "Filter · %d",
		KeyFilterToggleLabel:  "Toggle filters",
		KeyClipboardHistory:   "Clipboard History",
		KeyPaused:             "Paused",
		KeyResumeCaptureLabel: "Resume clipboard capture",
		KeyNewPinboard:        "New Collection",
		KeyMoreOptions:        "More options",
		KeySwitchToVertical:   "Switch to Vertical Layout",
		KeySwitchToHorizontal: "Switch to Horizontal Layout",
		KeyMenuVerticalStyle:  "Vertical Style",
		KeyMenuSettings:       "Settings…",
		KeyMenuPauseCapture:   "Pause Capture",
		KeyMenuResumeCapture:  "Resume Capture",
		KeyMenuClearHistory:   "Clear History",
		KeyMenuQuit:           "Quit HamClip",
		KeyPinboardEdit:       "Edit Collection",
		KeyPinboardDelete:     "Delete Collection",
		KeyLoadMore:           "Load more",
		KeyLoadingMore:        "Loading…",

		KeyFilterTypeLabel:    "Type:",
		KeyFilterDateLabel:    "Date:",
		KeyFilterAppLabel:     "App:",
		KeyFilterSuggestLabel: "Filter by:",
		KeyFilterClear:        "Clear",
		KeyFilterClearAll:     "Clear Search & Filters",
		KeyDateAny:            "Any Time",
		KeyDateToday:          "Today",
		KeyDate7Days:          "7 Days",
		KeyDate30Days:         "30 Days",

		KeyNoticeHistoryCleared:     "Clipboard history cleared.",
		KeyNoticeReadingImage:       "Reading the text in this image…",
		KeyNoticeTextExtracted:      "The text in this image is now a clip of its own.",
		KeyNoticeNoImageText:        "No text was found in this image.",
		KeyNoticeCannotReadImages:   "This computer cannot read text in images.",
		KeyNoticeAccessibilityFallb: "Copied. Allow HamClip to paste it for you?",
		KeyNoticeAccessibilityReady: "Direct paste is ready.",
		KeyGrantAccessibility:       "Continue",
		KeyNoticeCopyOnly:           "Just Copy",
		KeyDismissNotice:            "Dismiss notice",
		KeyEmptyNoMatchTitle:        "No matching clips",
		KeyEmptyNoMatchSubtitle:     "Try another keyword or clear the active filters.",
		KeyEmptyPinboardTitle:       "Collection is empty",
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
		KeyCardCopyAction:       "Copy ↩",
		KeyCardCopyCount:        "Copy %d",
		KeyCardMenuPaste:        "Paste",
		KeyCardMenuPasteTo:      "Paste to %s",
		KeyCardMenuPastePlain:   "Paste as Plain Text",
		KeyCardMenuEdit:         "Edit",
		KeyCardMenuShare:        "Share",
		KeyCardMenuCopy:         "Copy",
		KeyCardMenuOpen:         "Open",
		KeyCardMenuPinTo:        "Pin",
		KeyCardMenuNewPinboard:  "New Collection...",
		KeyCardMenuUnpin:        "Remove from Collection",
		KeyCardMenuRename:       "Rename",
		KeyCardMenuExtractText:  "Extract Text",
		KeyCardMenuPreview:      "Preview",
		KeyCardMenuDelete:       "Delete",

		KeyPreviewClose:       "Close preview",
		KeyPreviewEdit:        "Edit",
		KeyPreviewRotateLeft:  "Rotate Left",
		KeyPreviewRotateRight: "Rotate Right",
		KeyPreviewLoading:     "Loading…",
		KeyPreviewEmpty:       "No content to preview",
		KeyPreviewFailed:      "Couldn't load this clip",
		KeyPreviewStats:       "%d characters · %d words · %d lines",
		KeyPreviewRichHint:    "Saving replaces the formatting with plain text.",

		KeyModalClearHistoryTitle:   "Clear Clipboard History?",
		KeyModalClearHistoryBody:    "Unpinned history items will be removed. Items saved in collections are kept.",
		KeyModalClearHistoryConfirm: "Clear History",
		KeyLockPinboard:             "Lock Collection…",
		KeyLockRemove:               "Remove Lock…",
		KeyLockNow:                  "Lock Collections Now",
		KeyLockTitle:                "This collection is locked",
		KeyLockSubtitle:             "Unlocking shows all of your locked collections.",
		KeyLockUnlock:               "Unlock",
		KeyLockReason:               "show your locked collections",
		KeyLockDone:                 "“%s” is locked. Its clips are hidden in HamClip, but not encrypted on disk.",
		KeyLockUnsupported:          "Locking needs Windows Hello on this computer.",
		KeyLockUnsupportedMac:       "Locking needs a login password on this Mac.",
		KeyLockDeleteBody:           "Collection \"%s\" and all of its clips will be deleted.",
		KeyLockPinTitle:             "“%s” is locked",
		KeyLockPinBody:              "Move takes the clips out of your history and other collections. Copy leaves them there too.",
		KeyLockPinCopy:              "Copy",
		KeyLockPinMove:              "Move",
		KeyLockTabHidden:            "%s, locked",
		KeyLockTabShown:             "%s, unlocked for now",
		KeyModalDeletePBTitle:       "Delete Collection?",
		KeyModalDeletePBBody:        "Collection \"%s\" and its pinned entries will be removed.",
		KeyModalDeletePBConfirm:     "Delete",
		KeyModalRenameClipTitle:     "Rename Clip",
		KeyModalRenameClipPlace:     "Custom title",
		KeyModalCreateTextTitle:     "New Plain Text Item",
		KeyModalCreateTextPlace:     "Enter plain text...",
		KeyModalCreatePBTitle:       "New Collection",
		KeyModalEditPBTitle:         "Edit Collection",
		KeyModalPBNamePlace:         "Collection name",
		KeyButtonCancel:             "Cancel",
		KeyButtonSave:               "Save",
		KeyButtonCreate:             "Create",
		KeyButtonDelete:             "Delete",
		KeyButtonReset:              "Reset to Default",
		KeyButtonClear:              "Clear",
		KeyButtonAdd:                "Add",

		KeyTrayShow:                "Show HamClip",
		KeyTraySettings:            "Settings…",
		KeyTrayOpenAtLogin:         "Open at Login",
		KeyTrayTooltip:             "HamClip",
		KeyTrayTooltipPaused:       "HamClip (Paused)",
		KeyTrayUpdateAvailable:     "New Version %s…",
		KeyTrayUpdateInstalling:    "Installing Update…",
		KeyTrayUpdateInstallFailed: "Update %s Failed, Click to Retry",

		KeyNotifyUpdateAvailableTitle: "HamClip %s Is Available",
		KeyNotifyUpdateAvailableBody:  "Click to see what's new and install it.",

		KeySettingsTitle:               "HamClip Settings",
		KeySettingsTabGeneral:          "General",
		KeySettingsTabLayout:           "Layout",
		KeySettingsTabShortcuts:        "Shortcuts",
		KeySettingsTabPrivacy:          "Privacy",
		KeySettingsTabData:             "Data & Updates",
		KeySettingsTabDataOnly:         "Data",
		KeySettingsStateGeneral:        "%s, %s",
		KeySettingsStateLayoutVertical: "%s, %s",
		KeySettingsStateAutoLanguage:   "auto language",
		KeySettingsStateShortcuts:      "%s to open",
		KeySettingsStateIgnored:        "Ignored apps: %d",
		KeySettingsStateIgnoredNone:    "No ignored apps",
		KeySettingsStateKeep:           "Keeps %s",
		KeySettingsStateKeepForever:    "Keeps everything",

		KeySettingsOpenAtLogin:      "Open at Login",
		KeySettingsMenuBarIcon:      "Menu Bar Icon",
		KeySettingsTaskbarIcon:      "Taskbar Icon",
		KeySettingsSoundEffects:     "Sound Effects",
		KeySettingsPasteDirectly:    "Paste Directly",
		KeySettingsAlwaysPlainText:  "Always Paste as Plain Text",
		KeySettingsAppearance:       "Appearance",
		KeySettingsAppearanceSystem: "System",
		KeySettingsAppearanceLight:  "Light",
		KeySettingsAppearanceDark:   "Dark",
		KeySettingsPanelLayout:      "Panel Layout",
		KeySettingsLayoutHorizontal: "Horizontal",
		KeySettingsLayoutVertical:   "Vertical",
		KeySettingsVerticalStyle:    "Vertical Style",
		KeySettingsVStyleCards:      "Cards",
		KeySettingsVStyleSplit:      "Split",
		KeySettingsVStyleAccordion:  "Accordion",
		KeySettingsLanguage:         "Language",
		KeySettingsLanguageAuto:     "Auto",
		KeySettingsLanguageZhHans:   "简体中文",
		KeySettingsLanguageEn:       "English",

		KeySettingsToggleShortcut:        "Show or Hide Panel",
		KeySettingsReopenBehavior:        "Press Again While Open",
		KeySettingsReopenClose:           "Close Panel",
		KeySettingsReopenNextPinboard:    "Next Collection",
		KeySettingsPinboardShortcuts:     "Previous and Next Collection",
		KeySettingsPlainTextModifier:     "Paste as Plain Text",
		KeySettingsQuickPasteModifier:    "Quick Paste First 9",
		KeySettingsPauseShortcut:         "Pause or Resume Capture",
		KeySettingsSlotToggle:            "Show Panel",
		KeySettingsSlotPause:             "Pause Capture",
		KeySettingsSlotPrev:              "Previous Collection",
		KeySettingsSlotNext:              "Next Collection",
		KeySettingsShortcutLabel:         "%s shortcut: %s",
		KeySettingsLabelled:              "%s: %s",
		KeySettingsShortcutUnset:         "Click to set",
		KeySettingsShortcutRecording:     "Press keys, Esc cancels",
		KeySettingsShortcutNeedsModifier: "Include at least one of %s",
		KeySettingsShortcutBadKey:        "This key cannot be used in a shortcut. Try another one.",
		KeySettingsShortcutReserved:      "%s closes or quits apps. Try another combination.",
		KeySettingsShortcutConflict:      "%s is already used for “%s”. Try another combination.",
		KeySettingsShortcutFailed:        "Could not set %s: %v",

		KeySettingsScreenSharing:       "Show Panel While Sharing Screen",
		KeySettingsIgnoreConfidential:  "Ignore Confidential Content",
		KeySettingsIgnoreTransient:     "Ignore Temporary Content",
		KeySettingsFetchLinkPreviews:   "Fetch Link Previews",
		KeySettingsIgnoredApps:         "Ignore These Apps",
		KeySettingsIgnoredAppAdd:       "Add an app to ignore",
		KeySettingsIgnoredAppRemove:    "Stop ignoring %s",
		KeySettingsIgnoredAppSearch:    "Search, or type an app ID",
		KeySettingsIgnoredAppRecent:    "Recently copied from",
		KeySettingsIgnoredAppInstalled: "Installed apps",
		KeySettingsIgnoredAppAsTyped:   "Ignore “%s”",
		KeySettingsIgnoredAppNoMatch:   "No apps to add yet",

		KeySettingsRetention:           "Keep History",
		KeySettingsRetention1Day:       "1 Day",
		KeySettingsRetention1Week:      "1 Week",
		KeySettingsRetention1Month:     "1 Month",
		KeySettingsRetention1Year:      "1 Year",
		KeySettingsRetentionForever:    "Forever",
		KeySettingsClearHistory:        "Clear History",
		KeySettingsClearHistoryAsk:     "Clear…",
		KeySettingsClearHistoryConfirm: "Clear",
		KeySettingsClearHistoryDone:    "Cleared",
		KeySettingsDataFolder:          "Data Folder",
		KeySettingsOpenDataFolder:      "Open Folder",
		KeySettingsAutoCheckUpdates:    "Check for Updates Automatically",
		KeySettingsVersion:             "Software Version",
		KeySettingsCheckUpdatesBtn:     "Check Now",
		KeySettingsCheckingUpdates:     "Checking for updates…",
		KeySettingsUpdaterDisabled:     "This build has no update source.",
		KeySettingsUpToDate:            "You have the latest version.",
		KeySettingsUpdateAvailable:     "New version: %s",
		KeySettingsUpdateFailed:        "Update check failed: %v",
		KeySettingsViewUpdateBtn:       "View Update…",
		KeySettingsInstallUpdateBtn:    "Install & Relaunch",
		KeySettingsUpdateNotesTitle:    "What's New in HamClip %s",
		KeySettingsUpdateNotesNone:     "There are no notes for this version.",
		KeySettingsUpdateNotesNow:      "You have %s",
		KeySettingsUpdateNotesLater:    "Not Now",
		KeySettingsInstallingUpdate:    "Installing update…",
		KeySettingsUpdateDownloaded:    "%s of %s downloaded.",
		KeySettingsUpdateFinishing:     "Checking and installing. HamClip restarts when it is done.",
		KeySettingsInstallFailed:       "Update install failed: %v",
		KeySettingsWelcomeGuide:        "Welcome Guide",
		KeySettingsOpenWelcomeGuide:    "Open Guide",
		KeySettingsImport:              "Import from %s",
		KeySettingsImportChoose:        "Import…",
		KeySettingsImportChooseAgain:   "Choose Again…",
		KeySettingsImportStart:         "Import",
		KeySettingsImportAll:           "Import All",
		KeySettingsImportRecent:        "Skip Older Items",
		KeySettingsImportClose:         "Close",
		KeySettingsImportUndo:          "Undo Import…",
		KeySettingsImportUndoConfirm:   "Undo Import",
		KeySettingsImportScanning:      "Reading the data of %s…",
		KeySettingsImportNothing:       "There is nothing new to import.",
		KeySettingsImportPlanBoards:    "Collections: %d, with items: %d.",
		KeySettingsImportPlanHistory:   "History items: %d.",
		KeySettingsImportPlanSize:      "The oldest is from %s. About %s in total.",
		KeySettingsImportPlanKnown:     "Imported before, so skipped: %d.",
		KeySettingsImportPlanLocked:    "Locked collections are not imported: %d.",
		KeySettingsImportPlanExpired:   "History items older than the %[2]s you keep: %[1]d. Import All also changes Keep History to Forever.",
		KeySettingsImportPlanSync:      "If %s syncs, first check that it shows everything.",
		KeySettingsImportStarting:      "Starting…",
		KeySettingsImportProgress:      "%d of %d done. You can close this window.",
		KeySettingsImportUndoing:       "Undoing the import…",
		KeySettingsImportDone:          "Added: %d. Already here: %d.",
		KeySettingsImportIgnored:       "Skipped because of your privacy settings: %d.",
		KeySettingsImportUnusable:      "Could not be read: %d.",
		KeySettingsImportWrongFolder:   "That folder has no data of %s. Choose again and keep the folder that is selected at first.",
		KeySettingsImportUnsupported:   "This version of %s stores its data in a way HamClip does not know yet. Nothing was imported.",
		KeySettingsImportNoSpace:       "There is not enough disk space. Nothing was imported.",
		KeySettingsImportFailed:        "The import failed and was undone. Try again.",
		KeySettingsImportNotUndone:     "The import could not be undone, so its clips are still in HamClip. Try again later.",
		KeySettingsImportPanelMessage:  "Select the %s data folder to import from. HamClip only reads it and changes nothing.",
		KeySettingsImportPanelButton:   "Choose Folder",
		KeySettingsCapImport:           "Brings in collections and history with their original times. Undo it at any time until the next import.",
		KeySettingsCapImportAsks:       "Brings in collections and history. You choose the folder to read.",
		KeyOnboardingImportTitle:       "Bring Your %s History",
		KeyOnboardingImportBody:        "%s is on this Mac. HamClip can import its collections and history with their original times. It only reads the data, and you can undo the import.",
		KeyOnboardingImportButton:      "Go to Import",
		KeyOnboardingImportNote:        "You can also do this later in Settings, under Data.",

		KeySettingsCapIdle:             "Point at a setting to see what it does above.",
		KeySettingsCapLoginOn:          "Starts in the background when you sign in, without opening a window.",
		KeySettingsCapLoginOff:         "Open HamClip yourself when you need it.",
		KeySettingsCapMenuBarOn:        "The icon sits at the right of the menu bar. Open it to pause capture.",
		KeySettingsCapMenuBarOff:       "No icon in the menu bar. The shortcut still opens the panel.",
		KeySettingsCapTaskbarOn:        "The icon sits in the taskbar corner. Open it to pause capture.",
		KeySettingsCapTaskbarOff:       "No icon in the taskbar corner. The shortcut still opens the panel.",
		KeySettingsCapSoundOn:          "A soft sound when you paste or copy from HamClip.",
		KeySettingsCapSoundOff:         "No sound when you paste or copy from HamClip.",
		KeySettingsCapDirectOn:         "%s pastes into the app you are in.",
		KeySettingsCapDirectOff:        "%s only copies. Press %s to paste.",
		KeySettingsCapPlainOn:          "%s pastes without formatting. Hold %s to keep it.",
		KeySettingsCapPlainOff:         "%s keeps the original bold and colors.",
		KeySettingsCapLookSystem:       "Switches between light and dark with the system.",
		KeySettingsCapLookLight:        "The panel and settings are always light.",
		KeySettingsCapLookDark:         "The panel and settings are always dark.",
		KeySettingsCapLayoutHorizontal: "A horizontal card strip along the bottom of the screen.",
		KeySettingsCapLayoutVertical:   "Opens vertically beside the text cursor, or by the pointer if none.",
		KeySettingsCapLayoutPointer:    "Opens vertically beside the pointer.",
		KeySettingsCapVStyleCards:      "Stacks clip cards vertically beside your cursor.",
		KeySettingsCapVStyleSplit:      "Shows a dense list alongside a live preview card.",
		KeySettingsCapVStyleAccordion:  "Keeps a narrow list and expands only the focused clip.",
		KeySettingsCapLanguage:         "Changes the words in the interface. Your clips stay as they are.",
		KeySettingsCapToggle:           "Opens the panel from any app.",
		KeySettingsCapReopenClose:      "Press the shortcut again while the panel is open to close it.",
		KeySettingsCapReopenNext:       "Press the shortcut again while the panel is open for the next collection.",
		KeySettingsCapPrevPinboard:     "Goes to the previous collection while the panel is open.",
		KeySettingsCapNextPinboard:     "Goes to the next collection while the panel is open.",
		KeySettingsCapPlainMod:         "%s pastes the selected clip without formatting.",
		KeySettingsCapPlainModInverted: "Always plain text is on, so %s keeps the formatting.",
		KeySettingsCapQuickMod:         "Press %s and a number to paste that clip while the panel is open.",
		KeySettingsCapPauseSet:         "Press once to pause capture, and again to resume.",
		KeySettingsCapPauseUnset:       "Not set. Click on the right to record one.",
		KeySettingsCapSharingOn:        "People you share your screen with can see your clipboard.",
		KeySettingsCapSharingOff:       "People you share your screen with cannot see your clipboard.",
		KeySettingsCapConfidentialOn:   "What password managers copy leaves no record.",
		KeySettingsCapConfidentialOff:  "Passwords go into history too, where anyone at your screen can read them.",
		KeySettingsCapTransientOn:      "What other tools write on their own leaves no record.",
		KeySettingsCapTransientOff:     "What other tools write on their own is recorded too.",
		KeySettingsCapLinksOn:          "Gets the page title and a preview image when you copy a link.",
		KeySettingsCapLinksOff:         "Shows the address only and never goes online for a link.",
		KeySettingsCapAppsSome:         "What you copy in these apps leaves no record.",
		KeySettingsCapAppsNone:         "Copies from every app are recorded for now.",
		KeySettingsCapKeep:             "History older than %s is cleaned up. Collection items stay.",
		KeySettingsCapKeepForever:      "History stays for good and is never cleaned up.",
		KeySettingsCapClear:            "Clearing cannot be undone. Collection items stay.",
		KeySettingsCapClearDone:        "History is cleared. Collection items are still there.",
		KeySettingsCapFolder:           "Everything stays on this computer: %s",
		KeySettingsCapUpdatesOn:        "Looks for signed new versions on GitHub from time to time.",
		KeySettingsCapUpdatesOff:       "Goes online only when you click “Check Now”.",
		KeySettingsCapVersion:          "You can also check right now.",
		KeySettingsCapGuide:            "Read the introduction and the paste permission again.",

		KeySettingsDemoClock:        "Wed 14:50",
		KeySettingsDemoDocTitle:     "Reply to the team",
		KeySettingsDemoDocBefore:    "Confirm the plan ",
		KeySettingsDemoDocStrong:    "by Friday 18:00",
		KeySettingsDemoDocAfter:     ".",
		KeySettingsDemoSearch:       "Search",
		KeySettingsDemoTabHistory:   "History",
		KeySettingsDemoTabReplies:   "Replies",
		KeySettingsDemoTabCommands:  "Commands",
		KeySettingsDemoTabColors:    "Colors",
		KeySettingsDemoAppChat:      "Chat",
		KeySettingsDemoAppBrowser:   "Browser",
		KeySettingsDemoAppImages:    "Images",
		KeySettingsDemoAppColor:     "Color",
		KeySettingsDemoAppNotes:     "Notes",
		KeySettingsDemoAppPasswords: "Passwords",
		KeySettingsDemoAppTool:      "Utility",
		KeySettingsDemoAge0:         "now",
		KeySettingsDemoAge1:         "3d",
		KeySettingsDemoAge2:         "12d",
		KeySettingsDemoAge3:         "2mo",
		KeySettingsDemoAge4:         "2y",
		KeySettingsDemoChatText:     "Confirm the plan by Friday 18:00",
		KeySettingsDemoLinkTitle:    "Coast walks",
		KeySettingsDemoCharacters:   "%d chars",
		KeySettingsDemoIgnoredText:  "Anything copied here",
		KeySettingsDemoNotRecorded:  "Not recorded",
		KeySettingsDemoRecorded:     "Recorded",
		KeySettingsDemoNoHistory:    "No history yet",
		KeySettingsDemoSharedView:   "What others see",
		KeySettingsDemoPressAgain:   "press again",
		KeySettingsDemoPaused:       "Paused",

		KeySettingsQueueShortcut: "Open or Close Paste Queue",
		KeySettingsSlotQueue:     "Paste Queue",
		KeySettingsCapQueue:      "Copy several things, then press %s again and again to paste them in order.",
		KeyQueueTitle:            "Paste Queue",
		KeyQueueOpen:             "Open Paste Queue",
		KeyQueueClose:            "Close Paste Queue",
		KeyQueueAdd:              "Add to Paste Queue",
		KeyQueuePasteAll:         "Paste All",
		KeyQueueReverse:          "Reverse Order",
		KeyQueueClear:            "Clear Queue",
		KeyQueuePasteNow:         "Paste Now",
		KeyQueueRemove:           "Remove from Queue",
		KeyQueueEmpty:            "What you copy next lines up here.",
		KeyQueueHintPaste:        "%s pastes the first one",
		KeyQueueHintPaused:       "Capture is paused, so new copies stay out",
		KeyQueueHintAccess:       "Cannot paste yet",

		KeyOnboardingTitle:               "Welcome to HamClip",
		KeyOnboardingStepProgress:        "Step %d of %d",
		KeyOnboardingSkip:                "Skip",
		KeyOnboardingBack:                "Back",
		KeyOnboardingNext:                "Next",
		KeyOnboardingFinish:              "Get Started",
		KeyOnboardingMacWelcomeTitle:     "Your Clipboard, Always Within Reach",
		KeyOnboardingMacWelcomeBody:      "HamClip keeps a local, searchable card strip of everything you copy—text, links, images, files, and colors—without stealing focus from your current app.",
		KeyOnboardingMacShortcutHint:     "Press ⇧⌘V anytime to summon the bottom panel",
		KeyOnboardingMacAccessTitle:      "Enable Direct Paste",
		KeyOnboardingMacAccessBody:       "Let HamClip press ⌘V for you, so that Return pastes straight into the app you are in. It does not read what is in other apps.",
		KeyOnboardingMacAccessGranted:    "Direct Paste Is Allowed",
		KeyOnboardingMacAccessNotGranted: "Direct Paste Is Not Allowed Yet",
		KeyOnboardingMacAccessGuideBtn:   "Set Up Direct Paste",
		KeyOnboardingMacAccessSteps:      "In the list, click +, add HamClip and choose Override System Protections, or only the apps to paste into. If HamClip is already listed, remove it first.",
		KeyOnboardingMacAccessFallback:   "You can skip this step—HamClip will copy selected clips to your clipboard instead.",
		KeyOnboardingMacAccessStale:      "HamClip is on in the list but cannot paste? Remove it with − and add it again.",
		KeyOnboardingMacClipboardTitle:   "Background Clipboard Access (macOS 15.4+)",
		KeyOnboardingMacClipboardBody:    "macOS may ask whether HamClip can read the clipboard in the background. If you don't allow it, new copies may not be saved automatically. You can change this in System Settings.",
		KeyOnboardingMacClipboardNote:    "All data stays 100% local on your Mac. Password managers and screen recordings are protected by default.",
		KeyOnboardingWinWelcomeTitle:     "Your Clipboard, Always Within Reach",
		KeyOnboardingWinWelcomeBody:      "HamClip keeps a local, searchable card strip of everything you copy—text, links, images, files, and colors—without interrupting your active window.",
		KeyOnboardingWinShortcutHint:     "Press Ctrl+Shift+V anytime (independent of Windows Win+V)",
		KeyOnboardingWinSetupTitle:       "Startup & Privacy Defaults",
		KeyOnboardingWinSetupBody:        "Choose whether HamClip launches when you sign in, and confirm your local privacy protections.",
		KeyOnboardingWinPrivacySummary:   "Confidential & transient clipboard entries are skipped automatically, and the panel stays hidden during screen sharing by default.",
	},

	LangZhHans: {
		KeySearchPlaceholder:  "搜索…",
		KeySearchLabel:        "搜索剪贴板历史",
		KeySearchClear:        "清除搜索",
		KeyFilterCount:        "筛选 · %d",
		KeyFilterToggleLabel:  "切换筛选栏",
		KeyClipboardHistory:   "剪贴板历史",
		KeyPaused:             "已暂停",
		KeyResumeCaptureLabel: "恢复剪贴板记录",
		KeyNewPinboard:        "新建收藏夹",
		KeyMoreOptions:        "更多选项",
		KeySwitchToVertical:   "切换为竖屏展示",
		KeySwitchToHorizontal: "切换为横屏展示",
		KeyMenuVerticalStyle:  "竖屏样式",
		KeyMenuSettings:       "设置…",
		KeyMenuPauseCapture:   "暂停记录",
		KeyMenuResumeCapture:  "恢复记录",
		KeyMenuClearHistory:   "清空历史",
		KeyMenuQuit:           "退出 HamClip",
		KeyPinboardEdit:       "编辑收藏夹",
		KeyPinboardDelete:     "删除收藏夹",
		KeyLoadMore:           "加载更多",
		KeyLoadingMore:        "加载中…",

		KeyFilterTypeLabel:    "类型：",
		KeyFilterDateLabel:    "时间：",
		KeyFilterAppLabel:     "应用：",
		KeyFilterSuggestLabel: "快捷筛选：",
		KeyFilterClear:        "清除",
		KeyFilterClearAll:     "清除搜索与筛选",
		KeyDateAny:            "全部时间",
		KeyDateToday:          "今天",
		KeyDate7Days:          "近 7 天",
		KeyDate30Days:         "近 30 天",

		KeyNoticeHistoryCleared:     "已清空剪贴板历史。",
		KeyNoticeReadingImage:       "正在识别图片文字…",
		KeyNoticeTextExtracted:      "图片文字已存为新条目。",
		KeyNoticeNoImageText:        "这张图片里没有识别到文字。",
		KeyNoticeCannotReadImages:   "这台电脑无法识别图片文字。",
		KeyNoticeAccessibilityFallb: "已复制。要让 HamClip 直接帮你粘贴吗？",
		KeyNoticeAccessibilityReady: "直接粘贴已开启。",
		KeyGrantAccessibility:       "继续",
		KeyNoticeCopyOnly:           "仅复制",
		KeyDismissNotice:            "关闭提示",
		KeyEmptyNoMatchTitle:        "没有匹配的条目",
		KeyEmptyNoMatchSubtitle:     "试试其他关键词或清除当前筛选条件。",
		KeyEmptyPinboardTitle:       "此收藏夹暂无条目",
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
		KeyCardCopyAction:       "复制 ↩",
		KeyCardCopyCount:        "复制 %d 条",
		KeyCardMenuPaste:        "粘贴",
		KeyCardMenuPasteTo:      "粘贴到 %s",
		KeyCardMenuPastePlain:   "以纯文本粘贴",
		KeyCardMenuEdit:         "编辑",
		KeyCardMenuShare:        "分享",
		KeyCardMenuCopy:         "复制",
		KeyCardMenuOpen:         "打开",
		KeyCardMenuPinTo:        "固定",
		KeyCardMenuNewPinboard:  "新建收藏夹…",
		KeyCardMenuUnpin:        "从收藏夹移除",
		KeyCardMenuRename:       "重命名",
		KeyCardMenuExtractText:  "提取图片文字",
		KeyCardMenuPreview:      "预览",
		KeyCardMenuDelete:       "删除",

		KeyPreviewClose:       "关闭预览",
		KeyPreviewEdit:        "编辑",
		KeyPreviewRotateLeft:  "向左旋转",
		KeyPreviewRotateRight: "向右旋转",
		KeyPreviewLoading:     "载入中…",
		KeyPreviewEmpty:       "没有可预览的内容",
		KeyPreviewFailed:      "无法载入该条目",
		KeyPreviewStats:       "%d 个字符 · %d 单词 · %d 行",
		KeyPreviewRichHint:    "保存后将丢弃原有格式，转为纯文本。",

		KeyModalClearHistoryTitle:   "清空剪贴板历史？",
		KeyModalClearHistoryBody:    "将移除所有未固定的历史条目，收藏夹中保存的内容不受影响。",
		KeyModalClearHistoryConfirm: "清空历史",
		KeyLockPinboard:             "锁定收藏夹…",
		KeyLockRemove:               "移除锁定…",
		KeyLockNow:                  "立即锁定收藏夹",
		KeyLockTitle:                "此收藏夹已锁定",
		KeyLockSubtitle:             "解锁后会显示所有已锁定的收藏夹。",
		KeyLockUnlock:               "解锁",
		KeyLockReason:               "显示已锁定的收藏夹",
		KeyLockDone:                 "已锁定「%s」。其中的条目在 HamClip 里不再显示，但磁盘上的数据没有加密。",
		KeyLockUnsupported:          "锁定功能需要这台电脑设置 Windows Hello。",
		KeyLockUnsupportedMac:       "锁定功能需要这台 Mac 设有登录密码。",
		KeyLockDeleteBody:           "将删除收藏夹「%s」以及其中的所有条目。",
		KeyLockPinTitle:             "「%s」已锁定",
		KeyLockPinBody:              "选择“移动”，条目会从历史和其他收藏夹中移除；选择“复制”，原条目仍会保留。",
		KeyLockPinCopy:              "复制",
		KeyLockPinMove:              "移动",
		KeyLockTabHidden:            "%s，已锁定",
		KeyLockTabShown:             "%s，暂时解锁",
		KeyModalDeletePBTitle:       "删除收藏夹？",
		KeyModalDeletePBBody:        "将删除收藏夹「%s」并移除其中的固定条目。",
		KeyModalDeletePBConfirm:     "删除",
		KeyModalRenameClipTitle:     "重命名条目",
		KeyModalRenameClipPlace:     "输入自定义标题",
		KeyModalCreateTextTitle:     "新建纯文本条目",
		KeyModalCreateTextPlace:     "输入纯文本内容…",
		KeyModalCreatePBTitle:       "新建收藏夹",
		KeyModalEditPBTitle:         "编辑收藏夹",
		KeyModalPBNamePlace:         "收藏夹名称",
		KeyButtonCancel:             "取消",
		KeyButtonSave:               "保存",
		KeyButtonCreate:             "创建",
		KeyButtonDelete:             "删除",
		KeyButtonReset:              "恢复默认",
		KeyButtonClear:              "清除",
		KeyButtonAdd:                "添加",

		KeyTrayShow:                "显示 HamClip",
		KeyTraySettings:            "设置…",
		KeyTrayOpenAtLogin:         "开机启动",
		KeyTrayTooltip:             "HamClip",
		KeyTrayTooltipPaused:       "HamClip（已暂停）",
		KeyTrayUpdateAvailable:     "有新版本 %s…",
		KeyTrayUpdateInstalling:    "正在安装更新…",
		KeyTrayUpdateInstallFailed: "更新 %s 安装失败，点击重试",

		KeyNotifyUpdateAvailableTitle: "HamClip 有新版本 %s",
		KeyNotifyUpdateAvailableBody:  "点击查看更新内容并安装。",

		KeySettingsTitle:               "HamClip 设置",
		KeySettingsTabGeneral:          "通用",
		KeySettingsTabLayout:           "布局",
		KeySettingsTabShortcuts:        "快捷键",
		KeySettingsTabPrivacy:          "隐私",
		KeySettingsTabData:             "数据与更新",
		KeySettingsTabDataOnly:         "数据",
		KeySettingsStateGeneral:        "%s，%s",
		KeySettingsStateLayoutVertical: "%s，%s",
		KeySettingsStateAutoLanguage:   "自动语言",
		KeySettingsStateShortcuts:      "%s 呼出面板",
		KeySettingsStateIgnored:        "忽略 %d 个应用",
		KeySettingsStateIgnoredNone:    "没有忽略的应用",
		KeySettingsStateKeep:           "保留 %s",
		KeySettingsStateKeepForever:    "永久保留历史",

		KeySettingsOpenAtLogin:      "开机启动",
		KeySettingsMenuBarIcon:      "菜单栏图标",
		KeySettingsTaskbarIcon:      "托盘图标",
		KeySettingsSoundEffects:     "提示音",
		KeySettingsPasteDirectly:    "直接粘贴",
		KeySettingsAlwaysPlainText:  "始终粘贴为纯文本",
		KeySettingsAppearance:       "外观",
		KeySettingsAppearanceSystem: "跟随系统",
		KeySettingsAppearanceLight:  "浅色",
		KeySettingsAppearanceDark:   "深色",
		KeySettingsPanelLayout:      "展示形式",
		KeySettingsLayoutHorizontal: "横屏",
		KeySettingsLayoutVertical:   "竖屏",
		KeySettingsVerticalStyle:    "竖屏样式",
		KeySettingsVStyleCards:      "卡片流",
		KeySettingsVStyleSplit:      "分栏预览",
		KeySettingsVStyleAccordion:  "焦点展开",
		KeySettingsLanguage:         "语言",
		KeySettingsLanguageAuto:     "自动",
		KeySettingsLanguageZhHans:   "简体中文",
		KeySettingsLanguageEn:       "English",

		KeySettingsToggleShortcut:        "呼出或隐藏面板",
		KeySettingsReopenBehavior:        "面板打开时再按一次",
		KeySettingsReopenClose:           "关闭面板",
		KeySettingsReopenNextPinboard:    "换到下一个收藏夹",
		KeySettingsPinboardShortcuts:     "上一个和下一个收藏夹",
		KeySettingsPlainTextModifier:     "粘贴为纯文本",
		KeySettingsQuickPasteModifier:    "快速粘贴前 9 条",
		KeySettingsPauseShortcut:         "暂停或恢复记录",
		KeySettingsSlotToggle:            "呼出面板",
		KeySettingsSlotPause:             "暂停记录",
		KeySettingsSlotPrev:              "上一个收藏夹",
		KeySettingsSlotNext:              "下一个收藏夹",
		KeySettingsShortcutLabel:         "%s快捷键：%s",
		KeySettingsLabelled:              "%s：%s",
		KeySettingsShortcutUnset:         "点按设置",
		KeySettingsShortcutRecording:     "按下新组合，Esc 取消",
		KeySettingsShortcutNeedsModifier: "至少要包含 %s 中的一个键",
		KeySettingsShortcutBadKey:        "这个键不能用作快捷键，换一个试试",
		KeySettingsShortcutReserved:      "%s 是系统用来关闭或退出应用的，换一个组合",
		KeySettingsShortcutConflict:      "%s 已用于“%s”，换一个组合",
		KeySettingsShortcutFailed:        "无法设置快捷键 %s：%v",

		KeySettingsScreenSharing:       "录屏和共享屏幕时显示面板",
		KeySettingsIgnoreConfidential:  "忽略机密内容",
		KeySettingsIgnoreTransient:     "忽略临时内容",
		KeySettingsFetchLinkPreviews:   "抓取链接预览",
		KeySettingsIgnoredApps:         "忽略这些应用",
		KeySettingsIgnoredAppAdd:       "添加要忽略的应用",
		KeySettingsIgnoredAppRemove:    "不再忽略 %s",
		KeySettingsIgnoredAppSearch:    "搜索，或输入应用标识",
		KeySettingsIgnoredAppRecent:    "最近复制过内容的应用",
		KeySettingsIgnoredAppInstalled: "已安装的应用",
		KeySettingsIgnoredAppAsTyped:   "忽略“%s”",
		KeySettingsIgnoredAppNoMatch:   "还没有可添加的应用",

		KeySettingsRetention:           "保留历史",
		KeySettingsRetention1Day:       "1 天",
		KeySettingsRetention1Week:      "1 周",
		KeySettingsRetention1Month:     "1 个月",
		KeySettingsRetention1Year:      "1 年",
		KeySettingsRetentionForever:    "永久",
		KeySettingsClearHistory:        "清空历史",
		KeySettingsClearHistoryAsk:     "清空…",
		KeySettingsClearHistoryConfirm: "清空",
		KeySettingsClearHistoryDone:    "已清空",
		KeySettingsDataFolder:          "数据文件夹",
		KeySettingsOpenDataFolder:      "打开文件夹",
		KeySettingsAutoCheckUpdates:    "自动检查更新",
		KeySettingsVersion:             "软件版本",
		KeySettingsCheckUpdatesBtn:     "检查更新",
		KeySettingsCheckingUpdates:     "正在检查更新…",
		KeySettingsUpdaterDisabled:     "当前构建未启用自动更新源。",
		KeySettingsUpToDate:            "当前已是最新版本。",
		KeySettingsUpdateAvailable:     "发现新版本：%s",
		KeySettingsUpdateFailed:        "检查更新失败：%v",
		KeySettingsViewUpdateBtn:       "查看更新…",
		KeySettingsInstallUpdateBtn:    "安装并重启",
		KeySettingsUpdateNotesTitle:    "HamClip %s 更新内容",
		KeySettingsUpdateNotesNone:     "这个版本没有附带更新说明。",
		KeySettingsUpdateNotesNow:      "当前版本 %s",
		KeySettingsUpdateNotesLater:    "以后再说",
		KeySettingsInstallingUpdate:    "正在下载并安装更新…",
		KeySettingsUpdateDownloaded:    "已下载 %s，共 %s。",
		KeySettingsUpdateFinishing:     "正在验证并安装，完成后会自动重启。",
		KeySettingsInstallFailed:       "安装更新失败：%v",
		KeySettingsWelcomeGuide:        "欢迎引导",
		KeySettingsOpenWelcomeGuide:    "打开引导",
		KeySettingsImport:              "从 %s 导入",
		KeySettingsImportChoose:        "导入…",
		KeySettingsImportChooseAgain:   "重新选择…",
		KeySettingsImportStart:         "导入",
		KeySettingsImportAll:           "全部导入",
		KeySettingsImportRecent:        "只导入保留期内的",
		KeySettingsImportClose:         "关闭",
		KeySettingsImportUndo:          "撤销导入…",
		KeySettingsImportUndoConfirm:   "撤销导入",
		KeySettingsImportScanning:      "正在读取 %s 的数据…",
		KeySettingsImportNothing:       "没有新的内容可以导入。",
		KeySettingsImportPlanBoards:    "收藏夹 %d 个，共 %d 条。",
		KeySettingsImportPlanHistory:   "历史 %d 条。",
		KeySettingsImportPlanSize:      "最早的内容来自 %s，合计约 %s。",
		KeySettingsImportPlanKnown:     "之前导入过的 %d 条会跳过。",
		KeySettingsImportPlanLocked:    "有 %d 个锁定的收藏夹不会导入。",
		KeySettingsImportPlanExpired:   "其中 %d 条历史早于你设置的保留时长（%s）。全部导入会把保留时长改为永久。",
		KeySettingsImportPlanSync:      "如果 %s 开了同步，请先确认它已显示全部内容。",
		KeySettingsImportStarting:      "正在开始…",
		KeySettingsImportProgress:      "已处理 %d / %d 条，可以关闭这个窗口。",
		KeySettingsImportUndoing:       "正在撤销导入…",
		KeySettingsImportDone:          "新增 %d 条，%d 条原本就有。",
		KeySettingsImportIgnored:       "%d 条按隐私设置跳过。",
		KeySettingsImportUnusable:      "%d 条无法读取。",
		KeySettingsImportWrongFolder:   "这个文件夹里没有 %s 的数据。请重新选择，并保留面板一开始选中的文件夹。",
		KeySettingsImportUnsupported:   "HamClip 还不支持这个版本的 %s 数据，没有导入任何内容。",
		KeySettingsImportNoSpace:       "磁盘空间不足，没有导入任何内容。",
		KeySettingsImportFailed:        "导入失败，已撤销。请重试。",
		KeySettingsImportNotUndone:     "没能撤销导入，导入的内容还在 HamClip 中。请稍后重试。",
		KeySettingsImportPanelMessage:  "请选择要导入的 %s 数据文件夹。HamClip 只读取，不会改动。",
		KeySettingsImportPanelButton:   "选择文件夹",
		KeySettingsCapImport:           "导入收藏夹和历史，保留原来的时间。下次导入前可以随时撤销。",
		KeySettingsCapImportAsks:       "导入收藏夹和历史，由你选择要读取的文件夹。",
		KeyOnboardingImportTitle:       "把 %s 的历史带过来",
		KeyOnboardingImportBody:        "这台电脑上有 %s 的数据。HamClip 可以导入其中的收藏夹和历史，并保留原来的时间。导入只读取数据，之后也可以撤销。",
		KeyOnboardingImportButton:      "前往导入",
		KeyOnboardingImportNote:        "也可以以后在设置的「数据」里导入。",

		KeySettingsCapIdle:             "把指针移到一项设置上，上面会演示它的效果。",
		KeySettingsCapLoginOn:          "登录后自动在后台启动，不弹出窗口。",
		KeySettingsCapLoginOff:         "需要时自己打开 HamClip。",
		KeySettingsCapMenuBarOn:        "图标在菜单栏右侧，点开可以暂停记录。",
		KeySettingsCapMenuBarOff:       "菜单栏不再显示图标，仍可用快捷键呼出面板。",
		KeySettingsCapTaskbarOn:        "图标在任务栏角落，点开可以暂停记录。",
		KeySettingsCapTaskbarOff:       "任务栏角落不再显示图标，仍可用快捷键呼出面板。",
		KeySettingsCapSoundOn:          "从 HamClip 粘贴或复制条目时轻响一声。",
		KeySettingsCapSoundOff:         "从 HamClip 粘贴或复制条目时不出声。",
		KeySettingsCapDirectOn:         "按 %s 直接贴到你正在用的 App。",
		KeySettingsCapDirectOff:        "按 %s 只复制，再按 %s 自己粘贴。",
		KeySettingsCapPlainOn:          "按 %s 贴出来不带格式，按住 %s 才保留格式。",
		KeySettingsCapPlainOff:         "按 %s 贴出来保留原来的加粗和颜色。",
		KeySettingsCapLookSystem:       "跟着系统切换浅色和深色。",
		KeySettingsCapLookLight:        "面板和设置一直用浅色。",
		KeySettingsCapLookDark:         "面板和设置一直用深色。",
		KeySettingsCapLayoutHorizontal: "以横屏卡片条固定在屏幕底部。",
		KeySettingsCapLayoutVertical:   "以竖屏列表在输入光标旁弹出，无光标时在鼠标旁弹出。",
		KeySettingsCapLayoutPointer:    "以竖屏列表在鼠标旁弹出。",
		KeySettingsCapVStyleCards:      "在光标旁以独立卡片纵向排列展示剪贴内容。",
		KeySettingsCapVStyleSplit:      "左侧紧凑列表速览，右侧实时展示当前条目完整预览。",
		KeySettingsCapVStyleAccordion:  "极窄单栏不遮挡正文，仅自动展开当前选中的条目。",
		KeySettingsCapLanguage:         "界面上的文字换成所选语言，剪贴内容不变。",
		KeySettingsCapToggle:           "在任何应用里都能呼出面板。",
		KeySettingsCapReopenClose:      "面板开着时再按一次呼出键，面板收起。",
		KeySettingsCapReopenNext:       "面板开着时再按一次呼出键，换到下一个收藏夹。",
		KeySettingsCapPrevPinboard:     "面板打开时，往前换一个收藏夹。",
		KeySettingsCapNextPinboard:     "面板打开时，往后换一个收藏夹。",
		KeySettingsCapPlainMod:         "选中条目后按 %s，贴出来不带格式。",
		KeySettingsCapPlainModInverted: "已设为始终纯文本，按 %s 反而保留格式。",
		KeySettingsCapQuickMod:         "面板打开时，按 %s 加数字直接粘贴对应的条目。",
		KeySettingsCapPauseSet:         "按一次暂停记录，再按一次恢复。",
		KeySettingsCapPauseUnset:       "还没有设置，需要时点右侧录一个。",
		KeySettingsCapSharingOn:        "共享屏幕时，对方能看到你的剪贴板。",
		KeySettingsCapSharingOff:       "共享屏幕时，对方看不到你的剪贴板。",
		KeySettingsCapConfidentialOn:   "密码管理器写入的内容不会留下记录。",
		KeySettingsCapConfidentialOff:  "密码也会出现在历史里，看到屏幕的人都能看见。",
		KeySettingsCapTransientOn:      "其他工具自动写入的内容不会留下记录。",
		KeySettingsCapTransientOff:     "其他工具自动写入的内容也会记录。",
		KeySettingsCapLinksOn:          "复制链接后获取网页标题和预览图。",
		KeySettingsCapLinksOff:         "只显示网址，不再为链接访问网络。",
		KeySettingsCapAppsSome:         "在这些应用里复制的内容不会留下记录。",
		KeySettingsCapAppsNone:         "目前记录所有应用里的复制。",
		KeySettingsCapKeep:             "超过 %s的历史会自动清理，收藏夹里的条目不受影响。",
		KeySettingsCapKeepForever:      "历史一直保留，不自动清理。",
		KeySettingsCapClear:            "清空后无法恢复，收藏夹里的条目会保留。",
		KeySettingsCapClearDone:        "历史已清空，收藏夹里的条目还在。",
		KeySettingsCapFolder:           "所有内容只存在本机：%s",
		KeySettingsCapUpdatesOn:        "定期从 GitHub 获取已签名的新版本。",
		KeySettingsCapUpdatesOff:       "只在你点“检查更新”时联网。",
		KeySettingsCapVersion:          "也可以现在检查一次。",
		KeySettingsCapGuide:            "重新查看使用说明和粘贴权限。",

		KeySettingsDemoClock:        "周三 14:50",
		KeySettingsDemoDocTitle:     "写给团队的回复",
		KeySettingsDemoDocBefore:    "请在",
		KeySettingsDemoDocStrong:    "周五 18:00 前",
		KeySettingsDemoDocAfter:     "确认排期",
		KeySettingsDemoSearch:       "搜索",
		KeySettingsDemoTabHistory:   "历史",
		KeySettingsDemoTabReplies:   "常用回复",
		KeySettingsDemoTabCommands:  "命令",
		KeySettingsDemoTabColors:    "配色",
		KeySettingsDemoAppChat:      "聊天",
		KeySettingsDemoAppBrowser:   "浏览器",
		KeySettingsDemoAppImages:    "图片",
		KeySettingsDemoAppColor:     "颜色",
		KeySettingsDemoAppNotes:     "备忘",
		KeySettingsDemoAppPasswords: "密码",
		KeySettingsDemoAppTool:      "小工具",
		KeySettingsDemoAge0:         "刚刚",
		KeySettingsDemoAge1:         "3 天前",
		KeySettingsDemoAge2:         "12 天前",
		KeySettingsDemoAge3:         "2 个月前",
		KeySettingsDemoAge4:         "2 年前",
		KeySettingsDemoChatText:     "请在周五 18:00 前确认排期",
		KeySettingsDemoLinkTitle:    "海岸步道",
		KeySettingsDemoCharacters:   "%d 个字符",
		KeySettingsDemoIgnoredText:  "在这里复制的内容",
		KeySettingsDemoNotRecorded:  "不记录",
		KeySettingsDemoRecorded:     "已记录",
		KeySettingsDemoNoHistory:    "还没有历史",
		KeySettingsDemoSharedView:   "对方看到的画面",
		KeySettingsDemoPressAgain:   "再按一次",
		KeySettingsDemoPaused:       "已暂停",

		KeySettingsQueueShortcut: "开启或关闭粘贴队列",
		KeySettingsSlotQueue:     "粘贴队列",
		KeySettingsCapQueue:      "连续复制几样东西，再反复按 %s 依次粘贴。",
		KeyQueueTitle:            "粘贴队列",
		KeyQueueOpen:             "开启粘贴队列",
		KeyQueueClose:            "关闭粘贴队列",
		KeyQueueAdd:              "加入粘贴队列",
		KeyQueuePasteAll:         "全部粘贴",
		KeyQueueReverse:          "反转顺序",
		KeyQueueClear:            "清空队列",
		KeyQueuePasteNow:         "立即粘贴",
		KeyQueueRemove:           "移出队列",
		KeyQueueEmpty:            "接下来复制的内容会排在这里。",
		KeyQueueHintPaste:        "%s 粘贴第一条",
		KeyQueueHintPaused:       "记录已暂停，新复制的内容不会加入",
		KeyQueueHintAccess:       "暂时无法粘贴",

		KeyOnboardingTitle:               "欢迎使用 HamClip",
		KeyOnboardingStepProgress:        "第 %d 步，共 %d 步",
		KeyOnboardingSkip:                "跳过",
		KeyOnboardingBack:                "上一步",
		KeyOnboardingNext:                "下一步",
		KeyOnboardingFinish:              "开始使用",
		KeyOnboardingMacWelcomeTitle:     "你的剪贴板，随时触手可及",
		KeyOnboardingMacWelcomeBody:      "HamClip 在本地记录你复制的文本、链接、图片、文件与颜色，通过底部卡片面板快速检索与粘贴，不打断当前工作窗口。",
		KeyOnboardingMacShortcutHint:     "随时按 ⇧⌘V 呼出底部剪贴板面板",
		KeyOnboardingMacAccessTitle:      "开启直接粘贴",
		KeyOnboardingMacAccessBody:       "让 HamClip 替你按 ⌘V，按 Return 就能把选中的条目贴到光标处。它不会读取其他 App 里的内容。",
		KeyOnboardingMacAccessGranted:    "已允许直接粘贴",
		KeyOnboardingMacAccessNotGranted: "尚未允许直接粘贴",
		KeyOnboardingMacAccessGuideBtn:   "设置直接粘贴",
		KeyOnboardingMacAccessSteps:      "在列表里点 +，添加 HamClip，再选择允许控制所有 App（Override System Protections），或只选要粘贴到的 App。如果列表里已有 HamClip，请先移除。",
		KeyOnboardingMacAccessFallback:   "你也可以先跳过此步——未授权时会自动降级为复制到剪贴板。",
		KeyOnboardingMacAccessStale:      "列表里的 HamClip 已打开，却不能粘贴？请点 − 移除，再重新添加。",
		KeyOnboardingMacClipboardTitle:   "后台剪贴板访问（macOS 15.4+）",
		KeyOnboardingMacClipboardBody:    "系统可能会询问是否允许 HamClip 在后台读取剪贴板。如果不允许，新复制的内容可能无法自动保存。你可以随时在系统设置中更改。",
		KeyOnboardingMacClipboardNote:    "全部数据 100% 存储在本地，默认保护密码管理器内容且录屏不可见。",
		KeyOnboardingWinWelcomeTitle:     "你的剪贴板，随时触手可及",
		KeyOnboardingWinWelcomeBody:      "HamClip 在本地记录你复制的文本、链接、图片、文件与颜色，通过底部卡片面板快速检索与粘贴，不抢占当前窗口焦点。",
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
