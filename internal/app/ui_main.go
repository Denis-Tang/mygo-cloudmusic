package app

import (
	"fmt"
	"math"
	"runtime"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/diag"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/trackfilter"
)

// fullSidebar is the default sidebar width; dragging its right border stays
// within [minSidebar, maxSidebar].
const (
	fullSidebar = 290
	minSidebar  = 240
	maxSidebar  = 380
)

// sidebarPad anchors the shared top controls and the sidebar's edges, and
// sidebarContentLeft is the shared left axis of icons, playlist covers, and
// the player bar's album cover.
const (
	sidebarPad         = 14
	sidebarContentLeft = sidebarPad + 12
)

// sidebarAnim is the nonlinear spring that glides the sidebar open and shut.
var sidebarAnim = ui.Animation{Spring: ui.SpringOptions{Duration: 360 * time.Millisecond, Bounce: 0}}

// sideScale is how much larger the sidebar's words are than the rest of the
// app's, and its entries with them: the sidebar reads at a glance, and the
// pages keep their own sizes.
const sideScale = 1.25

// sideFont is a size of the app's type, as the sidebar draws it. The sizes
// are whole points: a fractional one draws its last letter clipped at the
// display scales that measure the letters in pixels, as 125% does.
func sideFont(size float32) float32 { return max(11, float32(math.Round(float64(size*sideScale)))) }

func clampSidebarWidth(w float32) float32 { return max(minSidebar, min(w, maxSidebar)) }

// targetSidebarWidth is the width the sidebar opens to, from settings or the
// default.
func (a *app) targetSidebarWidth() float32 {
	if a.settings.SidebarWidth <= 0 {
		return fullSidebar
	}
	return clampSidebarWidth(a.settings.SidebarWidth)
}

// sidebarRowWidth is the width of a full-span row inside the sidebar's scroll
// list, following the sidebar's current target width.
func (a *app) sidebarRowWidth() float32 { return a.targetSidebarWidth() - 38 }

// sidebarWidth is how wide the sidebar is now: animated toward
// targetSidebarWidth when open, or 0 when collapsed.
func (a *app) sidebarWidth() float32 {
	if a.sidebarReady {
		return a.sidebarCurW
	}
	if a.settings.Sidebar {
		return a.targetSidebarWidth()
	}
	return 0
}

// view draws the app, and says so if it cannot: a panic is logged with its
// stack, kept for the control API, and drawn as a message rather than
// crashing the app on every frame.
func (a *app) view(c *ui.Context) {
	if a.crashed != "" {
		ui.Column(c).Grow(1).Center().Padding(40, 0).Gap(10).Children(func() {
			ui.Text(c, "界面出错").FontSize(20).FontWeight(700)
			ui.Text(c, a.crashed).FontSize(14).TextColor(a.pal.muted)
			ui.Text(c, "详细堆栈见日志："+diag.Path()).FontSize(12).TextColor(a.pal.muted)
		})
		return
	}
	defer func() {
		if r := recover(); r != nil {
			if path := diag.Crash("view", r); path != "" {
				a.crashed = fmt.Sprint(r)
			} else {
				a.crashed = fmt.Sprint(r)
			}
			a.redraw()
		}
	}()
	a.viewBody(c)
}

