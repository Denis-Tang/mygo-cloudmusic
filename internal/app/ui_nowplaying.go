package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

var white = ui.RGB(255, 255, 255)

// npHeroSpring is how the cover goes from the bar to the page, and back:
// a spring that keeps its speed as the listener changes their mind.
var npHeroSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.14}}

// npContent is how the page's words and tools come in after the cover, and
// go before it does.
var npContent = ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.04}, Delay: 100 * time.Millisecond}

// npBackdrop is how the cover's colors come under the page, and go.
var npBackdrop = ui.Animation{Duration: 240 * time.Millisecond}

// npSettle is how long Now Playing takes to come or go, its cover at rest.
const npSettle = 650 * time.Millisecond

// npHeroMatch ties the cover of the bar to the cover of the page, which
// grows from it as the page opens.
type npHeroMatch struct{ id int64 }

// npCoverSize is the cover of the bar's, which the page's comes from.
const npCoverSize = 48

// npState tracks Now Playing opening and closing, and reports whether it is
// open and whether it has come to rest, open or closed. Call it once a
// build, before the window's content.
func (a *app) npState(c *ui.Context) (open, settled bool) {
	open = a.nowPlaying && a.pl.Current() != nil
	now := c.Now()
	if open != a.npOpen {
		// From rest, the page's cover grows from the bar's. Turned again
		// before it was at rest, it keeps the turn it had: no jump back to
		// the bar cover, which the spring would take as a new start.
		a.npHeroFromBar = open && a.npSettled
		a.npOpen, a.npChangedAt = open, now
		if open {
			// Shown, the page brings its tools with it: opening it by the
			// menu bar sends no pointer into the window.
			a.npActiveAt = now
		} else {
			a.npStyleOpen = false
		}
		// A build once it is at rest: to stop painting what it covers, or
		// itself once gone.
		c.After(npSettle)
		// The window buttons adapt to light/dark Now Playing canvases, and
		// return to the system theme over the normal pages (Windows).
		a.npWinLight = a.npStyleIsLightCanvas()
		a.syncNPWindowButtons(open)
	} else if open {
		if light := a.npStyleIsLightCanvas(); light != a.npWinLight {
			a.npWinLight = light
			a.syncNPWindowButtons(true)
		}
	}
	settled = now.Sub(a.npChangedAt) >= npSettle
	a.npSettled = settled
	return open, settled
}

func (a *app) syncNPWindowButtons(open bool) {
	if a.win == nil {
		return
	}
	buttons := mygo.ThemeSystem
	if open {
		if a.npStyleIsLightCanvas() {
			buttons = mygo.ThemeLight
		} else {
			buttons = mygo.ThemeDark
		}
	}
	a.win.SetWindowButtonsTheme(buttons)
}

// nowPlayingLayer holds Now Playing over the whole window. The page's cover
// grows from the bar's, the words follow it, and on the way out the cover
// goes back to the bar before the page is gone: a shared element, as
// Apple's Music opens its player, rather than a sheet sliding up. The
// layer stays on top all the way, building only what still shows.
func (a *app) nowPlayingLayer(c *ui.Context, open, settled bool) {
	layer := ui.Box(c.Key("now-playing-layer")).Absolute().Top(0).Left(0).Right(0).Bottom(0)
	if !open && settled || a.pl.Current() == nil {
		// Closed: nothing to paint or click. The page keeps its root, empty,
		// that what comes with the next opening has a parent to enter.
		layer.Invisible()
		a.queueAt = -1
		if a.pl.Current() != nil {
			layer.Children(func() { a.nowPlayingView(c, false, true) })
		}
		return
	}
	if !open {
		// On its way out, the window under it takes the clicks.
		layer.PassThrough()
	}
	layer.Children(func() { a.nowPlayingView(c, open, settled) })
}

