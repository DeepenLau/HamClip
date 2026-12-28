package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/DeepenLau/HamClip/internal/domain"
)

const (
	settingsFileName            = "settings.json"
	MaxPanelHeight              = 1200
	DefaultPrevPinboardShortcut = "CmdOrCtrl+Left"
	DefaultNextPinboardShortcut = "CmdOrCtrl+Right"
)

var (
	ErrInvalidDataDir = errors.New("app: invalid data directory")
)

type RetentionPolicy string

const (
	Retention1Day    RetentionPolicy = "1_day"
	Retention1Week   RetentionPolicy = "1_week"
	Retention1Month  RetentionPolicy = "1_month"
	Retention1Year   RetentionPolicy = "1_year"
	RetentionForever RetentionPolicy = "forever"
)

func (r RetentionPolicy) Valid() bool {
	switch r {
	case Retention1Day, Retention1Week, Retention1Month, Retention1Year, RetentionForever:
		return true
	default:
		return false
	}
}

func (r RetentionPolicy) Duration() (time.Duration, bool) {
	switch r {
	case Retention1Day:
		return 24 * time.Hour, true
	case Retention1Week:
		return 7 * 24 * time.Hour, true
	case Retention1Month:
		return 30 * 24 * time.Hour, true
	case Retention1Year:
		return 365 * 24 * time.Hour, true
	case RetentionForever:
		return 0, false
	default:
		return 0, false
	}
}

type AppearanceMode string

const (
	AppearanceSystem AppearanceMode = "system"
	AppearanceLight  AppearanceMode = "light"
	AppearanceDark   AppearanceMode = "dark"
)

func (a AppearanceMode) Valid() bool {
	switch a {
	case AppearanceSystem, AppearanceLight, AppearanceDark:
		return true
	default:
		return false
	}
}

type PanelLayout string

const (
	PanelLayoutHorizontal PanelLayout = "horizontal"
	PanelLayoutVertical   PanelLayout = "vertical"
)

func (l PanelLayout) Valid() bool {
	switch l {
	case PanelLayoutHorizontal, PanelLayoutVertical:
		return true
	default:
		return false
	}
}

// VerticalPanelStyle is how the vertical layout shows its clips.
type VerticalPanelStyle string

const (
	VerticalStyleCards     VerticalPanelStyle = "cards"
	VerticalStyleSplit     VerticalPanelStyle = "split"
	VerticalStyleAccordion VerticalPanelStyle = "accordion"
)

func (v VerticalPanelStyle) Valid() bool {
	switch v {
	case VerticalStyleCards, VerticalStyleSplit, VerticalStyleAccordion:
		return true
	default:
		return false
	}
}

type ReopenAction string

const (
	ReopenClose        ReopenAction = "close"
	ReopenNextPinboard ReopenAction = "next_pinboard"
)

func (a ReopenAction) Valid() bool {
	switch a {
	case ReopenClose, ReopenNextPinboard:
		return true
	default:
		return false
	}
}

type ModifierChoice string

const (
	ModShift     ModifierChoice = "shift"
	ModAlt       ModifierChoice = "alt"
	ModCmdOrCtrl ModifierChoice = "cmd_or_ctrl"
)

func (m ModifierChoice) Valid() bool {
	switch m {
	case ModShift, ModAlt, ModCmdOrCtrl:
		return true
	default:
		return false
	}
}

type LocaleChoice string

const (
	LocaleAuto   LocaleChoice = "auto"
	LocaleZhHans LocaleChoice = "zh-Hans"
	LocaleEn     LocaleChoice = "en"
)

func (l LocaleChoice) Valid() bool {
	switch l {
	case LocaleAuto, LocaleZhHans, LocaleEn:
		return true
	default:
		return false
	}
}

