package app

import (
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The playing page is one whole, as the album's own poster: the cover
// filling it, its proportions kept and its edges cropped to it, sharp at
// the left of a wide view and easing into its own blur at the right, whole
// where the window is not wide; the song's name, its singer and the line it
// sings at over the picture; the lyrics a click asks for, reading where
// there is room; the queue and the comments, drawers of the same picture;
// and the controls in one slim bar at the foot, which hides once the
// listener rests. The page keeps the window as it is: "全屏封面" is the
// page's, not the display's.

// npIdle is how long the playing page's tools wait for an act of the
// listener before they soften away: resting over the window hides them,
// as much as leaving it does.
const npIdle = 2750 * time.Millisecond

// npSink is how the song's name, its singer and the line sung at go down
// to the foot of the page once the bar hides, and back up as it returns.
var npSink = ui.Animation{Spring: ui.SpringOptions{Duration: 460 * time.Millisecond, Bounce: 0.06}}

// lyricLineFont is the light sans the line sung at uses, apart from the
// song's name and its singer above it.
func lyricLineFont() string {
	switch runtime.GOOS {
	case "windows":
		return "Microsoft YaHei UI Light"
	case "darwin":
		return "PingFang SC"
	default:
		return "Noto Sans CJK SC"
	}
}

// blendSource paints the cover over its own heavily blurred backdrop, matching
// the official NetEase Cloud Music player:
//   - The sharp square cover is shown in full (never cropped): flush-left on
//     landscape windows (width >= height), centered vertically on portrait
//     windows (height > width).
//   - The blurred extension aligns with the cover's own coordinate space and
//     stretches smoothly from its open edge(s) into a soft atmospheric wash,
//     avoiding any duplicate ghosting of the cover's center across the right
//     side of wide windows.
const blendSource = `package main

// A canvas draws in device pixels. Keep the original layout and sample
// positions even when the scaled window bounds fall between pixels.
var Poster vec3

func Fragment(dst vec4, pos vec2) vec4 {
	s := rectSize()
	if Poster.z > 0.0 {
		s = Poster.xy
		pos = pos / Poster.z
	}
	c0 := image0Size()
	c1 := image1Size()

	if s.x > s.y*1.02 {
		// Landscape: full square cover fitted to window height, flush left.
		side := s.y
		k0 := side / min(c0.x, c0.y)
		o0 := vec2(0.0, (side-c0.y*k0)*0.5)
		u := pos.x / side
		v := pos.y / side

		// Blur layer aligned to the same square cover, extending its right edge
		// smoothly across the remaining width into a soft atmospheric gradient.
		bu := clamp(u, 0.0, 0.92)
		if u > 0.65 {
			// Gently drift sample toward the right half's soft tone as x grows.
			ext := smoothstep(0.65, 1.35, u)
			bu = mix(min(u, 0.92), 0.82, ext)
		}
		bv := mix(clamp(v, 0.05, 0.95), 0.5, smoothstep(0.75, 1.6, u)*0.35)
		blur := image1Sample(vec2(bu*c1.x, bv*c1.y))

		if u >= 1.0 {
			return blur
		}
		sharp := image0Sample((pos - o0) / k0)
		t := smoothstep(0.42, 0.94, u)
		return mix(sharp, blur, t)
	}
	if s.y > s.x*1.02 {
		// Portrait: full square cover fitted to window width, centered vertically,
		// feathering softly at its top and bottom edges into their own tones.
		side := s.x
		top := (s.y - side) * 0.5
		u := clamp(pos.x/side, 0.02, 0.98)
		v := (pos.y - top) / side
		bv := clamp(v, 0.06, 0.94)
		// Soften horizontal detail in the top/bottom atmospheric bands.
		band := smoothstep(0.0, 0.25, max(-v, v-1.0))
		bu := mix(u, 0.5, band*0.5)
		blur := image1Sample(vec2(bu*c1.x, bv*c1.y))

		if v <= 0.0 || v >= 1.0 {
			return blur
		}
		k0 := side / min(c0.x, c0.y)
		o0 := vec2((side-c0.x*k0)*0.5, top+(side-c0.y*k0)*0.5)
		sharp := image0Sample((pos - o0) / k0)
		fadeTop := smoothstep(0.0, 0.14, v)
		fadeBot := smoothstep(0.0, 0.14, 1.0-v)
		return mix(blur, sharp, fadeTop*fadeBot)
	}
	// Near-square: full sharp cover filling the window.
	k0 := max(s.x/c0.x, s.y/c0.y)
	o0 := (s - c0*k0) * 0.5
	return image0Sample((pos - o0) / k0)
}
`

var blendShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(blendSource) })