// nowPlayingView fills the window with what plays: the cover over a slow
// drift of its own colors, the controls, and lyrics that follow the song.
// Opening, the cover is the bar's, grown; the words and tools follow it in.
// Closing, the cover goes back to the bar while the words fade behind it.
func (a *app) nowPlayingView(c *ui.Context, open, settled bool) {
	if !open && settled {
		// Closed: the page's root alone, that what comes with the next
		// opening has a parent to enter. Nothing of it is built or fetched.
		ui.Box(c.Key("now-playing")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough()
		return
	}
	pl := a.pl
	tr := pl.Current()
	w, h := c.Size()
	art := a.art.get(netease.Sized(tr.Album.PicURL, 600), true)
	// The colors stay the last song's while its cover loads, rather than
	// going gray between the two.
	shown := art
	if art == nil && tr.Album.PicURL != "" {
		shown = a.npArt
	}
	a.npArt = shown
	tint := ui.RGB(120, 120, 130)
	var coverTone npCoverTone
	if shown != nil && !shown.failed {
		tint = shown.tint
		coverTone = shown.tone
	}
	hue, saturation, _ := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
	accent := hsvColor(hue, min(saturation, 0.28), 0.96)
	regions := npRegions(coverTone, w, h)
	style := a.settings.nowPlayingStyle()

	root := ui.Box(c.Key("now-playing")).Absolute().Top(0).Left(0).Right(0).Bottom(0).TextColor(white)
	if !open {
		root.PassThrough()
	}
	// Resting, the page hides the pointer with its controls, as a video
	// does: the pointer is the only thing left of the listener over the
	// picture.
	if !a.npAwake(c) {
		root.Cursor(ui.CursorNone)
	}
	root.Children(func() {
		if style != npStylePoster {
			if open {
				stage := ui.Box(c.Key("np-stage-"+style)).Absolute().Top(0).Left(0).Right(0).Bottom(0)
				stage.Transition(ui.ElementTransition{
					Animation: &npContent,
					Enter:     &ui.Motion{Y: 16, Scale: 0.985},
					Exit:      &ui.Motion{Y: 12, Scale: 0.99},
				})
				stage.Children(func() {
					a.nowPlayingStyled(c, stage, style, tr, shown, tint, accent, w, h)
				})
			}
			return
		}
		if open {
			// The colors behind the cover, which keep the words readable
			// before it has painted and after it goes.
			bd := ui.Box(c.Key("np-backdrop")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
				Background(ui.Hex("#0b0b0d"))
			bd.Transition(ui.ElementTransition{Animation: &npBackdrop, Enter: &ui.Motion{}, Exit: &ui.Motion{}})
			bd.Children(func() { a.backdrop(c, shown, tint) })
		}
		// The cover, over the colors and under the words: the bar's grown
		// to the page, and, closing, the page's gone back to the bar.
		a.npHero(c, tr, art, open, settled)
		if open {
			// The words, the readers and the bar: after the cover, before it
			// goes, and moved a little as they come and go.
			body := ui.Box(c.Key("np-content")).Absolute().Top(0).Left(0).Right(0).Bottom(0)
			body.Transition(ui.ElementTransition{Animation: &npContent, Enter: &ui.Motion{Y: 10}, Exit: &ui.Motion{Y: 8}})
			body.Children(func() { a.nowPlayingBody(c, body, tr, tint, accent, regions, w, h) })
		}
	})
}

// nowPlayingStyled prepares shared track pane state and renders one of the
// curated custom Now Playing stage designs (Liquid Glass or Lyric Cinema).
func (a *app) nowPlayingStyled(c *ui.Context, stage ui.Element, style string, tr *netease.Track, art *artwork, tint, accent ui.Color, w, h float32) {
	a.commentsFor(tr)
	switch program := tr.ProgramID != 0; {
	case program && (a.npPane == paneLyrics || a.npPane == paneCover):
		a.npPane = paneProgram
		if a.captionsOn() {
			a.npPane = paneCaptions
		}
	case program && a.npPane == paneCaptions && !a.captionsShown():
		a.npPane = paneProgram
	case !program && (a.npPane == paneProgram || a.npPane == paneCaptions):
		a.npPane = paneCover
	case a.npPane == paneLyrics && (style != npStyleGlass || npGlassWide(w, h)):
		// These show the lyrics on the page itself. Left open from another
		// style or size, the pane would pin the bar and take an escape.
		a.npPane = paneCover
	}
	if a.npPane != paneQueue {
		a.queueAt = -1
	}
	if tr.ProgramID == 0 {
		a.npDrawer.open = a.npPane == paneQueue || a.npPane == paneComments
	} else {
		a.npDrawer.open = false
	}
	a.npTopDrag(c, a.npAwake(c))
	switch style {
	case npStyleGlass:
		a.npGlassView(c, stage, tr, art, tint, accent, w, h)
	case npStyleCinema:
		a.npCinemaView(c, stage, tr, art, tint, accent, w, h)
	}
}

// npHero draws the cover of the page: the bar's cover, grown to the whole
// window as the page opens, and, closing, shrinking back to the bar. While
// it comes from the bar, a shared element takes it there; on the way back
// it goes to the bar's own box, so it stays over the page's words to the
// end.
func (a *app) npHero(c *ui.Context, tr *netease.Track, art *artwork, open, settled bool) {
	w, h := c.Size()
	sharp := bitmap(a.art.get(netease.Sized(tr.Album.PicURL, npSharpSize(w, h)), false))
	if sharp == nil {
		sharp = bitmap(art)
	}
	hero := ui.Box(c.Key("np-hero")).Radius(radiusTile).Clip().PassThrough().Label("播放页封面")
	if open {
		hero.Absolute().Top(0).Left(0).Right(0).Bottom(0)
		t := ui.ElementTransition{Animation: &npHeroSpring, Position: true, Size: true}
		if !settled && a.npHeroFromBar {
			t.Match = npHeroMatch{tr.ID}
		}
		hero.Transition(t)
	} else {
		x, y := a.npCoverOrigin(c)
		hero.Absolute().Left(x).Top(y).Width(npCoverSize).Height(npCoverSize)
		hero.Transition(ui.ElementTransition{Animation: &npHeroSpring, Position: true, Size: true})
	}
	var cache *npHeroCache
	if open && settled && !tracksShaderImages(c) {
		cache = ui.Local(hero, "poster", func() npHeroCache { return npHeroCache{} })
	}
	hero.Draw(func(p *ui.Painter, r ui.Rect) {
		if sharp == nil {
			return
		}
		soft := sharp
		if art != nil && art.stage != nil {
			soft = art.stage
		}
		cache.draw(p, r, sharp, soft)
	})
}

// MyGo treats a shader with image inputs as changed on every frame. Once
// the cover settles, keep the composite at device resolution so a lyric or
// progress change no longer invalidates the whole window. The two source
// bitmaps are immutable and can arrive separately.
type npHeroCache struct {
	width, height, scale float32
	sharp, soft          *ui.Bitmap
	canvas               *ui.Canvas
}

func (c *npHeroCache) draw(p *ui.Painter, r ui.Rect, sharp, soft *ui.Bitmap) {
	opts := shader.Options{Images: [4]*ui.Bitmap{sharp, soft}}
	w, h := int(math.Round(float64(r.W*p.Scale()))), int(math.Round(float64(r.H*p.Scale())))
	// Draw directly during the transition and while resizing. Only allocate
	// at a repeated size, with a maximum of one 4K RGBA surface.
	if c == nil || !cacheAtSize(p, w, h, 3840*2160, c.width == r.W && c.height == r.H && c.scale == p.Scale()) {
		if c != nil {
			*c = npHeroCache{width: r.W, height: r.H, scale: p.Scale()}
		}
		blendShader().Draw(p, r, opts)
		return
	}
	if c.canvas == nil {
		c.canvas = ui.NewCanvas(w, h)
	}
	if sharp != c.sharp || soft != c.soft {
		c.canvas.Draw(p, func(cp *ui.Painter) {
			sh := blendShader()
			opts.Values = sh.NewValues().Vec3(sh.Uniform("Poster"), r.W, r.H, p.Scale())
			sh.Draw(cp, ui.Rect{W: float32(w), H: float32(h)}, opts)
		})
		c.sharp, c.soft = sharp, soft
	}
	p.Image(c.canvas.Bitmap(), r, ui.FillBox)
}

// npSharpSize is how large the playing page's cover is asked for: the
// window's longer side, within what the image CDNs serve, so the picture
// fills the page with no more scaling up than it takes.
func npSharpSize(w, h float32) int {
	return min(max(int(max(w, h)), 1200), 2560)
}

// npCoverOrigin is where the bar's cover sits in the window, which the
// page's cover goes back to.
func (a *app) npCoverOrigin(c *ui.Context) (float32, float32) {
	// The bar runs along the whole window, under the sidebar too: its
	// cover sits at its own left padding and its row's, not the content's.
	const pad = 8
	_, h := c.Size()
	top := h - playerBarHeight + pad + (playerBarHeight-pad-npCoverSize)/2
	return 28, top
}

func (a *app) nowPlayingBody(c *ui.Context, body ui.Element, tr *netease.Track, tint, accent ui.Color, regions npRegionSet, w, h float32) {
	a.commentsFor(tr)
	// An episode has what it is about and its captions in place of
	// lyrics; a song's lyrics hide until the picture or the bar asks.
	switch program := tr.ProgramID != 0; {
	case program && (a.npPane == paneLyrics || a.npPane == paneCover):
		a.npPane = paneProgram
		if a.captionsOn() {
			a.npPane = paneCaptions
		}
	case program && a.npPane == paneCaptions && !a.captionsShown():
		a.npPane = paneProgram
	case !program && (a.npPane == paneProgram || a.npPane == paneCaptions):
		a.npPane = paneCover
	}
	if a.npPane != paneQueue {
		a.queueAt = -1
	}
	// A song's queue and comments are the bar's [...] panel: the pane that
	// stands for them is the panel open, which its entry toggles, and a
	// press outside it, or the escape key, closes. An episode has its
	// program's drawers in their place.
	if tr.ProgramID == 0 {
		a.npDrawer.open = a.npPane == paneQueue || a.npPane == paneComments
	} else {
		a.npDrawer.open = false
	}
	// The page itself: the cover, the words, the readers and drawers, and
	// the bar. There is no other playing page's layout.
	awake := a.npAwake(c)
	a.immersive(c, body, tr, tint, accent, regions, w, h)
	// The top strip drags the window over the picture. Resting, the strip
	// hides the pointer too; collapsing lives on the bottom bar's left.
	top := ui.Row(c).Absolute().Top(0).Left(0).Right(0).Height(topBar(c)).AlignItems(ui.Center).DragWindow()
	if !awake {
		top.Cursor(ui.CursorNone)
	}
}

// paneButton is one of the buttons over the top of Now Playing, which open
// a pane of it, or, paneCover, return to the cover: lit where shown, gone
// in a pane's own view. Songs and episodes the icons differ of, and an
// episode's buttons show when ok is set for: captions only once the model
// is there, and its comments by its tab. The bar names one, over the
// picture, as its icon alone, its name kept for the reader.
func (a *app) paneButton(c *ui.Context, pane int, icon *ui.SVG, label string, ok bool, ink, soft ui.Color) {
	if !ok {
		return
	}
	at := a.npPane == pane
	// The button's name names where it goes: the panes' names are other
	// elements' too, as the song's menu's items are.
	b := barButton(c, label, at, label+"面板", ink, soft)
	b.Children(func() {
		ui.Icon(c, icon).Size(18, 18)
	})
	if b.Clicked() {
		a.choosePane(pane)
	}
}

// barButton is a button of the playing page's bar: a round icon button, as
// tall as the others there, and a soft disc under the pointer, lit while it
// stands for the pane showing. The bar's entries are all of it, that they
// sit on one line and keep one height.
func barButton(c *ui.Context, key any, lit bool, label string, ink, soft ui.Color) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Size(36, 32).Center().Radius(radiusPill).FocusRing(false).Label(label)
	var fill, active float32
	if lit {
		fill, active = 0.14, 1
	} else if b.Hovered() {
		fill, active = 0.08, 1
	}
	b.Background(ink.Alpha(b.AnimateTo("bg", fill, npHover))).
		TextColor(soft.Mix(ink, b.AnimateTo("fg", active, npHover)))
	return b
}

// drawerButton is the [...] of the bar, which opens what aids the playing
// page: the queue and the comments, at once, in a panel over the middle of
// the page, which a click on it again closes. The panel is built with the
// rest of the page, that its box is placed against the window.
func (a *app) drawerButton(c *ui.Context, ink, soft ui.Color) {
	open := a.npPane == paneQueue || a.npPane == paneComments
	// Its name stays what it opens, that a click on it closes it again as
	// the same entry: whether the panel is open is its own state.
	b := barButton(c, "more", open, "更多", ink, soft)
	b.Expanded(open)
	b.Children(func() {
		ui.Icon(c, iconMore).Size(18, 18)
	})
	if b.Clicked() {
		if open {
			a.choosePane(paneCover)
		} else {
			a.choosePane(paneQueue)
		}
	}
}

// reveal fades e in while the listener is at the playing page and out once
// they rest, and, the fade over, leaves it taking nothing, so that a click
// where it was falls on the picture under it. Only the listener wakes it:
// the page's own frames, drawn for the words as they are sung, must not.
func reveal(c *ui.Context, e ui.Element, shown bool) ui.Element {
	to := float32(0)
	if shown {
		to = 1
	}
	fade := e.AnimateTo("shown", to, ui.Animation{Duration: 200 * time.Millisecond})
	e.Opacity(fade)
	if !shown && fade < 0.02 {
		e.Invisible()
	}
	return e
}

// lyricsPaneChosen is the pane of lyrics the listener chose last: what
// the app starts on, before the player is made. Now Playing shows an
// episode's in place of either.
func (a *app) lyricsPaneChosen() int {
	return paneCover
}

// The panes of Now Playing. The cover comes first, as it is the view the
// app shows: a pane opens over it, and the app starts on the cover again.
const (
	paneCover = iota
	paneLyrics
	paneQueue
	paneComments
	paneProgram
	paneCaptions
)

// choosePane shows a pane of Now Playing, or, paneCover, the cover.
func (a *app) choosePane(i int) {
	a.npPane = i
}

// radioChip says which radio plays, over the title: a click on it, or on
// its cross, leaves the radio, playing on the song.
func (a *app) radioChip(c *ui.Context, name string, ink ui.Color) {
	icon, exit := iconRadio, "退出私人 FM"
	if name == heartRadio {
		icon, exit = iconHeartFill, "退出心动模式"
	}
	chip := ui.ButtonBase(c.Key("radio-chip")).Gap(5).Padding(3, 6, 3, 8).Margin(0, 0, 4, 0).Radius(radiusPill).
		AlignItems(ui.Center).AlignSelf(ui.Start).FocusRing(false).Label(exit).Description(exit)
	ui.TooltipBase(c.Key("radio-tip"), chip, func(tip ui.Element) {
		fill := ui.RGBA(20, 20, 22, 0.92)
		if !c.Theme().Dark {
			fill = ui.RGBA(28, 32, 42, 0.92)
		}
		tip.AttachTo(chip, ui.AnchorTop, ui.AnchorBottom).Margin(0, 0, 6, 0).
			Padding(5, 9).Radius(radiusTile).Background(fill).TextColor(white).FontSize(12).
			Shadow(0, 4, 12, -2, ui.RGBA(0, 0, 0, 0.28)).TransformOrigin(0.5, 1).
			Transition(ui.ElementTransition{
				Animation: &ui.Snappy,
				Colors:    true,
				Enter:     &ui.Motion{Scale: 0.94},
				Exit:      &ui.Motion{Scale: 0.96, Y: 3},
			})
		slideEnter(tip, 3, ui.Snappy)
		tip.Children(func() { ui.Text(c, exit).SingleLine() })
	})
	var hover float32
	if chip.Hovered() {
		hover = 1
	}
	active := chip.AnimateTo("hover", hover, npHover)
	chip.Background(ink.Alpha(0.12 * active)).TextColor(ink.Alpha(0.82 + 0.18*active))
	chip.Children(func() {
		ui.Icon(c, icon).Size(12, 12)
		ui.Text(c, radioLabel(name)).FontSize(14).FontWeight(700).LetterSpacing(0.3)
		ui.Icon(c, iconX).Size(11, 11).Opacity(0.5 + 0.5*active)
	})
	if chip.Clicked() {
		a.exitRadio()
	}
}

// qualityBadge marks a lossless stream, as it plays.
func qualityBadge(c *ui.Context, st *netease.Stream, gold ui.Color) {
	if st == nil || !netease.Lossless(st.Level) {
		return
	}
	label := "无损"
	switch st.Level {
	case "hires":
		label = "Hi-Res"
	case "jymaster":
		label = "母带"
	}
	// The icon buttons beside it carry 8-point hit padding on each side (plus
	// the chevron's inner inset), so add matching left breathing room to keep
	// all three left controls visually equidistant.
	ui.Text(c, label).FontSize(12).FontWeight(600).LetterSpacing(0.6).TextColor(gold).
		SingleLine().Shrink(0).
		Padding(1, 6).Margin(0, 0, 0, 10).Radius(radiusTile-2).Border(1, gold.Alpha(0.55))
}

// stageBar is gone with the stage: Now Playing's controls live under the
// cover, in every pane.

func (a *app) lyricsPane(c *ui.Context, tr *netease.Track, pal npTextColors, w, h float32) {
	pl := a.pl
	lines, loaded := pl.Lyrics()
	if len(lines) == 0 {
		col := ui.Column(c).Grow(1)
		if loaded {
			col.Center()
		}
		dim, _ := a.quietShown(c, col, tr, lines, loaded)
		quietUnder(col, dim)
		col.Children(func() {
			if !loaded {
				lyricsSkeleton(c, npShimmer(c))
				return
			}
			ui.Text(c, "纯音乐，请欣赏").FontSize(20).FontWeight(700).TextColor(pal.ink.Alpha(0.64))
		})
		a.quietCard(c, dim, h*0.18, pal.ink)
		return
	}
	pos := pl.Position()
	cur := lyrics.Index(lines, pos)
	// Start the scroll at the timestamp of the next line. A delayed
	// wakeup shifts the entire spring now that a pinned bar can sleep.
	if pl.Playing() && cur+1 < len(lines) {
		c.After(max(time.Millisecond, lines[cur+1].At-pos))
	}
	if a.lyricTrack != tr.ID {
		a.lyricTrack, a.lyricAt = tr.ID, -2
		a.lyricScroll, a.lyricGlide = ui.ScrollState{}, lyricGlide{}
	}
	a.lyricsIn(npStylePoster)
	lag := a.lyricGlide.step(c, &a.lyricScroll)

	topPad := clampRange(h*0.07, 16, 64)
	lyricSize := clampRange(min(w, h)*0.038, 22, 32)
	scroll := ui.Scroll(c.Key("lyrics")).Grow(1).TrackScroll(&a.lyricScroll).Padding(topPad, 8, h*0.5, 0)
	dim, quiet := a.quietShown(c, scroll, tr, lines, loaded)
	if dim > 0.98 {
		// Under the hot comment, gone, not drawn faint.
		scroll.Invisible()
	}
	defer a.quietCard(c, dim, h*0.18, pal.ink)
	a.timedLines(c, scroll, lines, pos, cur, lag, linesStyle{size: lyricSize, weight: 700, lineHeight: 1.28, quiet: quiet, ink: pal.ink, syncWords: pl.Ready()}, nil)
}

// linesStyle is how timedLines sets its lines: the size, weight and
// leading of their type; quiet nearly hides them, under a hot comment.
type linesStyle struct {
	size       float32
	weight     int
	lineHeight float32
	quiet      bool
	ink        ui.Color
	syncWords  bool
}

// lyricWordColor returns the original word tint and the delay until its next
// representable alpha. No wake is needed after the last visible change.
func lyricWordColor(ink ui.Color, word lyrics.Word, pos time.Duration, syncWords bool) (ui.Color, time.Duration) {
	const dim = 0.38
	const gain = 1 - dim
	duration := max(50*time.Millisecond, word.End-word.Start)
	lit := clamp01(float32((pos - word.Start).Seconds() / duration.Seconds()))
	color := ink.Alpha(dim + gain*lit)
	if color.A == ink.A {
		return color, 0
	}
	if !syncWords {
		// Keep the caption view's original cadence, also used while
		// Now Playing waits for the audio clock to start.
		return color, max(40*time.Millisecond, word.Start-pos)
	}
	// Alpha rounds to the nearest byte. The next boundary occurs half
	// a level above the currently displayed value.
	phase := ((float64(color.A)+0.5)/float64(ink.A) - dim) / gain
	at := word.Start + time.Duration(math.Ceil(phase*float64(duration)))
	return color, max(time.Millisecond, at-pos)
}

// timedLines fills scroll with lines that follow the track playing at
// pos: the line at cur lit, and brought to a third of the way down once
// it changes, but none with cur -1 before the first; a click on one seeks
// to it. The lines are held back by lag, how far the glide to the line
// lit has still to go (lyricGlide). foot, if set, follows the lines.
func (a *app) timedLines(c *ui.Context, scroll ui.Element, lines []lyrics.Line, pos time.Duration, cur int, lag float32, st linesStyle, foot func()) {
	pl := a.pl
	ink := st.ink
	if ink == (ui.Color{}) {
		ink = white
	}
	var active ui.Element
	scroll.Children(func() {
		ui.Column(c).Gap(6).Translate(0, -lag).Children(func() {
			for i, l := range lines {
				line := ui.ButtonBase(c.Key(i)).Column().AlignItems(ui.Start).Padding(10, 12).Radius(radiusRow).Gap(6).FocusRing(false).Label(l.Text)
				on := i == cur
				alpha := float32(0.28)
				if on {
					alpha = 1
				} else if line.Hovered() {
					alpha = 0.55
				}
				if st.quiet {
					// Nearly gone under a hot comment.
					alpha *= quietFaded
				}
				bg := ink.Alpha(0)
				if line.Hovered() {
					bg = ink.Alpha(0.06)
				}
				line.Background(line.AnimateColor("bg", bg, hoverFade))
				scale := float32(0.94)
				if on {
					scale = 1
				}
				line.TransformOrigin(0, 0.5).AnimatePose(ui.Pose{Scale: scale}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.1}})
				line.Children(func() {
					// The line fades as a pose, in frames that only paint, rather
					// than building the view at the display's rate as it does.
					text := ui.Column(c).AlignItems(ui.Start).Gap(6)
					text.AnimatePose(ui.Pose{Fade: 1 - alpha}, ui.Animation{Duration: 380 * time.Millisecond})
					text.Children(func() {
						if on && len(l.Words) > 0 {
							var next time.Duration
							ui.RichText(c.Key("words")).FontSize(st.size).FontWeight(st.weight).LineHeight(st.lineHeight).LetterSpacing(-0.4).Children(func() {
								for wi, wd := range l.Words {
									color, d := lyricWordColor(ink, wd, pos, st.syncWords)
									ui.Text(c.Key(wi), wd.Text).TextColor(color)
									if d > 0 && (next == 0 || d < next) {
										next = d
									}
								}
							})
							if next > 0 && pl.Playing() {
								c.After(next)
							}
						} else {
							ui.Text(c, l.Text).FontSize(st.size).FontWeight(st.weight).LineHeight(st.lineHeight).LetterSpacing(-0.4).TextColor(ink)
						}
						if l.Translation != "" {
							ui.Text(c, l.Translation).FontSize(17).TextColor(ink.Alpha(0.82))
						}
					})
				})
				if line.Clicked() {
					pl.Seek(l.At)
				}
				if on {
					active = line
				}
			}
		})
		if foot != nil {
			foot()
		}
	})
	// Bring the line sung to a third of the way down, once it changed.
	if cur != a.lyricAt {
		box := scroll.Bounds()
		target := float32(0)
		if active.Valid() {
			// Where the glide is going, without where it still is.
			if lb := active.LayoutBounds(); lb.H > 0 && box.H > 0 {
				target = lb.Y - box.Y + a.lyricScroll.Y - box.H*0.3
			} else {
				return // not laid out yet: the next frame scrolls
			}
		}
		a.lyricAt = cur
		a.lyricGlide.to(c, &a.lyricScroll, min(max(0, target), a.lyricScroll.MaxY))
	}
}

