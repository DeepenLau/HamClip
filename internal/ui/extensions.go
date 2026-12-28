package ui

import (
	"context"

	"github.com/DeepenLau/HamClip/pkg/clipimport"
	mygoui "github.com/egoist/mygo/ui"
)

type Runtime struct {
	DataDir             string
	Notify              func()
	OpenSettingsSection func(sectionID string)
	OpenURL             func(rawURL string) error
}

type Capabilities struct {
	CanRecord      func() bool
	CanDirectPaste func() bool
	CanPasteQueue  func() bool
	CanAutoPrune   func() bool
}

type PanelBanner struct {
	Height float32
	Render func(c *mygoui.Context, lang string, dark bool, vertical bool)
}

type SettingsSectionExtension struct {
	ID     string
	Title  func(lang string) string
	State  func(lang string) string
	Icon   *mygoui.SVG
	OnOpen func()
	Render func(c *mygoui.Context, lang string, dark bool)
}

type OnboardingStepExtension struct {
	ID     string
	Active func() bool
	Render func(c *mygoui.Context, lang string, dark bool)
}

type MenuAction struct {
	Label   func(lang string) string
	OnClick func()
}

type Options struct {
	Version             string
	StoreManagedUpdates bool
	Capabilities        Capabilities

	// ImportSources are the apps whose history can be imported.
	ImportSources []clipimport.Source

	OnStart  func(ctx context.Context, rt Runtime)
	OnResume func()
	OnSummon func()
	OnClose  func()

	PanelBanner     func() *PanelBanner
	SettingsSection *SettingsSectionExtension
	OnboardingStep  *OnboardingStepExtension
	TrayAction      *MenuAction
	PanelMenuAction *MenuAction
}
