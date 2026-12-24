package ui

import (
	"errors"
	"log"
	"time"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/platform"
	"github.com/DeepenLau/OpenPaste/internal/ui/i18n"
)

// readingNoticeDelay keeps the notice away when the text is there at once.
const readingNoticeDelay = 400 * time.Millisecond

// extractImageText turns the text in an image into a clip of its own.
func (a *openPasteApp) extractImageText(id domain.ClipItemID) {
	reading := time.AfterFunc(readingNoticeDelay, func() { a.showNotice(i18n.KeyNoticeReadingImage) })
	// The text in a hidden image stays as hidden as the image.
	var pinboardID *domain.PinboardID
	if a.state.InLockedPinboard() {
		pinboardID = a.state.ActivePinboardID
	}
	go func() {
		text, err := a.imageText.Extract(a.bgCtx, id)
		if err == nil {
			_, err = a.pasteService.CreateTextItem(a.bgCtx, text, pinboardID)
		}
		reading.Stop()
		switch {
		case a.bgCtx.Err() != nil:
		case err == nil:
			a.notifyStoreChanged()
			a.showNotice(i18n.KeyNoticeTextExtracted)
		case errors.Is(err, platform.ErrUnsupported):
			a.showNotice(i18n.KeyNoticeCannotReadImages)
		default:
			if !errors.Is(err, app.ErrNoImageText) {
				log.Printf("openpaste: extract text from image %s: %v", id, err)
			}
			a.showNotice(i18n.KeyNoticeNoImageText)
		}
	}()
}

func (a *openPasteApp) showNotice(key i18n.Key) {
	if panel := a.window(); panel != nil {
		panel.Update(func() {
			a.dispatch(domain.ActionSetNotice{Text: i18n.T(a.currentLang(), key)})
		})
	}
}