// lyricsIn notes the layout that shows the lyrics. Every layout sizes and
// places the lines its own way, so an offset from another one is wrong even
// while the line sung is the same: the line is brought into place again.
func (a *app) lyricsIn(place string) {
	if a.lyricPlace != place {
		a.lyricPlace, a.lyricAt = place, -2
	}
}

// lyricGlide scrolls the lyrics to the line sung, as a critically damped
// spring, as ScrollTo's would. ScrollTo moves the offset in every frame,
// and MyGo builds the view again in the frame after each that moved it,
// and its spring creeps over the last pixel for half a second: with a line
// following another every second or two, most of a song. So the offset
// goes to the line at once, in one frame, and the lines are held back by
// what the glide has still to go, its lag, which settles to nothing within
// half a pixel.
type lyricGlide struct {
	on bool
	// The lag t after start: (a + b·t)·e^(−ωt), in DIPs.
	a, b  float64
	start time.Time
	// The offset it goes to, set in the next frame (pending), with the lag
	// that holds the lines back from it: the layout of the frame that
	// chose it takes the offset too, the lines built without the lag.
	target  float32
	pending bool
	set     float32 // the offset it set
}

// lyricOmega is the spring's ω: a line or two away, it comes within half a
// pixel in about 800 ms.
const lyricOmega = 10