type Settings struct {
	OpenAtLogin          bool            `json:"open_at_login"`
	ShowTrayIcon         bool            `json:"show_tray_icon"`
	Retention            RetentionPolicy `json:"retention"`
	SoundEnabled         bool            `json:"sound_enabled"`
	Appearance           AppearanceMode  `json:"appearance"`
	PanelLayout          PanelLayout     `json:"panel_layout"`
	// VerticalStyle is kept while the layout is horizontal, for the next
	// switch to vertical.
	VerticalStyle VerticalPanelStyle `json:"vertical_style"`
	AlwaysPastePlainText bool            `json:"always_paste_plain_text"`
	// PasteDirectly is off for those who press the paste keys themselves.
	PasteDirectly       bool         `json:"paste_directly"`
	ReopenBehavior      ReopenAction `json:"reopen_behavior"`
	PanelHeight         int          `json:"panel_height"`
	Locale              LocaleChoice `json:"locale"`
	OnboardingCompleted bool         `json:"onboarding_completed"`

	ToggleShortcut       string         `json:"toggle_shortcut"`
	PauseShortcut        string         `json:"pause_shortcut"`
	PrevPinboardShortcut string         `json:"prev_pinboard_shortcut"`
	NextPinboardShortcut string         `json:"next_pinboard_shortcut"`
	PasteQueueShortcut   string         `json:"paste_queue_shortcut"`
	PlainTextModifier    ModifierChoice `json:"plain_text_modifier"`
	QuickPasteModifier   ModifierChoice `json:"quick_paste_modifier"`

	IgnoreConfidential      bool           `json:"ignore_confidential"`
	IgnoreTransient         bool           `json:"ignore_transient"`
	IgnoredApps             []domain.AppID `json:"ignored_apps"`
	ShowDuringScreenSharing bool           `json:"show_during_screen_sharing"`
	FetchLinkPreviews       bool           `json:"fetch_link_previews"`

	AutoCheckUpdates          bool   `json:"auto_check_updates"`
	LastNotifiedUpdateVersion string `json:"last_notified_update_version,omitempty"`

	// ImportAllowedDir is the folder of an import source that the user let
	// HamClip read, which macOS remembers too.
	ImportAllowedDir string `json:"import_allowed_dir,omitempty"`
}

func DefaultSettings() Settings {
	return Settings{
		OpenAtLogin:             false,
		ShowTrayIcon:            true,
		Retention:               Retention1Month,
		SoundEnabled:            true,
		Appearance:              AppearanceSystem,
		PanelLayout:             PanelLayoutHorizontal,
		VerticalStyle:           VerticalStyleCards,
		AlwaysPastePlainText:    false,
		PasteDirectly:           true,
		ReopenBehavior:          ReopenClose,
		PanelHeight:             domain.DefaultPanelHeight,
		Locale:                  LocaleAuto,
		OnboardingCompleted:     false,
		ToggleShortcut:          domain.DefaultToggleShortcut,
		PauseShortcut:           "",
		PrevPinboardShortcut:    DefaultPrevPinboardShortcut,
		NextPinboardShortcut:    DefaultNextPinboardShortcut,
		PasteQueueShortcut:      domain.DefaultPasteQueueShortcut,
		PlainTextModifier:       ModShift,
		QuickPasteModifier:      ModCmdOrCtrl,
		IgnoreConfidential:      true,
		IgnoreTransient:         true,
		IgnoredApps:             []domain.AppID{},
		ShowDuringScreenSharing: false,
		FetchLinkPreviews:       true,
		AutoCheckUpdates:        true,
	}
}

