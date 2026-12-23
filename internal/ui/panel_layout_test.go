package ui

import (
	"fmt"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/ui/i18n"
	mygoui "github.com/egoist/mygo/ui"
)

type panelHarness struct {
	state    domain.PanelState
	settings app.Settings
	uiState  panelUIState
	actions  []domain.PanelAction
	nowMs    int64
	moreOpen bool
	tester   *mygoui.Tester
}

func sampleLayoutItems(nowMs int64) []domain.ClipCardSummary {
	slack := &domain.SourceApp{AppID: "com.slack", DisplayName: "Slack", AccentHex: "#C2185B"}
	code := &domain.SourceApp{AppID: "com.vscode", DisplayName: "Visual Studio Code", AccentHex: "#1F86D0"}
	safari := &domain.SourceApp{AppID: "com.apple.Safari", DisplayName: "Safari", AccentHex: "#1C8DEB"}
	term := &domain.SourceApp{AppID: "com.ghostty", DisplayName: "Ghostty", AccentHex: "#2A3AA8"}
	finder := &domain.SourceApp{AppID: "com.apple.finder", DisplayName: "Finder", AccentHex: "#1E9BF0"}

	return []domain.ClipCardSummary{
		{
			ID:          "clip-short",
			Kind:        domain.KindText,
			PreviewText: "安装包稍后发你，先用测试版。",
			Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 14, LineCount: 1}},
			SourceApp:   slack,
			UpdatedAtMs: nowMs - 20_000,
		},
		{
			ID:   "clip-code",
			Kind: domain.KindText,
			PreviewText: "func (r *PanelReducer) Select(i int) {\n" +
				"  if i < 0 || i >= len(r.Items) {\n    return\n  }\n" +
				"  r.Focused = i\n  r.Selected = []int{i}\n}",
			Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 94, LineCount: 7}},
			SourceApp:   code,
			UpdatedAtMs: nowMs - 4*60_000,
		},
		{
			ID:          "clip-color",
			Kind:        domain.KindColor,
			PreviewText: "#12B981",
			Metadata: domain.ClipMetadata{Color: &domain.ColorMeta{
				Hex: "#12B981", Red: 18.0 / 255, Green: 185.0 / 255, Blue: 129.0 / 255, Alpha: 1,
			}},
			SourceApp:   safari,
			UpdatedAtMs: nowMs - 9*60_000,
		},
		{
			ID:          "clip-link",
			Kind:        domain.KindLink,
			PreviewText: "https://sqlite.org/fts5.html",
			Metadata: domain.ClipMetadata{Link: &domain.LinkMeta{
				URL: "https://sqlite.org/fts5.html", Host: "sqlite.org", PageTitle: "SQLite FTS5 Extension",
			}},
			SourceApp:   safari,
			UpdatedAtMs: nowMs - 20*60_000,
		},
		{
			ID:          "clip-shell",
			Kind:        domain.KindText,
			PreviewText: "git log --oneline main..HEAD",
			Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 28, LineCount: 1}},
			SourceApp:   term,
			UpdatedAtMs: nowMs - 60*60_000,
		},
		{
			ID:          "clip-file",
			Kind:        domain.KindFile,
			PreviewText: "/Users/someone/Documents/spec.pdf",
			Metadata: domain.ClipMetadata{File: &domain.FileMeta{
				Paths:       []string{"/Users/someone/Documents/spec.pdf", "/Users/someone/Documents/notes.md"},
				PrimaryName: "spec.pdf",
				TotalBytes:  1_258_291,
			}},
			SourceApp:   finder,
			UpdatedAtMs: nowMs - 26*60*60_000,
		},
		{
			ID:          "clip-medium",
			Kind:        domain.KindText,
			PreviewText: "Ship the beta build to the design team before Friday review",
			Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 59, LineCount: 1}},
			SourceApp:   slack,
			UpdatedAtMs: nowMs - 48*60*60_000,
		},
	}
}

func newPanelHarness(t *testing.T, width, height int) *panelHarness {
	t.Helper()
	nowMs := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC).UnixMilli()
	state := domain.NewPanelState()
	state.Visible = true
	state, _ = domain.ReducePanel(state, domain.ActionItemsLoaded{Items: sampleLayoutItems(nowMs)}, domain.PanelConfig{}, nowMs)

	h := &panelHarness{state: state, settings: app.DefaultSettings(), nowMs: nowMs}
	h.tester = mygoui.NewTester(func(c *mygoui.Context) {
		renderPanelView(c, h.state, panelViewHooks{
			Settings:     h.settings,
			UIState:      &h.uiState,
			NowMs:        h.nowMs,
			MoreMenuOpen: &h.moreOpen,
			OnAction: func(a domain.PanelAction) {
				h.actions = append(h.actions, a)
				h.state, _ = domain.ReducePanel(h.state, a, domain.PanelConfig{}, h.nowMs)
			},
		})
	}, width, height)
	return h
}

