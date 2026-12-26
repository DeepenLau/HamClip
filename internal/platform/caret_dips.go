package platform

import "github.com/DeepenLau/HamClip/internal/domain"

type winDisplayPixels struct {
	Bounds domain.Rect
	DPI    int
}

// winPixelRectToDIP converts a physical-pixel Win32 rectangle to the DIP space
// used by mygo.Screen (each monitor anchored at its top-left scaled by the
// minimum DPI across monitors, then scaled by its own DPI).
func winPixelRectToDIP(r domain.Rect, displays []winDisplayPixels, fallbackDPI int) domain.Rect {
	if fallbackDPI <= 0 {
		fallbackDPI = 96
	}
	minDPI := fallbackDPI
	for i, d := range displays {
		dpi := d.DPI
		if dpi <= 0 {
			dpi = fallbackDPI
		}
		if i == 0 || dpi < minDPI {
			minDPI = dpi
		}
	}

	idx := nearestWinDisplay(r, displays)
	if idx < 0 {
		return domain.Rect{
			X:      winScaleRound(r.X, 96, minDPI),
			Y:      winScaleRound(r.Y, 96, minDPI),
			Width:  winScaleRound(r.Width, 96, minDPI),
			Height: winScaleRound(r.Height, 96, minDPI),
		}
	}

	d := displays[idx]
	dpi := d.DPI
	if dpi <= 0 {
		dpi = fallbackDPI
	}
	dipOriginX := winScaleRound(d.Bounds.X, 96, minDPI)
	dipOriginY := winScaleRound(d.Bounds.Y, 96, minDPI)
	return domain.Rect{
		X:      dipOriginX + winScaleRound(r.X-d.Bounds.X, 96, dpi),
		Y:      dipOriginY + winScaleRound(r.Y-d.Bounds.Y, 96, dpi),
		Width:  winScaleRound(r.Width, 96, dpi),
		Height: winScaleRound(r.Height, 96, dpi),
	}
}

func nearestWinDisplay(r domain.Rect, displays []winDisplayPixels) int {
	if len(displays) == 0 {
		return -1
	}
	cx := r.X + r.Width/2
	cy := r.Y + r.Height/2
	bestIdx := 0
	bestDist := int64(-1)
	for i, d := range displays {
		b := d.Bounds
		dx := 0
		if cx < b.X {
			dx = b.X - cx
		} else if cx > b.X+b.Width {
			dx = cx - (b.X + b.Width)
		}
		dy := 0
		if cy < b.Y {
			dy = b.Y - cy
		} else if cy > b.Y+b.Height {
			dy = cy - (b.Y + b.Height)
		}
		dist := int64(dx)*int64(dx) + int64(dy)*int64(dy)
		if bestDist < 0 || dist < bestDist {
			bestDist = dist
			bestIdx = i
		}
	}
	return bestIdx
}

func winScaleRound(v, num, den int) int {
	if den <= 0 {
		return v
	}
	n := 2*v*num + den
	d := 2 * den
	q := n / d
	if n%d != 0 && (n < 0) != (d < 0) {
		q--
	}
	return q
}