func (a *app) viewBody(c *ui.Context) {
	// A slice of a video ends where its tracklist says, and what follows
	// begins there.
	a.pl.CheckSliceEnd()
	t := *c.Theme()
	a.pal = paletteFor(&t)
	p := a.pal
	if a.win != nil && t.Dark != a.frameDark {
		a.frameDark = t.Dark
		// The frame around the window follows the appearance at once,
		// drawn again (Windows).
		repaintFrame(a.win.NativeHandle())
	}
	t.Accent, t.AccentText = p.accent, p.onAccent
	t.Selection = p.accent.Alpha(0.3)
	t.Text, t.TextMuted = p.text, p.faint
	t.FontSize = 16
	c.SetTheme(&t)

	a.shortcuts(c)

	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	}
	root := ui.Box(c).Fill()
	// Every act of the listener wakes the playing page's tools, which
	// sleep again once nothing moves a while. A move that wakes them is
	// taken, that a frame follows it: nothing of the picture changes as
	// they come back to ask for one.
	root.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerMove, ui.InputPointerDown, ui.InputScroll:
		default:
			return false
		}
		// The event's own time, by the window's clock: the context of the
		// last build is not what an event between frames runs on.
		rested := a.npOpen && ev.Time.Sub(a.npActiveAt) >= npIdle
		a.npActiveAt = ev.Time
		return rested && ev.Kind == ui.InputPointerMove
	})
	if !a.settingsOpen && !c.Focused(a.searchBox) {
		// Space plays and pauses wherever the focus is, as in Music. On
		// the container around everything, it comes before a button the
		// pointer focused, which would take Space as a click; on the
		// window, it would come after.
		root.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
		// And where nothing has the focus, as once Now Playing covers the
		// button that had it.
		c.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
	}
	npOpen, npSettled := a.npState(c)
	root.Children(func() {
		arcActive := (!npOpen || !npSettled) && a.arcBackdropActive()
		page := ui.Row(c.Key("page")).Fill().AlignItems(ui.Stretch)
		if !c.Vibrancy() || arcActive {
			page.Background(p.bg)
		}
		if arcActive {
			a.attachArcBackdrop(page, c)
		}
		sidebarTarget := float32(0)
		if a.settings.Sidebar {
			sidebarTarget = 1
		}
		var sideOpen float32
		if c.Preferences().ReduceMotion {
			sideOpen = page.Jump("sidebar-open", sidebarTarget)
		} else {
			sideOpen = page.AnimateTo("sidebar-open", sidebarTarget, sidebarAnim)
		}
		targetW := a.targetSidebarWidth()
		curW := targetW * sideOpen
		if sideOpen <= 0.005 {
			curW = 0
		} else if sideOpen >= 0.995 {
			curW = targetW
		}
		a.sidebarCurW, a.sidebarReady = curW, true
		if npOpen || !a.settings.Sidebar {
			a.sidebarResizing = false
		}
		page.Children(func() {
			if npOpen && npSettled {
				// Covered by Now Playing: not built, which would cost each
				// of its frames as much again as the stage itself. Where
				// it is scrolled is the app's (pageScroll, navScroll,
				// trackList), so it shows again as it was.
				return
			}
			if curW > 0 {
				slot := ui.Box(c.Key("sidebar-slot")).Width(curW).Shrink(0).Clip()
				a.attachSidebarSurface(slot, c, arcActive)
				slot.Children(func() {
					// Keep the sidebar's inner layout anchored at Left(0) and
					// full targetW while the slot narrows and fades so rows
					// never squish and the search box never slides under the logo.
					side := ui.Column(c.Key("sidebar")).Absolute().Top(0).Bottom(0).Left(0).Width(targetW)
					if sideOpen < 0.999 {
						side.Opacity(clamp01((sideOpen - 0.1) / 0.9))
					}
					side.Children(func() { a.sidebar(c) })
				})
			}
			// Keyed, so that a popover of the sidebar opening or closing
			// keeps what the page and its bars hold, their edges' fades.
			mainBox := ui.Box(c.Key("main")).Grow(1)
			if c.Vibrancy() && !arcActive {
				mainBox.Background(p.bg)
			}
			mainBox.Children(func() {
				a.content(c)
				// The bars float over the page, which scrolls under them:
				// positioned, they paint over it.
				a.pageTop(c)
			})
		})
		if !npOpen || !npSettled {
			a.playerBar(c)
		}
		if !npOpen && a.settings.Sidebar && sideOpen >= 0.995 {
			a.sidebarResizeHandle(c, curW)
		}
		if !npOpen {
			a.sidebarToggle(c)
		}
		a.nowPlayingLayer(c, npOpen, npSettled)
		a.dragCardLayer(c)
	})
	a.loginDialog(c)
	a.collectDialogBody(c)
	a.playlistNameDialog(c)
	a.biliNameDialog(c)
	a.biliDeleteDialog(c)
	a.biliDraftDialog(c)
	a.biliCollectDialog(c)
	a.biliSliceDialog(c)
	a.addToPlaylistDialog(c)
	a.biliNewDialog(c)
	a.biliLoginDialog(c)
	a.biliImportDialog(c)
	a.deletePlaylistDialog(c)
	a.settingsDialog(c)
	a.windowControls(c)
	if a.toast != "" {
		c.AddToast(ui.Toast{ID: "status", Title: a.toast, Timeout: 2500 * time.Millisecond})
		a.toast = ""
	}
	a.statusToast(c)
	a.syncWindows()
}

func (a *app) shortcuts(c *ui.Context) {
	// The side buttons of a mouse, the keys of keyboards that have them
	// and swipes between pages, and the keys of Music.
	c.OnShortcut(0, ui.KeyBack, a.back)
	c.OnShortcut(0, ui.KeyForward, a.goForward)

	c.OnShortcut(ui.Cmd, ui.KeyBracketLeft, a.back)
	c.OnShortcut(ui.Cmd, ui.KeyBracketRight, a.goForward)
	c.OnShortcut(ui.Cmd, ui.KeyF, func() {
		a.nowPlaying = false
		a.searchBox.Focus(c)
	})
	if a.nowPlaying {
		// The escape leaves the reading and the drawers first, the playing
		// page then, the pages' way back for the last. The panel of the
		// bar's [...] closes itself, as its popover takes the key first.
		c.OnShortcut(0, ui.KeyEscape, func() {
			if a.npPane != paneCover {
				a.npPane, a.npDrawer.open = paneCover, false
				return
			}
			a.nowPlaying = false
		})
	}
}

