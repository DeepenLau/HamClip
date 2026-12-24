//go:build darwin

package platform

import (
	"slices"
	"testing"
)

func TestPasteAccess(t *testing.T) {
	const denied, front = uint32(1), "com.apple.TextEdit"
	for _, tc := range []struct {
		name            string
		keys            uint32
		perApp          bool
		allowed         []string
		front           string
		everywhere, now bool
	}{
		{name: "granted", keys: hidAccessGranted, front: front, everywhere: true, now: true},
		{name: "denied", keys: denied, front: front},
		{name: "never asked", keys: hidAccessUnknown, front: front},
		{name: "27.3 granted for all", keys: denied, perApp: true, allowed: []string{everyApp, front}, front: front, everywhere: true, now: true},
		{name: "27.3 only the keys granted", keys: hidAccessGranted, perApp: true, front: front, everywhere: true, now: true},
		{name: "27.3 chosen app in front", keys: denied, perApp: true, allowed: []string{front}, front: front, now: true},
		{name: "27.3 other app in front", keys: denied, perApp: true, allowed: []string{front}, front: "com.apple.Stickies"},
		{name: "27.3 no app in front", keys: denied, perApp: true, allowed: []string{front}},
	} {
		access := &darwinPasteAccess{
			live:     func() bool { return false },
			keys:     func() uint32 { return tc.keys },
			frontApp: func() string { return tc.front },
		}
		if tc.perApp {
			access.trusted = func(target string, prompt bool) bool {
				if prompt {
					t.Errorf("%s: a check asked the user", tc.name)
				}
				return slices.Contains(tc.allowed, target)
			}
		}
		if got := access.allowedEverywhere(); got != tc.everywhere {
			t.Errorf("%s: allowed everywhere = %v", tc.name, got)
		}
		if got := access.allowedInFront(); got != tc.now {
			t.Errorf("%s: allowed in front = %v", tc.name, got)
		}
	}
}

// The answer about sending keys never changes while the app runs.
func TestPasteAccessFollowsTheSwitch(t *testing.T) {
	keys, on, asked := hidAccessUnknown, false, 0
	access := &darwinPasteAccess{
		keys: func() uint32 { return keys },
		live: func() bool { asked++; return on },
	}
	want := func(when string, allowed bool) {
		t.Helper()
		if got := access.allowedInFront(); got != allowed {
			t.Fatalf("%s: allowed = %v", when, got)
		}
	}
	access.frontApp = func() string { return "" }
	want("before the prompt", false)
	if asked != 0 {
		t.Fatal("the check spent the prompt")
	}
	keys = 1
	want("after the prompt", false)
	on = true
	want("switched on", true)
	on = false
	want("switched off", false)

	keys, on = hidAccessGranted, true
	want("started while on", true)
	on = false
	want("switched off after that", false)
}

func TestPasteAccessRequest(t *testing.T) {
	asked := 0
	access := &darwinPasteAccess{
		keys:     func() uint32 { return hidAccessUnknown },
		askKeys:  func() bool { asked++; return false },
		frontApp: func() string { return "com.apple.TextEdit" },
	}
	if !access.request() || asked != 1 {
		t.Fatalf("first request: asked %d times, or reported no prompt", asked)
	}
	access.keys = func() uint32 { return 1 }
	if access.request() {
		t.Fatal("macOS asks once, but a second prompt was reported")
	}
	var prompted []string
	access.keys = func() uint32 { return hidAccessUnknown }
	access.trusted = func(target string, prompt bool) bool {
		if prompt {
			prompted = append(prompted, target)
		}
		return false
	}
	if access.request() || !slices.Equal(prompted, []string{"com.apple.TextEdit"}) {
		t.Fatalf("27.3: prompted for %q, or reported a prompt nobody can rely on", prompted)
	}
}

func TestLoadPasteAccess(t *testing.T) {
	access, err := loadDarwinPasteAccess()
	if err != nil {
		t.Fatal(err)
	}
	if state := access.keys(); state > hidAccessUnknown {
		t.Fatalf("state = %d", state)
	}
	if access.trusted != nil {
		access.trusted(everyApp, false)
	}
}
