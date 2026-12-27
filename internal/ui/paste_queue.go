package ui

import (
	"context"
	"errors"
	"log"
	"runtime"
	"time"

	"github.com/DeepenLau/HamClip/internal/app"
	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/platform"
	"github.com/DeepenLau/HamClip/internal/storage"
	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"
)

const (
	queueWindowMargin = 16
	// maxWaitingPastes is how many presses of the paste key can wait while
	// one is being pasted.
	maxWaitingPastes = 64
	pasteTimePerItem = time.Second
	// injectedKeysDelay is how long Windows may take to deliver injected
	// keys, and to hand them to whoever registered them.
	injectedKeysDelay = 50 * time.Millisecond
)

// pasteQueueState is the paste queue and its window. The main thread owns it.
type pasteQueueState struct {
	clips domain.PasteQueue
	// cards are the queued clips as last read from the store.
	cards map[domain.ClipItemID]domain.ClipCardSummary
	win   *mygo.Window
	list  mygoui.ListState
	// pastes are taken from the queue and wait for their turn.
	pastes chan []domain.QueuedClip
}

func (a *hamClipApp) togglePasteQueue() {
	if a.queue.clips.IsOpen() {
		a.closePasteQueue()
		return
	}
	if !a.canPasteQueue() {
		if a.ext.SettingsSection != nil {
			a.openSettingsSection(a.ext.SettingsSection.ID)
		}
		return
	}
	a.queue.clips.Open()
	a.pasteQueueChanged()
	if a.settings != nil {
		a.rebuildTrayMenu(a.settings.Get())
	}
}

func (a *hamClipApp) closePasteQueue() {
	a.queue.clips.Close()
	a.pasteQueueChanged()
	if a.settings != nil {
		a.rebuildTrayMenu(a.settings.Get())
	}
}

// queueClips puts clips the user chose at the end of the queue.
func (a *hamClipApp) queueClips(ids []domain.ClipItemID) {
	if !a.canPasteQueue() {
		if a.ext.SettingsSection != nil {
			a.openSettingsSection(a.ext.SettingsSection.ID)
		}
		return
	}
	if !a.queue.clips.IsOpen() {
		a.togglePasteQueue()
	}
	a.queue.clips.Add(ids...)
	a.pasteQueueChanged()
}

// queueCaptured lines up what was just copied, if a queue is open.
func (a *hamClipApp) queueCaptured(id domain.ClipItemID) {
	if panel := a.window(); panel != nil {
		panel.Update(func() {
			if a.canPasteQueue() && a.queue.clips.IsOpen() {
				a.queue.clips.Add(id)
				a.pasteQueueChanged()
			}
		})
	}
}

// pasteQueueChanged brings the window, the shortcuts and the cards in step
// with the queue. Every change of the queue ends here.
func (a *hamClipApp) pasteQueueChanged() {
	a.syncQueueShortcuts()
	a.syncQueueWindow()
	for _, entry := range a.queue.clips.Entries() {
		if _, known := a.queue.cards[entry.ItemID]; !known {
			a.refreshQueuedClips()
			return
		}
	}
}

// refreshQueuedClips reads the queued clips again and drops those that are
// gone or locked.
func (a *hamClipApp) refreshQueuedClips() {
	if a.queue.clips.Len() == 0 || a.store == nil {
		return
	}
	var asked []domain.ClipItemID
	seen := map[domain.ClipItemID]bool{}
	for _, entry := range a.queue.clips.Entries() {
		if !seen[entry.ItemID] {
			seen[entry.ItemID] = true
			asked = append(asked, entry.ItemID)
		}
	}
	filters := domain.SearchFilters{ItemIDs: asked, Limit: len(asked), Unlocked: a.state.Unlocked}
	go func() {
		ctx, cancel := context.WithTimeout(a.bgCtx, startupShutdownTimeout)
		found, err := a.store.SearchClips(ctx, domain.SearchQuery{Filters: filters})
		cancel()
		if err != nil {
			if a.bgCtx.Err() == nil {
				log.Printf("hamclip: read queued clips: %v", err)
			}
			return
		}
		panel := a.window()
		if panel == nil {
			return
		}
		panel.Update(func() {
			if a.state.Unlocked != filters.Unlocked {
				a.refreshQueuedClips()
				return
			}
			cards := make(map[domain.ClipItemID]domain.ClipCardSummary, len(found))
			for _, card := range found {
				cards[card.ID] = card
			}
			before := a.queue.clips.Len()
			a.queue.clips.Drop(func(id domain.ClipItemID) bool {
				_, exists := cards[id]
				return seen[id] && !exists
			})
			a.queue.cards = cards
			if a.queue.clips.Len() != before {
				a.pasteQueueChanged()
			} else if win := a.queue.win; win != nil {
				win.Invalidate()
			}
		})
	}()
}