func (h *panelHarness) cardRect(t *testing.T, index int) mygoui.Rect {
	t.Helper()
	item := h.state.Items[index]
	label := cardAccessibilityLabel(i18n.LangEn, item)
	r, ok := h.tester.Find(label)
	if !ok {
		t.Fatalf("card %d (%q) is not in the layout; texts: %v", index, label, h.tester.Texts())
	}
	return r
}

func TestCardsStaySquareAtEveryPanelSize(t *testing.T) {
	for _, height := range []int{260, 340, 500} {
		for _, width := range []int{900, 1440, 2560} {
			h := newPanelHarness(t, width, height)
			wantSide := float32(height) - panelTopPadding - panelBarHeight - panelBarGap - stripPadTop - stripPadBottom
			r := h.cardRect(t, 0)
			if math.Abs(float64(r.W-r.H)) > 0.5 {
				t.Fatalf("%dx%d: card is %.1f x %.1f, want a square", width, height, r.W, r.H)
			}
			if math.Abs(float64(r.W-wantSide)) > 0.5 {
				t.Fatalf("%dx%d: card side = %.1f, want %.1f", width, height, r.W, wantSide)
			}
			if height == 340 && math.Abs(float64(r.W-256)) > 0.5 {
				t.Fatalf("%dx340: card side = %.1f, want 256", width, r.W)
			}
		}
	}
}

// The rows above the strip take their height from the cards, which stay
// square.
func TestCardsStaySquareBelowTheFilterStripAndNotice(t *testing.T) {
	h := newPanelHarness(t, 1440, 340)
	plain := h.cardRect(t, 0)

	h.state.FilterOpen = true
	h.state.Notice = "Copied to clipboard."
	h.tester.Frame()
	r := h.cardRect(t, 0)

	if math.Abs(float64(r.W-r.H)) > 0.5 {
		t.Fatalf("card is %.1f x %.1f, want a square", r.W, r.H)
	}
	if r.W >= plain.W {
		t.Fatalf("card side = %.1f, want it smaller than %.1f", r.W, plain.W)
	}
	if r.Y+r.H+stripPadBottom > 340.5 {
		t.Fatalf("card bottom %.1f leaves the panel", r.Y+r.H)
	}
}

func TestFiveWholeCardsFitAt1440(t *testing.T) {
	h := newPanelHarness(t, 1440, 340)
	whole := 0
	for i := range h.state.Items {
		r := h.cardRect(t, i)
		if math.Abs(float64(r.W-256)) < 0.5 && r.X >= 0 && r.X+r.W <= 1440.5 {
			whole++
		}
	}
	if whole != 5 {
		t.Fatalf("whole cards visible at 1440 = %d, want 5", whole)
	}
}

func TestCardKeepsItsBoxThroughHoverAndClick(t *testing.T) {
	h := newPanelHarness(t, 1440, 340)
	before := h.cardRect(t, 1)

	cx, cy := before.X+before.W/2, before.Y+before.H/2
	h.tester.Move(cx-40, cy)
	h.tester.Move(cx, cy)
	h.tester.Advance(300 * time.Millisecond)
	if !h.uiState.HoverLive {
		t.Fatal("expected the pointer move to turn hover looks on")
	}
	during := h.cardRect(t, 1)
	if during != before {
		t.Fatalf("hover moved the card: %+v -> %+v", before, during)
	}

	h.tester.ClickAt(cx, cy)
	h.tester.Advance(600 * time.Millisecond)
	after := h.cardRect(t, 1)
	if after != before {
		t.Fatalf("click moved the card: %+v -> %+v", before, after)
	}
}

