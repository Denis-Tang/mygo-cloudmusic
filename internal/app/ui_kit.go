package app

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// The corners of the app, one set of them: covers that fill a box and the
// cards they make, rows and the small tiles in them, the buttons over a
// card and the fields, the panels that float over a page and the dialogs,
// and the pills of a single line, round by their height. What is already
// round, as a photo or a knob, is its size's half.
const (
	radiusCover = 12 // a cover, and the card it heads
	radiusTile  = 8  // a small cover in a row, and its rows' mark
	radiusRow   = 10 // a row of a list, and the items of a menu
	radiusCard  = 18 // a card that holds a row of its own, a bar's panel
	radiusPanel = 22 // a drawer over the playing page, a dialog
	radiusField = 10 // the search field and the inputs of a dialog
	radiusPill  = 999
)

// hoverFade is how a row's background comes under the pointer, and goes
// once it leaves, as every row of a list does.
var hoverFade = ui.Animation{Duration: 120 * time.Millisecond}

// The renderer in scripts/gpu compares input bitmap versions itself.
// Stock MyGo needs a canvas to avoid repainting an unchanged image shader.
func tracksShaderImages(c *ui.Context) bool {
	renderer, ok := any(c).(interface{ TracksShaderImages() bool })
	return ok && renderer.TracksShaderImages()
}

// cacheAtSize allows a device-resolution canvas only at a repeated size.
// Ask for one more paint after resize: a quiet view may never rebuild,
// and MyGo may repaint only a sibling that asked for its own timer.
func cacheAtSize(p *ui.Painter, w, h, maxPixels int, stable bool) bool {
	if w <= 0 || h <= 0 || w > 8192 || h > 8192 || w*h > maxPixels {
		return false
	}
	if !stable {
		p.After(80 * time.Millisecond)
	}
	return stable
}

type dialogPartKey struct {
	key  any
	part string
}

var (
	dialogScrimMotion = ui.ElementTransition{
		Duration: 180 * time.Millisecond,
		Enter:    &ui.Motion{},
		Exit:     &ui.Motion{},
	}
	dialogPanelMotion = ui.ElementTransition{
		Animation: &ui.Snappy,
		Enter:     &ui.Motion{Scale: 0.94},
		Exit:      &ui.Motion{Scale: 0.96},
	}
	selectPopupMotion = ui.ElementTransition{
		Animation: &ui.Snappy,
		Enter:     &ui.Motion{Scale: 0.95},
		Exit:      &ui.Motion{Scale: 0.97},
	}
)

// appDialog shows a modal dialog over a dimmed scrim with bilateral enter
// and exit transitions. Both the scrim and the centering modal shell sit
// directly under the persistent overlay root so MyGo's ElementTransition
// runs both on open (parent existed before this frame) and on close (parent
// remains alive while exit ghosts animate).
func appDialog(c *ui.Context, key any, open *bool, scrim ui.Color, fn func(panel ui.Element)) {
	ui.Overlay(c, func() {
		if !*open {
			return
		}
		scrimBox := ui.Box(c.Key(dialogPartKey{key: key, part: "scrim"})).
			Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Background(scrim).
			Transition(dialogScrimMotion)
		if scrimBox.Clicked() {
			*open = false
		}
		shell := ui.Box(c.Key(dialogPartKey{key: key, part: "shell"})).
			Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Center().Modal().
			Transition(dialogPanelMotion)
		if shell.Clicked() || shell.OverlayShortcut(0, ui.KeyEscape) {
			*open = false
		}
		shell.Children(func() {
			panel := ui.Box(c).Role(ui.RoleDialog)
			_ = panel.Clicked() // swallow clicks inside the dialog panel
			panel.Children(func() { fn(panel) })
		})
	})
}

