package ui

import mygoui "github.com/egoist/mygo/ui"

var (
	searchIcon = mustSVG(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><circle cx="7" cy="7" r="4.3"/><path d="m10.3 10.3 3.2 3.2"/></svg>`)
	filterIcon = mustSVG(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><path d="M2 4.5h12M4.5 8h7M6.5 11.5h3"/></svg>`)
	plusIcon   = mustSVG(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="M8 3v10M3 8h10"/></svg>`)
	moreIcon   = mustSVG(`<svg viewBox="0 0 16 16" fill="currentColor"><circle cx="3.4" cy="8" r="1.15"/><circle cx="8" cy="8" r="1.15"/><circle cx="12.6" cy="8" r="1.15"/></svg>`)
	fileIcon   = mustSVG(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round" stroke-linecap="round"><path d="M14 2.5H7a1.5 1.5 0 0 0-1.5 1.5v16A1.5 1.5 0 0 0 7 21.5h10a1.5 1.5 0 0 0 1.5-1.5V7z"/><path d="M14 2.5V7h4.5"/></svg>`)
	folderIcon = mustSVG(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round" stroke-linecap="round"><path d="M2.6 6.4A1.4 1.4 0 0 1 4 5h5l2 2.4h7a1.4 1.4 0 0 1 1.4 1.4v9.8A1.4 1.4 0 0 1 18 20H4a1.4 1.4 0 0 1-1.4-1.4z"/></svg>`)
)

func mustSVG(src string) *mygoui.SVG {
	svg, err := mygoui.ParseSVG([]byte(src))
	if err != nil {
		panic(err)
	}
	return svg
}