// npLightThreshold is the perceived background luminance (0..1) above which
// Now Playing switches a region's ink from light to dark instead of laying a
// heavy black scrim over a bright cover.
const npLightThreshold = 0.62

// npBusySpread and npBusyContrast detect high-contrast artwork detail (such as
// text or logos near a corner) where an icon needs an adaptive pill backing.
const (
	npBusySpread   = 0.16
	npBusyContrast = 0.45
)

var (
	npDarkInk      = ui.RGB(20, 20, 24)
	npLightBadgeFg = ui.Hex("#9A6B16")
	npDarkBadgeFg  = ui.Hex("#F3D99B")
)

// npRegionSet holds the sampled tones for each UI zone at the current aspect ratio.
type npRegionSet struct {
	topLeft  regionTone
	topRight regionTone
	foot     regionTone
	lyrics   regionTone
}

// npTextColors holds foreground colors for titles, artists, and lyrics in one zone.
type npTextColors struct {
	title    ui.Color
	artist   ui.Color
	artistHi ui.Color
	lyric    ui.Color
	lyricSub ui.Color
	ink      ui.Color
}

// npChromeColors holds rest/hover/press colors for top-corner icon buttons.
type npChromeColors struct {
	restBg   ui.Color
	hoverBg  ui.Color
	pressBg  ui.Color
	restFg   ui.Color
	activeFg ui.Color
}

func npRegions(tone npCoverTone, w, h float32) npRegionSet {
	if !tone.valid {
		d := regionTone{luma: 0.12}
		return npRegionSet{topLeft: d, topRight: d, foot: d, lyrics: d}
	}
	if w > h*1.02 {
		// On landscape windows the top-right sits over the heavily blurred
		// atmospheric extension (never sharp busy artwork), so keep its window
		// controls frameless and adapt their ink purely by luminance.
		return npRegionSet{
			topLeft:  tone.topLeft,
			topRight: regionTone{luma: tone.topRight.luma},
			foot:     tone.foot,
			lyrics:   tone.rightMid,
		}
	}
	if h > w*1.02 {
		return npRegionSet{
			topLeft:  regionTone{luma: tone.topEdge.luma},
			topRight: regionTone{luma: tone.topEdge.luma},
			foot:     tone.footCenter,
			lyrics:   tone.footCenter,
		}
	}
	return npRegionSet{
		topLeft:  tone.topLeft,
		topRight: tone.topRight,
		foot:     tone.footCenter,
		lyrics:   tone.rightMid,
	}
}

func (a *app) npTopRightTone(w, h float32) regionTone {
	var tone npCoverTone
	if a.npArt != nil && !a.npArt.failed {
		tone = a.npArt.tone
	}
	return npRegions(tone, w, h).topRight
}

func npChromeStyle(rt regionTone) npChromeColors {
	lightBg := rt.luma >= npLightThreshold
	busy := rt.spread >= npBusySpread || rt.contrast >= npBusyContrast
	if lightBg {
		restBg := ui.Transparent
		hoverBg, pressBg := ui.RGBA(0, 0, 0, 0.08), ui.RGBA(0, 0, 0, 0.15)
		if busy {
			restBg = ui.RGBA(255, 255, 255, 0.78)
			hoverBg = ui.RGBA(255, 255, 255, 0.90)
			pressBg = ui.RGBA(255, 255, 255, 0.96)
		}
		return npChromeColors{
			restBg:   restBg,
			hoverBg:  hoverBg,
			pressBg:  pressBg,
			restFg:   npDarkInk.Alpha(0.82),
			activeFg: npDarkInk,
		}
	}
	restBg := ui.Transparent
	hoverBg, pressBg := white.Alpha(0.14), white.Alpha(0.22)
	if busy {
		restBg = ui.RGBA(0, 0, 0, 0.42)
		hoverBg = ui.RGBA(0, 0, 0, 0.56)
		pressBg = ui.RGBA(0, 0, 0, 0.66)
	}
	return npChromeColors{
		restBg:   restBg,
		hoverBg:  hoverBg,
		pressBg:  pressBg,
		restFg:   white.Alpha(0.86),
		activeFg: white,
	}
}

var npHover = ui.Animation{Duration: 110 * time.Millisecond}