// softButton is a compact secondary button with eased hover/press feedback
// and a snappy press scale.
func softButton(c *ui.Context, label string) ui.Element {
	p := paletteFor(c.Theme())
	b := ui.ButtonBase(c).Height(34).PaddingX(14).Radius(radiusField).Center().TextColor(p.text)
	bg := p.hover.Over(p.bg)
	switch {
	case b.Pressed():
		bg = p.press.Over(p.bg)
	case b.Hovered():
		bg = p.press.Alpha(0.75).Over(p.bg)
	}
	b.Background(b.AnimateColor("bg", bg, hoverFade)).Border(1, p.hairline)
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.96
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() {
		ui.Text(c, label).FontSize(14).FontWeight(500).SingleLine()
	})
	return b
}

// accentButton is a compact primary action button in the accent color, with
// eased hover tint and a snappy press scale.
func accentButton(c *ui.Context, label string) ui.Element {
	p := paletteFor(c.Theme())
	b := ui.ButtonBase(c).Height(34).PaddingX(16).Radius(radiusField).Center().TextColor(p.onAccent)
	bg := p.accent
	switch {
	case b.Pressed():
		bg = p.accent.Mix(ui.RGB(0, 0, 0), 0.1)
	case b.Hovered():
		bg = p.accent.Mix(ui.RGB(255, 255, 255), 0.12)
	}
	b.Background(b.AnimateColor("bg", bg, hoverFade))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.96
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() {
		ui.Text(c, label).FontSize(14).FontWeight(600).SingleLine()
	})
	return b
}

// selectField is a dropdown built on SelectBase with eased trigger hover/press
// feedback, a rotating chevron, eased option highlights, and a bilateral
// snappy scale+fade popup transition.
func selectField(c *ui.Context, selected *string, options []string) ui.Element {
	t := c.Theme()
	p := paletteFor(t)
	pop := popoverColors(t.Dark)
	sel := ui.SelectBase(c, selected)
	b := sel.Trigger
	b.Height(36).PaddingX(12).Gap(8).Radius(radiusField).Justify(ui.SpaceBetween).AlignItems(ui.Center).TextColor(p.text)
	bg := p.hover.Over(p.bg)
	edge := p.hairline
	switch {
	case b.Pressed():
		bg = p.press.Over(p.bg)
		edge = p.faint.Alpha(0.35)
	case b.Hovered() || sel.Open():
		bg = p.press.Alpha(0.75).Over(p.bg)
		edge = p.faint.Alpha(0.28)
	}
	b.Background(b.AnimateColor("bg", bg, hoverFade)).Border(1, b.AnimateColor("edge", edge, hoverFade))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.98
	}
	b.AnimatePose(pose, ui.Snappy)
	rotTo := float32(0)
	if sel.Open() {
		rotTo = 180
	}
	rot := b.AnimateTo("chev", rotTo, ui.Snappy)
	b.Children(func() {
		ui.Text(c, *selected).FontSize(14).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		ui.Icon(c, iconDown).Size(14, 14).TextColor(p.muted).Shrink(0).Rotate(rot)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Margin(4, 0, 0, 0).Padding(4).Radius(radiusRow+2).
			Background(pop.fill).Border(0.5, pop.edge).
			Shadow(0, 8, 24, -4, ui.RGBA(0, 0, 0, 0.22)).
			TransformOrigin(0.5, 0).
			Transition(selectPopupMotion)
		ui.Scroll(c).MaxHeight(260).Gap(2).Children(func() {
			for _, opt := range options {
				item := sel.Item(opt).Height(34).PaddingX(10).Gap(8).Radius(radiusRow - 2).AlignItems(ui.Center)
				ib := ui.Transparent
				fg := p.text
				switch {
				case item.Highlighted():
					ib = p.accent
					fg = p.onAccent
				case opt == *selected:
					ib = p.hover
				}
				item.Background(item.AnimateColor("bg", ib, hoverFade))
				item.Children(func() {
					txt := ui.Text(c, opt).FontSize(14).SingleLine().Grow(1).Shrink(1).MinWidth(0)
					txt.TextColor(txt.AnimateColor("fg", fg, hoverFade))
					if opt == *selected {
						chk := ui.Icon(c, iconCheck).Size(14, 14).Shrink(0)
						chk.TextColor(chk.AnimateColor("fg", fg, hoverFade))
					}
				})
			}
		})
	})
	return b
}

