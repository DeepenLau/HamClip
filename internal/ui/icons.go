package ui

import mygoui "github.com/egoist/mygo/ui"

var (
	searchIcon           = mustSVG(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><circle cx="7" cy="7" r="4.3"/><path d="m10.3 10.3 3.2 3.2"/></svg>`)
	filterIcon           = mustSVG(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><path d="M2 4.5h12M4.5 8h7M6.5 11.5h3"/></svg>`)
	plusIcon             = mustSVG(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="M8 3v10M3 8h10"/></svg>`)
	moreIcon             = mustSVG(`<svg viewBox="0 0 16 16" fill="currentColor"><circle cx="3.4" cy="8" r="1.15"/><circle cx="8" cy="8" r="1.15"/><circle cx="12.6" cy="8" r="1.15"/></svg>`)
	layoutVerticalIcon   = mustSVG(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="2.5" y="2.2" width="11" height="4.6" rx="1.4"/><rect x="2.5" y="9.2" width="11" height="4.6" rx="1.4"/></svg>`)
	layoutHorizontalIcon = mustSVG(`<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="1.8" y="4.2" width="5" height="7.6" rx="1.4"/><rect x="9.2" y="4.2" width="5" height="7.6" rx="1.4"/></svg>`)
	lockIcon             = mustSVG(`<svg viewBox="0 0 16 16"><path d="M5.2 7V5.3a2.8 2.8 0 0 1 5.6 0V7" fill="none" stroke="currentColor" stroke-width="1.6"/><rect x="3.4" y="6.8" width="9.2" height="6.7" rx="1.9" fill="currentColor"/></svg>`)
	unlockIcon           = mustSVG(`<svg viewBox="0 0 16 16"><path d="M5.2 7V4.7a2.8 2.8 0 0 1 5.5-.7" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/><rect x="3.4" y="6.8" width="9.2" height="6.7" rx="1.9" fill="currentColor"/></svg>`)
	fileIcon             = mustSVG(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round" stroke-linecap="round"><path d="M14 2.5H7a1.5 1.5 0 0 0-1.5 1.5v16A1.5 1.5 0 0 0 7 21.5h10a1.5 1.5 0 0 0 1.5-1.5V7z"/><path d="M14 2.5V7h4.5"/></svg>`)
	folderIcon           = mustSVG(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round" stroke-linecap="round"><path d="M2.6 6.4A1.4 1.4 0 0 1 4 5h5l2 2.4h7a1.4 1.4 0 0 1 1.4 1.4v9.8A1.4 1.4 0 0 1 18 20H4a1.4 1.4 0 0 1-1.4-1.4z"/></svg>`)
)

func mustSVG(src string) *mygoui.SVG {
	svg, err := mygoui.ParseSVG([]byte(src))
	if err != nil {
		panic(err)
	}
	return svg
}

// The settings sidebar's icons.
var (
	slidersIcon   = mustSVG(`<svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h7M14.5 6H17M3 14h2.5M10 14h7"/><circle cx="12.2" cy="6" r="2.2"/><circle cx="7.8" cy="14" r="2.2"/></svg>`)
	layoutTabIcon = mustSVG(`<svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3.5" width="14" height="13" rx="2.5"/><path d="M9 3.5v13M9 10h8"/></svg>`)
	keyboardIcon  = mustSVG(`<svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="2.5" y="5" width="15" height="10.5" rx="2.6"/><path d="M6 8.6h.01M10 8.6h.01M14 8.6h.01M7 12h6"/></svg>`)
	shieldIcon    = mustSVG(`<svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M10 2.6 16 5v4.6c0 3.7-2.5 6.4-6 7.8-3.5-1.4-6-4.1-6-7.8V5z"/><path d="m7.4 9.9 1.9 1.9 3.4-3.6"/></svg>`)
	databaseIcon  = mustSVG(`<svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><ellipse cx="10" cy="5" rx="6" ry="2.4"/><path d="M4 5v10c0 1.3 2.7 2.4 6 2.4s6-1.1 6-2.4V5M4 10c0 1.3 2.7 2.4 6 2.4s6-1.1 6-2.4"/></svg>`)
	removeIcon    = mustSVG(`<svg viewBox="0 0 10 10" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="m2 2 6 6M8 2 2 8"/></svg>`)
	undoIcon      = mustSVG(`<svg viewBox="0 0 14 14" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 5.5h5.8a3.1 3.1 0 0 1 0 6.2H5M5 2.8 2.4 5.5 5 8.2"/></svg>`)
)

// The settings preview's pictures, all drawn for HamClip.
var (
	// previewWallpaper is a bay seen from a hill: sky, far capes, sea and a
	// wooded headland that keeps the text over it readable.
	previewWallpaper = mustSVG(`<svg viewBox="0 0 668 290">
<defs>
<linearGradient id="sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#7fb2e6"/><stop offset=".7" stop-color="#b4d4f0"/><stop offset="1" stop-color="#d6e6f3"/></linearGradient>
<linearGradient id="sea" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#3f8fcb"/><stop offset=".45" stop-color="#1f7fae"/><stop offset="1" stop-color="#1c8f94"/></linearGradient>
<linearGradient id="far" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#5b83a8"/><stop offset="1" stop-color="#48759a"/></linearGradient>
<linearGradient id="mid" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#3d6a78"/><stop offset="1" stop-color="#27525c"/></linearGradient>
<linearGradient id="near" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#2f5f55"/><stop offset="1" stop-color="#16413f"/></linearGradient>
<linearGradient id="shore" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stop-color="#5fc3bb"/><stop offset="1" stop-color="#5fc3bb" stop-opacity="0"/></linearGradient>
</defs>
<rect width="668" height="80" fill="url(#sky)"/>
<rect y="78" width="668" height="212" fill="url(#sea)"/>
<path d="M330 80c40-6 70-10 112-7 46 3 82 6 130 7z" fill="#8fb4d3"/>
<path d="M668 80v18c-58 2-104-1-150-4-32-2-62-5-88-8 46-7 86-15 128-14 40 1 78 5 110 8z" fill="url(#far)"/>
<path d="M0 60c42-4 78 0 122 10 52 12 96 20 150 27 44 6 84 8 116 16-52 13-96 13-148 21C160 146 84 168 0 174z" fill="url(#mid)"/>
<path d="M0 174c84-6 160-28 240-40 52-8 96-8 148-21 10 3 18 7 22 11-42 16-84 18-126 30C196 178 120 204 0 214z" fill="url(#shore)"/>
<path d="M0 104c44 6 80 22 112 48 32 26 62 66 86 138H0z" fill="url(#near)"/>
<path d="M0 104c44 6 80 22 112 48 9 7 18 15 26 25-44-22-88-33-138-34z" fill="#4d7f66" opacity=".55"/>
<g fill="none" stroke="#fff" stroke-linecap="round" stroke-width="1.2" opacity=".28"><path d="M440 128h46M512 142h70M456 164h34M560 176h54M404 196h60M520 214h38M610 134h30"/></g>
<path d="M548 118c6 4 16 4 22 0l-3 7h-16z" fill="#f4f8fb"/><path d="M558 116V98l11 17z" fill="#fff" opacity=".92"/>
</svg>`)
	previewCoast = mustSVG(`<svg viewBox="0 0 108 38">
<defs><linearGradient id="s" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#8fc0ea"/><stop offset="1" stop-color="#cfe3f2"/></linearGradient><linearGradient id="w" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#3a8fc4"/><stop offset="1" stop-color="#2aa09c"/></linearGradient></defs>
<rect width="108" height="14" fill="url(#s)"/><rect y="13" width="108" height="25" fill="url(#w)"/>
<path d="M0 8c18 0 30 5 46 9 10 3 18 4 24 7-14 4-30 5-42 9-10 3-18 4-28 5z" fill="#3a6f63"/>
<path d="M0 34c12-3 22-5 34-8 14-3 26-2 36-4 3 1 5 3 6 4-14 5-28 5-42 9-10 3-20 3-34 3z" fill="#f0dfb4"/>
<circle cx="88" cy="7" r="3.2" fill="#fff4cf"/></svg>`)
	previewPicture = mustSVG(`<svg viewBox="0 0 110 65">
<defs><linearGradient id="b" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#b9c8f2"/><stop offset="1" stop-color="#e7d3ea"/></linearGradient><linearGradient id="p" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stop-color="#e2725b"/><stop offset="1" stop-color="#b94c43"/></linearGradient></defs>
<rect width="110" height="65" fill="url(#b)"/><rect y="50" width="110" height="15" fill="#8d7aa8" opacity=".45"/>
<path d="M54 42C50 30 40 22 30 21c1 12 11 20 24 21zM56 42c2-14 11-25 24-29 1 15-9 27-24 29zM55 42c-5-11-4-23 2-32 7 10 6 22-2 32z" fill="#3f8a63"/>
<path d="M54 42c-3-9-3-19 1-29" stroke="#2d6b4b" fill="none" stroke-width="1"/>
<path d="M41 40h28l-4 18H45z" fill="url(#p)"/><rect x="39" y="37" width="32" height="6" rx="2" fill="#ef8a70"/></svg>`)
	// The menu bar icon, as in packaging/icon/tray-mono.svg.
	previewAppIcon = mustSVG(`<svg viewBox="0 0 32 32" fill="currentColor"><path fill-rule="evenodd" d="M7.6 2.6C9 2.6 10.1 3.3 10.7 4.3C12.3 3.5 14.1 3.1 16 3.1S19.7 3.5 21.3 4.3C21.9 3.3 23 2.6 24.4 2.6C26.5 2.6 28 4.2 28 6.2C28 7.5 27.3 8.6 26.3 9.2C27.2 11 27.8 13.2 28 15.6H4C4.2 13.2 4.8 11 5.7 9.2C4.7 8.6 4 7.5 4 6.2C4 4.2 5.5 2.6 7.6 2.6ZM10.5 8.7A2.5 2.5 0 1 0 10.5 13.7A2.5 2.5 0 1 0 10.5 8.7ZM21.5 8.7A2.5 2.5 0 1 0 21.5 13.7A2.5 2.5 0 1 0 21.5 8.7Z"/><rect x="1.5" y="17.6" width="13.4" height="11.4" rx="3.6"/><rect x="17.1" y="17.6" width="13.4" height="11.4" rx="3.6"/></svg>`)

	chatTile     = previewTile("#d8485f", `<path d="M4 4.6h8a1 1 0 0 1 1 1v4a1 1 0 0 1-1 1H8l-2.6 2v-2H4a1 1 0 0 1-1-1v-4a1 1 0 0 1 1-1z" fill="#fff"/>`)
	browserTile  = previewTile("#1b88e6", `<g fill="none" stroke="#fff" stroke-width="1.1"><circle cx="8" cy="8" r="4.6"/><path d="M3.4 8h9.2M8 3.4c3 2.8 3 6.4 0 9.2-3-2.8-3-6.4 0-9.2z"/></g>`)
	imagesTile   = previewTile("#4a6fe0", `<path d="M3 12l3.4-5 2.3 3.2L10.2 8.6 13 12z" fill="#fff"/><circle cx="11" cy="5.2" r="1.3" fill="#fff"/>`)
	colorTile    = previewTile("#7a56cf", `<path d="M8 3c2.2 2.6 3.5 4.3 3.5 6.100a3.5 3.5 0 0 1-7 0C4.5 7.3 5.8 5.6 8 3z" fill="#fff"/>`)
	notesTile    = previewTile("#d99a00", `<path d="M4 5h8M4 8h8M4 11h5" stroke="#fff" stroke-width="1.4" stroke-linecap="round"/>`)
	passwordTile = previewTile("#3c4654", `<circle cx="6" cy="8" r="2.3" fill="none" stroke="#fff" stroke-width="1.4"/><path d="M8.3 8H13v2M10.8 8v1.6" stroke="#fff" stroke-width="1.4" stroke-linecap="round" fill="none"/>`)
	toolTile     = previewTile("#5a6675", `<path d="M4.5 5.5 7 8l-2.5 2.500M8.5 11h3" stroke="#fff" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round" fill="none"/>`)
)

func previewTile(fill, glyph string) *mygoui.SVG {
	return mustSVG(`<svg viewBox="0 0 16 16"><rect width="16" height="16" rx="4" fill="` + fill + `"/>` + glyph + `</svg>`)
}
