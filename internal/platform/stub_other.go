//go:build !darwin && !windows

package platform

import "github.com/DeepenLau/HamClip/internal/domain"

type stubSystem struct{}

func newPlatformSystem() System {
	return stubSystem{}
}

func (stubSystem) FrontmostApp() (FrontmostAppInfo, error) {
	return FrontmostAppInfo{}, ErrUnsupported
}

func (stubSystem) HasAccessibility() bool {
	return false
}

func (stubSystem) CanPaste() bool {
	return false
}

func (stubSystem) RequestAccessibility() bool {
	return false
}

func (stubSystem) SendPaste() error {
	return ErrUnsupported
}

func (stubSystem) FocusedCaretBounds() (domain.Rect, bool) {
	return domain.Rect{}, false
}
