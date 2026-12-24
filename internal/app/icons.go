package app

import (
	"bytes"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/icon"
)

// Icons drawn on a 24-point grid in a Bauhaus geometric solid style:
// solid pictograms with crisp geometric negative-space cutouts, paired with
// harmonized 2-point rounded-cap geometric strokes for linear utility glyphs.

func strokeIcon(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}

func fillIcon(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor" fill-rule="evenodd">` + paths + `</svg>`))
}

func mixedIcon(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">` + paths + `</svg>`))
}

var (
	// Transport controls
	iconPlay  = fillIcon(`<path d="M7.5 4.8v14.4c0 .9 1 1.4 1.8.9l11.2-7.2c.7-.4.7-1.4 0-1.8L9.3 3.9c-.8-.5-1.8 0-1.8.9z"/>`)
	iconPause = fillIcon(`<rect x="5.5" y="4" width="4.75" height="16" rx="1.6"/><rect x="13.75" y="4" width="4.75" height="16" rx="1.6"/>`)
	iconNext  = fillIcon(`<path d="M3 5.7v12.6c0 .8.9 1.3 1.6.8l8.8-6.3c.6-.4.6-1.2 0-1.6L4.6 4.9C3.9 4.4 3 4.9 3 5.7z"/><path d="M11.6 5.7v12.6c0 .8.9 1.3 1.6.8l8.8-6.3c.6-.4.6-1.2 0-1.6l-8.8-6.3c-.7-.5-1.6 0-1.6.8z"/>`)
	iconPrev  = fillIcon(`<g transform="matrix(-1 0 0 1 24 0)"><path d="M3 5.7v12.6c0 .8.9 1.3 1.6.8l8.8-6.3c.6-.4.6-1.2 0-1.6L4.6 4.9C3.9 4.4 3 4.9 3 5.7z"/><path d="M11.6 5.7v12.6c0 .8.9 1.3 1.6.8l8.8-6.3c.6-.4.6-1.2 0-1.6l-8.8-6.3c-.7-.5-1.6 0-1.6.8z"/></g>`)

	iconShuffle = strokeIcon(`<path d="M3 17.5h1.8c1.3 0 2.5-.6 3.3-1.7l5.8-7.6c.8-1.1 2-1.7 3.3-1.7H21"/><path d="m17.5 3 3.5 3.5-3.5 3.5"/><path d="M3 6.5h1.8c1.4 0 2.7.7 3.4 1.9"/><path d="M21 17.5h-4.8c-1.3 0-2.5-.6-3.3-1.7l-.5-.7"/><path d="m17.5 14 3.5 3.5-3.5 3.5"/>`)
	iconRepeat  = strokeIcon(`<path d="m17 3 3.5 3.5L17 10"/><path d="M3.5 11v-1a3.5 3.5 0 0 1 3.5-3.5h13.5"/><path d="m7 21-3.5-3.5L7 14"/><path d="M20.5 13v1a3.5 3.5 0 0 1-3.5 3.5H3.5"/>`)
	iconRepeat1 = strokeIcon(`<path d="m17 3 3.5 3.5L17 10"/><path d="M3.5 11v-1a3.5 3.5 0 0 1 3.5-3.5h13.5"/><path d="m7 21-3.5-3.5L7 14"/><path d="M20.5 13v1a3.5 3.5 0 0 1-3.5 3.5H3.5"/><path d="M11.2 10.2 12.4 9.5v5"/>`)

	// Audio & volume (solid geometric speaker + clean arcs/X)
	iconVolume    = mixedIcon(`<path fill="currentColor" d="M11 4.8a1 1 0 0 0-1.6-.75L5.7 7.5H3.5A1.5 1.5 0 0 0 2 9v6a1.5 1.5 0 0 0 1.5 1.5h2.2l3.7 3.45A1 1 0 0 0 11 19.2V4.8z"/><path fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" d="M15.2 8.8a4.8 4.8 0 0 1 0 6.4"/><path fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" d="M18.6 6a8.8 8.8 0 0 1 0 12"/>`)
	iconVolumeLow = mixedIcon(`<path fill="currentColor" d="M11 4.8a1 1 0 0 0-1.6-.75L5.7 7.5H3.5A1.5 1.5 0 0 0 2 9v6a1.5 1.5 0 0 0 1.5 1.5h2.2l3.7 3.45A1 1 0 0 0 11 19.2V4.8z"/><path fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" d="M15.2 8.8a4.8 4.8 0 0 1 0 6.4"/>`)
	iconMute      = mixedIcon(`<path fill="currentColor" d="M11 4.8a1 1 0 0 0-1.6-.75L5.7 7.5H3.5A1.5 1.5 0 0 0 2 9v6a1.5 1.5 0 0 0 1.5 1.5h2.2l3.7 3.45A1 1 0 0 0 11 19.2V4.8z"/><path fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" d="m15.5 9.2 5.6 5.6m0-5.6-5.6 5.6"/>`)

	// Sidebar & discovery (Bauhaus geometric solids with crisp cutouts)
	iconSearch  = strokeIcon(`<circle cx="10.8" cy="10.8" r="6.8"/><path d="m20 20-4.1-4.1"/>`)
	iconHome    = fillIcon(`<path d="M11.1 3.3a1.5 1.5 0 0 1 1.8 0l7.5 5.8c.4.3.6.8.6 1.3V19a2 2 0 0 1-2 2h-4.5v-5.5a1 1 0 0 0-1-1h-3a1 1 0 0 0-1 1V21H5a2 2 0 0 1-2-2v-8.6c0-.5.2-1 .6-1.3l7.5-5.8z"/>`)
	iconDaily   = fillIcon(`<path d="M7.5 2.5a1 1 0 0 1 1 1V5h7V3.5a1 1 0 1 1 2 0V5H19a2.5 2.5 0 0 1 2.5 2.5V19A2.5 2.5 0 0 1 19 21.5H5A2.5 2.5 0 0 1 2.5 19V7.5A2.5 2.5 0 0 1 5 5h1.5V3.5a1 1 0 0 1 1-1zM4.5 9.5v2h15v-2h-15z"/>`)
	iconCharts  = fillIcon(`<rect x="3" y="11" width="4.5" height="10" rx="1.4"/><rect x="9.75" y="4" width="4.5" height="17" rx="1.4"/><rect x="16.5" y="8" width="4.5" height="13" rx="1.4"/>`)
	iconQueue   = mixedIcon(`<path fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" d="M3 6h10.5M3 12h9M3 18h6.5"/><circle fill="currentColor" cx="15.5" cy="17.2" r="3"/><path fill="currentColor" d="M16.5 17.2V6a1 1 0 0 1 1-1h3.2a1.1 1.1 0 0 1 0 2.2H18.5v10z"/>`)
	iconCollect = fillIcon(`<path d="M6.5 3.5h11a3 3 0 0 1 3 3v11a3 3 0 0 1-3 3h-11a3 3 0 0 1-3-3v-11a3 3 0 0 1 3-3zM11 8v3H8v2h3v3h2v-3h3v-2h-3V8h-2z"/>`)
	iconLyrics  = fillIcon(`<path d="M5 3.5h14a2.5 2.5 0 0 1 2.5 2.5v9.5A2.5 2.5 0 0 1 19 18H8.2l-4.5 3.4a.8.8 0 0 1-1.2-.65V6A2.5 2.5 0 0 1 5 3.5zM7.5 8.5v2h9v-2h-9zm0 4v2h6v-2h-6z"/>`)
	iconDown    = strokeIcon(`<path d="m6.5 9.5 5.5 5.5 5.5-5.5"/>`)
	iconBack    = strokeIcon(`<path d="m14.5 17.5-5.5-5.5 5.5-5.5"/>`)
	iconForward = strokeIcon(`<path d="m9.5 17.5 5.5-5.5-5.5-5.5"/>`)
	iconNote    = fillIcon(`<circle cx="7" cy="17.8" r="3.1"/><circle cx="17" cy="15.8" r="3.1"/><path d="M8 17.8V6.8Q8 5.7 9.08 5.48L19.02 3.5Q20.1 3.28 20.1 4.38V15.8H18V6.4L10.1 7.98V17.8Z"/>`)
	iconVideo   = fillIcon(`<path d="M5 4.5h14a3 3 0 0 1 3 3v9a3 3 0 0 1-3 3H5a3 3 0 0 1-3-3v-9a3 3 0 0 1 3-3zm5 4.3v6.4l5.6-3.2L10 8.8z"/>`)
	iconFolder  = fillIcon(`<path d="M4.5 5h4.3c.6 0 1.2.3 1.6.8l1.2 1.5c.3.4.8.7 1.3.7H19.5A2.5 2.5 0 0 1 22 10.5v7A2.5 2.5 0 0 1 19.5 20h-15A2.5 2.5 0 0 1 2 17.5v-10A2.5 2.5 0 0 1 4.5 5z"/>`)
	iconHeart     = strokeIcon(`<path d="M19 14c1.5-1.5 3-3.2 3-5.5A5.5 5.5 0 0 0 16.5 3c-1.8 0-3 .6-4.5 2.1C10.5 3.6 9.3 3 7.5 3A5.5 5.5 0 0 0 2 8.5c0 2.3 1.5 4 3 5.5l7 7z"/>`)
	iconHeartFill = fillIcon(`<path d="M19 14c1.5-1.5 3-3.2 3-5.5A5.5 5.5 0 0 0 16.5 3c-1.8 0-3 .6-4.5 2.1C10.5 3.6 9.3 3 7.5 3A5.5 5.5 0 0 0 2 8.5c0 2.3 1.5 4 3 5.5l7 7z"/>`)
	iconUser      = fillIcon(`<circle cx="12" cy="7.5" r="4"/><path d="M4 20.5a8 8 0 0 1 16 0 .5.5 0 0 1-.5.5h-15a.5.5 0 0 1-.5-.5z"/>`)
	iconPodcast   = mixedIcon(`<rect fill="currentColor" x="8.5" y="2.5" width="7" height="11.5" rx="3.5"/><path fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" d="M18.5 10.5v.5a6.5 6.5 0 0 1-13 0v-.5M12 17.5V21M8.5 21h7"/>`)
	iconHeadset   = mixedIcon(`<path fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" d="M4 13v-1a8 8 0 0 1 16 0v1"/><rect fill="currentColor" x="2.5" y="12.5" width="4.5" height="7.5" rx="2"/><rect fill="currentColor" x="17" y="12.5" width="4.5" height="7.5" rx="2"/>`)
)

