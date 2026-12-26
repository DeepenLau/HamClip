package platform

import (
	"errors"
	"strings"

	"github.com/DeepenLau/HamClip/internal/domain"
)

var (
	ErrUnsupported         = errors.New("platform: unsupported")
	ErrNoFrontmostApp      = errors.New("platform: no frontmost app")
	ErrAccessibilityDenied = errors.New("platform: accessibility permission required")
)

type FrontmostAppInfo struct {
	AppID       domain.AppID
	DisplayName string
	AppPath     string
}

type FrontmostAppProvider interface {
	FrontmostApp() (FrontmostAppInfo, error)
}

// AccessibilityChecker tells whether HamClip may press the paste keys in
// other apps. macOS keeps that permission with Accessibility.
type AccessibilityChecker interface {
	// HasAccessibility is about every app.
	HasAccessibility() bool
	// CanPaste is about the app in front, which can be allowed alone.
	CanPaste() bool
	// RequestAccessibility has the system ask the user. It reports false
	// when no prompt came up, and only the system's settings are left.
	RequestAccessibility() (prompted bool)
}

type PasteInjector interface {
	SendPaste() error
}

// CaretProvider locates the active text insertion cursor in the frontmost app,
// in screen DIP coordinates (top-left origin, matching mygo.Screen).
type CaretProvider interface {
	FocusedCaretBounds() (domain.Rect, bool)
}

type System interface {
	FrontmostAppProvider
	AccessibilityChecker
	PasteInjector
	CaretProvider
}

func NewSystem() System {
	return newPlatformSystem()
}

func buildDarwinFrontmostAppInfo(bundleID, localizedName, appPath string) (FrontmostAppInfo, error) {
	bundleID = strings.TrimSpace(bundleID)
	localizedName = strings.TrimSpace(localizedName)
	appPath = strings.TrimSpace(appPath)

	baseName := trimAppBundleSuffix(pathBaseName(appPath))

	rawID := bundleID
	if rawID == "" {
		rawID = localizedName
	}
	if rawID == "" {
		rawID = baseName
	}

	appID, err := domain.ParseAppID(rawID)
	if err != nil {
		return FrontmostAppInfo{}, ErrNoFrontmostApp
	}

	displayName := localizedName
	if displayName == "" {
		displayName = baseName
	}
	if displayName == "" {
		displayName = appID.String()
	}

	return FrontmostAppInfo{
		AppID:       appID,
		DisplayName: displayName,
		AppPath:     appPath,
	}, nil
}

func buildWindowsFrontmostAppInfo(exePath string) (FrontmostAppInfo, error) {
	exePath = strings.TrimSpace(exePath)
	baseName := pathBaseName(exePath)
	if baseName == "" {
		return FrontmostAppInfo{}, ErrNoFrontmostApp
	}

	appID, err := domain.ParseAppID(strings.ToLower(baseName))
	if err != nil {
		return FrontmostAppInfo{}, ErrNoFrontmostApp
	}

	displayName := trimExeSuffix(baseName)
	if displayName == "" {
		displayName = baseName
	}

	return FrontmostAppInfo{
		AppID:       appID,
		DisplayName: displayName,
		AppPath:     exePath,
	}, nil
}

func pathBaseName(p string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(p), `/\`)
	if trimmed == "" {
		return ""
	}
	idx := strings.LastIndexAny(trimmed, `/\`)
	var base string
	if idx >= 0 {
		base = trimmed[idx+1:]
	} else {
		base = trimmed
	}
	base = strings.TrimSpace(base)
	if base == "" || base == "." || base == ".." {
		return ""
	}
	return base
}

func trimAppBundleSuffix(name string) string {
	if len(name) > 4 && strings.EqualFold(name[len(name)-4:], ".app") {
		return name[:len(name)-4]
	}
	return name
}

func trimExeSuffix(name string) string {
	if len(name) > 4 && strings.EqualFold(name[len(name)-4:], ".exe") {
		return name[:len(name)-4]
	}
	return name
}