func styleNPChrome(b ui.Element, st npChromeColors, danger bool) {
	restBg := b.AnimateColor("rest-bg", st.restBg, ui.Snappy)
	restFg := b.AnimateColor("rest-fg", st.restFg, ui.Snappy)
	hoverBg := b.AnimateColor("hover-bg", st.hoverBg, ui.Snappy)
	pressBg := b.AnimateColor("press-bg", st.pressBg, ui.Snappy)
	activeFg := b.AnimateColor("active-fg", st.activeFg, ui.Snappy)
	if danger {
		hoverBg, pressBg, activeFg = ui.RGBA(225, 58, 72, 0.85), ui.RGBA(205, 42, 56, 0.92), white
	}
	var hover, press float32
	if b.Pressed() {
		press = 1
	} else if b.Hovered() {
		hover = 1
	}
	hover = b.AnimateTo("hover", hover, npHover)
	press = b.AnimateTo("press", press, npHover)
	b.Background(restBg.Mix(hoverBg, hover).Mix(pressBg, press)).
		TextColor(restFg.Mix(activeFg, max(hover, press)))
}

func npTextStyle(tint ui.Color, rt regionTone) npTextColors {
	h, s, _ := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
	if rt.luma >= npLightThreshold {
		title := hsvColor(h, min(s, 0.42), 0.18)
		return npTextColors{
			title:    title,
			artist:   title.Alpha(0.74),
			artistHi: title,
			lyric:    npDarkInk.Alpha(0.92),
			lyricSub: npDarkInk.Alpha(0.68),
			ink:      npDarkInk,
		}
	}
	title := hsvColor(h, min(s, 0.30), 0.97)
	return npTextColors{
		title:    title,
		artist:   title.Alpha(0.82),
		artistHi: title.Mix(white, 0.2),
		lyric:    white.Alpha(0.96),
		lyricSub: white.Alpha(0.78),
		ink:      white,
	}
}

func animateTextColors(e ui.Element, key string, p npTextColors) npTextColors {
	return npTextColors{
		title:    e.AnimateColor(key+".title", p.title, ui.Snappy),
		artist:   e.AnimateColor(key+".artist", p.artist, ui.Snappy),
		artistHi: e.AnimateColor(key+".artistHi", p.artistHi, ui.Snappy),
		lyric:    e.AnimateColor(key+".lyric", p.lyric, ui.Snappy),
		lyricSub: e.AnimateColor(key+".lyricSub", p.lyricSub, ui.Snappy),
		ink:      e.AnimateColor(key+".ink", p.ink, ui.Snappy),
	}
}

func npScrimBase(tint ui.Color) ui.Color {
	h, s, _ := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
	return hsvColor(h, min(s*0.65, 0.42), 0.08)
}

func npSmoothScrimStops(base ui.Color, maxAlpha float32) []ui.GradientStop {
	const steps = 16
	stops := make([]ui.GradientStop, 0, steps+1)
	for i := range steps + 1 {
		u := float32(i) / steps
		stops = append(stops, ui.GradientStop{
			Color: base.Alpha(maxAlpha * u * u * (3 - 2*u)),
			At:    u,
		})
	}
	return stops
}

// immersive fills the playing page: the words over the cover, the lyrics
// and the drawers, and the bar at the foot. It is the same view in every
// pane; the panes only say what shows over the picture. The cover itself
// is npHero's, which the page's opening and closing moves.
func (a *app) immersive(c *ui.Context, body ui.Element, tr *netease.Track, tint, accent ui.Color, regions npRegionSet, w, h float32) {
	footStyle := npTextStyle(tint, regions.foot)
	footPal := animateTextColors(body, "foot", footStyle)
	scrimBase := npScrimBase(tint)
	scrim := body.AnimateColor("scrim-color", scrimBase, ui.Snappy)

	// Soften the darker parts of the cover where the controls sit.
	var topAlpha, footAlpha float32
	if l := regions.topRight.luma; l > 0.30 && l < npLightThreshold {
		topAlpha = 0.22
	}
	if regions.foot.luma < npLightThreshold {
		footAlpha = clampRange(0.24+regions.foot.luma*0.42, 0.24, 0.50)
	}
	if alpha := body.AnimateTo("top-scrim", topAlpha, ui.Snappy); alpha > 0 {
		ui.Box(c.Key("top-scrim")).Absolute().Top(0).Left(0).Right(0).Height(h * 0.12).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: scrim.Alpha(alpha), At: 0},
				{Color: scrim.Alpha(0), At: 1},
			}}, 0)
		})
	}
	if alpha := body.AnimateTo("foot-scrim", footAlpha, ui.Snappy); alpha > 0 {
		stops := npSmoothScrimStops(scrim, alpha)
		ui.Box(c.Key("foot-scrim")).Absolute().Left(0).Right(0).Bottom(0).Top(h * 0.52).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: stops}, 0)
		})
	}

	// The picture's click shows and hides the lyrics, over the band of
	// picture above the words: under the words and the bar that come
	// after it, which take the clicks of themselves. Resting, it hides the
	// pointer with the controls.
	b := ui.ButtonBase(c.Key("fc-cover")).Absolute().Top(topBar(c)).Left(0).Right(0).Bottom(h * 0.40).
		FocusRing(false).Label(coverOverlayLabel(a.npPane == paneLyrics))
	if !a.npAwake(c) {
		b.Cursor(ui.CursorNone)
	}
	if b.Clicked() {
		if a.npPane == paneLyrics {
			a.npPane = paneCover
		} else {
			a.npPane = paneLyrics
		}
	}

	// The song's name, its singer, and the line it sings at, over the
	// picture above the bar. Reading the lyrics, that line reads there,
	// and the single line steps aside.
	if a.npPane != paneLyrics {
		a.infoColumn(c, tr, footPal, w, h)
	}

	// The lyrics, reading where there is room; an episode's program or its
	// captions a drawer of the same picture. A song's queue and comments
	// are the panel the bar's [...] opens, over the picture.
	if a.npDrawer.open {
		if ui.ButtonBase(c.Key("dismiss-drawer")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Label("关闭更多面板").FocusRing(false).Clicked() {
			a.choosePane(paneCover)
		}
	}
	if a.npPane == paneLyrics {
		a.reading(c, tr, tint, regions.lyrics, w, h)
	} else if a.npPane == paneProgram || a.npPane == paneCaptions {
		a.drawer(c, tr, w, h)
	}

	// The bar at the foot, hiding once the listener rests, and the panel
	// its [...] opens over the picture, which is placed against the window.
	a.immBar(c, tr, footStyle.title, regions.foot, scrimBase, accent, w)
	if a.npPane == paneQueue || a.npPane == paneComments {
		a.npDrawerPanel(c, tr)
	}
}