// checkboxRow is a checkbox built on CheckboxBase with eased fill/border
// colors, a spring-scaled checkmark, and tactile press feedback.
func checkboxRow(c *ui.Context, checked *bool, label string) ui.Element {
	p := paletteFor(c.Theme())
	row := ui.CheckboxBase(c, checked).Gap(8).AlignItems(ui.Center).FocusRing(false)
	on := *checked
	row.Children(func() {
		box := ui.Box(c).Size(18, 18).Radius(5).Shrink(0).Center()
		fill, edge := p.bg, p.faint.Alpha(0.55)
		switch {
		case on:
			fill, edge = p.accent, p.accent
		case row.Hovered():
			fill, edge = p.hover.Over(p.bg), p.accent.Alpha(0.75)
		}
		box.Background(box.AnimateColor("bg", fill, hoverFade)).
			Border(1.5, box.AnimateColor("edge", edge, hoverFade))
		pose := ui.Pose{}
		if row.Pressed() {
			pose.Scale = 0.90
		}
		box.AnimatePose(pose, ui.Snappy)
		markTo := float32(0)
		if on {
			markTo = 1
		}
		mark := box.AnimateTo("mark", markTo, ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0.25}})
		ink := p.onAccent
		focus := row.FocusVisible()
		box.DrawOver(func(pt *ui.Painter, r ui.Rect) {
			if mark > 0.01 {
				s := 0.55 + 0.45*mark
				cx, cy := r.X+r.W/2, r.Y+r.H/2
				ptAt := func(fx, fy float32) (float32, float32) {
					return cx + (fx-0.5)*r.W*s, cy + (fy-0.5)*r.H*s
				}
				x1, y1 := ptAt(0.22, 0.52)
				x2, y2 := ptAt(0.42, 0.71)
				x3, y3 := ptAt(0.78, 0.31)
				var path ui.Path
				path.MoveTo(x1, y1).LineTo(x2, y2).LineTo(x3, y3)
				pt.StrokePath(&path, 1.8, ink.Alpha(clamp01(mark)))
			}
			if focus {
				pt.FocusRing(r, [4]float32{5, 5, 5, 5})
			}
		})
		if label != "" {
			ui.Text(c, label).FontSize(15).TextColor(p.text)
		}
	})
	return row
}

// palette holds the app's colors, for the light and the dark appearance.
type palette struct {
	dark      bool
	bg        ui.Color // the content's background
	sidebar   ui.Color // under the sidebar where no material shows
	text      ui.Color
	muted     ui.Color
	faint     ui.Color
	hairline  ui.Color
	hover     ui.Color
	press     ui.Color
	accent    ui.Color
	onAccent  ui.Color
	ink       ui.Color // on a white button, in either appearance
	cardShade ui.Color
}

func paletteFor(t *ui.Theme) palette {
	if t.Dark {
		return palette{
			dark:      true,
			bg:        ui.Hex("#141416"),
			sidebar:   ui.Hex("#1c1c1f"),
			text:      ui.Hex("#ffffff"),
			muted:     ui.Hex("#d1d1d3"),
			faint:     ui.Hex("#a3a3a3"),
			hairline:  ui.RGBA(255, 255, 255, 0.07),
			hover:     ui.RGBA(255, 255, 255, 0.06),
			press:     ui.RGBA(255, 255, 255, 0.1),
			accent:    ui.Oklch(0.66, 0.2, 22),
			onAccent:  ui.Hex("#ffffff"),
			ink:       ui.Hex("#1d1d1f"),
			cardShade: ui.RGBA(0, 0, 0, 0.45),
		}
	}
	return palette{
		bg:        ui.Hex("#ffffff"),
		sidebar:   ui.Hex("#f4f4f6"),
		text:      ui.Hex("#283248"),
		muted:     ui.Hex("#515769"),
		faint:     ui.Hex("#7b808e"),
		hairline:  ui.RGBA(0, 0, 0, 0.07),
		hover:     ui.RGBA(0, 0, 0, 0.04),
		press:     ui.RGBA(0, 0, 0, 0.08),
		accent:    ui.Oklch(0.6, 0.21, 24),
		onAccent:  ui.Hex("#ffffff"),
		ink:       ui.Hex("#1d1d1f"),
		cardShade: ui.RGBA(0, 0, 0, 0.16),
	}
}