// go opens a page, remembering the one before for the back button, and
// closes Now Playing over it, though it is the page open.
func (a *app) open(r route) {
	diag.Logf("page %s", pageName(r.page))
	a.nowPlaying = false
	if r == a.route {
		return
	}
	a.history, a.forward = append(a.history, a.route), nil
	a.show(r)
}

// show shows the page of r.
func (a *app) show(r route) {
	a.route = r
	if r.page == pageSearch {
		a.query, a.searched = r.query, r
	}
	a.load(r)
}

// load loads what the page of r shows, unless it has.
func (a *app) load(r route) {
	switch r.page {
	case pageHome:
		a.freshenHome()
	case pagePlaylist:
		a.loadPlaylist(r.id, false)
	case pageSearch:
		a.loadSearch(r, false)
	case pageArtist:
		a.loadArtist(r.id)
	case pageAlbum:
		a.loadAlbum(r.id)
	case pageUser:
		a.loadUser(r.id)
	case pagePodcast:
		a.loadPodcast(r.id)
	case pagePodcasts:
		a.loadPodcastTab()
	}
}

// back goes to the page before, as the back button of a mouse does, or
// closes Now Playing, which covers the pages.
func (a *app) back() {
	if a.nowPlaying {
		a.nowPlaying = false
		return
	}
	if len(a.history) == 0 {
		return
	}
	a.forward = append(a.forward, a.route)
	r := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.show(r)
}

// goForward goes to the page back left, as the forward button of a mouse
// does.
func (a *app) goForward() {
	if len(a.forward) == 0 {
		return
	}
	a.history = append(a.history, a.route)
	r := a.forward[len(a.forward)-1]
	a.forward = a.forward[:len(a.forward)-1]
	a.nowPlaying = false
	a.show(r)
}

func (a *app) sidebar(c *ui.Context) {
	// Under the window buttons where they sit over the sidebar, as the
	// traffic lights do; elsewhere, as close to the top as to the sides.
	top := float32(sidebarPad)
	if c.TitleBar().Left > 0 {
		top = topBar(c) + 4
	}
	// Where nothing in it takes the press, the sidebar moves the window, as
	// the title bar it reaches up into would.
	ui.Column(c).Fill().Padding(top, sidebarPad, playerBarHeight+sidebarPad, sidebarPad).Gap(4).DragWindow().Children(func() {
		a.searchField(c)

		ui.Scroll(c.Key("nav")).TrackScroll(&a.navScroll).Grow(1).Margin(0, -6).Padding(0, 16, 0, 6).Gap(4).Children(func() {
			a.navItem(c, iconHome, "为你推荐", route{page: pageHome})
			a.navItem(c, iconRadio, "私人 FM", route{page: pageFM})
			a.navItem(c, iconHeartFill, "我的收藏", route{page: pageCollected})
			a.navItem(c, iconFolder, "本地音乐", route{page: pageLocal})
			a.navItemBadge(c, iconVideo, "哔哩哔哩", route{page: pageBili}, a.biliNewNum)
			if a.searched.query != "" {
				a.navItem(c, iconSearch, "搜索结果", a.searched)
			}
			a.mineSidebar(c)
		})
	})
}

// sidebarResizeHandle lets the listener drag the sidebar's right border
// within [minSidebar, maxSidebar], saving the chosen width when released.
func (a *app) sidebarResizeHandle(c *ui.Context, x float32) {
	h := ui.Box(c.Key("sidebar-resize")).Absolute().Top(0).Bottom(playerBarHeight + 8).
		Left(x - 4).Width(8).Cursor(ui.CursorResizeColumn).Label("调整侧栏宽度")
	dx, _, dragging := h.Dragged()
	if dragging {
		if !a.sidebarResizing {
			a.sidebarResizing = true
			a.sidebarDragRaw = a.targetSidebarWidth()
		}
		if dx != 0 {
			a.sidebarDragRaw += dx
			a.settings.SidebarWidth = clampSidebarWidth(a.sidebarDragRaw)
		}
	} else if a.sidebarResizing {
		a.sidebarResizing = false
		a.settings.save()
	}
	line := ui.Transparent
	switch {
	case dragging:
		line = a.pal.accent.Alpha(0.55)
	case h.Hovered():
		line = a.pal.text.Alpha(0.18)
	}
	tint := h.AnimateColor("line", line, hoverFade)
	h.Draw(func(p *ui.Painter, r ui.Rect) {
		if tint.A == 0 {
			return
		}
		p.Fill(ui.Rect{X: r.X + (r.W-2)/2, Y: r.Y, W: 2, H: r.H}, tint, 0)
	})
}