// clampRange constrains v to [lo, hi].
func clampRange(v, lo, hi float32) float32 {
	return min(max(v, lo), hi)
}

// npEdgePad is the horizontal safe inset shared by Now Playing's top controls,
// bottom bar, and side panels.
func npEdgePad(w float32) float32 {
	return clampRange(w*0.024, 20, 32)
}

// npWideLyrics reports whether the window has enough width beside the full
// square cover on the left to show the lyrics column on the blurred right side.
func npWideLyrics(w, h float32) bool {
	return w >= 980 && w/h >= 1.25
}

// npInfoBottom is how far above the foot the words sit: over the bar,
// which the words keep their room from, or at the foot once the bar has
// gone to sleep.
func (a *app) npInfoBottom(c *ui.Context, h float32) float32 {
	if a.npAwake(c) {
		return playerBarHeight + clampRange(h*0.035, 20, 44)
	}
	return clampRange(h*0.045, 24, 54)
}

// infoColumn sets the song's name, its singer and the line it sings at,
// centered over the picture above the bar across every aspect ratio, matching
// the official client's layout. When a podcast drawer opens on the right of a
// wide window, it centers within the remaining space on the left.
func (a *app) infoColumn(c *ui.Context, tr *netease.Track, pal npTextColors, w, h float32) {
	edge := npEdgePad(w)
	name := clampRange(h*0.040, 24, 38)
	artist := clampRange(h*0.021, 14, 19)
	line := clampRange(h*0.026, 17, 24)
	gap := clampRange(h*0.018, 12, 18)
	bottom := a.npInfoBottom(c, h)

	left, right := edge, edge
	if w >= 1000 && (a.npPane == paneProgram || a.npPane == paneCaptions) {
		drawerW := min(420, max(360, w*0.3))
		right = drawerW + edge*2
	}
	avail := max(w-left-right, 240)
	width := min(avail, clampRange(w*0.66, 320, 760))
	lineWidth := min(avail, clampRange(w*0.62, 300, 680))

	col := ui.Column(c.Key("np-info")).Absolute().Left(left).Right(right).Bottom(bottom).
		AlignItems(ui.Center).Gap(6)
	col.Transition(ui.ElementTransition{
		Animation: &npSink,
		Position:  true,
		Enter:     &ui.Motion{Y: 10},
		Exit:      &ui.Motion{Y: 8},
	})
	col.Children(func() {
		if r := a.pl.Radio(); r != "" {
			a.radioChip(c, r, pal.ink)
		}
		ui.Text(c, tr.Name).FontSize(name).FontWeight(600).LetterSpacing(-0.3).MaxLines(2).LineHeight(1.22).
			Width(width).TextAlign(ui.Center).TextColor(pal.title)
		a.artistLinks(c, tr, pal.artist, pal.artistHi).FontSize(artist).SingleLine()
		a.nowLine(c, tr, pal, line, lineWidth, gap, ui.Center)
	})
}

