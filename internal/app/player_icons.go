package app

import "github.com/egoist/mygo/ui"

func mustPlayerIcon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">` + body + `</svg>`))
}

var (
	// YouTube-style crisp 24x24 vector player icons
	ytIconPlay = mustPlayerIcon(
		`<path d="M8 5.14v13.72L19 12 8 5.14z" fill="#fff"/>`,
	)
	ytIconPause = mustPlayerIcon(
		`<rect x="6" y="5" width="4" height="14" rx="1" fill="#fff"/><rect x="14" y="5" width="4" height="14" rx="1" fill="#fff"/>`,
	)
	ytIconPrev = mustPlayerIcon(
		`<rect x="5" y="6" width="2.4" height="12" rx="0.6" fill="#fff"/><path d="M18.5 6.3v11.4L9.4 12l9.1-5.7z" fill="#fff"/>`,
	)
	ytIconNext = mustPlayerIcon(
		`<path d="M5.5 6.3v11.4L14.6 12 5.5 6.3z" fill="#fff"/><rect x="16.6" y="6" width="2.4" height="12" rx="0.6" fill="#fff"/>`,
	)
	ytIconVolHigh = mustPlayerIcon(
		`<path d="M3 9.5v5h4l5 4.5V5L7 9.5H3z" fill="#fff"/>` +
			`<path d="M15.5 8.5a4.8 4.8 0 0 1 0 7" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round"/>` +
			`<path d="M18.3 5.7a8.6 8.6 0 0 1 0 12.6" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round"/>`,
	)
	ytIconVolLow = mustPlayerIcon(
		`<path d="M3 9.5v5h4l5 4.5V5L7 9.5H3z" fill="#fff"/>` +
			`<path d="M15.5 8.5a4.8 4.8 0 0 1 0 7" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round"/>`,
	)
	ytIconVolMute = mustPlayerIcon(
		`<path d="M3 9.5v5h4l5 4.5V5L7 9.5H3z" fill="#fff"/>` +
			`<path d="M15.5 9l5.5 6M21 9l-5.5 6" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round"/>`,
	)
	ytIconCC = mustPlayerIcon(
		`<rect x="2.5" y="4.5" width="19" height="15" rx="2.5" fill="none" stroke="#fff" stroke-width="1.9"/>` +
			`<path d="M10.4 10.2a2.1 2.1 0 1 0 0 3.6" fill="none" stroke="#fff" stroke-width="1.9" stroke-linecap="round"/>` +
			`<path d="M16.9 10.2a2.1 2.1 0 1 0 0 3.6" fill="none" stroke="#fff" stroke-width="1.9" stroke-linecap="round"/>`,
	)
	ytIconSettings = mustPlayerIcon(
		`<circle cx="12" cy="12" r="3.2" fill="none" stroke="#fff" stroke-width="2"/>` +
			`<path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09a1.65 1.65 0 0 0-1.08-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09a1.65 1.65 0 0 0 1.51-1.08 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.6.85 1 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z" fill="none" stroke="#fff" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>`,
	)
	ytIconCast = mustPlayerIcon(
		`<path d="M2 16.1A5 5 0 0 1 5.9 20M2 12.05A9 9 0 0 1 9.95 20M2 8V6a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-6" fill="none" stroke="#fff" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"/>` +
			`<circle cx="2.5" cy="19.5" r="1.2" fill="#fff"/>`,
	)
	ytIconEpisodes = mustPlayerIcon(
		`<path d="M4 6h16M4 11h11M4 16h9" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round"/>` +
			`<path d="M16.5 13.5v5l4-2.5-4-2.5z" fill="#fff"/>`,
	)
	ytIconFullscreen = mustPlayerIcon(
		`<path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5" fill="none" stroke="#fff" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>`,
	)
	ytIconExitFullscreen = mustPlayerIcon(
		`<path d="M9 4v5H4M15 4v5h5M9 20v-5H4M15 20v-5h5" fill="none" stroke="#fff" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>`,
	)
	ytIconBack = mustPlayerIcon(
		`<path d="M19 12H5M11.5 5.5 5 12l6.5 6.5" fill="none" stroke="#fff" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>`,
	)
	ytIconExternal = mustPlayerIcon(
		`<path d="M14 4h6v6M10 14 20 4M18 13v5a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h5" fill="none" stroke="#fff" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"/>`,
	)
	ytIconRewind = mustPlayerIcon(
		`<path d="M11 18 3.5 12 11 6v12zM20.5 18 13 12l7.5-6v12z" fill="#fff"/>`,
	)
	ytIconForward = mustPlayerIcon(
		`<path d="M13 18l7.5-6L13 6v12zM3.5 18l7.5-6-7.5-6v12z" fill="#fff"/>`,
	)
	ytIconChevronRight = mustPlayerIcon(
		`<path d="M9 6l6 6-6 6" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>`,
	)
	ytIconChevronLeft = mustPlayerIcon(
		`<path d="M15 6l-6 6 6 6" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>`,
	)
	ytIconCheck = mustPlayerIcon(
		`<path d="M5 12.5l4.5 4.5L19 7.5" fill="none" stroke="#fff" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>`,
	)
	ytIconPiP = mustPlayerIcon(
		`<rect x="2.5" y="4.5" width="19" height="15" rx="2" fill="none" stroke="#fff" stroke-width="1.9"/>` +
			`<rect x="11.5" y="11" width="7.5" height="6" rx="1" fill="#fff"/>`,
	)
	ytIconPiPExit = mustPlayerIcon(
		`<rect x="2.5" y="4.5" width="19" height="15" rx="2" fill="none" stroke="#fff" stroke-width="1.9"/>` +
			`<path d="M15 14 9.5 8.5M9.5 13V8.5H14" fill="none" stroke="#fff" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"/>`,
	)
	ytIconClose = mustPlayerIcon(
		`<path d="M6 6l12 12M18 6 6 18" fill="none" stroke="#fff" stroke-width="2.2" stroke-linecap="round"/>`,
	)
)

// allPlayerIcons returns every parsed SVG icon so tests can verify zero unsupported SVG features.
func allPlayerIcons() []*ui.SVG {
	return []*ui.SVG{
		ytIconPlay, ytIconPause, ytIconPrev, ytIconNext,
		ytIconVolHigh, ytIconVolLow, ytIconVolMute,
		ytIconCC, ytIconSettings, ytIconCast, ytIconEpisodes,
		ytIconFullscreen, ytIconExitFullscreen, ytIconBack,
		ytIconExternal, ytIconRewind, ytIconForward,
		ytIconChevronRight, ytIconChevronLeft, ytIconCheck,
		ytIconPiP, ytIconPiPExit, ytIconClose,
	}
}