var (
	// Radio, actions, window controls & utility glyphs
	iconRadio    = mixedIcon(`<circle fill="currentColor" cx="12" cy="12" r="2.2"/><path fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" d="M15.9 8.1a5.5 5.5 0 0 1 0 7.8M8.1 15.9a5.5 5.5 0 0 1 0-7.8M18.8 5.2a9.6 9.6 0 0 1 0 13.6M5.2 18.8a9.6 9.6 0 0 1 0-13.6"/>`)
	iconTrash    = fillIcon(`<path d="M9.5 2.5h5A1.5 1.5 0 0 1 16 4v2h3.5a1 1 0 1 1 0 2h-15a1 1 0 1 1 0-2H8V4a1.5 1.5 0 0 1 1.5-1.5zM9.6 4.1V6h4.8V4.1H9.6zM5.6 9.4h12.8l-.8 10.1a2 2 0 0 1-2 1.9H8.4a2 2 0 0 1-2-1.9l-.8-10.1zM9.4 12v6.2H11V12H9.4zM13 12v6.2h1.6V12H13z"/>`)
	iconThumb    = strokeIcon(`<path d="M7 10v11"/><path d="M15 5.88 14 10h5.6a2 2 0 0 1 1.93 2.54l-2.1 7.6A2 2 0 0 1 17.5 21.5H4a1.5 1.5 0 0 1-1.5-1.5v-8.5A1.5 1.5 0 0 1 4 10h2.8a2 2 0 0 0 1.8-1.1L12 2.5a3 3 0 0 1 3 3.38Z"/>`)
	iconComment  = fillIcon(`<path d="M12 3.2A8.8 8.8 0 0 1 20.8 12a8.8 8.8 0 0 1-8.8 8.8c-1.4 0-2.8-.35-4-.95L3.3 21.2a.7.7 0 0 1-.88-.88l1.35-4.7A8.75 8.75 0 0 1 3.2 12 8.8 8.8 0 0 1 12 3.2z"/>`)
	iconPlus     = strokeIcon(`<path d="M12 5v14M5 12h14"/>`)
	iconCheck    = strokeIcon(`<path d="m5 12.5 4.5 4.5L19 7"/>`)
	iconX        = strokeIcon(`<path d="M18 6 6 18M6 6l12 12"/>`)
	iconMin      = strokeIcon(`<path d="M5 12h14"/>`)
	iconMax      = strokeIcon(`<rect x="5" y="5" width="14" height="14" rx="2"/>`)
	iconRestore  = strokeIcon(`<rect x="8" y="8" width="11" height="11" rx="2"/><path d="M5 15V6.5A1.5 1.5 0 0 1 6.5 5H15"/>`)
	iconDownload = strokeIcon(`<path d="M12 4v11"/><path d="m7.5 10.5 4.5 4.5 4.5-4.5"/><path d="M5 20h14"/>`)
	iconMore     = fillIcon(`<circle cx="5" cy="12" r="2.1"/><circle cx="12" cy="12" r="2.1"/><circle cx="19" cy="12" r="2.1"/>`)
	iconCopy     = mixedIcon(`<rect fill="currentColor" x="8" y="8" width="13" height="13" rx="2.5"/><path fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" d="M5 15.5H4.5A1.5 1.5 0 0 1 3 14V4.5A1.5 1.5 0 0 1 4.5 3H14a1.5 1.5 0 0 1 1.5 1.5V5"/>`)
	iconLink     = strokeIcon(`<path d="M10 13a4.8 4.8 0 0 0 7.2.5l2.8-2.8a4.8 4.8 0 0 0-6.8-6.8l-1.6 1.6"/><path d="M14 11a4.8 4.8 0 0 0-7.2-.5L4 13.3a4.8 4.8 0 0 0 6.8 6.8l1.6-1.6"/>`)
	iconPencil   = fillIcon(`<path d="M15.18 5.42L16.95 3.66Q18.01 2.60 19.07 3.66L20.34 4.93Q21.40 5.99 20.34 7.05L18.58 8.82ZM13.56 7.05L16.95 10.44L9.60 17.80L4.89 19.74Q3.94 20.06 4.26 19.11L6.20 14.40Z"/>`)
	iconCover    = fillIcon(`<path d="M5.5 3.5h13a2 2 0 0 1 2 2v13a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2v-13a2 2 0 0 1 2-2zm10 4a1.75 1.75 0 1 0 0 3.5 1.75 1.75 0 0 0 0-3.5zM5.5 18.5h13l-3.8-4.5-2.3 2.5-3.4-4-3.5 6z"/>`)
	iconInfo     = fillIcon(`<path d="M12 2.5a9.5 9.5 0 1 1 0 19 9.5 9.5 0 0 1 0-19zm0 4.8a1.25 1.25 0 1 0 0 2.5 1.25 1.25 0 0 0 0-2.5zm-1.1 4.2v5.2h2.2v-5.2h-2.2z"/>`)
	iconCaptions = fillIcon(`<path d="M5 4.5h14a2.5 2.5 0 0 1 2.5 2.5v10a2.5 2.5 0 0 1-2.5 2.5H5A2.5 2.5 0 0 1 2.5 17V7A2.5 2.5 0 0 1 5 4.5zm1.5 6v2h5v-2h-5zm7 0v2h4v-2h-4zm-7 3.5v2h3.5v-2H6.5zm5 0v2h6v-2h-6z"/>`)
	iconFull     = strokeIcon(`<path d="M8 3.5H5.5a2 2 0 0 0-2 2V8M16 3.5h2.5a2 2 0 0 1 2 2V8M8 20.5H5.5a2 2 0 0 1-2-2V16M16 20.5h2.5a2 2 0 0 0 2-2V16"/>`)
)