// nowLine is the line of the lyrics the song sings at, under the song's
// name, or what an instrumental shows instead. It draws only on the
// cover's state, where the lyrics are not being read.
func (a *app) nowLine(c *ui.Context, tr *netease.Track, pal npTextColors, size, width, gap float32, align ui.Align) {
	if tr.ProgramID != 0 {
		return
	}
	pl := a.pl
	lines, loaded := pl.Lyrics()
	if len(lines) == 0 {
		// Still loading, it says nothing; none at NetEase, 纯音乐.
		if !loaded {
			return
		}
		ui.Text(c, "纯音乐，请欣赏").FontSize(size*0.75).TextColor(pal.lyricSub).SingleLine().
			Margin(gap, 0, 0, 0).TextAlign(align)
		return
	}
	pos := pl.Position()
	cur := lyrics.Index(lines, pos)
	if cur < 0 {
		// Before the song reaches its first line there is none to show; a
		// build once it does shows it. Indexing the lines as it was here
		// panicked on a song at its start.
		if pl.Playing() {
			c.After(lines[0].At - pos + 20*time.Millisecond)
		}
		return
	}
	line := lines[cur]
	ui.Column(c).Gap(3).Width(width).AlignItems(align).Margin(gap, 0, 0, 0).Children(func() {
		ui.Text(c, line.Text).Font(lyricLineFont()).FontSize(size).FontWeight(500).TextColor(pal.lyric).MaxLines(2).LineHeight(1.35).TextAlign(align)
		if line.Translation != "" && a.settings.CoverTranslation {
			ui.Text(c, line.Translation).Font(lyricLineFont()).FontSize(size * 0.64).FontWeight(400).TextColor(pal.lyricSub).MaxLines(1).TextAlign(align)
		}
	})
	// The cover shows the whole line in one color. Only the lyrics pane
	// lights the words as they are sung.
	if pl.Playing() && cur+1 < len(lines) {
		c.After(lines[cur+1].At - pos + 20*time.Millisecond)
	}
}

// coverOverlayLabel says what the picture's click does now.
func coverOverlayLabel(lyricsShown bool) string {
	if lyricsShown {
		return "隐藏歌词，回到封面"
	}
	return "显示歌词"
}

// reading shows the song's lyrics where there is room: over the blurred right
// half beside the full square cover on wide windows, or in a centered soft
// panel on square, portrait, and compact windows.
func (a *app) reading(c *ui.Context, tr *netease.Track, tint ui.Color, lyricsTone regionTone, w, h float32) {
	edge := npEdgePad(w)
	wide := npWideLyrics(w, h)
	panel := ui.Column(c.Key("reading"))
	var pal npTextColors
	if wide {
		pal = npTextStyle(tint, lyricsTone)
		// Place the lyrics column over the blurred area to the right of the
		// sharp cover's core (0..0.72*h) so the album art stays unobstructed.
		minLeft := max(h*0.76, w*0.50)
		avail := max(w-minLeft-edge, 360)
		colW := min(avail, 580)
		right := max(edge, (w-minLeft-colW)/2)
		panel.Absolute().Top(topBar(c) + 8).Bottom(playerBarHeight + 24).Right(right).Width(colW).
			Transition(ui.ElementTransition{
				Animation: &ui.Snappy,
				Colors:    true,
				Enter:     &ui.Motion{X: 20},
				Exit:      &ui.Motion{X: 16},
			})
	} else {
		// Compact panel has its own dark translucent backing, so text stays light.
		pal = npTextStyle(tint, regionTone{luma: 0.1})
		panelW := min(w-2*edge, 640)
		side := max(edge, (w-panelW)/2)
		panel.Absolute().Top(topBar(c) + 10).Bottom(playerBarHeight + 20).Left(side).Right(side)
		panel.Radius(radiusPanel).Background(ui.RGBA(14, 14, 16, 0.84)).Border(1, white.Alpha(0.1)).
			Shadow(0, 24, 60, -20, ui.RGBA(0, 0, 0, 0.5)).Padding(16, 20).
			TransformOrigin(0.5, 0.5).
			Transition(ui.ElementTransition{
				Animation: &ui.Snappy,
				Colors:    true,
				Enter:     &ui.Motion{Y: 14, Scale: 0.96},
				Exit:      &ui.Motion{Y: 10, Scale: 0.98},
			})
	}
	panel.AlignItems(ui.Stretch)
	pal = animateTextColors(panel, "lyrics", pal)
	panel.Children(func() {
		ui.Column(c.Key("reading-head")).Padding(0, 12, 10, 12).Gap(4).AlignItems(ui.Start).Children(func() {
			ui.Text(c, tr.Name).FontSize(clampRange(h*0.030, 20, 28)).FontWeight(600).LetterSpacing(-0.3).
				SingleLine().TextColor(pal.title)
			a.artistLinks(c, tr, pal.artist, pal.artistHi).FontSize(clampRange(h*0.018, 13, 16)).SingleLine()
		})
		a.lyricsPane(c, tr, pal, w, h)
	})
}