// statusToast keeps brief feedback above the player, in the page's colors.
func (a *app) statusToast(c *ui.Context) {
	p := a.collectPalette()
	pop := popoverColors(p.dark)
	left := a.sidebarWidth()
	if a.npOpen || a.reportOpen {
		left = 0
	}
	w, _ := c.Size()
	ui.ToastViewportBase(c, func(viewport ui.Element, toasts []ui.Toast) {
		viewport.Left(left).Bottom(playerBarHeight + 16).AlignItems(ui.Center)
		for _, t := range toasts {
			parts := ui.ToastBase(c, t)
			parts.Root.Row().AlignItems(ui.Center).Gap(8).Padding(10, 16).MaxWidth(w-left-32).
				Radius(radiusPill).Background(pop.fill).Border(1, pop.edge).TextColor(p.text).
				Shadow(0, 4, 16, -4, p.cardShade).
				Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Y: 6}, Exit: &ui.Motion{Y: 4}}).
				Children(func() {
					ui.Text(c, t.Title).FontSize(14).MaxLines(2)
				})
		}
	})
}

// iconButton is a borderless button showing an icon, which a soft circle
// marks under the pointer and which gives a little as it is pressed.
func iconButton(c *ui.Context, icon *ui.SVG, size float32, color ui.Color, label string) ui.Element {
	b := roundButton(c, size, color, label)
	b.Children(func() { ui.Icon(c, icon).Size(size, size) })
	return b
}

// playButton is the icon button that plays and pauses, its icon turning
// from one into the other.
func playButton(c *ui.Context, playing bool, size float32, color ui.Color) ui.Element {
	b := roundButton(c, size, color, "播放/暂停")
	b.Children(func() { playPause(c, b, playing, size) })
	return b
}

// playPause draws the icon of b, a button that plays and pauses: as it
// goes from one to the other, the icon going shrinks and fades as the one
// coming grows in, with a little spring.
func playPause(c *ui.Context, b ui.Element, playing bool, size float32) {
	to := float32(0)
	if playing {
		to = 1
	}
	v := b.AnimateTo("playing", to, ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.3}})
	ui.Box(c).Size(size, size).Children(func() {
		for _, icon := range []struct {
			svg   *ui.SVG
			shown float32
		}{{iconPlay, 1 - v}, {iconPause, v}} {
			if icon.shown <= 0.01 {
				continue
			}
			s := 0.4 + 0.6*icon.shown
			ui.Icon(c, icon.svg).Absolute().Top(0).Left(0).Size(size, size).Scale(s, s).Opacity(min(icon.shown, 1))
		}
	})
}

// clamp01 is v held in 0 to 1.
func clamp01(v float32) float32 { return max(0, min(v, 1)) }

// roundButton is the button of iconButton, without its icon.
func roundButton(c *ui.Context, size float32, color ui.Color, label string) ui.Element {
	b := ui.ButtonBase(c).Size(size+16, size+16).Center().Radius(radiusPill).Label(label).TextColor(color)
	bg := ui.Transparent
	if b.Hovered() {
		bg = ui.RGBA(128, 128, 128, 0.14)
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.88
	}
	b.AnimatePose(pose, ui.Snappy)
	return b
}

// pillButton is a rounded button with an icon and a label.
func pillButton(c *ui.Context, icon *ui.SVG, label string, bg, fg ui.Color) ui.Element {
	b := ui.ButtonBase(c).Height(40).PaddingX(18).Gap(8).Radius(radiusPill).AlignItems(ui.Center).TextColor(fg)
	fill := bg
	if b.Hovered() {
		fill = bg.Mix(ui.RGB(255, 255, 255), 0.12)
	}
	b.Background(b.AnimateColor("bg", fill, ui.Animation{Duration: 120 * time.Millisecond}))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.96
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(18, 18)
		}
		ui.Text(c, label).FontSize(17).FontWeight(600).SingleLine()
	})
	return b
}