func (a *app) navItem(c *ui.Context, icon *ui.SVG, label string, r route) {
	a.navItemBadge(c, icon, label, r, 0)
}

// navItemBadge is navItem with a count of what came in since it was last
// looked at, shown at its right.
func (a *app) navItemBadge(c *ui.Context, icon *ui.SVG, label string, r route, count int) {
	p := a.pal
	selected := a.route.page == r.page && !a.nowPlaying
	// As wide as the sidebar gives it, its sides kept: a row that took only
	// its words' width would cut the last of them where the display draws
	// the letters a little wider than it measures them.
	b := ui.ButtonBase(c.Key(label)).Label(label).Width(a.sidebarRowWidth()).Height(42).PaddingX(12).Gap(11).Radius(radiusRow).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false)
	bg := ui.Transparent
	switch {
	case selected:
		bg = p.press
	case b.Hovered():
		bg = p.hover
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	color := p.muted
	if selected {
		color = p.accent
	}
	ink := b.AnimateColor("ink", color, ui.Animation{Duration: 120 * time.Millisecond})
	b.Children(func() {
		ui.Icon(c, icon).Size(21, 21).TextColor(ink)
		// The words take what the row has left, rather than just the width
		// they measure: at some display scales the letters drawn are a
		// little wider than measured, and the last would be cut.
		ui.Text(c, label).FontSize(sideFont(13)).TextColor(ink).Grow(1).Shrink(1).MinWidth(0).SingleLine()
		if count > 0 {
			ui.Box(c).Height(18).MinWidth(18).Padding(0, 5).Radius(radiusPill).Background(p.accent).Center().Children(func() {
				ui.Text(c, fmt.Sprint(count)).FontSize(sideFont(9.5)).FontWeight(600).TextColor(p.onAccent).FontFeatures("tnum")
			})
		}
	})
	if b.Clicked() {
		a.open(r)
	}
}

// windowControls draws Windows' minimize, maximize or restore, and close
// buttons at the top right. Over ordinary pages they have no hover box,
// darkening or brightening under the pointer as the official client's do.
// Over Now Playing they stay frameless (no pill container) in crisp white
// with clear per-button hover/press feedback, and fade out while idle.
func (a *app) windowControls(c *ui.Context) {
	if runtime.GOOS != "windows" {
		return
	}
	maximized := a.win != nil && a.win.IsMaximized()
	if a.npOpen {
		w, h := c.Size()
		awake := a.npAwake(c)
		chrome := npChromeStyle(a.npTopRightTone(w, h))
		row := reveal(c, ui.Row(c.Key("window-controls")).Absolute().Top(0).Right(0).Height(topBar(c)).
			AlignItems(ui.Center).Gap(4).Padding(0, npEdgePad(w), 0, 0), awake)
		if !awake {
			row.Cursor(ui.CursorNone)
		}
		row.Children(func() {
			a.npWindowControl(c, "minimize", iconMin, "最小化", false, false, chrome, func() {
				if a.win != nil {
					a.win.Minimize()
				}
			})
			if maximized {
				a.npWindowControl(c, "restore", iconRestore, "还原", false, true, chrome, func() {
					if a.win != nil {
						a.win.Restore()
					}
				})
			} else {
				a.npWindowControl(c, "maximize", iconMax, "最大化", false, true, chrome, func() {
					if a.win != nil {
						a.win.Maximize()
					}
				})
			}
			a.npWindowControl(c, "close", iconX, "关闭", true, false, chrome, func() {
				if a.win != nil {
					a.win.Close()
				}
			})
		})
		return
	}
	ui.Row(c.Key("window-controls")).Absolute().Top(0).Right(0).Height(buttonsHeight).AlignItems(ui.Center).Children(func() {
		a.windowControl(c, "minimize", iconMin, "最小化", false, func() {
			if a.win != nil {
				a.win.Minimize()
			}
		})
		if maximized {
			a.windowControl(c, "restore", iconRestore, "还原", true, func() {
				if a.win != nil {
					a.win.Restore()
				}
			})
		} else {
			a.windowControl(c, "maximize", iconMax, "最大化", true, func() {
				if a.win != nil {
					a.win.Maximize()
				}
			})
		}
		a.windowControl(c, "close", iconX, "关闭", false, func() {
			if a.win != nil {
				a.win.Close()
			}
		})
	})
}

// npWindowControl is one of the three adaptive window buttons over Now
// Playing: light ink over dark backdrops, dark ink over bright/white covers,
// with subtle hover/press feedback (and red fill for close).
func (a *app) npWindowControl(c *ui.Context, key string, icon *ui.SVG, label string, danger, maximize bool, st npChromeColors, action func()) {
	b := ui.ButtonBase(c.Key(key)).Size(36, 36).Radius(radiusRow).
		AlignItems(ui.Center).Justify(ui.Center).FocusRing(false).Label(label)
	if maximize {
		b.MaximizeButton()
	}
	styleNPChrome(b, st, danger)
	b.Children(func() {
		ui.Icon(c, icon).Size(15, 15)
	})
	if b.Clicked() {
		action()
	}
}

