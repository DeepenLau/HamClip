package platform

// menuTopToFit returns where the top of a menu goes so that it is shown
// whole, in coordinates that grow upwards: where asked if there is room
// below, else just high enough.
func menuTopToFit(top, height, screenBottom, screenTop float64) float64 {
	if top-height >= screenBottom {
		return top
	}
	return min(screenBottom+height, screenTop)
}