// cover shows an artwork, or a placeholder of the same size while it loads.
func (a *app) cover(c *ui.Context, url string, px int, size, radius float32) ui.Element {
	p := a.pal
	box := ui.Box(c).Size(size, size).Radius(radius).Center()
	bmp := bitmap(a.art.get(netease.Sized(url, px), false))
	in := artIn(box, bmp)
	if in < 1 {
		box.Background(p.hover)
	}
	box.Children(func() {
		if in < 1 {
			ui.Icon(c, iconNote).Size(size*0.3, size*0.3).TextColor(p.muted).Opacity(1 - in)
		}
		artImage(c, bmp, radius, in)
	})
	return box
}

// bitmap returns the cover of art, nil while it loads.
func bitmap(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.bmp
}

// backdrop returns the blurred cover of art, nil while it loads.
func backdrop(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.backdrop
}

// artFade is how an artwork fades in over its placeholder.
var artFade = ui.Animation{Duration: 320 * time.Millisecond}

// artIn returns how far bmp has faded in on el, the element that shows it
// or its placeholder: over a moment once it loads while el shows, and at
// once if it was ready as el first showed.
func artIn(el ui.Element, bmp *ui.Bitmap) float32 {
	if bmp == nil {
		return el.Jump("art", 0)
	}
	return el.AnimateTo("art", 1, artFade)
}

// artImage fills its parent with bmp, its corners rounded by radius, as
// far faded in as in.
func artImage(c *ui.Context, bmp *ui.Bitmap, radius, in float32) {
	if bmp == nil || in <= 0 {
		return
	}
	img := ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Radius(radius)
	if in < 1 {
		img.Opacity(in)
	}
}

// clock formats a duration as minutes and seconds.
func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// plays formats a play count as people in China read it.
func plays(n float64) string {
	switch {
	case n >= 1e8:
		return fmt.Sprintf("%.1f亿", n/1e8)
	case n >= 1e4:
		return fmt.Sprintf("%.0f万", n/1e4)
	default:
		return fmt.Sprintf("%.0f", n)
	}
}

// greeting returns what to say at this hour.
func greeting(now time.Time) string {
	switch h := now.Hour(); {
	case h < 5:
		return "夜深了"
	case h < 11:
		return "早上好"
	case h < 13:
		return "中午好"
	case h < 18:
		return "下午好"
	default:
		return "晚上好"
	}
}

// bars draws n bars of an equalizer in r, from the levels of what plays,
// smoothed in st between frames; idle bars rest low.
type barState struct {
	h    [player.Bands]float32
	last time.Time
}

func (st *barState) step(now time.Time, target [player.Bands]float32, live bool) {
	dt := float32(now.Sub(st.last).Seconds())
	if st.last.IsZero() || dt > 0.2 {
		dt = 0.016
	}
	st.last = now
	for i := range st.h {
		tg := target[i]
		if !live {
			tg = 0
		}
		k := float32(18) // rises fast
		if tg < st.h[i] {
			k = 6 // falls slowly
		}
		st.h[i] += (tg - st.h[i]) * min(1, k*dt)
	}
}

// group returns the mean of bands [from, to).
func (st *barState) group(from, to int) float32 {
	var s float32
	for i := from; i < to; i++ {
		s += st.h[i]
	}
	return s / float32(to-from)
}

func drawBars(p *ui.Painter, r ui.Rect, st *barState, n int, color ui.Color, minH float32) {
	gap := r.W / float32(n) * 0.38
	w := (r.W - gap*float32(n-1)) / float32(n)
	per := player.Bands / n
	for i := range n {
		// Shape the response: low bands are loud already.
		v := st.group(i*per, (i+1)*per)
		v = v * v * 1.15
		h := max(minH, min(r.H, r.H*v))
		x := r.X + float32(i)*(w+gap)
		p.Fill(ui.Rect{X: x, Y: r.Y + (r.H-h)/2, W: w, H: h}, color, w/2)
	}
}

// segmented is a segmented control as AppKit draws one: segments of one
// width in a small gray track, the one chosen raised on a capsule that
// slides to the next as it changes. It reports whether the user chose
// another.
func segmented(c *ui.Context, selected *int, labels ...string) bool {
	return segmentedIn(c, selected, 36, 16, labels, nil, false)
}