// syncQueueShortcuts borrows the system's paste key while pressing it means
// the queue's next clip, and gives it back the moment it does not.
func (a *hamClipApp) syncQueueShortcuts() {
	if a.shortcuts == nil {
		return
	}
	next, all := "", ""
	if a.canPasteQueue() && a.queue.clips.Len() > 0 && !a.state.Visible && a.system != nil && a.system.HasAccessibility() {
		next, all = domain.PasteShortcut, domain.PasteAllShortcut(runtime.GOOS)
	}
	a.shortcuts.hold(slotQueuedPaste, next)
	a.shortcuts.hold(slotQueuedPasteAll, all)
}

func (a *hamClipApp) syncQueueWindow() {
	win := a.queue.win
	if !a.queue.clips.IsOpen() {
		if win != nil {
			win.Hide()
		}
		return
	}
	size := mygo.Rectangle{Width: queueWindowWidth, Height: queueWindowHeight(a.queue.clips.Len())}
	if win == nil {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:         "HamClip",
			Panel:         true,
			Hidden:        true,
			Frameless:     true,
			Transparent:   true,
			Vibrancy:      mygo.VibrancyGlass,
			CornerRadius:  int(queueCornerRadius),
			DisableResize: true,
			Width:         size.Width,
			Height:        size.Height,
			Content:       mygoui.View(a.pasteQueueView),
		})
		win.SetContentProtection(!a.settings.Get().ShowDuringScreenSharing)
		win.OnClose(func(e *mygo.CloseEvent) {
			if !a.state.Quitting {
				e.PreventDefault()
				a.closePasteQueue()
			}
		})
		a.queue.win = win
	}
	if win.IsVisible() {
		at := win.Bounds()
		size.X, size.Y = at.X, at.Y
	} else {
		area := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).WorkArea
		size.X = area.X + area.Width - size.Width - queueWindowMargin
		size.Y = area.Y + queueWindowMargin
	}
	if win.Bounds() != size {
		win.SetBounds(size)
	}
	if !win.IsVisible() {
		win.ShowInactive()
	}
	win.Invalidate()
}

func (a *hamClipApp) pasteQueueView(c *mygoui.Context) {
	settings := a.settings.Get()
	var blobs *storage.BlobStore
	if a.store != nil {
		blobs = a.store.Blobs()
	}
	renderPasteQueue(c, pasteQueueHooks{
		GOOS:      runtime.GOOS,
		Settings:  settings,
		Entries:   a.queue.clips.Entries(),
		Cards:     a.queue.cards,
		List:      &a.queue.list,
		Paused:    a.state.Paused,
		CanPaste:  a.system != nil && a.system.HasAccessibility(),
		Blobs:     blobs,
		Bitmaps:   a.bitmaps,
		OnPaste:   func(key int) { a.pasteQueued(a.takeQueued(key)) },
		OnRemove:  func(key int) { a.takeQueued(key); a.pasteQueueChanged() },
		OnMove:    func(rows []int, to int) { a.queue.clips.Move(rows, to); a.pasteQueueChanged() },
		OnAll:     a.pasteAllQueued,
		OnReverse: func() { a.queue.clips.Reverse(); a.pasteQueueChanged() },
		OnClear:   func() { a.queue.clips.TakeAll(); a.pasteQueueChanged() },
		OnClose:   a.closePasteQueue,
		OnGuide:   a.guideAccessibility,
	})
}