// at returns the lag at now, and how fast it changes, in DIPs a second.
func (g *lyricGlide) at(now time.Time) (lag, v float64) {
	if !g.on {
		return 0, 0
	}
	t := now.Sub(g.start).Seconds()
	e := math.Exp(-lyricOmega * t)
	return (g.a + g.b*t) * e, (g.b - lyricOmega*(g.a+g.b*t)) * e
}

// to scrolls s to target from the next frame, gliding from where it
// shows, at the speed it went if it was on its way.
func (g *lyricGlide) to(c *ui.Context, s *ui.ScrollState, target float32) {
	now := c.Now()
	lag, v := g.at(now)
	shown := float64(s.Y) + lag
	g.target, g.pending = target, true
	g.on = !c.Preferences().ReduceMotion
	g.start, g.a = now, shown-float64(target)
	g.b = v + lyricOmega*g.a
	c.AnimationFrame()
}

// step returns the lag of the lines in this frame, and asks for the next
// while there is one. The listener scrolling stops the glide where it
// shows.
func (g *lyricGlide) step(c *ui.Context, s *ui.ScrollState) float32 {
	if g.pending {
		s.Y, g.set, g.pending = g.target, g.target, false
	}
	if !g.on {
		return 0
	}
	lag, v := g.at(c.Now())
	if s.Y != g.set {
		// The listener took over: the offset takes what showed.
		s.Y, g.on = max(0, min(s.Y+float32(lag), s.MaxY)), false
		return 0
	}
	if math.Abs(lag) < 0.5 && math.Abs(v) < 20 {
		g.on = false
		return 0
	}
	c.AnimationFrame()
	return float32(lag)
}

