//go:build darwin && appstore

package platform

import "github.com/DeepenLau/HamClip/internal/domain"

// FocusedCaretBounds never finds a caret in the Mac App Store build, as App
// Review may reject Accessibility queries that only place a window.
func (darwinSystem) FocusedCaretBounds() (domain.Rect, bool) {
	return domain.Rect{}, false
}
