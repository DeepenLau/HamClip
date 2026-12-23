package ui

import (
	"log"
	"slices"
	"strings"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/ui/i18n"
)

// shortcutSlot is one of the shortcuts the user can record.
type shortcutSlot uint8

const (
	slotNone shortcutSlot = iota
	slotToggle
	slotPause
	slotPrevPinboard
	slotNextPinboard
)

type shortcutSlotSpec struct {
	Setting settingID
	Name    i18n.Key
	Field   func(*app.Settings) *string
	// Default is empty for a slot that may be unset.
	Default string
	// Global slots work in every app and are registered with the system;
	// the others only work in the panel.
	Global bool
}

var shortcutSlots = map[shortcutSlot]shortcutSlotSpec{
	slotToggle: {
		Setting: settingToggleShortcut, Name: i18n.KeySettingsSlotToggle, Default: domain.DefaultToggleShortcut, Global: true,
		Field: func(s *app.Settings) *string { return &s.ToggleShortcut },
	},
	slotPause: {
		Setting: settingPauseShortcut, Name: i18n.KeySettingsSlotPause, Global: true,
		Field: func(s *app.Settings) *string { return &s.PauseShortcut },
	},
	slotPrevPinboard: {
		Setting: settingPrevPinboard, Name: i18n.KeySettingsSlotPrev, Default: app.DefaultPrevPinboardShortcut,
		Field: func(s *app.Settings) *string { return &s.PrevPinboardShortcut },
	},
	slotNextPinboard: {
		Setting: settingNextPinboard, Name: i18n.KeySettingsSlotNext, Default: app.DefaultNextPinboardShortcut,
		Field: func(s *app.Settings) *string { return &s.NextPinboardShortcut },
	},
}

// shortcutConflict finds the other slot that already holds the shortcut acc
// is about to become in slot. It is the only check for duplicates.
func shortcutConflict(settings app.Settings, slot shortcutSlot, acc domain.Accelerator, goos string) (shortcutSlot, bool) {
	for _, other := range []shortcutSlot{slotToggle, slotPause, slotPrevPinboard, slotNextPinboard} {
		if other == slot {
			continue
		}
		held, err := domain.ParseAccelerator(*shortcutSlots[other].Field(&settings), goos)
		if err == nil && held == acc {
			return other, true
		}
	}
	return slotNone, false
}

// globalShortcuts keeps the system's registrations in step with the global
// slots. Suspended, it holds none, so that a shortcut being recorded reaches
// the recorder instead of firing.
type globalShortcuts struct {
	register   func(acc string, fn func()) error
	unregister func(acc string)
	actions    map[shortcutSlot]func()

	wanted    map[shortcutSlot]string
	live      map[shortcutSlot]string
	suspended bool
}

func newGlobalShortcuts(
	settings app.Settings,
	actions map[shortcutSlot]func(),
	register func(acc string, fn func()) error,
	unregister func(acc string),
) *globalShortcuts {
	g := &globalShortcuts{
		register:   register,
		unregister: unregister,
		actions:    actions,
		wanted:     map[shortcutSlot]string{},
		live:       map[shortcutSlot]string{},
	}
	for slot := range actions {
		g.wanted[slot] = strings.TrimSpace(*shortcutSlots[slot].Field(&settings))
	}
	g.resume()
	return g
}

// replace moves slot to acc, empty for none. On an error the slot keeps the
// shortcut it had.
func (g *globalShortcuts) replace(slot shortcutSlot, acc string) error {
	g.release(slot)
	if acc != "" {
		if err := g.register(acc, g.actions[slot]); err != nil {
			g.claim(slot)
			return err
		}
		g.live[slot] = acc
	}
	g.wanted[slot] = acc
	return nil
}

func (g *globalShortcuts) suspend() {
	g.suspended = true
	for slot := range g.wanted {
		g.release(slot)
	}
}

func (g *globalShortcuts) resume() {
	g.suspended = false
	slots := make([]shortcutSlot, 0, len(g.wanted))
	for slot := range g.wanted {
		slots = append(slots, slot)
	}
	slices.Sort(slots)
	for _, slot := range slots {
		g.claim(slot)
	}
}

func (g *globalShortcuts) claim(slot shortcutSlot) {
	acc := g.wanted[slot]
	if acc == "" || g.suspended || g.live[slot] != "" {
		return
	}
	if err := g.register(acc, g.actions[slot]); err != nil {
		log.Printf("openpaste: global shortcut %q unavailable: %v", acc, err)
		return
	}
	g.live[slot] = acc
}

func (g *globalShortcuts) release(slot shortcutSlot) {
	if acc := g.live[slot]; acc != "" {
		g.unregister(acc)
		delete(g.live, slot)
	}
}