func TestHoverRingFollowsRealPointerMovesOnly(t *testing.T) {
	h := newPanelHarness(t, 1440, 340)
	// Card 1 is not the focused card, so only hover can ring it.
	r := h.cardRect(t, 1)
	sampleX, sampleY := r.X-2, r.Y+r.H/2

	h.tester.Advance(400 * time.Millisecond)
	resting := pixelAt(t, h.tester, sampleX, sampleY)

	cx, cy := r.X+r.W/2, r.Y+r.H/2
	h.tester.Move(cx-40, cy)
	h.tester.Move(cx, cy)
	h.tester.Advance(400 * time.Millisecond)
	hovered := pixelAt(t, h.tester, sampleX, sampleY)
	if hovered == resting {
		t.Fatalf("hover drew nothing beside the card (pixel %v at %.0f,%.0f)", resting, sampleX, sampleY)
	}

	h.tester.Key(0, mygoui.KeyRight)
	h.tester.Advance(400 * time.Millisecond)
	if h.uiState.HoverLive {
		t.Fatal("a key press should take the hover looks off again")
	}
}

func TestFocusedCardPasteButtonPastesOnce(t *testing.T) {
	h := newPanelHarness(t, 1440, 340)
	h.actions = nil
	if err := h.tester.Click("Paste ↩"); err != nil {
		t.Fatalf("click the paste button: %v", err)
	}
	want := []domain.PanelAction{domain.ActionPasteSelected{}}
	if !reflect.DeepEqual(h.actions, want) {
		t.Fatalf("paste button dispatched %#v, want %#v", h.actions, want)
	}
}

func TestCardFooterShowsTheQuickPasteShortcut(t *testing.T) {
	h := newPanelHarness(t, 1440, 340)
	// The focused card shows the paste button instead of its shortcut.
	if h.tester.HasText(quickPasteSlotLabel(app.ModCmdOrCtrl, 0)) {
		t.Fatalf("the focused card should show the paste button, not %q", quickPasteSlotLabel(app.ModCmdOrCtrl, 0))
	}
	for i := 1; i < 5; i++ {
		want := quickPasteSlotLabel(app.ModCmdOrCtrl, i)
		if !h.tester.HasText(want) {
			t.Fatalf("card %d does not show %q; texts: %v", i, want, h.tester.Texts())
		}
	}

	h.settings.QuickPasteModifier = app.ModShift
	h.tester.Frame()
	if !h.tester.HasText(quickPasteSlotLabel(app.ModShift, 1)) {
		t.Fatalf("shortcut does not follow the configured modifier; texts: %v", h.tester.Texts())
	}
}

func TestSearchCapsuleExpandsWhenFocusedAndCollapsesAgain(t *testing.T) {
	h := newPanelHarness(t, 1440, 340)
	rest := searchCapsuleWidth(t, h)

	h.tester.Key(mygoui.Cmd, mygoui.KeyF)
	h.tester.Advance(900 * time.Millisecond)
	wide := searchCapsuleWidth(t, h)
	if math.Abs(float64(rest-searchRestWidth)) > 4 {
		t.Fatalf("search capsule at rest = %.0f, want %.0f", rest, searchRestWidth)
	}
	if math.Abs(float64(wide-searchWideWidth)) > 4 {
		t.Fatalf("focused search capsule = %.0f, want %.0f", wide, searchWideWidth)
	}
	if !h.tester.HasText("Rich Text") {
		t.Fatalf("the expanded search should show the type chips; texts: %v", h.tester.Texts())
	}

	h.tester.Key(0, mygoui.KeyTab)
	h.tester.Advance(900 * time.Millisecond)
	if back := searchCapsuleWidth(t, h); math.Abs(float64(back-rest)) > 1 {
		t.Fatalf("search capsule did not collapse: %.0f, want %.0f", back, rest)
	}
	if h.tester.HasText("Rich Text") {
		t.Fatalf("the collapsed search should hide the type chips; texts: %v", h.tester.Texts())
	}
}

// searchCapsuleWidth measures the capsule from its icon's left edge to
// the filter toggle's right edge plus the padding the design gives them.
func searchCapsuleWidth(t *testing.T, h *panelHarness) float32 {
	t.Helper()
	in, ok := h.tester.Find("Search clipboard history")
	if !ok {
		t.Fatal("no search field")
	}
	toggle, ok := h.tester.Find("Toggle filters")
	if !ok {
		t.Fatal("no filter toggle")
	}
	return (toggle.X + toggle.W + 14) - (in.X - 9 - 17 - 15)
}