// iconThumbFill is iconThumb filled, its cuff and hand apart as the outline draws them.
var iconThumbFill = fillIcon(`<path d="M4 10h2.1v11.5H4A1.5 1.5 0 0 1 2.5 20v-8.5A1.5 1.5 0 0 1 4 10z"/><path d="M7.9 9.68A2 2 0 0 0 8.6 8.9L12 2.5a3 3 0 0 1 3 3.38L14 10h5.6a2 2 0 0 1 1.93 2.54l-2.1 7.6A2 2 0 0 1 17.5 21.5H7.9V9.68z"/>`)

var (
	iconReload   = strokeIcon(`<path d="M20 7.5V12h-4.5"/><path d="M19.8 12a7.8 7.8 0 1 0-2.2 5.4"/>`)
	iconUpDown   = strokeIcon(`<path d="m7.5 15 4.5 4.5 4.5-4.5M7.5 9 12 4.5 16.5 9"/>`)
	iconSettings   = fillIcon(`<path d="M18.96 10.58L21.04 10.57Q21.59 10.57 21.59 11.12L21.59 12.88Q21.59 13.43 21.04 13.43L18.96 13.42A7.1 7.1 0 0 1 17.92 15.92L19.41 17.38Q19.80 17.77 19.41 18.16L18.16 19.41Q17.77 19.80 17.38 19.41L15.92 17.92A7.1 7.1 0 0 1 13.42 18.96L13.43 21.04Q13.43 21.59 12.88 21.59L11.12 21.59Q10.57 21.59 10.57 21.04L10.58 18.96A7.1 7.1 0 0 1 8.08 17.92L6.62 19.41Q6.23 19.80 5.84 19.41L4.59 18.16Q4.20 17.77 4.59 17.38L6.08 15.92A7.1 7.1 0 0 1 5.04 13.42L2.96 13.43Q2.41 13.43 2.41 12.88L2.41 11.12Q2.41 10.57 2.96 10.57L5.04 10.58A7.1 7.1 0 0 1 6.08 8.08L4.59 6.62Q4.20 6.23 4.59 5.84L5.84 4.59Q6.23 4.20 6.62 4.59L8.08 6.08A7.1 7.1 0 0 1 10.58 5.04L10.57 2.96Q10.57 2.41 11.12 2.41L12.88 2.41Q13.43 2.41 13.43 2.96L13.42 5.04A7.1 7.1 0 0 1 15.92 6.08L17.38 4.59Q17.77 4.20 18.16 4.59L19.41 5.84Q19.80 6.23 19.41 6.62L17.92 8.08A7.1 7.1 0 0 1 18.96 10.58ZM12 8.8a3.2 3.2 0 1 0 0 6.4a3.2 3.2 0 1 0 0 -6.4Z"/>`)
	iconAppearance = fillIcon(`<path d="M12 2.8A9.2 9.2 0 0 0 12 21.2h1.35a2.1 2.1 0 0 0 1.55-3.52 1.65 1.65 0 0 1 1.22-2.78h1.78A3.3 3.3 0 0 0 21.2 11.6 8.8 8.8 0 0 0 12 2.8ZM7.3 9.25a1.35 1.35 0 1 0 0 2.7a1.35 1.35 0 1 0 0-2.7ZM9.8 5.55a1.35 1.35 0 1 0 0 2.7a1.35 1.35 0 1 0 0-2.7ZM14.3 5.55a1.35 1.35 0 1 0 0 2.7a1.35 1.35 0 1 0 0-2.7ZM17.3 8.75a1.35 1.35 0 1 0 0 2.7a1.35 1.35 0 1 0 0-2.7Z"/>`)
	iconSignOut     = strokeIcon(`<path d="M9.5 20.5H5.5a2 2 0 0 1-2-2v-13a2 2 0 0 1 2-2h4"/><path d="m16 16.5 4.5-4.5L16 7.5"/><path d="M20.5 12H9.5"/>`)
	iconSparkle     = fillIcon(`<path d="M12 2.4c.5 3.9 2.7 6.1 6.6 6.6-3.9.5-6.1 2.7-6.6 6.6-.5-3.9-2.7-6.1-6.6-6.6 3.9-.5 6.1-2.7 6.6-6.6zm6.5 11.4c.3 2 1.3 3 3.3 3.3-2 .3-3 1.3-3.3 3.3-.3-2-1.3-3-3.3-3.3 2-.3 3-1.3 3.3-3.3zM5.6 14.5c.2 1.4.9 2.1 2.3 2.3-1.4.2-2.1.9-2.3 2.3-.2-1.4-.9-2.1-2.3-2.3 1.4-.2 2.1-.9 2.3-2.3z"/>`)
	iconStyleSwitch = strokeIcon(`<rect x="3.5" y="4" width="17" height="16" rx="2.8"/><path d="M10.5 4v16"/><path d="M10.5 12h10"/>`)
)