// drawer shows what aids the playing page: what a podcast is about, or its
// captions. One at a time, they cover the right of the view where there is
// room, and most of it where there is not, the bar at the foot kept beneath.
// A song's queue and comments are the [...] of the bar's, in drawerPanel.
func (a *app) drawer(c *ui.Context, tr *netease.Track, w, h float32) {
	wide := w >= 1000
	panel := ui.Column(c.Key("drawer"))
	if wide {
		panel.Absolute().Top(topBar(c)+6).Bottom(playerBarHeight+24).Right(28).Grow(0).Width(min(420, max(360, w*0.3))).
			TransformOrigin(1, 0.5).
			Transition(ui.ElementTransition{
				Animation: &ui.Snappy,
				Colors:    true,
				Enter:     &ui.Motion{X: 24, Scale: 0.98},
				Exit:      &ui.Motion{X: 18, Scale: 0.98},
			})
	} else {
		panel.Absolute().Top(topBar(c)+6).Bottom(playerBarHeight+24).Left(28).Right(28).
			TransformOrigin(0.5, 1).
			Transition(ui.ElementTransition{
				Animation: &ui.Snappy,
				Colors:    true,
				Enter:     &ui.Motion{Y: 16, Scale: 0.96},
				Exit:      &ui.Motion{Y: 12, Scale: 0.98},
			})
	}
	title := "节目简介"
	if a.npPane == paneCaptions {
		title = "字幕"
	}
	// Its corners, its shade and its head are the panel's of the [...] the
	// bar opens.
	panel.Radius(radiusPanel).Background(ui.RGBA(14, 14, 16, 0.88)).Border(1, white.Alpha(0.1)).
		Shadow(0, 30, 70, -20, ui.RGBA(0, 0, 0, 0.5)).
		Padding(12, 16).AlignItems(ui.Stretch).TextColor(white)
	panel.Children(func() {
		// The drawer's head: what it is, and the closing of it, which the
		// same of its entry, and the escape key, do also.
		ui.Row(c).Height(34).Padding(0, 4).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).FontSize(20).FontWeight(700).Grow(1).SingleLine()
			if iconButton(c.Key("close-drawer"), iconX, 16, white.Alpha(0.82), "收起").Clicked() {
				a.npPane = paneCover
			}
		})
		// Its body, which keeps its scroll of itself.
		ui.Box(c.Key(a.npPane)).Grow(1).AlignItems(ui.Stretch).Transition(paneMotion).Children(func() {
			switch a.npPane {
			case paneProgram:
				a.programPane(c, tr)
			default:
				a.captionsPane(c, tr, h)
			}
		})
	})
}

