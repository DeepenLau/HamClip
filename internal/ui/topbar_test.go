package ui

import (
	"testing"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
)

func TestTopBarSearchIsProminentAndTabsStayVisible(t *testing.T) {
	for _, width := range []int{1280, 1512, 2560} {
		h := newShortcutHarness(true, app.DefaultSettings())
		h.state.Pinboards = append(h.state.Pinboards, domain.Pinboard{ID: "pb-design", Name: "Design", ColorHex: "#EF4444"})
		h.tester.SetSize(width, 340)
		h.tester.Frame()

		search, ok := h.tester.Find("Search clipboard history")
		if !ok || search.W < 480 {
			t.Fatalf("width %d: search field = %+v, found %v", width, search, ok)
		}
		filter, ok := h.tester.Find("Toggle filters")
		if !ok || filter.X < search.X+search.W || filter.X > search.X+search.W+20 {
			t.Fatalf("width %d: filter button %+v is not at the end of the search field %+v", width, filter, search)
		}
		more, _ := h.tester.Find("More options")
		last, ok := h.tester.Find("Design")
		if !ok || last.X < filter.X+filter.W || last.X+last.W > more.X {
			t.Fatalf("width %d: last pinboard %+v is hidden (more menu at %+v)", width, last, more)
		}
		left, right := search.X, float32(width)-(last.X+last.W)
		if diff := right - left; diff < -90 || diff > 90 {
			t.Fatalf("width %d: search and tabs are not centred (left %.0f, right %.0f)", width, left, right)
		}
	}
}
