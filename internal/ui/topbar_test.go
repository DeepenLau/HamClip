package ui

import (
	"math"
	"testing"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
)

// The three capsules — search, tabs, buttons — sit as one centred group,
// and the search rests at its narrow width until it is used.
func TestTopBarCapsulesStayCentredAndTabsStayVisible(t *testing.T) {
	for _, width := range []int{900, 1280, 1512, 2560} {
		h := newShortcutHarness(true, app.DefaultSettings())
		h.state.Pinboards = append(h.state.Pinboards, domain.Pinboard{ID: "pb-design", Name: "Design", ColorHex: "#EF4444"})
		h.tester.SetSize(width, 340)
		h.tester.Frame()

		search, ok := h.tester.Find("Search clipboard history")
		if !ok {
			t.Fatalf("width %d: no search field", width)
		}
		filter, ok := h.tester.Find("Toggle filters")
		if !ok || filter.X < search.X+search.W || filter.X > search.X+search.W+24 {
			t.Fatalf("width %d: filter button %+v is not at the end of the search field %+v", width, filter, search)
		}

		// The capsule runs from the search icon to just past the toggle.
		capsuleLeft := search.X - 9 - 17 - 15
		capsuleRight := filter.X + filter.W + 14
		if w := capsuleRight - capsuleLeft; math.Abs(float64(w-searchRestWidth)) > 4 {
			t.Fatalf("width %d: resting search capsule = %.0f, want %.0f", width, w, searchRestWidth)
		}

		more, ok := h.tester.Find("More options")
		if !ok {
			t.Fatalf("width %d: no more-options button", width)
		}
		last, ok := h.tester.Find("Design")
		if !ok || last.X < capsuleRight || last.X+last.W > more.X {
			t.Fatalf("width %d: last pinboard %+v is hidden (search ends %.0f, more menu at %+v)", width, last, capsuleRight, more)
		}

		left, right := capsuleLeft, float32(width)-(more.X+more.W+4)
		if diff := right - left; diff < -14 || diff > 14 {
			t.Fatalf("width %d: the top bar group is not centred (left %.0f, right %.0f)", width, left, right)
		}
	}
}