// immBar is the bar at the foot of the playing page: the progress, with
// the times it stands between, and the controls, what acts on the song at
// their left, the entries of the page, the quality, its volume and the
// rest at their right. It shows while the listener is at it, and softens
// away once they rest.
func (a *app) immBar(c *ui.Context, tr *netease.Track, title ui.Color, tone regionTone, scrimBase, accent ui.Color, w float32) {
	pl := a.pl
	awake := a.npAwake(c)
	if awake && !a.npBarPinned() {
		// Asleep again after the wait, a build turns the tools to their
		// hiding pose. A pinned bar would rearm this timer in the past.
		c.After(npIdle - c.Now().Sub(a.npActiveAt) + 10*time.Millisecond)
	}
	edge := npEdgePad(w)
	barBg, border, badge := scrimBase.Alpha(0.48), ui.Transparent, npDarkBadgeFg
	fg, fgSoft, dim, scrubTrack, scrubFill := white, white.Alpha(0.84), white.Alpha(0.64), accent.Alpha(0.22), accent
	if tone.luma >= npLightThreshold {
		barBg, border, badge = ui.RGBA(255, 255, 255, 0.72), ui.RGBA(0, 0, 0, 0.08), npLightBadgeFg
		fg, fgSoft, dim = npDarkInk, npDarkInk.Alpha(0.80), npDarkInk.Alpha(0.52)
		scrubTrack, scrubFill = npDarkInk.Alpha(0.14), title
	}
	bar := reveal(c, ui.Column(c.Key("fc-bar")).Absolute().Left(0).Right(0).Bottom(0).Height(playerBarHeight), awake)
	bar.Background(bar.AnimateColor("bg", barBg, ui.Snappy)).
		BorderWidth(1, 0, 0, 0).BorderColor(bar.AnimateColor("border", border, ui.Snappy))
	fg = bar.AnimateColor("fg", fg, ui.Snappy)
	fgSoft = bar.AnimateColor("soft", fgSoft, ui.Snappy)
	dim = bar.AnimateColor("dim", dim, ui.Snappy)
	badge = bar.AnimateColor("badge", badge, ui.Snappy)
	likeTint, _ := accentColors(a.settings.AccentColor, tone.luma < npLightThreshold)
	likeTint = bar.AnimateColor("like-accent", likeTint, ui.Snappy)
	scrubTrack = bar.AnimateColor("scrub-track", scrubTrack, ui.Snappy)
	scrubFill = bar.AnimateColor("cover-accent", scrubFill, ui.Snappy)
	bar.Children(func() {
		ui.Row(c).Height(playerBarHeight).Padding(8, edge, 0, edge).AlignItems(ui.Center).Gap(14).Children(func() {
			// What plays is named once, over the picture above: here are
			// only what acts on it, at the left, and the page's entries at
			// the right.
			ui.Row(c).Grow(1).Basis(0).MinWidth(120).Gap(8).AlignItems(ui.Center).Children(func() {
				if iconButton(c.Key("np-info-toggle"), iconDown, 18, fgSoft, "收起正在播放").Clicked() {
					a.nowPlaying = false
				}
				if tr.ID > 0 || tr.ProgramID != 0 {
					a.likeButton(c.Key("like"), tr, 20, fgSoft, likeTint)
				}
				qualityBadge(c, pl.Stream(), badge)
			})
			// The playing and the going, in the middle, where they stay
			// whatever the words beside them do.
			a.transport(c, fg, dim, fg, 24)
			// The playing page's entries at the right, aligned with the main
			// player bar's right cluster: collect (+), drawer (...), volume.
			ui.Row(c).Grow(1).Basis(0).MinWidth(120).Justify(ui.End).AlignItems(ui.Center).Gap(8).Children(func() {
				// An episode has its description and its captions for a
				// song's drawer.
				if tr.ProgramID != 0 {
					a.paneButton(c, paneProgram, iconInfo, "简介", true, fg, fgSoft)
					if a.captionsShown() {
						a.paneButton(c, paneCaptions, iconCaptions, "字幕", true, fg, fgSoft)
					}
				} else if tr.ID > 0 {
					a.collectButton(c, tr, fgSoft)
				} else if tr.ID < 0 {
					if iconButton(c.Key("collect"), iconCollect, 20, fgSoft, "添加到歌单").Clicked() {
						a.plAdding = playlistAdding{open: true, track: *tr}
					}
				}
				a.drawerButton(c, fg, fgSoft)
				a.volumeButton(c.Key("volume"), fgSoft)
			})
		})
		a.scrubber(c.Key("fc-scrub"), &a.coverScrub, scrubTrack, scrubFill, 16).
			Absolute().Left(0).Right(0).Top(-8)

	})
}

// npDrawerW is how wide the panel of the bar's [...] is, and npDrawerH how
// tall it may grow: as much of the page as reads without covering it all,
// over the middle of the window rather than over its right, as a menu of
// the system opens towards what it belongs to.
const (
	npDrawerW = 380
	npDrawerH = 400
	// drawerHead is how tall each of the panel's lists names itself, its
	// name's type and the room it keeps.
	drawerHead = 36
)

// npDrawer is the [...] of the bar's panel, as the popover it opens shows:
// open while it shows, which its entry toggles, and dismissed when a press
// falls outside it, or the escape key.
type npDrawer struct {
	open      bool
	queueList ui.ListState
	collapsed [2]bool
	position  ui.Point
	share     float32
}