// windowControl is one of the window buttons: its glyph is the button's
// whole face, so the button has no fill of its own. The glyph takes the
// page's color, as the official client's do: dark over a light page, where
// it darkens further under the pointer and on the press, and light over a
// dark one, where it brightens.
func (a *app) windowControl(c *ui.Context, key string, icon *ui.SVG, label string, maximize bool, action func()) {
	b := ui.ButtonBase(c.Key(key)).Width(windowButtonWidth).Height(buttonsHeight).
		AlignItems(ui.Center).Justify(ui.Center).FocusRing(false).Label(label)
	if maximize {
		b.MaximizeButton()
	}
	color := a.pal.text.Alpha(0.62)
	switch {
	case b.Pressed():
		color = a.pal.text
	case b.Hovered():
		color = a.pal.text.Alpha(0.88)
	}
	tint := b.AnimateColor("tint", color, ui.Animation{Duration: 110 * time.Millisecond})
	b.Children(func() {
		ui.Icon(c, icon).Size(16, 16).TextColor(tint)
	})
	if b.Clicked() {
		action()
	}
}

// playerBarHeight is the height of the player along the foot of the pages.
const playerBarHeight = 84

// pageGap is the room between the bar over a page and its content.
const pageGap = 7

// insets returns the room the bars over a page take at its top and its
// bottom: pages pad their content by it, and scroll under the bars.
func (a *app) insets(c *ui.Context) (top, bottom float32) {
	top = topBar(c)
	if runtime.GOOS == "darwin" {
		// The edge reaches a little below the traffic lights' strip.
		top += topEdgePad
	}
	return top, playerBarHeight
}

// topEdgePad is the room the edge over a page leaves below the strip, on
// macOS.
const topEdgePad = 6

// buttonsHeight is the height of the window buttons off macOS, which fill
// the edge over a page.
const buttonsHeight = topBarHeight + 2*sidebarPad

// windowButtonWidth is the width of one of Windows' window buttons, as the
// official client draws them: a wide hit area, a small glyph.
const windowButtonWidth = 50

// windowControlsRight is how far the window controls reach in from the
// right edge, where the app draws them.
func windowControlsRight(c *ui.Context) float32 {
	if runtime.GOOS == "windows" {
		return 3 * windowButtonWidth
	}
	return c.TitleBar().Right
}

// topBar returns the height of the strip along the top of the window, as
// tall as the window buttons and the room above and below them, which
// what sits in it centers on.
func topBar(c *ui.Context) float32 {
	if runtime.GOOS != "darwin" {
		// The whole edge, which the buttons fill: what sits in the strip
		// centers on their glyphs.
		return buttonsHeight
	}
	return max(c.TitleBar().Height, topBarHeight)
}

// topBarHeight is the least height of the strip along the top.
const topBarHeight = 40

// startMark marks where a page's content starts, first in what scrolls:
// once it has moved up, content is under the bar at the top.
func (a *app) startMark(c *ui.Context) {
	b := ui.Box(c.Key("start-mark")).Height(0).Bounds()
	if b.W > 0 {
		top, _ := a.insets(c)
		a.underTop = b.Y < top+pageGap-0.5
	}
}

// edgeShown returns how much of a scroll edge shows over el: fully while
// content is under its bar, and none at rest, as AppKit shows its edges.
func edgeShown(el ui.Element, under bool) float32 {
	target := float32(0)
	if under {
		target = 1
	}
	return el.AnimateTo("shown", target, ui.Animation{Duration: 180 * time.Millisecond})
}