// The shared artwork has a fixed bundle color; the sidebar supplies its own tint.
var iconLogo = ui.MustParseSVG(bytes.ReplaceAll(icon.Note, []byte(`fill="#F3D99B"`), []byte(`fill="currentColor"`)))

// iconClassicLogo is the original record and tonearm.
var iconClassicLogo = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="2 2 20 20"><path fill="currentColor" d="M13.046 9.388a3.919 3.919 0 0 0-.66.19c-.809.312-1.447.991-1.666 1.775a2.269 2.269 0 0 0-.074.81c.048.546.333 1.05.764 1.35a1.483 1.483 0 0 0 2.01-.286c.406-.531.355-1.183.24-1.636-.098-.387-.22-.816-.345-1.249a64.76 64.76 0 0 1-.269-.954zm-.82 10.07c-3.984 0-7.224-3.24-7.224-7.223 0-.98.226-3.02 1.884-4.822A7.188 7.188 0 0 1 9.502 5.6a.792.792 0 1 1 .587 1.472 5.619 5.619 0 0 0-2.795 2.462 5.538 5.538 0 0 0-.707 2.7 5.645 5.645 0 0 0 5.638 5.638c1.844 0 3.627-.953 4.542-2.428 1.042-1.68.772-3.931-.627-5.238a3.299 3.299 0 0 0-1.437-.777c.172.589.334 1.18.494 1.772.284 1.12.1 2.181-.519 2.989-.39.51-.956.888-1.592 1.064a3.038 3.038 0 0 1-2.58-.44 3.45 3.45 0 0 1-1.44-2.514c-.04-.467.002-.93.128-1.376.35-1.256 1.356-2.339 2.622-2.826a5.5 5.5 0 0 1 .823-.246l-.134-.505c-.37-1.371.25-2.579 1.547-3.007.329-.109.68-.145 1.025-.105.792.09 1.476.592 1.709 1.023.258.507-.096 1.153-.706 1.153a.788.788 0 0 1-.54-.213c-.088-.08-.163-.174-.259-.247a.825.825 0 0 0-.632-.166.807.807 0 0 0-.634.551c-.056.191-.031.406.02.595.07.256.159.597.217.82 1.11.098 2.162.54 2.97 1.296 1.974 1.844 2.35 4.886.892 7.233-1.197 1.93-3.509 3.177-5.889 3.177z"/></svg>`))
