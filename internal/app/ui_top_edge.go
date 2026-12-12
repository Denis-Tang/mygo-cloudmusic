package app

import (
	"image"
	"math"
	"runtime"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// topMistCache holds cached white premultiplied alpha feather masks for the
// Progressive Mist top scroll edge (with and without a soft left-edge feather
// next to an open sidebar), tinted dynamically per frame via ImageOptions.Tint.
type topMistCache struct {
	full        *ui.Bitmap
	leftFeather *ui.Bitmap
}

func (a *app) topMistMaskBitmap(softLeft bool) *ui.Bitmap {
	if softLeft && a.topMistTex.leftFeather != nil {
		return a.topMistTex.leftFeather
	}
	if !softLeft && a.topMistTex.full != nil {
		return a.topMistTex.full
	}
	const w, h = 256, 96
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for iy := range h {
		y := (float64(iy) + 0.5) / float64(h)
		// Smooth plateau behind top controls followed by a gentle nonlinear
		// descent to 0 so there is never a hard horizontal cut or hairline.
		v := math.Pow(1.0-arcSmoothstep(0.06, 1.0, y), 1.65)
		for ix := range w {
			aVal := v
			if softLeft {
				x := (float64(ix) + 0.5) / float64(w)
				// Gently feather the leftmost ~3.5% (~20-35 DIPs) so the mist
				// never forms a sharp vertical seam next to the sidebar.
				lf := 0.45 + 0.55*arcSmoothstep(0.0, 0.035, x)
				aVal *= lf
			}
			u8 := uint8(math.Round(arcClamp01(aVal) * 255))
			off := img.PixOffset(ix, iy)
			img.Pix[off+0] = u8
			img.Pix[off+1] = u8
			img.Pix[off+2] = u8
			img.Pix[off+3] = u8
		}
	}
	bmp := ui.NewBitmap(img)
	if softLeft {
		a.topMistTex.leftFeather = bmp
	} else {
		a.topMistTex.full = bmp
	}
	return bmp
}

// pageTop is the top navigation overlay above the active page. Depending on
// settings.TopEdgeStyle, it renders either:
//   - topEdgeMist: progressive variable blur + OKLCH backdrop-harmonized mist
//     feather driven continuously by scrollY (zero hard edge or vertical seam).
//   - topEdgeIslands: frameless canvas with a whisper-soft top veil and
//     floating Liquid Glass capsules condensing around the top controls.
func (a *app) pageTop(c *ui.Context) {
	top, _ := a.insets(c)
	// Keep window dragging strictly on the top bar height so feathered visual
	// layers below it never swallow pointer events on page content.
	ui.Box(c.Key("top-drag")).Absolute().Top(0).Left(0).Right(0).Height(top).DragWindow()

	style := a.settings.topEdgeStyle()
	if style == topEdgeIslands {
		a.pageTopIslands(c, top)
		return
	}
	a.pageTopMist(c, top)
}

// pageTopMist draws Scheme 1 (Progressive Mist): a continuous scroll-linked
// progressive Gaussian blur paired with an OKLCH cover-harmonized feathered
// mist veil, leaving zero hairline and zero sidebar vertical seam.
func (a *app) pageTopMist(c *ui.Context, top float32) {
	prog := float32(arcSmoothstep(0, 88, float64(a.scrollY)))
	if a.scrollY <= 0.5 {
		prog = 0
	}
	mistH := top + 32
	if prog > 0.005 {
		harm := a.arcBackdropTint()
		deepMix := float32(arcSmoothstep(100, 260, float64(a.scrollY)))
		mistColor := harm.Mix(a.pal.bg, deepMix)
		topAlpha := float32(0.80)
		if a.pal.dark {
			topAlpha = 0.84
		}
		tint := mistColor.Alpha(topAlpha * prog)
		mask := a.topMistMaskBitmap(a.sidebarWidth() > 0)

		ui.Box(c.Key("top-edge-blur")).Absolute().Top(0).Left(0).Right(0).Height(mistH).PassThrough().
			Material(glass.Blur{
				Radius: 10,
				Mask:   &ui.LinearGradient{From: ui.RGBA(0, 0, 0, 1), To: ui.Transparent, Angle: 180},
			}).Opacity(prog * 0.96)

		ui.Box(c.Key("top-edge")).Absolute().Top(0).Left(0).Right(0).Height(mistH).PassThrough().
			Draw(func(pt *ui.Painter, r ui.Rect) {
				pt.ImageRegion(mask, ui.Rect{}, r, ui.ImageOptions{Tint: tint})
			})
	}
	a.pageTopAccount(c)
	a.pageTopNavHistory(c)
}

// pageTopIslands draws Scheme 3 (Floating Liquid Glass Pills): cancels the
// full-width top bar entirely, leaving a whisper-soft 44px breathing veil and
// condensing native Liquid Glass capsules tightly around the left navigation
// cluster and right account/window controls as content scrolls underneath.
func (a *app) pageTopIslands(c *ui.Context, top float32) {
	pillP := float32(arcSmoothstep(10, 86, float64(a.scrollY)))
	if a.scrollY <= 0.5 {
		pillP = 0
	}
	ctxP := float32(arcSmoothstep(185, 255, float64(a.scrollY)))
	harm := a.arcBackdropTint()

	// Whisper-soft top breathing veil only (no bar shape, no hairline).
	if pillP > 0.005 {
		veilA := float32(0.20)
		if a.pal.dark {
			veilA = 0.24
		}
		ui.Box(c.Key("top-edge")).Absolute().Top(0).Left(0).Right(0).Height(44).PassThrough().
			LinearGradient(ui.LinearGradient{
				Angle: 180,
				Stops: []ui.GradientStop{
					{Color: harm.Alpha(veilA * pillP), At: 0},
					{Color: harm.Alpha(0), At: 1},
				},
			})
	}

	// Right Liquid Glass capsule framing avatar (+ Windows window controls).
	if pillP > 0.005 {
		rightPad := float32(sidebarPad - 2)
		capsuleH := float32(topBarHeight + 4)
		capsuleW := capsuleH
		if runtime.GOOS == "windows" {
			// Wraps the 40px account avatar + 14px gap + 3*50px window buttons
			// cleanly with balanced inner padding on both ends.
			rightPad = 8
			capsuleW = windowControlsRight(c) + sidebarPad + 40 + 6 - rightPad
		}
		a.liquidGlassCapsule(c.Key("right-island-glass"), pillP, harm).
			Absolute().Top(sidebarPad - 2).Right(rightPad).Width(capsuleW).Height(capsuleH).PassThrough()
	}

	a.pageTopAccount(c)
	a.pageTopNavIslands(c, pillP, ctxP, harm)
}

func (a *app) liquidGlassCapsule(c *ui.Context, strength float32, harm ui.Color) ui.Element {
	tint := ui.RGBA(255, 255, 255, 0.24)
	rim := ui.RGBA(255, 255, 255, 0.65)
	shade := ui.RGBA(20, 30, 55, 0.12*strength)
	if a.pal.dark {
		tint = harm.Alpha(0.28)
		rim = ui.RGBA(255, 255, 255, 0.16)
		shade = ui.RGBA(0, 0, 0, 0.36*strength)
	}
	return ui.Box(c).Radius(radiusPill).
		Material(glass.Glass{Style: glass.Regular, Clarity: 0.35, Tint: tint}).
		Border(1, rim.Alpha(strength)).
		Shadow(0, 6, 18, -6, shade).
		Opacity(strength)
}

func (a *app) pageTopAccount(c *ui.Context) {
	ui.Row(c.Key("top-account")).Absolute().Top(sidebarPad).Right(windowControlsRight(c) + sidebarPad).Height(topBarHeight).AlignItems(ui.Center).Children(func() {
		a.accountRow(c)
	})
}

func (a *app) navHistoryLeft(c *ui.Context) float32 {
	left := a.pagePadX(c) - 17 // center the 34-point back button on the content edge
	if !a.settings.Sidebar {
		left = sidebarLogoLeft + sidebarLogoWidth + sidebarLogoGap // the same gap after the logo as the search field
	}
	return left
}

func (a *app) pageTopNavHistory(c *ui.Context) {
	if len(a.history) == 0 && len(a.forward) == 0 {
		return
	}
	ui.Row(c.Key("nav-history")).Absolute().Top(sidebarPad).Left(a.navHistoryLeft(c)).Height(topBarHeight).AlignItems(ui.Center).Gap(2).
		Transition(ui.ElementTransition{
			Animation: &ui.Snappy,
			Colors:    true,
			Enter:     &ui.Motion{X: -6, Scale: 0.92},
			Exit:      &ui.Motion{X: -4, Scale: 0.94},
		}).Children(func() {
		a.navHistoryButtons(c)
	})
}

func (a *app) pageTopNavIslands(c *ui.Context, pillP, ctxP float32, harm ui.Color) {
	hasNav := len(a.history) > 0 || len(a.forward) > 0
	title := a.currentPageTitle()
	showCtx := title != "" && ctxP > 0.02
	if !hasNav && !showCtx {
		return
	}
	padX := float32(0)
	if pillP > 0.005 {
		padX = 6 * pillP
	}
	left := a.navHistoryLeft(c) - padX
	if left < 8 {
		left = 8
	}
	// Paint the left Liquid Glass capsule as a sibling strictly BEFORE
	// nav-history so the refraction shader blurs page content underneath
	// without ever blurring the back chevron or floating page title.
	if pillP > 0.005 {
		w := a.navIsland.Bounds(c).W
		if w <= 0 {
			w = float32(topBarHeight + 4)
		}
		a.liquidGlassCapsule(c.Key("left-island-glass"), pillP, harm).
			Absolute().Top(sidebarPad - 2).Left(left).Width(w).Height(topBarHeight + 4).PassThrough()
	}

	row := ui.Row(c.Key("nav-history")).Bind(&a.navIsland).Absolute().Top(sidebarPad-2).Left(left).Height(topBarHeight+4).
		Padding(0, padX).AlignItems(ui.Center).Gap(4).Radius(radiusPill)

	row.Children(func() {
		if hasNav {
			a.navHistoryButtons(c)
		}
		if showCtx {
			if hasNav {
				ui.Box(c.Key("island-sep")).Width(1).Height(14).Margin(0, 2, 0, 2).
					Background(a.pal.text.Alpha(0.14 * ctxP))
			}
			ui.Text(c.Key("island-title"), title).FontSize(13).FontWeight(600).
				TextColor(a.pal.text).MaxWidth(200).SingleLine().Padding(0, 8, 0, 4).Opacity(ctxP)
		}
	})
}

func (a *app) navHistoryButtons(c *ui.Context) {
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
}

// currentPageTitle returns a concise title for the active collection/detail
// page to display inside the deep-scrolled Liquid Glass island.
func (a *app) currentPageTitle() string {
	switch a.route.page {
	case pageDaily:
		return "每日歌曲推荐"
	case pagePlaylist:
		if pl := a.playlists[a.route.id]; pl != nil {
			return pl.Name
		}
	case pageAlbum:
		if d := a.albums[a.route.id]; d != nil && d.album != nil {
			return d.album.Name
		}
	case pageArtist:
		if d := a.artists[a.route.id]; d != nil && d.profile != nil {
			return d.profile.Name
		}
	case pageBiliPlaylist:
		if pl := a.biliPlaylist(a.route.id); pl != nil {
			return pl.Name
		}
	case pagePodcast:
		if d := a.podcasts[a.route.id]; d != nil && d.podcast != nil {
			return d.podcast.Name
		}
	case pageLocal:
		return "本地音乐"
	case pageCharts:
		return "排行榜"
	}
	return ""
}