// segmentedWide is segmented across the width its parent gives it: the
// segments share that width equally, and the capsule is a segment wide. It
// is for a bar that heads a page, where nothing else shares the row.
func segmentedWide(c *ui.Context, selected *int, labels ...string) bool {
	return segmentedIn(c, selected, 36, 16, labels, nil, true)
}

// paneMotion brings in what a tab of a page shows as the tab changes: the
// pane fades and rises a little under its tabs, so that a switch reads as
// one motion with the capsule above it, not a snap.
var paneMotion = ui.ElementTransition{
	Colors:   true,
	Enter:    &ui.Motion{Y: 6},
	Exit:     &ui.Motion{Y: -4},
	Duration: 180 * time.Millisecond,
}

// pane is what a tab of a page shows, keyed by the tab: where the key
// changes the pane that was goes and the new one comes in with paneMotion.
func pane(c *ui.Context, key any, fn func()) {
	ui.Column(c.Key(key)).Transition(paneMotion).Children(fn)
}

// segmentedStyled is segmented in a height and a type size of its caller's,
// its segments named for a screen reader by a11yLabels where given.
func segmentedStyled(c *ui.Context, selected *int, height, fontSize float32, labels, a11yLabels []string) bool {
	return segmentedIn(c, selected, height, fontSize, labels, a11yLabels, false)
}

// segmentedIn builds a segmented control: as wide as its widest label, or,
// where fill is set, as wide as the parent gives it, its segments sharing
// that width equally.
func segmentedIn(c *ui.Context, selected *int, height, fontSize float32, labels, a11yLabels []string, fill bool) bool {
	t := c.Theme()
	const inset = 3
	radius := float32(radiusRow)
	if height <= 30 {
		radius = radiusTile
	}
	width := float32(0)
	for _, l := range labels {
		w, _ := c.MeasureText(0, ui.Span{Text: l, Size: fontSize})
		width = max(width, w+24)
	}
	// A quiet outline with a tinted capsule: neither the white of a card
	// nor the page's ink, so a switch set beside other words does not
	// pull the eye first.
	edge, capsule, pressed, ink := ui.RGBA(0, 0, 0, 0.055), ui.RGBA(40, 50, 72, 0.075), ui.RGBA(0, 0, 0, 0.1), ui.Hex("#3c4250")
	if t.Dark {
		edge, capsule, pressed, ink = ui.RGBA(255, 255, 255, 0.1), ui.RGBA(255, 255, 255, 0.1), ui.RGBA(255, 255, 255, 0.13), ui.RGB(255, 255, 255)
	}
	before := *selected
	parts := ui.SegmentedBase(c, selected, len(labels))
	at := parts.Track.AnimateTo("at", float32(*selected), ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.08}})
	parts.Track.Height(height).Shrink(0).Padding(inset).Radius(radius).Border(1, edge)
	if !fill {
		parts.Track.Width(width*float32(len(labels)) + 2*inset)
	}
	parts.Track.Draw(func(p *ui.Painter, r ui.Rect) {
		// A segment's width: measured, or a share of the track.
		one := width
		if fill {
			one = (r.W - 2*inset) / float32(len(labels))
		}
		pill := ui.Rect{X: r.X + inset + at*one, Y: r.Y + inset, W: one, H: r.H - 2*inset}
		p.Fill(pill, capsule, radius-1)
	}).Children(func() {
		for i, l := range labels {
			seg := parts.Segment(i).Height(height - 2*inset).Center().Radius(radius - 1)
			if fill {
				seg = seg.Grow(1)
			} else {
				seg = seg.Width(width)
			}
			if len(a11yLabels) == len(labels) {
				seg = seg.Label(a11yLabels[i])
			}
			segBG := ui.Transparent
			if seg.Pressed() && i != *selected {
				segBG = pressed
			}
			seg.Background(seg.AnimateColor("press", segBG, hoverFade))
			seg.Children(func() {
				color := t.TextMuted
				if i == *selected {
					color = ink
				}
				txt := ui.Text(c, l).FontSize(fontSize).FontWeight(500).SingleLine()
				txt.TextColor(txt.AnimateColor("ink", color, ui.Animation{Duration: 160 * time.Millisecond}))
			})
		}
	})
	return *selected != before
}

