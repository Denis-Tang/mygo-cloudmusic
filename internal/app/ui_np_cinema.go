package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// 声景剧场 (Kinetic Lyric Cinema & Acoustic Halo).
// A pure, theatrical lyric stage bathed in a deep cover-harmonized acoustic
// halo shader that breathes subtly with real-time audio energy. Centered
// monumental typography with progressive distance fade puts the voice and words
// first; the sleek bottom cinema dock with glowing mini album jewel auto-hides
// on idle for uninterrupted listening.
func (a *app) npCinemaView(c *ui.Context, stage ui.Element, tr *netease.Track, art *artwork, tint, accent ui.Color, w, h float32) {
	awake := a.npAwake(c)
	reduceMotion := c.Preferences().ReduceMotion
	playing := a.pl.Playing()
	sharp := a.npCoverSharp(tr, art, w, h)
	pal := npCinemaPalette(art, tint)

	// Deep nocturnal acoustic halo stage shader (cached GPU canvas, 0 idle frames).
	ui.Box(c.Key("cinema-bg")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().
		Draw(func(p *ui.Painter, rc ui.Rect) {
			energy, _ := a.npStepAudioEnergy(p.Now(), reduceMotion)
			a.npAmbient.draw(p, rc, npAmbientCinema, true, pal, playing, reduceMotion, energy)
		})

	ink := white
	soft := white.Alpha(0.76)
	dim := white.Alpha(0.44)
	likeTint, _ := accentColors(a.settings.AccentColor, true)
	haloAccent := rgb3Color(pal.poleC, 1)

	// Re-arm idle timer when awake and unpinned so cinema controls soften away.
	if awake && !a.npBarPinned() {
		c.After(npIdle - c.Now().Sub(a.npActiveAt) + 10*time.Millisecond)
	}

	// Optional subtle top-center stage header (track mode / radio chip) — fades while resting.
	topH := topBar(c)
	topStrip := reveal(c, ui.Row(c.Key("cinema-top")).Absolute().Top(max(12, (topH-30)/2)).
		Left(npEdgePad(w)).Right(npEdgePad(w)+windowControlsRight(c)).Height(30).
		AlignItems(ui.Center).Justify(ui.Center).Gap(10), awake)
	topStrip.Children(func() {
		if r := a.pl.Radio(); r != "" {
			a.radioChip(c, r, ink)
		} else {
			ui.Text(c, tr.Name+"  ·  "+tr.ArtistNames()).FontSize(12.5).FontWeight(500).
				LetterSpacing(0.4).TextColor(white.Alpha(0.46)).SingleLine().Shrink(1).MinWidth(0)
		}
	})

	// Monumental centered lyric stage (or radiant instrumental medallion when no lyrics).
	lines, loaded := a.pl.Lyrics()
	barReserve := float32(playerBarHeight + 54)
	if !awake {
		barReserve = 62
	}
	stagePadX := max(npEdgePad(w)+16, (w-min(w*0.78, 860))/2)
	lyricBox := ui.Column(c.Key("cinema-stage")).Absolute().
		Top(topH + 18).Bottom(barReserve).Left(stagePadX).Right(stagePadX).AlignItems(ui.Stretch)

	if len(lines) == 0 && loaded {
		// Pure instrumental cinema centerpiece: glowing floating album jewel surrounded by acoustic halo rings.
		lyricBox.Center().Children(func() {
			dimQ, _ := a.quietShown(c, lyricBox, tr, lines, loaded)
			medallion := ui.Column(c.Key("cinema-instrumental")).Center().Gap(22)
			quietUnder(medallion, dimQ)
			medallion.Children(func() {
				artS := clampRange(min(w, h)*0.30, 180, 250)
				ui.Box(c.Key("cinema-medallion")).Size(artS+90, artS+90).Center().
					Draw(func(p *ui.Painter, rc ui.Rect) {
						energy, active := a.npStepAudioEnergy(p.Now(), reduceMotion)
						cx, cy := rc.X+rc.W/2, rc.Y+rc.H/2
						for i := range 3 {
							rr := artS*0.54 + float32(i+1)*18 + energy*float32(i+1)*9
							aRing := (0.20 - float32(i)*0.055) * (0.65 + 0.55*energy)
							p.Stroke(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, haloAccent.Alpha(aRing), rr, 1.1)
						}
						if active {
							p.AnimationFrameRate(30)
						}
					}).
					Children(func() {
						ui.Box(c).Size(artS, artS).Radius(18).
							Shadow(0, 26, 60, -14, ui.RGBA(0, 0, 0, 0.65)).
							Border(1, white.Alpha(0.18)).
							Draw(func(p *ui.Painter, rc ui.Rect) {
								p.Fill(rc, white.Alpha(0.08), 18)
								if sharp != nil {
									p.Clip(rc, 18, func() { p.Image(sharp, rc, ui.Cover) })
								}
								p.Stroke(rc, white.Alpha(0.20), 18, 1)
							})
					})
				ui.Column(c).Center().Gap(6).Children(func() {
					ui.Text(c, tr.Name).FontSize(clampRange(h*0.042, 26, 36)).FontWeight(700).
						LetterSpacing(-0.4).TextColor(ink).TextAlign(ui.Center).SingleLine()
					a.artistLinks(c, tr, soft, ink).FontSize(16).SingleLine()
					ui.Text(c, "纯音乐，请欣赏").FontSize(14).LetterSpacing(1.4).
						TextColor(haloAccent.Alpha(0.76)).Margin(8, 0, 0, 0)
				})
			})
			a.quietCard(c, dimQ, h*0.18, ink)
		})
	} else {
		// Monumental centered kinetic synced lyrics with progressive depth fade.
		cinemaCfg := styledLyricsConfig{
			place:            npStyleCinema,
			size:             clampRange(min(w, h)*0.050, 26, 40),
			weight:           800,
			lineHeight:       1.28,
			letterSpacing:    -0.5,
			transSize:        clampRange(min(w, h)*0.023, 15, 20),
			align:            ui.Center,
			ink:              white,
			activeInk:        white,
			transInk:         white.Alpha(0.72),
			accent:           haloAccent,
			dimAlpha:         0.24,
			hoverBg:          white.Alpha(0.05),
			progressiveDepth: true,
			lineGap:          14,
			padTop:           clampRange(h*0.16, 48, 128),
			padBottom:        h * 0.44,
			padX:             16,
			scrollAnchor:     0.38,
		}
		lyricBox.Children(func() {
			a.styledLyricsPane(c, tr, cinemaCfg, h)
		})
	}

	// Ultra-fine tapered symmetric acoustic horizon waveform gliding just above the dock.
	waveY := float32(playerBarHeight + 26)
	if !awake {
		waveY = 20
	}
	ui.Box(c.Key("cinema-wave")).Absolute().Left(npEdgePad(w)).Right(npEdgePad(w)).Bottom(waveY).Height(22).PassThrough().
		Draw(func(p *ui.Painter, rc ui.Rect) {
			_, active := a.npStepAudioEnergy(p.Now(), reduceMotion)
			wBar := min(rc.W*0.46, 420)
			bx := rc.X + (rc.W-wBar)/2
			cy := rc.Y + rc.H/2
			const n = 44
			step := wBar / float32(n-1)
			for i := range n {
				// Symmetric frequency mapping with smooth edge envelope fade.
				u := float32(i) / float32(n-1)
				env := float32(math.Sin(float64(u) * math.Pi))
				env = env * env
				dist := float32(math.Abs(float64(u*2 - 1)))
				band := min(len(a.npBars.h)-1, int(dist*float32(len(a.npBars.h)-1)))
				v := a.npBars.h[band]
				bh := max(float32(2.0), min(rc.H, (3.0+rc.H*v*1.15)*env))
				tx := bx + float32(i)*step
				p.Fill(ui.Rect{X: tx - 1.25, Y: cy - bh/2, W: 2.5, H: bh}, haloAccent.Alpha(0.16+0.42*env), 1.25)
			}
			if active {
				p.AnimationFrameRate(30)
			}
		})

	// Sleek bottom cinema dock: glowing mini album jewel + scrubber + minimalist transport.
	edge := npEdgePad(w)
	dock := reveal(c, ui.Column(c.Key("fc-bar")).Absolute().Left(edge).Right(edge).Bottom(14).Height(playerBarHeight+4).
		Radius(20).Background(ui.RGBA(12, 13, 20, 0.74)).Border(1, white.Alpha(0.11)).
		Shadow(0, 20, 48, -14, ui.RGBA(0, 0, 0, 0.65)).Padding(8, 18, 8, 18).Gap(4).AlignItems(ui.Stretch), awake)

	dock.Children(func() {
		// Full-width slim scrubber along the top of the cinema capsule.
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			a.tickTimes(c)
			pos := a.pl.Position()
			if a.coverScrub.active || a.coverScrub.held {
				pos = secs(a.coverScrub.v)
			}
			ui.Text(c, clock(pos)).Font(deckMonoFont()).FontSize(11.5).FontWeight(500).
				FontFeatures("tnum").TextColor(dim).SingleLine()
			ui.Box(c).Grow(1).Children(func() {
				a.scrubber(c.Key("fc-scrub"), &a.coverScrub, white.Alpha(0.16), haloAccent, 14)
			})
			ui.Text(c, clock(a.pl.Duration())).Font(deckMonoFont()).FontSize(11.5).FontWeight(500).
				FontFeatures("tnum").TextColor(dim).SingleLine()
		})

		// Main cinema dock controls row.
		ui.Row(c).Grow(1).AlignItems(ui.Center).Gap(12).Children(func() {
			// Left cluster: collapse + glowing mini album jewel + title & artist + Like.
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Gap(10).AlignItems(ui.Center).Children(func() {
				if iconButton(c.Key("np-info-toggle"), iconDown, 17, soft, "收起正在播放").Clicked() {
					a.nowPlaying = false
				}
				// Glowing mini album jewel.
				ui.Box(c.Key("cinema-jewel")).Size(40, 40).Shrink(0).Radius(8).
					Shadow(0, 0, 18, 0, haloAccent.Alpha(0.45)).
					Draw(func(p *ui.Painter, rc ui.Rect) {
						p.Fill(rc, white.Alpha(0.10), 8)
						if sharp != nil {
							p.Clip(rc, 8, func() { p.Image(sharp, rc, ui.Cover) })
						}
						p.Stroke(rc, white.Alpha(0.24), 8, 0.9)
					})
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).AlignItems(ui.Start).Children(func() {
					ui.Text(c, tr.Name).FontSize(14.5).FontWeight(600).TextColor(ink).SingleLine()
					a.artistLinks(c, tr, soft, ink).FontSize(12.5).SingleLine()
				})
				if tr.ID > 0 || tr.ProgramID != 0 {
					a.likeButton(c.Key("like"), tr, 18, soft, likeTint)
				}
			})

			// Center cluster: clean minimalist transport.
			a.transport(c, ink, dim, haloAccent, 22)

			// Right cluster: Quality badge + Collect + Style Switcher + More Drawer + Volume.
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Justify(ui.End).AlignItems(ui.Center).Gap(6).Children(func() {
				qualityBadge(c, a.pl.Stream(), npDarkBadgeFg)
				if tr.ProgramID != 0 {
					a.paneButton(c, paneProgram, iconInfo, "简介", true, ink, soft)
					if a.captionsShown() {
						a.paneButton(c, paneCaptions, iconCaptions, "字幕", true, ink, soft)
					}
				} else if tr.ID > 0 {
					a.collectButton(c, tr, soft)
				} else if tr.ID < 0 {
					if iconButton(c.Key("collect"), iconCollect, 19, soft, "添加到歌单").Clicked() {
						a.plAdding = playlistAdding{open: true, track: *tr}
					}
				}
				a.npStyleButton(c, ink, soft)
				a.drawerButton(c, ink, soft)
				a.volumeButton(c.Key("volume"), soft)
			})
		})
	})

	a.npCommonOverlays(c, tr, w, h, awake)
}
