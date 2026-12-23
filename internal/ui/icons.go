package ui

import mygoui "github.com/egoist/mygo/ui"

var (
	searchIcon = mustSVG(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><circle cx="7" cy="7" r="4.6"/><path d="M10.5 10.5 14 14"/></svg>`)
	filterIcon = mustSVG(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><path d="M2 4.5h12M4.5 8h7M6.5 11.5h3"/></svg>`)
)

func mustSVG(src string) *mygoui.SVG {
	svg, err := mygoui.ParseSVG([]byte(src))
	if err != nil {
		panic(err)
	}
	return svg
}