// emptyState is what a page says where it has nothing to show: what is
// missing, a hint of where to find it, and a way there.
func (a *app) emptyState(c *ui.Context, title, hint, btnLabel string, action func()) {
	ui.Column(c).Center().Padding(56, 0, 40, 0).Gap(10).Children(func() {
		ui.Text(c, title).FontSize(20).FontWeight(600)
		if hint != "" {
			ui.Text(c, hint).FontSize(14).TextColor(a.pal.muted)
		}
		if btnLabel != "" && action != nil {
			if pillButton(c.Key("empty-action"), nil, btnLabel, a.pal.hover.Over(a.pal.bg), a.pal.text).Clicked() {
				action()
			}
		}
	})
}

// paged is how a list loaded a page at a time is coming along.
type paged struct {
	loaded  bool // whether the first page came
	loading bool
	more    bool   // whether there is a page after those loaded
	err     string // why the last page didn't load
}

// pageFoot ends a list loaded a page at a time, asking next for the next
// page once it is within a screen of coming into view: where the last
// failed, it says so, with a button to try again.
func (a *app) pageFoot(c *ui.Context, pg *paged, next func()) {
	foot := ui.Row(c.Key("foot")).Height(56).Gap(12).Center()
	foot.Children(func() {
		switch {
		case pg.loading:
			ui.Text(c, "正在加载…").FontSize(12).TextColor(a.pal.muted)
		case pg.err != "":
			ui.Text(c, pg.err).FontSize(12).TextColor(a.pal.muted)
			if softButton(c.Key("retry"), "重试").Clicked() {
				next()
			}
		}
	})
	_, h := c.Size()
	if b := foot.Bounds(); pg.more && !pg.loading && pg.err == "" && b.W > 0 && b.Y < 2*h {
		next()
	}
}

// introduction keeps long biographies and descriptions readable in their page.
func (a *app) introduction(c *ui.Context, text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	section := ui.Column(c.Key("introduction")).Gap(4).Margin(2, 0, 0, 0)
	expanded := ui.Local(section, "expanded", func() bool { return false })
	section.Children(func() {
		shown := text
		if !*expanded {
			shown = strings.ReplaceAll(text, "\n", " ")
		}
		ui.Box(c.Key("intro-body")).Clip().
			Transition(ui.ElementTransition{Size: true, Animation: &ui.Snappy}).
			Children(func() {
				body := ui.Text(c.Key(*expanded), shown).FontSize(15).TextColor(a.pal.muted).LineHeight(1.5).
					Transition(ui.ElementTransition{
						Duration: 160 * time.Millisecond,
						Enter:    &ui.Motion{},
						Exit:     &ui.Motion{},
					})
				if !*expanded {
					body.MaxLines(2)
				}
			})
		label := "展开简介"
		if *expanded {
			label = "收起简介"
		}
		btn := ui.ButtonBase(c.Key("expand")).Label(label).AlignSelf(ui.Start).Padding(4, 0).FocusRing(false)
		ink := a.pal.muted
		if btn.Hovered() {
			ink = a.pal.text
		}
		pose := ui.Pose{}
		if btn.Pressed() {
			pose.Scale = 0.96
		}
		btn.AnimatePose(pose, ui.Snappy)
		btn.Children(func() {
			txt := ui.Text(c, label).FontSize(14)
			txt.TextColor(txt.AnimateColor("ink", ink, hoverFade))
		})
		if btn.Clicked() {
			*expanded = !*expanded
		}
	})
}

// writeFailed is what the app says when a change to the listener's account
// failed. While NetEase has refused such changes, it says that instead: the
// listener knows to wait rather than to ask again at once.
func writeFailed(err error, fallback string) string {
	if errors.Is(err, netease.ErrPaused) {
		return err.Error()
	}
	return fallback
}