// pageTop is the strip over the top of a page, frosting what scrolls under
// it as macOS 26's hard scroll edge does: it drags the window, and holds
// the back button once there is a page to go back to.
func (a *app) pageTop(c *ui.Context) {
	top, _ := a.insets(c)
	edge := ui.Box(c.Key("top-edge")).Absolute().Top(0).Left(0).Right(0).Height(top).DragWindow().
		Material(glass.ScrollEdge{Hard: true, Background: a.pal.bg})
	edge.Opacity(edgeShown(edge, a.underTop))
	ui.Row(c.Key("top-account")).Absolute().Top(sidebarPad).Right(windowControlsRight(c) + sidebarPad).Height(topBarHeight).AlignItems(ui.Center).Children(func() {
		a.accountRow(c)
	})
	if len(a.history) > 0 || len(a.forward) > 0 {
		left := a.pagePadX(c) - 17 // center the 34-point back button on the content edge
		if !a.settings.Sidebar {
			left = sidebarLogoLeft + sidebarLogoWidth + sidebarLogoGap // the same gap after the logo as the search field
		}
		ui.Row(c.Key("nav-history")).Absolute().Top(sidebarPad).Left(left).Height(topBarHeight).AlignItems(ui.Center).Gap(2).
			Transition(ui.ElementTransition{
				Animation: &ui.Snappy,
				Colors:    true,
				Enter:     &ui.Motion{X: -6, Scale: 0.92},
				Exit:      &ui.Motion{X: -4, Scale: 0.94},
			}).Children(func() {
			back := iconButton(c.Key("back"), iconBack, 18, a.pal.muted, "返回").Disabled(len(a.history) == 0)
			backAlpha := float32(1)
			if len(a.history) == 0 {
				backAlpha = 0.35
			}
			if op := back.AnimateTo("disabled-opacity", backAlpha, ui.Animation{Duration: 150 * time.Millisecond}); op < 1 {
				back.Opacity(op)
			}
			if back.Clicked() {
				a.back()
			}
			if len(a.forward) > 0 {
				fwd := iconButton(c.Key("forward"), iconForward, 18, a.pal.muted, "前进").
					Transition(ui.ElementTransition{
						Animation: &ui.Snappy,
						Colors:    true,
						Enter:     &ui.Motion{X: -6, Scale: 0.9},
						Exit:      &ui.Motion{X: -4, Scale: 0.92},
					})
				if fwd.Clicked() {
					a.goForward()
				}
			}
		})
	}
}

// FM can skip pixels hidden under the card once this fade has finished.
const pageEnterDuration = 180 * time.Millisecond

func (a *app) content(c *ui.Context) {
	// A new page starts at its top. Not as it is opened: a control in a
	// list, as a page's tabs in its header, opens it as the list builds.
	if a.scrolled != a.route {
		a.trackList, a.pageScroll, a.scrolled = ui.ListState{}, ui.ScrollState{}, a.route
	}
	// Pages mark where their content is, as they scroll.
	a.underTop = false
	enter := &ui.Motion{Y: 6}
	if a.route.page == pageFM {
		// Full-pane aurora backdrop fades in flush with all four edges.
		enter = &ui.Motion{}
	}
	ui.Column(c.Key(keyOf(a.route))).Fill().Grow(1).MinHeight(0).Transition(ui.ElementTransition{
		Duration: pageEnterDuration,
		Colors:   true,
		Enter:    enter,
	}).Children(func() {
		switch a.route.page {
		case pageHome:
			a.homePage(c)
		case pageDaily:
			a.dailyPage(c)
		case pageCharts:
			a.chartsPage(c)
		case pagePlaylist:
			a.playlistPage(c)
		case pageSearch:
			a.searchPage(c)
		case pageFM:
			a.fmPage(c)
		case pageArtist:
			a.artistPage(c)
		case pageAlbum:
			a.albumPage(c)
		case pageCollected:
			a.collectedPage(c)
		case pageUser:
			a.userPage(c)
		case pagePodcast:
			a.podcastPage(c)
		case pagePodcasts:
			a.podcastsPage(c)
		case pageLocal:
			a.localPage(c)
		case pageBili:
			a.biliPage(c)
		case pageBiliPlaylist:
			a.biliPlaylistPage(c)
		}
	})
}

// centered shows a message, with a retry button if retry is set: what a
// page shows in place of what failed to load.
func (a *app) centered(c *ui.Context, err string, retry func()) {
	top, bottom := a.insets(c)
	ui.Column(c).Grow(1).Padding(top, 0, bottom, 0).Center().Gap(12).Children(func() {
		ui.Text(c, err).TextColor(a.pal.muted).FontSize(14)
		if retry != nil && ui.Button(c, "重试").Clicked() {
			retry()
		}
	})
}

// Loading what the pages show.

var dailySongs = netease.DailySongs