type queueRowKey struct {
	idx int
	id  int64
}

// queuePane lists the queue in play order in a virtualized list, the track
// playing marked among the others: a click plays one there, and the list
// stays as it is.
func (a *app) queuePane(c *ui.Context) {
	pl := a.pl
	order, at := pl.PlayOrder()
	queue := pl.Queue()
	ui.List(c.Key("queue-list"), &a.npDrawer.queueList, len(order)).
		ItemKey(func(r int) any {
			i := order[r]
			return queueRowKey{idx: i, id: queue[i].ID}
		}).
		Rows(func(lr ui.ListRow) {
			r := lr.Index
			i := order[r]
			tr := &queue[i]
			playing := r == at
			row := ui.ButtonBase(c.Key(queueRowKey{idx: i, id: tr.ID})).Height(52).PaddingX(10).Gap(12).Radius(radiusRow).AlignItems(ui.Center).FocusRing(false).Label(tr.Name)
			bg := ui.Transparent
			switch {
			case playing:
				bg = white.Alpha(0.12)
			case row.Hovered():
				bg = white.Alpha(0.08)
			}
			row.Background(row.AnimateColor("bg", bg, hoverFade))
			if !tr.Playable() {
				row.Opacity(0.4)
			}
			row.Children(func() {
				a.cover(c, tr.Album.PicURL, 96, 34, radiusTile)
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, tr.Name).FontSize(16).SingleLine()
					a.artistLinks(c, tr, white.Alpha(0.82), white).FontSize(14).SingleLine()
				})
				ui.Text(c, clock(tr.Length())).FontSize(14).FontFeatures("tnum").TextColor(white.Alpha(0.64))
				a.songMenu(c, row, tr, 0, white.Alpha(0.82))
			})
			if row.Clicked() && tr.Playable() && !playing {
				pl.Jump(i)
			}
		}).Grow(1).MinHeight(0).Gap(2).Padding(0, 2, 6, 2)
}