func (a *hamClipApp) takeQueued(key int) []domain.QueuedClip {
	if entry, ok := a.queue.clips.Take(key); ok {
		return []domain.QueuedClip{entry}
	}
	return nil
}

func (a *hamClipApp) pasteNextQueued() {
	if entry, ok := a.queue.clips.TakeNext(); ok {
		a.pasteQueued([]domain.QueuedClip{entry})
	}
}

func (a *hamClipApp) pasteAllQueued() {
	a.pasteQueued(a.queue.clips.TakeAll())
}

// pasteQueued pastes entries already taken from the queue, after those taken
// before them.
func (a *hamClipApp) pasteQueued(taken []domain.QueuedClip) {
	if len(taken) == 0 {
		return
	}
	select {
	case a.queue.pastes <- taken:
	default:
		a.queue.clips.PutBack(taken...)
	}
	a.pasteQueueChanged()
}

func (a *hamClipApp) runQueuedPastes() {
	for {
		select {
		case <-a.bgCtx.Done():
			return
		case taken := <-a.queue.pastes:
			a.pasteTaken(taken)
		}
	}
}

func (a *hamClipApp) pasteTaken(taken []domain.QueuedClip) {
	ctx, cancel := context.WithTimeout(a.bgCtx, startupShutdownTimeout+time.Duration(len(taken))*pasteTimePerItem)
	defer cancel()

	ids := make([]domain.ClipItemID, len(taken))
	for i, entry := range taken {
		ids[i] = entry.ItemID
	}
	outcome, err := a.pasteService.PasteInTurn(ctx, app.PasteRequest{
		ItemIDs:      ids,
		PlainText:    a.settings.Get().AlwaysPastePlainText,
		BeforeInject: func() { a.onMain(ctx, a.returnKeyboard) },
	})
	if errors.Is(err, storage.ErrNotFound) && len(taken) == 1 {
		a.onMain(ctx, a.pasteNextQueued)
		return
	}
	if err != nil && a.bgCtx.Err() == nil {
		log.Printf("hamclip: paste %d queued clips: %v", len(taken), err)
	}
	if outcome.Unreached > 0 {
		a.onMain(a.bgCtx, func() {
			a.queue.clips.PutBack(taken[len(taken)-outcome.Unreached:]...)
			a.pasteQueueChanged()
		})
	}
}

// returnKeyboard gives the keyboard back to the app the user is in, which
// loses it to the queue's window when they click there.
func (a *hamClipApp) returnKeyboard() {
	if win := a.queue.win; win != nil && win.IsFocused() {
		win.Hide()
		win.ShowInactive()
	}
}

// onMain runs fn on the main thread and waits for it.
func (a *hamClipApp) onMain(ctx context.Context, fn func()) {
	win := a.window()
	if win == nil {
		return
	}
	done := make(chan struct{})
	win.Update(func() {
		defer close(done)
		fn()
	})
	select {
	case <-done:
	case <-ctx.Done():
	}
}

// pasteSystem keeps the paste keys HamClip injects from coming back to it:
// Windows hands them to whoever registered them, and that is the open queue.
type pasteSystem struct {
	platform.System
	app *hamClipApp
}

func (s pasteSystem) SendPaste() error {
	if runtime.GOOS != "windows" {
		return s.System.SendPaste()
	}
	platform.WaitForHeldKeys()
	s.app.onMain(s.app.bgCtx, func() { s.app.shortcuts.release(slotQueuedPaste) })
	defer s.app.onMain(s.app.bgCtx, func() { s.app.shortcuts.claim(slotQueuedPaste) })
	err := s.System.SendPaste()
	time.Sleep(injectedKeysDelay)
	return err
}
