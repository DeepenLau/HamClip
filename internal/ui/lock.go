package ui

import (
	"context"
	"errors"
	"log"
	"runtime"
	"time"

	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/platform"
	"github.com/DeepenLau/HamClip/internal/ui/i18n"
	mygoui "github.com/egoist/mygo/ui"
)

const (
	// relockDelay is how long locked pinboards stay open once the panel is
	// gone.
	relockDelay = 3 * time.Minute
	authTimeout = 2 * time.Minute
)

// askSystem asks for the user. Tests of the whole app replace it.
var askSystem = platform.Authenticate

// authenticate asks for the user, with the panel staying up behind the
// system's dialog.
func (a *hamClipApp) authenticate() {
	if a.authenticating {
		return
	}
	a.authenticating = true
	reason := i18n.T(a.currentLang(), i18n.KeyLockReason)
	go func() {
		ctx, cancel := context.WithTimeout(a.bgCtx, authTimeout)
		err := askSystem(ctx, reason)
		cancel()
		panel := a.window()
		if panel == nil {
			return
		}
		panel.Update(func() {
			a.authenticating = false
			if err == nil {
				a.dispatch(domain.ActionUnlocked{})
			} else {
				a.dispatch(domain.ActionUnlockRefused{})
			}
			switch {
			case errors.Is(err, platform.ErrUnsupported):
				key := i18n.KeyLockUnsupported
				if runtime.GOOS == "darwin" {
					key = i18n.KeyLockUnsupportedMac
				}
				a.dispatch(domain.ActionSetNotice{Text: i18n.T(a.currentLang(), key)})
			case err != nil && !errors.Is(err, platform.ErrAuthRefused):
				log.Printf("hamclip: authenticate: %v", err)
			}
			if a.state.Visible {
				panel.Show()
			}
		})
	}()
}

func (a *hamClipApp) handleSetPinboardLocked(e domain.EffectSetPinboardLocked) {
	notice := ""
	if e.Locked {
		notice = i18n.Tf(a.currentLang(), i18n.KeyLockDone, e.Name)
	}
	a.runStoreMutationWithNotice("lock pinboard", func(ctx context.Context) error {
		return a.store.SetPinboardLocked(ctx, e.ID, e.Locked)
	}, true, true, notice)
}

// syncRelock locks pinboards again some time after the panel went away.
func (a *hamClipApp) syncRelock() {
	if !a.state.Unlocked || a.state.Visible {
		if a.relock != nil {
			a.relock.Stop()
			a.relock = nil
		}
		return
	}
	if a.relock == nil {
		a.relock = time.AfterFunc(relockDelay, func() {
			if panel := a.window(); panel != nil {
				panel.Update(func() {
					if !a.state.Visible {
						a.dispatch(domain.ActionLockNow{})
					}
				})
			}
		})
	}
}

func pinboardLockIcon(pinboard domain.Pinboard, unlocked bool) *mygoui.SVG {
	switch {
	case !pinboard.Locked:
		return nil
	case unlocked:
		return unlockIcon
	default:
		return lockIcon
	}
}

func pinboardSpokenLabel(lang i18n.Lang, pinboard domain.Pinboard, unlocked bool) string {
	switch {
	case !pinboard.Locked:
		return ""
	case unlocked:
		return i18n.Tf(lang, i18n.KeyLockTabShown, pinboard.Name)
	default:
		return i18n.Tf(lang, i18n.KeyLockTabHidden, pinboard.Name)
	}
}

func renderLockedCard(c *mygoui.Context, lang i18n.Lang, cardSide float32, vertical bool, dispatch func(domain.PanelAction)) {
	theme := c.Theme()
	renderCenteredCard(c, "locked", cardSide, vertical, func() {
		mygoui.Icon(c, lockIcon).Size(26, 26).TextColor(theme.TextMuted)
		mygoui.Text(c, i18n.T(lang, i18n.KeyLockTitle)).FontSize(17).FontWeight(600).TextColor(theme.Text).TextAlign(mygoui.Center)
		mygoui.Text(c, i18n.T(lang, i18n.KeyLockSubtitle)).FontSize(13).TextColor(theme.TextMuted).TextAlign(mygoui.Center)
		if renderCardButton(c, "unlock", i18n.T(lang, i18n.KeyLockUnlock)).Clicked() {
			dispatch(domain.ActionUnlock{})
		}
	})
}

func renderPinToLockedModal(c *mygoui.Context, lang i18n.Lang, modal domain.ModalState, dispatch func(domain.PanelAction)) {
	theme := c.Theme()
	mygoui.Text(c, i18n.Tf(lang, i18n.KeyLockPinTitle, modal.TargetName)).FontSize(15).Bold().TextColor(theme.Text)
	mygoui.Text(c, i18n.T(lang, i18n.KeyLockPinBody)).FontSize(12).TextColor(theme.TextMuted)
	mygoui.Row(c).FillWidth().Gap(8).Justify(mygoui.End).Children(func() {
		if mygoui.Button(c, i18n.T(lang, i18n.KeyButtonCancel)).Key("modal-cancel").Clicked() {
			dispatch(domain.ActionEscape{})
		}
		if mygoui.Button(c, i18n.T(lang, i18n.KeyLockPinCopy)).Key("pin-copy").Clicked() {
			dispatch(domain.ActionConfirmPin{Move: false})
		}
		if mygoui.PrimaryButton(c, i18n.T(lang, i18n.KeyLockPinMove)).Key("pin-move").Clicked() {
			dispatch(domain.ActionConfirmPin{Move: true})
		}
	})
}