func (a *app) loadHome() {
	a.homeLoading, a.homeErr = true, ""
	a.homeSeq++
	seq, profile := a.homeSeq, a.profile
	options := trackfilter.Options{
		ByDate:  a.settings.FilterDaily,
		ByAI:    a.settings.FilterAI,
		Blocked: a.blockedArtists(),
	}
	current := func() bool {
		return a.homeSeq == seq && a.profile == profile &&
			a.settings.FilterDaily == options.ByDate && a.settings.FilterAI == options.ByAI
	}
	fetchDaily := dailySongs
	at := time.Now()
	if profile != nil {
		go func() {
			rec, err := netease.RecommendedPlaylists()
			a.post(func() {
				if err == nil && a.homeSeq == seq && a.profile == profile {
					a.recPlaylists = rec
				}
			})
		}()
	}
	go func() {
		daily, err := fetchDaily()
		kept := a.filter.Apply(daily, options)
		a.post(func() {
			if !current() {
				return
			}
			a.homeLoading = false
			if err != nil && len(a.daily) == 0 {
				a.homeErr = "无法连接网易云音乐，请检查网络"
				return
			}
			a.homeErr = ""
			a.daily = kept
			a.homeAt = at
			a.pruneDaily(func(s netease.Track) bool {
				if a.hasBlockedArtist(s) {
					return true
				}
				if !options.ByDate || s.ProgramID != 0 || s.ID < 0 {
					return false
				}
				// An album still unknown after the batch gets a follow-up lookup.
				t, known := a.albumTime(s.Album.ID)
				return known && t >= blockCutoff.UnixMilli()
			})
			if options.ByAI {
				go func(songs []netease.Track) {
					a.filter.ResolveAI(songs)
					a.post(func() {
						if current() && a.homeAt == at {
							a.pruneDaily(a.filter.IsAI)
						}
					})
				}(a.daily)
			}
		})
	}()
}

// freshenHome loads the home page again once NetEase has picked the day's
// songs anew since it last did: the app may stay open overnight.
func (a *app) freshenHome() {
	if !a.homeLoading && !a.homeAt.IsZero() && dailyRenewed(a.homeAt, time.Now()) {
		a.loadHome()
	}
}

// beijing is NetEase's time, without daylight saving.
var beijing = time.FixedZone("CST", 8*60*60)

// dailyRenewed reports whether NetEase has picked new daily songs between
// loaded and now. It does at 6:00, Beijing time.
func dailyRenewed(loaded, now time.Time) bool {
	b := now.In(beijing)
	six := time.Date(b.Year(), b.Month(), b.Day(), 6, 0, 0, 0, beijing)
	if b.Before(six) {
		six = six.AddDate(0, 0, -1)
	}
	return loaded.Before(six)
}

// requestPlay keeps the newest asynchronous play request and the selection it began with.
func (a *app) requestPlay(r route) {
	a.pendingPlay, a.pendingTrack = r, a.pl.Current()
	a.radioStarting = ""
}

func (a *app) takePlay(r route) bool {
	if a.pendingPlay != r {
		return false
	}
	a.pendingPlay = route{}
	return a.pendingTrack == a.pl.Current()
}

func (a *app) loadPlaylist(id int64, thenPlay bool) {
	r := route{page: pagePlaylist, id: id}
	if thenPlay {
		a.requestPlay(r)
	}
	if pl := a.playlists[id]; pl != nil {
		if thenPlay && a.takePlay(r) {
			a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
		}
		return
	}
	if a.loadingPl[id] {
		return
	}
	a.loadingPl[id] = true
	delete(a.plErr, id)
	go func() {
		pl, err := netease.PlaylistDetail(id)
		a.post(func() {
			delete(a.loadingPl, id)
			if err != nil {
				a.plErr[id] = "歌单加载失败"
				return
			}
			a.mergeLocalAdds(pl)
			a.playlists[id] = pl
			if a.takePlay(r) {
				a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
			}
		})
	}()
}

func firstPlayable(tracks []netease.Track) int {
	for i := range tracks {
		if tracks[i].Playable() {
			return i
		}
	}
	return 0
}

// mineSidebar is 我的歌单: the playlists of the site, made and collected,
// or the ones made here from videos, the switch between them at its head.
func (a *app) mineSidebar(c *ui.Context) {
	ui.Row(c.Key("我的歌单")).Width(a.sidebarRowWidth()).Height(30).PaddingX(12).AlignItems(ui.Center).Margin(12, 0, 14, 0).Children(func() {
		a.mineSourceSwitch(c)
	})
	ui.Column(c.Key(a.mineSrc)).Gap(4).Transition(ui.ElementTransition{
		Animation: &ui.Snappy,
		Colors:    true,
		Enter:     &ui.Motion{Y: 6},
		Exit:      &ui.Motion{Y: -4},
	}).Children(func() {
		if a.mineSrc == mineBili {
			kept := a.biliKept()
			a.sideGroup(c, "哔哩哔哩歌单", &a.biliPLCollapsed, func() { a.openBiliNew() })
			if !a.biliPLCollapsed {
				a.sideGroupBody(c, "bili-pl-rows", func() { a.biliPlaylistRows(c, kept) })
			}
			return
		}
		a.sideGroup(c, "创建的歌单", &a.mineListCollapsed, func() { a.newPlaylist(nil) })
		if !a.mineListCollapsed {
			a.sideGroupBody(c, "mine-pl-rows", func() { a.playlistRows(c, a.mine, true) })
		}
		a.sideGroup(c, "收藏的歌单", &a.savedCollapsed, nil)
		if !a.savedCollapsed {
			a.sideGroupBody(c, "saved-pl-rows", func() { a.playlistRows(c, a.saved, false) })
		}
	})
}

