package platform

import (
	"errors"
	"runtime"
	"testing"

	"github.com/DeepenLau/OpenPaste/internal/domain"
)

func TestNewSystemNonNil(t *testing.T) {
	sys := NewSystem()
	if sys == nil {
		t.Fatal("NewSystem() returned nil")
	}

	var _ FrontmostAppProvider = sys
	var _ AccessibilityChecker = sys
	var _ PasteInjector = sys
}

func TestHasAccessibilityNoPanic(t *testing.T) {
	sys := NewSystem()
	trusted := sys.HasAccessibility()
	t.Logf("GOOS=%s HasAccessibility=%v", runtime.GOOS, trusted)
}

func TestFrontmostApp(t *testing.T) {
	sys := NewSystem()
	info, err := sys.FrontmostApp()
	switch runtime.GOOS {
	case "darwin":
		if errors.Is(err, ErrNoFrontmostApp) {
			t.Log("no frontmost app in headless session")
			return
		}
		if err != nil {
			t.Fatalf("FrontmostApp() unexpected error: %v", err)
		}
		if info.AppID == "" {
			t.Fatal("FrontmostApp() returned empty AppID")
		}
		if _, parseErr := domain.ParseAppID(info.AppID.String()); parseErr != nil {
			t.Fatalf("FrontmostApp() returned invalid AppID %q: %v", info.AppID, parseErr)
		}
		if info.DisplayName == "" {
			t.Fatal("FrontmostApp() returned empty DisplayName")
		}
		t.Logf("FrontmostApp: AppID=%q DisplayName=%q AppPath=%q", info.AppID, info.DisplayName, info.AppPath)
	case "windows":
		if err != nil && !errors.Is(err, ErrNoFrontmostApp) {
			t.Fatalf("FrontmostApp() unexpected error: %v", err)
		}
	default:
		if !errors.Is(err, ErrUnsupported) {
			t.Fatalf("FrontmostApp() err = %v, want %v", err, ErrUnsupported)
		}
	}
}

func TestBuildDarwinFrontmostAppInfo(t *testing.T) {
	tests := []struct {
		name        string
		bundleID    string
		localized   string
		appPath     string
		wantID      domain.AppID
		wantDisplay string
		wantErr     error
	}{
		{
			name:        "full bundle metadata",
			bundleID:    "com.apple.Safari",
			localized:   "Safari",
			appPath:     "/Applications/Safari.app",
			wantID:      "com.apple.Safari",
			wantDisplay: "Safari",
		},
		{
			name:        "fallback to localized name when bundle id missing",
			bundleID:    "",
			localized:   "Terminal",
			appPath:     "/System/Applications/Utilities/Terminal.app",
			wantID:      "Terminal",
			wantDisplay: "Terminal",
		},
		{
			name:        "fallback to executable base name",
			bundleID:    "   ",
			localized:   "",
			appPath:     "/usr/local/bin/mytool",
			wantID:      "mytool",
			wantDisplay: "mytool",
		},
		{
			name:        "fallback to app bundle base name strips .app",
			bundleID:    "",
			localized:   "",
			appPath:     "/Applications/Notes.app/",
			wantID:      "Notes",
			wantDisplay: "Notes",
		},
		{
			name:    "empty metadata returns ErrNoFrontmostApp",
			wantErr: ErrNoFrontmostApp,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := buildDarwinFrontmostAppInfo(tc.bundleID, tc.localized, tc.appPath)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				return
			}
			if got.AppID != tc.wantID {
				t.Errorf("AppID = %q, want %q", got.AppID, tc.wantID)
			}
			if got.DisplayName != tc.wantDisplay {
				t.Errorf("DisplayName = %q, want %q", got.DisplayName, tc.wantDisplay)
			}
			if got.AppPath != tc.appPath {
				t.Errorf("AppPath = %q, want %q", got.AppPath, tc.appPath)
			}
		})
	}
}

func TestBuildWindowsFrontmostAppInfo(t *testing.T) {
	tests := []struct {
		name        string
		exePath     string
		wantID      domain.AppID
		wantDisplay string
		wantErr     error
	}{
		{
			name:        "standard exe path",
			exePath:     `C:\Users\alice\AppData\Local\Programs\Microsoft VS Code\Code.exe`,
			wantID:      "code.exe",
			wantDisplay: "Code",
		},
		{
			name:        "uppercase exe suffix",
			exePath:     `C:\Windows\System32\NOTEPAD.EXE`,
			wantID:      "notepad.exe",
			wantDisplay: "NOTEPAD",
		},
		{
			name:        "non-exe binary",
			exePath:     `C:\Tools\helper`,
			wantID:      "helper",
			wantDisplay: "helper",
		},
		{
			name:    "empty path",
			exePath: "",
			wantErr: ErrNoFrontmostApp,
		},
		{
			name:    "trailing backslash only",
			exePath: `\\\`,
			wantErr: ErrNoFrontmostApp,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := buildWindowsFrontmostAppInfo(tc.exePath)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				return
			}
			if got.AppID != tc.wantID {
				t.Errorf("AppID = %q, want %q", got.AppID, tc.wantID)
			}
			if got.DisplayName != tc.wantDisplay {
				t.Errorf("DisplayName = %q, want %q", got.DisplayName, tc.wantDisplay)
			}
			if got.AppPath != tc.exePath {
				t.Errorf("AppPath = %q, want %q", got.AppPath, tc.exePath)
			}
		})
	}
}