func TestCardToneSetCapsChromaAndFollowsAppearance(t *testing.T) {
	const accent = domain.ColorHex("#C2185B")

	light := cardToneSet(accent, false)
	dark := cardToneSet(accent, true)

	if relativeLuminance(light.HeaderFill) <= relativeLuminance(light.HeaderText) {
		t.Fatal("light header fill should be lighter than its text")
	}
	if relativeLuminance(dark.HeaderFill) >= relativeLuminance(dark.HeaderText) {
		t.Fatal("dark header fill should be darker than its text")
	}

	caps := map[string]struct {
		c   mygoui.Color
		max float64
	}{
		"HeaderFill":  {light.HeaderFill, 0.06},
		"HeaderText":  {light.HeaderText, 0.09},
		"Ring":        {light.Ring, 0.07},
		"HoverRing":   {light.HoverRing, 0.055},
		"ButtonFill":  {light.ButtonFill, 0.05},
		"ButtonHover": {light.ButtonHover, 0.08},
		"ButtonText":  {light.ButtonText, 0.09},
	}
	for name, want := range caps {
		got, _ := oklchOf(fmt.Sprintf("#%02X%02X%02X", want.c.R, want.c.G, want.c.B))
		if got > want.max+0.006 {
			t.Fatalf("%s chroma = %.4f, want at most %.4f", name, got, want.max)
		}
	}

	grey := cardToneSet("#808080", false)
	if c, _ := oklchOf(fmt.Sprintf("#%02X%02X%02X", grey.Ring.R, grey.Ring.G, grey.Ring.B)); c > 0.01 {
		t.Fatalf("a grey accent should stay grey, chroma = %.4f", c)
	}
}

func TestLooksLikeCode(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"func (r *PanelReducer) Select(i int) {\n\tif i < 0 || i >= len(r.Items) {\n\t\treturn\n\t}\n}", true},
		{"git log --oneline main..HEAD", true},
		{"CGO_ENABLED=0 go build ./...", true},
		{"make either/or a rule.", false},
		{`{"name": "openpaste", "version": "0.3.0"}`, true},
		{"#!/bin/sh\nset -eu", true},
		{"const total = items.filter(x => x.done).length;", true},
		{"rm -rf node_modules", true},
		{"安装包稍后发你，先用测试版。", false},
		{"Ship the beta build to the design team before Friday review", false},
		{"Meeting notes\n- agenda\n- owners\n- next steps", false},
		{"1600 Amphitheatre Parkway\nMountain View, CA 94043", false},
		{"https://sqlite.org/fts5.html", false},
		{"go to the store and make it happen", false},
		{"Release notes\n=============\nFixed a crash", false},
		{"", false},
		{"let me know when the build is green", false},
	}
	for _, tc := range cases {
		if got := looksLikeCode(tc.text); got != tc.want {
			t.Errorf("looksLikeCode(%q) = %v, want %v", tc.text, got, tc.want)
		}
	}
}

// TestWritePanelScreenshots is a tool, not a check: set OPENPASTE_PANEL_SHOTS
// to a directory to render the panel light and dark for a visual compare.
func TestWritePanelScreenshots(t *testing.T) {
	dir := os.Getenv("OPENPASTE_PANEL_SHOTS")
	if dir == "" {
		t.Skip("set OPENPASTE_PANEL_SHOTS to render the panel")
	}
	for _, mode := range []struct {
		name string
		dark bool
	}{{"light", false}, {"dark", true}} {
		h := newPanelHarness(t, 1440, 340)
		h.tester.SetDark(mode.dark)
		h.tester.Advance(900 * time.Millisecond)
		path := filepath.Join(dir, "panel-"+mode.name+".png")
		f, err := os.Create(path)
		if err != nil {
			t.Fatalf("create %s: %v", path, err)
		}
		if err := png.Encode(f, h.tester.Image()); err != nil {
			t.Fatalf("encode %s: %v", path, err)
		}
		f.Close()
		t.Logf("wrote %s", path)
	}
}

func pixelAt(t *testing.T, tester *mygoui.Tester, x, y float32) color.RGBA {
	t.Helper()
	img := tester.Image()
	if img == nil {
		t.Fatal("the tester rendered no image")
	}
	b := img.Bounds()
	px, py := int(x), int(y)
	if px < b.Min.X || py < b.Min.Y || px >= b.Max.X || py >= b.Max.Y {
		t.Fatalf("pixel (%.0f, %.0f) is outside the frame %v", x, y, b)
	}
	c := img.RGBAAt(px, py)
	return c
}

func relativeLuminance(c mygoui.Color) float64 {
	return 0.2126*srgbToLinear(float64(c.R)/255) +
		0.7152*srgbToLinear(float64(c.G)/255) +
		0.0722*srgbToLinear(float64(c.B)/255)
}