// sideGroupBody wraps the playlist rows under a collapsible sidebar group so
// expanding and folding glide smoothly along height while keeping rowPitch.
func (a *app) sideGroupBody(c *ui.Context, key string, fn func()) {
	ui.Column(c.Key(key)).Gap(4).Transition(ui.ElementTransition{
		Animation: &ui.Snappy,
		Colors:    true,
		Enter:     &ui.Motion{Collapse: true},
		Exit:      &ui.Motion{Collapse: true},
	}).Children(fn)
}

// mineSourceSwitch is the full-width text switch between NetEase and Bilibili
// playlists: two equal centered labels parted by a hairline, with only a
// sliding accent underline marking the active side.
func (a *app) mineSourceSwitch(c *ui.Context) {
	p := a.pal
	labels := []string{"网易云音乐", "哔哩哔哩"}
	a11y := []string{"看网易云歌单", "看哔哩哔哩歌单"}
	fontSize := sideFont(11.5)
	barW := make([]float32, len(labels))
	for i, l := range labels {
		w, _ := c.MeasureText(0, ui.Span{Text: l, Size: fontSize})
		barW[i] = max(24, float32(math.Round(float64(w*0.56))))
	}
	sep := ui.RGBA(0, 0, 0, 0.14)
	if p.dark {
		sep = ui.RGBA(255, 255, 255, 0.16)
	}
	parts := ui.SegmentedBase(c.Key("mine-src"), &a.mineSrc, len(labels))
	at := parts.Track.AnimateTo("at", float32(a.mineSrc), ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.08}})
	parts.Track.Grow(1).Height(30).Draw(func(pt *ui.Painter, r ui.Rect) {
		pt.Fill(ui.Rect{X: r.X + r.W/2 - 0.5, Y: r.Y + (r.H-12)/2, W: 1, H: 12}, sep, 0.5)
		half := r.W / float32(len(labels))
		cx := r.X + half*(0.5+at)
		w := barW[0] + (barW[1]-barW[0])*at
		pt.Fill(ui.Rect{X: cx - w/2, Y: r.Y + r.H - 2, W: w, H: 2}, p.accent, 1)
	}).Children(func() {
		for i, l := range labels {
			seg := parts.Segment(i).Grow(1).Height(30).Center().Radius(radiusTile).Label(a11y[i])
			color := p.muted
			if seg.Hovered() {
				color = p.text
			}
			seg.Children(func() {
				txt := ui.Text(c, l).FontSize(fontSize).SingleLine()
				txt.TextColor(txt.AnimateColor("ink", color, hoverFade))
			})
		}
	})
}

// sideGroup is a heading of the sidebar's playlists: its name and the arrow
// that folds it, with a way to make one beside it.
func (a *app) sideGroup(c *ui.Context, title string, collapsed *bool, plus func()) {
	p := a.pal
	row := ui.Row(c.Key(title)).Width(a.sidebarRowWidth()).AlignItems(ui.Center).Margin(8, 0, 2, 0).
		Transition(ui.ElementTransition{Animation: &ui.Snappy, Position: true})
	if plus != nil {
		row.Gap(4)
	}
	row.Children(func() {
		b := ui.ButtonBase(c.Key("toggle")).Grow(1).Height(32).PaddingX(12).Gap(6).Radius(radiusRow).
			AlignItems(ui.Center).Justify(ui.Start).Role(ui.RoleDisclosure).Label(title)
		if b.Clicked() {
			*collapsed = !*collapsed
		}
		b.Expanded(!*collapsed)
		hb := ui.Transparent
		if b.Hovered() {
			hb = p.hover
		}
		b.Background(b.AnimateColor("bg", hb, ui.Animation{Duration: 120 * time.Millisecond}))
		deg := float32(90)
		if *collapsed {
			deg = 0
		}
		rot := b.AnimateTo("chevron", deg, ui.Snappy)
		b.Children(func() {
			ui.Text(c, title).FontSize(sideFont(11.5)).TextColor(p.faint).Grow(1).SingleLine()
			ui.Icon(c.Key("arrow"), iconForward).Size(15, 15).TextColor(p.faint).Rotate(rot)
		})
		if plus != nil {
			if iconButton(c.Key("new"), iconPlus, 15, p.faint, "新建歌单").Size(28, 28).Radius(radiusTile).Clicked() {
				plus()
			}
		} else {
			// Transparent click-absorbing gutter matching the 4px gap + 28px "+"
			// button so clicks here toggle the section instead of dragging the window.
			if ui.Box(c.Key("gutter")).Size(32, 32).Clicked() {
				*collapsed = !*collapsed
			}
		}
	})
}

// which playlists the sidebar's 我的歌单 lists.
const (
	mineSite = iota
	mineBili
)
