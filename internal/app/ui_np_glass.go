package app

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// npGlassWide reports whether the window has room for the lyrics beside the
// player; a narrower one opens them as a sheet.
func npGlassWide(w, h float32) bool {
	return w >= 920 && w/h >= 1.15
}

// 流光玻璃 (Spatial Fluid Mesh & Liquid Glass).
// Combines a 4-pole OKLCH fluid mesh shader derived from the active cover with
// native Liquid Glass frosted surfaces, the tactile 3D tilt/fling album cover,
// and full-height synced YRC lyrics. Adapts natively to both Light and Dark themes.
func (a *app) npGlassView(c *ui.Context, stage ui.Element, tr *netease.Track, art *artwork, tint, accent ui.Color, w, h float32) {
	dark := a.pal.dark
	awake := a.npAwake(c)
	reduceMotion := c.Preferences().ReduceMotion
	playing := a.pl.Playing()
	pal := npFluidPalette(art, tint, dark)

	// Full-bleed 4-pole fluid mesh backdrop (cached to a compact GPU canvas).
	ui.Box(c.Key("glass-bg")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().
		Draw(func(p *ui.Painter, r ui.Rect) {
			energy, _ := a.npStepAudioEnergy(p.Now(), reduceMotion)
			a.npAmbient.draw(p, r, npAmbientFluid, dark, pal, playing, reduceMotion, energy)
		})

	// Adaptive ink and Liquid Glass material tokens for Dark vs Light mode.
	var (
		ink, soft, dim, glassTint, glassRim, glassShade ui.Color
		scrubTrack, scrubFill, badgeCol, hoverBg        ui.Color
	)
	likeTint, _ := accentColors(a.settings.AccentColor, dark)
	if dark {
		ink = white
		soft = white.Alpha(0.76)
		dim = white.Alpha(0.46)
		glassTint = ui.RGBA(18, 20, 28, 0.34)
		glassRim = white.Alpha(0.18)
		glassShade = ui.RGBA(0, 0, 0, 0.42)
		scrubTrack = white.Alpha(0.18)
		scrubFill = accent
		badgeCol = npDarkBadgeFg
		hoverBg = white.Alpha(0.08)
	} else {
		ink = ui.RGB(22, 23, 28)
		soft = ink.Alpha(0.72)
		dim = ink.Alpha(0.44)
		glassTint = ui.RGBA(255, 255, 255, 0.56)
		glassRim = white.Alpha(0.82)
		glassShade = ui.RGBA(20, 30, 52, 0.14)
		scrubTrack = ink.Alpha(0.14)
		scrubFill = tint.Mix(ink, 0.42)
		badgeCol = npLightBadgeFg
		hoverBg = ink.Alpha(0.06)
	}

	// Subtle top-left collapse pill — single exit control, frameless & tactile.
	topY := max(14, (topBar(c)-34)/2)
	edge := npEdgePad(w)
	topLeft := ui.Row(c.Key("glass-top-left")).Absolute().Top(topY).Left(edge).Gap(8).AlignItems(ui.Center)
	topLeft.Children(func() {
		colBtn := ui.ButtonBase(c.Key("np-info-toggle")).Size(34, 34).Radius(radiusPill).Center().
			Material(glass.Glass{Style: glass.Regular, Clarity: 0.40, Tint: glassTint, Interactive: true}).
			Border(1, glassRim).Shadow(0, 6, 16, -6, glassShade).
			TextColor(soft).FocusRing(false).Label("收起正在播放")
		colBtn.Children(func() { ui.Icon(c, iconDown).Size(17, 17) })
		if colBtn.Clicked() {
			a.nowPlaying = false
		}
		if r := a.pl.Radio(); r != "" {
			a.radioChip(c, r, ink)
		}
	})

	wide := npGlassWide(w, h)
	padX := clampRange(w*0.048, 28, 68)
	padTop := max(topBar(c)+18, h*0.082)
	padBot := clampRange(h*0.068, 28, 56)

	lyricsCfg := styledLyricsConfig{
		place:         npStyleGlass,
		size:          clampRange(min(w, h)*0.034, 20, 28),
		weight:        700,
		lineHeight:    1.30,
		letterSpacing: -0.35,
		transSize:     clampRange(min(w, h)*0.020, 14, 17),
		align:         ui.Start,
		ink:           ink,
		activeInk:     ink,
		transInk:      soft,
		accent:        scrubFill,
		dimAlpha:      0.30,
		hoverBg:       hoverBg,
		lineGap:       6,
		padTop:        clampRange(h*0.05, 16, 44),
		padBottom:     h * 0.42,
		padX:          12,
		scrollAnchor:  0.30,
	}

	if wide {
		leftW := clampRange(w*0.37, 348, 430)
		gap := clampRange(w*0.026, 20, 34)
		row := ui.Row(c.Key("glass-split")).Absolute().
			Top(padTop).Bottom(padBot).Left(padX).Right(padX).Gap(gap).AlignItems(ui.Stretch)
		row.Children(func() {
			// Left Liquid Glass player deck card.
			leftCard := ui.Column(c.Key("glass-deck")).Width(leftW).Shrink(0).Radius(26).Clip().
				Material(glass.Glass{Style: glass.Regular, Clarity: 0.42, Tint: glassTint}).
				Border(1, glassRim).Shadow(0, 24, 54, -18, glassShade).
				Padding(26, 26, 22, 26).Gap(16).AlignItems(ui.Stretch)
			leftCard.Children(func() {
				// Center the tactile 3D tilt-and-fling square album cover.
				availH := h - padTop - padBot
				coverSize := min(leftW-44, max(190, availH*0.48), 336)
				ui.Box(c.Key("glass-art-slot")).Grow(1).MinHeight(coverSize).Center().Children(func() {
					a.npCover(c, tr, art, coverSize)
				})

				// Track title, artist links, and inline actions.
				ui.Row(c.Key("glass-meta")).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).AlignItems(ui.Start).Children(func() {
						ui.Text(c, tr.Name).FontSize(22).FontWeight(700).LetterSpacing(-0.3).
							SingleLine().TextColor(ink)
						a.artistLinks(c, tr, soft, ink).FontSize(14.5).SingleLine()
					})
					if tr.ID > 0 || tr.ProgramID != 0 {
						a.likeButton(c.Key("like"), tr, 20, soft, likeTint)
					}
					if tr.ProgramID == 0 && tr.ID > 0 {
						a.collectButton(c, tr, soft)
					} else if tr.ID < 0 {
						if iconButton(c.Key("collect"), iconCollect, 20, soft, "添加到歌单").Clicked() {
							a.plAdding = playlistAdding{open: true, track: *tr}
						}
					}
				})

				// Scrubber + tabular timestamps.
				a.npScrubberWithTimes(c, scrubTrack, scrubFill, dim, "")

				// Transport cluster.
				ui.Box(c).Padding(2, 0, 0, 0).Center().Children(func() {
					a.transport(c, ink, dim, scrubFill, 23)
				})
			})

			// Right Liquid Glass synced lyrics surface.
			rightCard := ui.Column(c.Key("glass-lyrics-card")).Grow(1).MinWidth(0).Radius(26).Clip().
				Material(glass.Glass{Style: glass.Regular, Clarity: 0.48, Tint: glassTint}).
				Border(1, glassRim).Shadow(0, 24, 54, -18, glassShade).
				Padding(18, 22, 16, 22).Gap(8).AlignItems(ui.Stretch)
			rightCard.Children(func() {
				// Delicate card header: album & stream info + live mini spectrum + tools.
				ui.Row(c.Key("glass-lyrics-head")).Height(36).PaddingX(8).Gap(10).AlignItems(ui.Center).Children(func() {
					// Subtle 5-bar audio level pill while playing.
					ui.Box(c.Key("glass-eq")).Size(18, 14).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
						_, active := a.npStepAudioEnergy(p.Now(), reduceMotion)
						drawBars(p, r, &a.npBars, 5, scrubFill.Alpha(0.88), 2.5)
						if active {
							p.AnimationFrameRate(30)
						}
					})
					metaText := tr.Album.Name
					if metaText == "" {
						metaText = npStreamSpec(a.pl.Stream())
					}
					ui.Text(c, metaText).FontSize(13).FontWeight(600).TextColor(soft).SingleLine().Grow(1).Shrink(1).MinWidth(0)
					qualityBadge(c, a.pl.Stream(), badgeCol)
					if tr.ProgramID != 0 {
						a.paneButton(c, paneProgram, iconInfo, "简介", true, ink, soft)
						if a.captionsShown() {
							a.paneButton(c, paneCaptions, iconCaptions, "字幕", true, ink, soft)
						}
					}
					a.npStyleButton(c, ink, soft)
					a.drawerButton(c, ink, soft)
					a.volumeButton(c.Key("volume"), soft)
				})

				// Hairline divider separating header from lyrics scroll.
				ui.Box(c).Height(1).Shrink(0).MarginX(8).Background(ink.Alpha(0.08))

				// Synced lyrics pane.
				a.styledLyricsPane(c, tr, lyricsCfg, h)

				// Crisp subtle footer metadata line.
				ui.Row(c.Key("glass-foot")).Height(24).PaddingX(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, npStreamSpec(a.pl.Stream())).Font(deckMonoFont()).FontSize(11).FontWeight(600).
						LetterSpacing(0.6).TextColor(dim).SingleLine()
					ui.Box(c).Grow(1)
					ui.Text(c, "TRACK "+a.npTrackIndexLabel()).Font(deckMonoFont()).FontSize(11).FontWeight(600).
						LetterSpacing(0.6).FontFeatures("tnum").TextColor(dim).SingleLine()
				})
			})
		})
	} else {
		// Square / compact layout: single centered Liquid Glass player jewel.
		cardW := min(w-2*padX, 460)
		cardH := min(h-padTop-padBot, 660)
		center := ui.Box(c.Key("glass-compact-wrap")).Absolute().
			Top(padTop).Bottom(padBot).Left(padX).Right(padX).Center()
		center.Children(func() {
			card := ui.Column(c.Key("glass-compact-card")).Width(cardW).Height(cardH).Radius(28).Clip().
				Material(glass.Glass{Style: glass.Regular, Clarity: 0.42, Tint: glassTint}).
				Border(1, glassRim).Shadow(0, 24, 56, -18, glassShade).
				Padding(24, 24, 20, 24).Gap(14).AlignItems(ui.Stretch)
			card.Children(func() {
				coverSize := min(cardW-48, max(160, cardH*0.44), 280)
				ui.Box(c).Grow(1).MinHeight(coverSize).Center().Children(func() {
					a.npCover(c, tr, art, coverSize)
				})
				ui.Column(c).AlignItems(ui.Center).Gap(3).Children(func() {
					ui.Text(c, tr.Name).FontSize(22).FontWeight(700).SingleLine().TextColor(ink).TextAlign(ui.Center)
					a.artistLinks(c, tr, soft, ink).FontSize(14).SingleLine()
				})
				a.npScrubberWithTimes(c, scrubTrack, scrubFill, dim, "")
				ui.Box(c).Center().Children(func() { a.transport(c, ink, dim, scrubFill, 22) })
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					a.npTrackActionButtons(c, tr, ink, soft, likeTint, badgeCol)
					ui.Box(c).Grow(1)
					lyrOn := a.npPane == paneLyrics
					lb := barButton(c, "toggle-lyrics", lyrOn, coverOverlayLabel(lyrOn), ink, soft)
					lb.Children(func() { ui.Icon(c, iconLyrics).Size(17, 17) })
					if lb.Clicked() {
						if lyrOn {
							a.choosePane(paneCover)
						} else {
							a.choosePane(paneLyrics)
						}
					}
					a.npStyleButton(c, ink, soft)
					a.drawerButton(c, ink, soft)
					a.volumeButton(c.Key("volume"), soft)
				})
			})
		})
		if a.npPane == paneLyrics {
			sheetBg := ui.RGBA(14, 16, 22, 0.88)
			if !dark {
				sheetBg = ui.RGBA(248, 249, 252, 0.92)
			}
			lyricsCfg.place = npStyleGlass + "-sheet"
			a.npCompactLyricsSheet(c, tr, lyricsCfg, w, h, sheetBg, glassRim)
		}
	}

	a.npCommonOverlays(c, tr, w, h, awake)
}
