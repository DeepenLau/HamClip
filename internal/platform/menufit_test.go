package platform

import "testing"

func TestMenuTopToFit(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		top, height, bottom, max float64
		want                     float64
	}{
		{"room below", 900, 300, 0, 1000, 900},
		{"near the bottom", 175, 300, 0, 1000, 300},
		{"screen below the main one", -600, 300, -708, 1852, -408},
		{"taller than the screen", 175, 1200, 0, 1000, 1000},
	} {
		if got := menuTopToFit(tc.top, tc.height, tc.bottom, tc.max); got != tc.want {
			t.Errorf("%s: top = %v, want %v", tc.name, got, tc.want)
		}
	}
}