func (s *Settings) Normalize() {
	defaults := DefaultSettings()

	if !s.Retention.Valid() {
		s.Retention = defaults.Retention
	}
	if !s.Appearance.Valid() {
		s.Appearance = defaults.Appearance
	}
	if !s.PanelLayout.Valid() {
		s.PanelLayout = defaults.PanelLayout
	}
	if !s.VerticalStyle.Valid() {
		s.VerticalStyle = defaults.VerticalStyle
	}
	if !s.ReopenBehavior.Valid() {
		s.ReopenBehavior = defaults.ReopenBehavior
	}
	if !s.Locale.Valid() {
		s.Locale = defaults.Locale
	}
	if !s.PlainTextModifier.Valid() {
		s.PlainTextModifier = defaults.PlainTextModifier
	}
	if !s.QuickPasteModifier.Valid() {
		s.QuickPasteModifier = defaults.QuickPasteModifier
	}

	if s.PanelHeight < domain.MinPanelHeight {
		s.PanelHeight = domain.MinPanelHeight
	} else if s.PanelHeight > MaxPanelHeight {
		s.PanelHeight = MaxPanelHeight
	}

	s.ToggleShortcut = strings.TrimSpace(s.ToggleShortcut)
	if s.ToggleShortcut == "" {
		s.ToggleShortcut = defaults.ToggleShortcut
	}
	s.PauseShortcut = strings.TrimSpace(s.PauseShortcut)
	s.PrevPinboardShortcut = strings.TrimSpace(s.PrevPinboardShortcut)
	if s.PrevPinboardShortcut == "" {
		s.PrevPinboardShortcut = defaults.PrevPinboardShortcut
	}
	s.NextPinboardShortcut = strings.TrimSpace(s.NextPinboardShortcut)
	if s.NextPinboardShortcut == "" {
		s.NextPinboardShortcut = defaults.NextPinboardShortcut
	}
	s.PasteQueueShortcut = strings.TrimSpace(s.PasteQueueShortcut)
	if s.PasteQueueShortcut == "" {
		s.PasteQueueShortcut = defaults.PasteQueueShortcut
	}

	s.IgnoredApps = normalizeAppIDs(s.IgnoredApps)
	s.LastNotifiedUpdateVersion = strings.TrimSpace(s.LastNotifiedUpdateVersion)
}

func (s Settings) Clone() Settings {
	cp := s
	if s.IgnoredApps != nil {
		cp.IgnoredApps = make([]domain.AppID, len(s.IgnoredApps))
		copy(cp.IgnoredApps, s.IgnoredApps)
	} else {
		cp.IgnoredApps = []domain.AppID{}
	}
	return cp
}

// PanelMode is the panel the layout and the vertical style add up to.
func (s Settings) PanelMode() domain.PanelMode {
	if s.PanelLayout != PanelLayoutVertical {
		return domain.PanelModeHorizontal
	}
	switch s.VerticalStyle {
	case VerticalStyleSplit:
		return domain.PanelModeVerticalSplit
	case VerticalStyleAccordion:
		return domain.PanelModeVerticalAccordion
	default:
		return domain.PanelModeVerticalCards
	}
}

func (s Settings) PrivacyRules() domain.PrivacyRules {
	apps := make([]domain.AppID, len(s.IgnoredApps))
	copy(apps, s.IgnoredApps)
	return domain.PrivacyRules{
		IgnoreConfidential: s.IgnoreConfidential,
		IgnoreTransient:    s.IgnoreTransient,
		IgnoredApps:        apps,
	}
}

func normalizeAppIDs(raw []domain.AppID) []domain.AppID {
	seen := make(map[string]struct{}, len(raw))
	out := make([]domain.AppID, 0, len(raw))
	for _, id := range raw {
		parsed, err := domain.ParseAppID(string(id))
		if err != nil {
			continue
		}
		key := strings.ToLower(string(parsed))
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, parsed)
	}
	return out
}

type SettingsStore struct {
	mu      sync.RWMutex
	path    string
	current Settings
}

func NewSettingsStore(dataDir string) (*SettingsStore, error) {
	trimmed := strings.TrimSpace(dataDir)
	if trimmed == "" {
		return nil, ErrInvalidDataDir
	}

	store := &SettingsStore{
		path:    filepath.Join(trimmed, settingsFileName),
		current: DefaultSettings(),
	}

	raw, err := os.ReadFile(store.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return store, nil
		}
		return nil, err
	}

	loaded := DefaultSettings()
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return nil, err
	}
	loaded.Normalize()
	store.current = loaded
	return store, nil
}

func (s *SettingsStore) Path() string {
	return s.path
}

func (s *SettingsStore) Get() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current.Clone()
}

func (s *SettingsStore) Update(fn func(*Settings)) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.current.Clone()
	if fn != nil {
		fn(&next)
	}
	next.Normalize()

	payload, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return Settings{}, err
	}
	payload = append(payload, '\n')

	if err := writeFileAtomic(s.path, payload); err != nil {
		return Settings{}, err
	}

	s.current = next
	return next.Clone(), nil
}

func (s *SettingsStore) PrivacyRules() domain.PrivacyRules {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current.PrivacyRules()
}

func writeFileAtomic(dst string, data []byte) error {
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}
