package hamclip

import (
	"context"

	"github.com/DeepenLau/HamClip/internal/ui"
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

type SettingsSection struct {
	ID     string
	Title  func(lang string) string
	State  func(lang string) string
	Icon   *mygoui.SVG
	OnOpen func()
	Render func(c *mygoui.Context, lang string, dark bool)
}

type OnboardingStep struct {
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

	// ImportSources are the apps whose history can be imported. Without any,
	// the app does not mention importing.
	ImportSources []clipimport.Source

	OnStart  func(ctx context.Context, rt Runtime)
	OnResume func()
	OnSummon func()
	OnClose  func()

	PanelBanner     func() *PanelBanner
	SettingsSection *SettingsSection
	OnboardingStep  *OnboardingStep
	TrayAction      *MenuAction
	PanelMenuAction *MenuAction
}

func Run(opts Options) error {
	return ui.RunWithOptions(toUIOptions(opts))
}

func toUIOptions(opts Options) ui.Options {
	out := ui.Options{
		Version:             opts.Version,
		StoreManagedUpdates: opts.StoreManagedUpdates,
		Capabilities: ui.Capabilities{
			CanRecord:      opts.Capabilities.CanRecord,
			CanDirectPaste: opts.Capabilities.CanDirectPaste,
			CanPasteQueue:  opts.Capabilities.CanPasteQueue,
			CanAutoPrune:   opts.Capabilities.CanAutoPrune,
		},
		ImportSources: opts.ImportSources,

		OnResume: opts.OnResume,
		OnSummon: opts.OnSummon,
		OnClose:  opts.OnClose,
	}

	if opts.OnStart != nil {
		out.OnStart = func(ctx context.Context, rt ui.Runtime) {
			opts.OnStart(ctx, Runtime{
				DataDir:             rt.DataDir,
				Notify:              rt.Notify,
				OpenSettingsSection: rt.OpenSettingsSection,
				OpenURL:             rt.OpenURL,
			})
		}
	}

	if opts.PanelBanner != nil {
		out.PanelBanner = func() *ui.PanelBanner {
			b := opts.PanelBanner()
			if b == nil || b.Render == nil {
				return nil
			}
			return &ui.PanelBanner{
				Height: b.Height,
				Render: b.Render,
			}
		}
	}

	if opts.SettingsSection != nil {
		out.SettingsSection = &ui.SettingsSectionExtension{
			ID:     opts.SettingsSection.ID,
			Title:  opts.SettingsSection.Title,
			State:  opts.SettingsSection.State,
			Icon:   opts.SettingsSection.Icon,
			OnOpen: opts.SettingsSection.OnOpen,
			Render: opts.SettingsSection.Render,
		}
	}

	if opts.OnboardingStep != nil {
		out.OnboardingStep = &ui.OnboardingStepExtension{
			ID:     opts.OnboardingStep.ID,
			Active: opts.OnboardingStep.Active,
			Render: opts.OnboardingStep.Render,
		}
	}

	if opts.TrayAction != nil {
		out.TrayAction = &ui.MenuAction{
			Label:   opts.TrayAction.Label,
			OnClick: opts.TrayAction.OnClick,
		}
	}

	if opts.PanelMenuAction != nil {
		out.PanelMenuAction = &ui.MenuAction{
			Label:   opts.PanelMenuAction.Label,
			OnClick: opts.PanelMenuAction.OnClick,
		}
	}

	return out
}