// npDrawerPanel shows what aids a song's playing, in the panel the bar's
// [...] opens: the queue and the comments, one under the other, each as
// tall as the page gives it. It floats over the middle of the window,
// rather than at the button's end of the bar, as a menu rises from what it
// belongs to, and covers the picture until closed.
func (a *app) npDrawerPanel(c *ui.Context, tr *netease.Track) {
	d := &a.npDrawer
	w, h := c.Size()
	boxW, boxH := float32(npDrawerW), min(npDrawerH, max(h*0.62, 260))
	x, y := w/2-boxW/2, h-boxH-playerBarHeight-24
	if d.collapsed[0] && d.collapsed[1] {
		// Its two heads, the grip over them, the gap between, and its
		// padding.
		boxH = 12 + 2 + 2*drawerHead + 1 + 24
	}
	if d.share == 0 {
		d.share = 60
	}
	box := ui.Column(c.Key("np-drawer")).Width(boxW).Height(boxH).
		Absolute().Left(x).Top(y).
		Padding(12, 16).Gap(2).
		Radius(radiusPanel).Background(ui.RGBA(14, 14, 16, 0.88)).Border(1, white.Alpha(0.1)).
		Shadow(0, 30, 70, -20, ui.RGBA(0, 0, 0, 0.55)).TextColor(white).
		AlignItems(ui.Stretch).TransformOrigin(0.5, 1).Label("待播清单与评论")
	box.Draggable(&d.position, ui.DraggableOptions{Rigid: true, Bounds: &ui.Rect{
		X: 12 - x, Y: topBar(c) + 8 - y,
		W: max(0, w-boxW-24), H: max(0, h-boxH-topBar(c)-16),
	}})
	box.Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.94, Y: 12}, Exit: &ui.Motion{Scale: 0.96, Y: 6}})
	box.Children(func() {
		ui.Box(c).Height(12).Shrink(0).Center().Cursor(ui.CursorMove).Label("移动更多面板").Children(func() {
			ui.Box(c).Size(36, 3).Radius(radiusPill).Background(white.Alpha(0.25))
		})
		queue := func() {
			a.drawerList(c.Key("queue"), "待播清单", iconQueue, &d.collapsed[0], nil, func() { a.queuePane(c) })
		}
		comments := func() {
			a.drawerList(c.Key("comments"), "评论", iconComment, &d.collapsed[1], &a.tabCount, func() { a.commentsPane(c, tr) })
		}
		if !d.collapsed[0] && !d.collapsed[1] {
			ui.SplitVerticalPercent(c.Key("split"), &d.share, queue, comments).Grow(1).MinHeight(0)
		} else {
			ui.Column(c.Key("collapsed")).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
				queue()
				ui.Box(c).Height(1).Shrink(0).Background(white.Alpha(0.1))
				comments()
			})
		}
	})
	if box.OverlayShortcut(0, ui.KeyEscape) {
		a.npPane, d.open = paneCover, false
	}
}

// drawerList folds at its heading and gives its pane a bounded box to scroll in.
func (a *app) drawerList(c *ui.Context, title string, icon *ui.SVG, collapsed *bool, roll *rollState, body func()) {
	list := ui.Column(c).MinHeight(0).AlignItems(ui.Stretch)
	if *collapsed {
		list.Height(drawerHead).Shrink(0)
	} else {
		list.Grow(1).Fill()
	}
	list.Children(func() {
		head := ui.ButtonBase(c.Key("heading")).Height(drawerHead).Shrink(0).Padding(2, 8).Gap(7).
			AlignItems(ui.Center).TextColor(white.Alpha(0.82)).Radius(radiusRow).
			Role(ui.RoleDisclosure).Label(title).Expanded(!*collapsed)
		if head.Clicked() {
			*collapsed = !*collapsed
		}
		bg := ui.Transparent
		if head.Hovered() {
			bg = white.Alpha(0.08)
		}
		head.Background(head.AnimateColor("bg", bg, hoverFade))
		deg := float32(90)
		if *collapsed {
			deg = 0
		}
		rot := head.AnimateTo("chevron", deg, ui.Snappy)
		head.Children(func() {
			ui.Icon(c, icon).Size(18, 18)
			ui.Text(c, title).FontSize(20).FontWeight(700).Grow(1).SingleLine()
			if roll != nil {
				n := a.commentCount()
				text := ""
				if n > 0 {
					text = " " + count(n)
				}
				rollCount(c, roll, n, text, white.Alpha(0.82))
			}
			ui.Icon(c.Key("arrow"), iconForward).Size(18, 18).Rotate(rot)
		})
		if *collapsed {
			return
		}
		// Keep a bounded viewport so virtualized lists build only visible rows.
		ui.Column(c.Key("body")).Grow(1).MinHeight(0).Width(npDrawerW - 2*16 - 6).
			AlignItems(ui.Stretch).
			Transition(ui.ElementTransition{
				Animation: &ui.Snappy,
				Colors:    true,
				Enter:     &ui.Motion{Collapse: true},
				Exit:      &ui.Motion{Collapse: true},
			}).Children(body)
	})
}

// npAwake reports whether the listener acted on the playing page lately,
// whose tools show while it is awake: moving, clicking or scrolling wakes
// it, and so does dragging the progress, or the volume's popover.
func (a *app) npAwake(c *ui.Context) bool {
	return a.npBarPinned() || c.Now().Sub(a.npActiveAt) < npIdle
}

func (a *app) npBarPinned() bool {
	return a.npPane != paneCover || a.npDrawer.open || a.npScrub.active || a.coverScrub.active || a.volumeOpen
}
