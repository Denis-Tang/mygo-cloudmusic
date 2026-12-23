package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/player"
)

// scrubState is a progress bar's own: the value dragged, while it is.
type scrubState struct {
	v float64
	// held is set while the pointer pressed on the bar is down, wherever
	// it has gone since: Pressed is false off the bar, which is thin.
	held   bool
	active bool // dragged since the last frame, to seek once let go
}

func secs(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

// scrubber shows how far the track is, and seeks where it is dragged or
// clicked: the bar thickens under the pointer, and its knob shows.
func (a *app) scrubber(c *ui.Context, st *scrubState, track, fill ui.Color, height float32) ui.Element {
	pl := a.pl
	dur := pl.Duration().Seconds()
	if !st.active && !st.held {
		st.v = pl.Position().Seconds()
	}
	s := ui.SliderBase(c, &st.v, 0, max(dur, 1)).Height(height).FocusRing(false).Label("播放进度").Cursor(ui.CursorPointer)
	// The press and its release come to the bar wherever the pointer is,
	// and go on to the slider, which follows the pointer.
	s.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			st.held = ev.Button == 0
		case ui.InputPointerUp:
			st.held = false
		}
		return false
	})
	pressed := st.held
	switch {
	case pressed:
		st.active = true
	case st.active:
		// Let go: there, but not right at the end, which would end the
		// song as it begins to play.
		st.active = false
		pl.Seek(secs(min(st.v, max(0, dur-1))))
	case s.Changed():
		pl.Seek(secs(min(st.v, max(0, dur-1))))
	}
	hot := s.Hovered() || pressed
	thick := float32(2)
	if hot {
		thick = 6
	}
	thick = s.AnimateTo("thick", thick, ui.Snappy)
	knob := float32(0)
	if hot {
		knob = 1
	}
	knob = s.AnimateTo("knob", knob, ui.Snappy)
	// A timed cover line used to rebuild the page every 40 ms. Keep its
	// progress sampling on the visible bar, without rebuilding the line.
	coverTick := false
	if st == &a.coverScrub && a.npPane == paneCover {
		lines, _ := pl.Lyrics()
		if i := lyrics.Index(lines, pl.Position()); i >= 0 {
			coverTick = len(lines[i].Words) > 0
		}
	}
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		at := st.v
		if !st.active {
			at = pl.Position().Seconds()
		}
		frac := float32(0)
		if dur > 0 {
			frac = float32(min(1, max(0, at/dur)))
		}
		y := r.Y + (r.H-thick)/2
		head := r.X + r.W*frac
		p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, track, thick/2)
		// What has downloaded, a shade lighter.
		if got, ok := pl.Downloaded(); ok && float32(got) < 1 {
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W * float32(got), H: thick}, track, thick/2)
		}
		played := ui.Rect{X: r.X, Y: y, W: max(thick, head-r.X), H: thick}
		p.Fill(played, fill, thick/2)
		if knob > 0.01 {
			k := 12 * knob
			p.Shadow(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, k/2, 0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.3))
			p.Fill(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, fill, k/2)
		}
		switch {
		case pl.Playing() && !st.active && dur > 0 && r.W > 0:
			delay := dur / float64(r.W*p.Scale())
			if coverTick {
				delay = min(delay, 0.04)
			} else if st == &a.coverScrub && a.npPane != paneCover && pl.Ready() {
				// Use the absolute timestamp of the next snapped pixel.
				// Accumulating the remaining fraction from a float32
				// position can miss a refresh at a half-pixel boundary.
				next := math.Round(float64(head*p.Scale())) + 0.5
				fraction := (next/float64(p.Scale()) - float64(r.X)) / float64(r.W)
				delay = dur*fraction - at
			}
			p.After(max(16*time.Millisecond, secs(delay)))
		}
	})
	if hot {
		width := s.Bounds().W
		x := float32(0)
		if dur > 0 {
			x = width * float32(st.v/dur)
		}
		s.Children(func() {
			ui.Text(c.Key("scrub-tip"), clock(secs(st.v))+" / "+clock(pl.Duration())).Absolute().
				Left(max(8, min(width-120, x-56))).Bottom(height+8).Padding(6, 12).
				Radius(radiusPill).Background(ui.RGBA(0, 0, 0, 0.85)).TextColor(white).
				FontSize(12).FontWeight(600).FontFeatures("tnum").SingleLine().PassThrough().
				TransformOrigin(0.5, 1).
				Transition(ui.ElementTransition{
					Animation: &ui.Snappy,
					Colors:    true,
					Enter:     &ui.Motion{Y: 4, Scale: 0.94},
					Exit:      &ui.Motion{Y: 3, Scale: 0.96},
				})
		})
	}
	return s
}

// tickTimes redraws the view as the next second of the track begins, for
// the times shown.
func (a *app) tickTimes(c *ui.Context) {
	if a.pl.Playing() && a.pl.Ready() {
		pos := a.pl.Position()
		c.After(time.Second - pos%time.Second + 10*time.Millisecond)
	}
}

// slideEnter eases a freshly opened attached popover into place along Y via
// Translate, which survives AttachTo's post-transition layout pass.
func slideEnter(el ui.Element, fromY float32, anim ui.Animation) {
	seen := ui.Local(el, "slide-enter", func() bool { return false })
	if !*seen {
		*seen = true
		el.Jump("slide-y", fromY)
	}
	if y := el.AnimateTo("slide-y", 0, anim); y != 0 {
		el.Translate(0, y)
	}
}

// volumeButton is the speaker, which opens the volume in a popover above
// it, as an AppKit popover: a native slider standing up, the volume in
// percent over it. The wheel over the speaker turns it up and down
// without opening it.
func (a *app) volumeButton(c *ui.Context, color ui.Color) {
	b := iconButton(c.Key("volume-button"), volumeIcon(a.volume), 20, color, "音量")
	if b.Clicked() {
		a.volumeOpen = !a.volumeOpen
	}
	b.HandleInput(func(ev ui.InputEvent) bool { return a.scrollVolume(ev) })
	pop := popoverColors(a.pal.dark)
	ui.PopoverBase(c.Key("volume-popover"), b, &a.volumeOpen, func(panel ui.Element) {
		const arrow = 7
		panel.AttachTo(b, ui.AnchorTop, ui.AnchorBottom).Margin(0, 0, arrow+3, 0).Width(52).Padding(11, 0, 12, 0).
			Radius(radiusCard).Background(pop.fill).Border(0.5, pop.edge).Shadow(0, 8, 24, -4, ui.RGBA(0, 0, 0, 0.2)).
			AlignItems(ui.Center).Gap(8).Label("音量").TransformOrigin(0.5, 1).
			Transition(ui.ElementTransition{
				Animation: &ui.Snappy,
				Colors:    true,
				Enter:     &ui.Motion{Scale: 0.94},
				Exit:      &ui.Motion{Scale: 0.96, Y: 4},
			})
		slideEnter(panel, 4, ui.Snappy)
		panel.Draw(func(p *ui.Painter, r ui.Rect) {
			// The arrow pointing at the speaker, its sides edged as the
			// panel is, over the panel's border.
			cx, foot := r.X+r.W/2, r.Y+r.H
			tip := (&ui.Path{}).MoveTo(cx-arrow-1, foot-0.75).LineTo(cx-1.2, foot+arrow-1.2).
				QuadTo(cx, foot+arrow, cx+1.2, foot+arrow-1.2).LineTo(cx+arrow+1, foot-0.75).Close()
			p.FillPath(tip, pop.fill)
			edge := (&ui.Path{}).MoveTo(cx-arrow-1, foot).LineTo(cx-1.2, foot+arrow-1.2).
				QuadTo(cx, foot+arrow, cx+1.2, foot+arrow-1.2).LineTo(cx+arrow+1, foot)
			p.StrokePath(edge, 0.5, pop.edge)
		})
		ui.Textf(c, "%d%%", int(a.volume*100+0.5)).FontSize(12).FontWeight(600).FontFeatures("tnum").TextColor(a.pal.faint)
		a.nativeVolumeSlider(c, pop)
	})
}

// popover holds the colors of a popover as AppKit draws them.
type popover struct {
	fill, edge, track, knob ui.Color
}

func popoverColors(dark bool) popover {
	if dark {
		return popover{fill: ui.Hex("#2b2b2e"), edge: ui.RGBA(255, 255, 255, 0.14), track: ui.RGBA(255, 255, 255, 0.16), knob: ui.Hex("#ececec")}
	}
	return popover{fill: ui.Hex("#f6f6f6"), edge: ui.RGBA(0, 0, 0, 0.12), track: ui.RGBA(0, 0, 0, 0.12), knob: ui.Hex("#ffffff")}
}

// nativeVolumeSlider is a vertical slider as AppKit draws one: a thin
// track, filled with the accent from the foot to a round knob.
func (a *app) nativeVolumeSlider(c *ui.Context, pop popover) {
	const knob, track = 20, 4
	s := ui.SliderBase(c.Key("volume"), &a.volume, 0, 1).Vertical().Size(knob+8, 124).PaddingY(knob / 2).
		Step(0.01).AutoFocus().FocusRing(false).Label("音量")
	if s.Changed() {
		a.pl.SetVolume(a.volume)
	}
	s.HandleInput(func(ev ui.InputEvent) bool { return a.scrollVolume(ev) })
	knobFill := pop.knob
	if s.Pressed() {
		knobFill = knobFill.Mix(ui.RGB(0, 0, 0), 0.06)
	}
	knobFill = s.AnimateColor("knob", knobFill, hoverFade)
	v := float32(a.volume)
	accent := a.pal.accent
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		top, foot := r.Y+knob/2, r.Y+r.H-knob/2
		x := r.X + (r.W-track)/2
		y := foot - (foot-top)*v
		p.Fill(ui.Rect{X: x, Y: top - track/2, W: track, H: foot - top + track}, pop.track, track/2)
		p.Fill(ui.Rect{X: x, Y: y, W: track, H: foot - y + track/2}, accent, track/2)
		k := ui.Rect{X: r.X + (r.W-knob)/2, Y: y - knob/2, W: knob, H: knob}
		p.Shadow(k, knob/2, 0, 0.5, 1.5, 0, ui.RGBA(0, 0, 0, 0.3))
		p.Shadow(k, knob/2, 0, 1, 4, 0, ui.RGBA(0, 0, 0, 0.12))
		p.Fill(k, knobFill, knob/2)
		p.Stroke(k, ui.RGBA(0, 0, 0, 0.08), knob/2, 0.5)
	})
}

// scrollVolume turns the volume up as the wheel or the fingers scroll up.
func (a *app) scrollVolume(ev ui.InputEvent) bool {
	if ev.Kind != ui.InputScroll {
		return false
	}
	a.volume = min(1, max(0, a.volume-float64(ev.DY)/400))
	a.pl.SetVolume(a.volume)
	return true
}

// volumeIcon is the speaker for volume v: silent, or with one or two waves.
func volumeIcon(v float64) *ui.SVG {
	switch {
	case v == 0:
		return iconMute
	case v < 0.4:
		return iconVolumeLow
	default:
		return iconVolume
	}
}

// muteButton is the speaker, which mutes and unmutes.
func (a *app) muteButton(c *ui.Context, color ui.Color) {
	icon := iconVolume
	if a.volume == 0 {
		icon = iconMute
	}
	if iconButton(c.Key("mute"), icon, 16, color, "静音").Clicked() {
		if a.volume > 0 {
			a.mutedFrom, a.volume = a.volume, 0
		} else {
			a.volume = max(a.mutedFrom, 0.5)
		}
		a.pl.SetVolume(a.volume)
	}
}

// volumeSlider is a slim slider with the speaker before it, which mutes.
func (a *app) volumeSlider(c *ui.Context, color, track ui.Color, width float32) {
	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		a.muteButton(c, color)
		s := ui.SliderBase(c.Key("volume"), &a.volume, 0, 1).Width(width).Height(16).FocusRing(false).Label("音量")
		if s.Changed() {
			a.pl.SetVolume(a.volume)
		}
		hot := s.Hovered() || s.Pressed()
		thick := float32(4)
		if hot {
			thick = 5
		}
		thick = s.AnimateTo("thick", thick, ui.Snappy)
		v := float32(a.volume)
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			y := r.Y + (r.H-thick)/2
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, track, thick/2)
			p.Fill(ui.Rect{X: r.X, Y: y, W: max(thick, r.W*v), H: thick}, color, thick/2)
		})
	})
}

// transport is the row of controls: shuffle, previous, play, next, repeat.
func (a *app) transport(c *ui.Context, color, dim, on ui.Color, size float32) {
	pl := a.pl
	ui.Row(c).Gap(size * 0.5).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		shuffle := dim
		if pl.Shuffle() {
			shuffle = on
		}
		sb := iconButton(c.Key("shuffle"), iconShuffle, size*0.62, shuffle, "随机播放")
		sb.TextColor(sb.AnimateColor("fg", shuffle, hoverFade))
		if sb.Clicked() {
			pl.ToggleShuffle()
		}
		if iconButton(c.Key("prev"), iconPrev, size*0.85, color, "上一首").Clicked() {
			pl.Prev()
		}
		if playButton(c.Key("play"), pl.Playing(), size*1.25, color).Clicked() {
			pl.TogglePlay()
		}
		if iconButton(c.Key("next"), iconNext, size*0.85, color, "下一首").Clicked() {
			pl.Next()
		}
		repeat, ricon := dim, iconRepeat
		switch pl.Repeat() {
		case player.RepeatAll:
			repeat = on
		case player.RepeatOne:
			repeat, ricon = on, iconRepeat1
		}
		rb := iconButton(c.Key("repeat"), ricon, size*0.62, repeat, "循环")
		rb.TextColor(rb.AnimateColor("fg", repeat, hoverFade))
		if rb.Clicked() {
			pl.CycleRepeat()
		}
	})
}

// playerBar runs along the foot of the content: what plays, its controls
// and its progress, and the volume.
func (a *app) playerBar(c *ui.Context) {
	p := a.pal
	pl := a.pl
	tr := pl.Current()
	a.tickTimes(c)
	if a.picked.id != 0 && (tr == nil || tr.ID != a.picked.id || pl.Playing()) {
		// Played, or gone: it says what it is again.
		a.picked = pickedUp{}
	}
	// Over the foot of the page: while content is under it, its edge frosts
	// it, with a hairline along the top.
	ui.Box(c.Key("bottom-edge")).Absolute().Left(0).Right(0).Bottom(0).Height(playerBarHeight).
		Background(p.bg).BorderWidth(1, 0, 0, 0).BorderColor(p.hairline)
	// The controls keep the middle, between sides that share what is left:
	// narrower, the middle shrinks, and what plays keeps room
	// for its cover, some of its title and its heart.
	const controls = 38 + 2*36 + 2*8 // collection, lyrics and the speaker, and the gaps between
	ui.Row(c).Absolute().Left(0).Right(0).Bottom(0).Height(playerBarHeight).Padding(8, 28, 0, sidebarContentLeft).Gap(20).AlignItems(ui.Center).Children(func() {
		// What plays.
		ui.Row(c).Grow(1).Basis(0).MinWidth(150).Children(func() {
			if tr == nil {
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(48, 48).Radius(radiusTile).Background(p.hover).Center().Children(func() {
						ui.Icon(c, iconNote).Size(18, 18).TextColor(p.muted)
					})
					ui.Text(c, "未在播放").FontSize(16).TextColor(p.faint)
				})
				return
			}
			infoLabel := "打开正在播放"
			if a.nowPlaying {
				infoLabel = "收起正在播放"
			}
			info := ui.ButtonBase(c.Key("info")).Gap(12).AlignItems(ui.Center).
				FocusRing(false).Shrink(1).MinWidth(0).Label(infoLabel)
			hovered := info.Hovered()
			info.Children(func() {
				cov := ui.Box(c.Key("bar-cover")).Size(48, 48).Shrink(0).Label("播放栏封面")
				if !a.npOpen && !a.npSettled {
					// The page's cover is on its way back to this slot. Drawing
					// this one too showed a second cover there before it came.
					cov.Invisible()
				}
				if !a.npOpen && a.npSettled {
					// At rest under the page: the page's cover grows from here.
					cov.Transition(ui.ElementTransition{Animation: &npHeroSpring, Match: npHeroMatch{tr.ID}})
				}
				cov.Children(func() {
					a.cover(c, tr.Album.PicURL, 120, 48, radiusTile).Shadow(0, 2, 8, 0, p.cardShade)
					if ov := cov.AnimateTo("hover-overlay", b2f(hovered), hoverFade); ov > 0.01 {
						ui.Box(c.Key("hover-overlay")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radiusTile).Center().
							Background(ui.RGBA(0, 0, 0, 0.35)).TextColor(ui.RGB(255, 255, 255)).Opacity(ov).Children(func() {
							ui.Icon(c, iconDown).Size(18, 18).Rotate(180)
						})
					}
				})
				ui.Column(c).Shrink(1).MinWidth(0).Gap(3).AlignItems(ui.Start).Children(func() {
					ui.Text(c, tr.Name).FontSize(16).SingleLine()
					// What it is waiting on shows in place of the artists.
					var sub string
					color := p.muted
					switch {
					case a.picked.id == tr.ID:
						sub = a.picked.heard
					case pl.Loading():
						sub = "正在缓冲…"
					case pl.Err() != "":
						sub, color = pl.Err(), p.accent
					}
					if sub == "" {
						a.artistLinks(c, tr, p.muted, p.text).FontSize(14).SingleLine()
					} else {
						ui.Text(c, sub).FontSize(14).TextColor(color).SingleLine()
					}
				})
			})
			if info.Clicked() {
				// The cover, the name and the space around them open the page,
				// and close it again. A singer's name opens their page, which
				// closes this one on the way.
				a.nowPlaying = !a.nowPlaying
			}

			if tr == nil || tr.ID > 0 {
				a.likeButton(c.Key("like"), tr, 20, p.muted, p.accent).Margin(0, 0, 0, 4).Shrink(0)
			}
		})

		a.transport(c, p.text, p.muted, p.accent, 24)

		// Collection, lyrics and volume.
		ui.Row(c).Grow(1).Basis(0).MinWidth(controls).Justify(ui.End).AlignItems(ui.Center).Gap(8).Children(func() {
			if tr != nil && tr.ProgramID == 0 && tr.ID > 0 {
				a.collectButton(c, tr, p.muted)
			}
			lyr := p.muted
			if a.nowPlaying {
				lyr = p.accent
			}
			label := "歌词"
			if tr != nil && tr.ProgramID != 0 {
				label = "节目简介"
			}
			lb := iconButton(c.Key("lyrics"), iconLyrics, 20, lyr, label)
			lb.TextColor(lb.AnimateColor("fg", lyr, hoverFade))
			if lb.Clicked() && tr != nil {
				a.nowPlaying, a.npPane = true, a.lyricsPaneChosen()
			}
			a.volumeButton(c, p.text.Alpha(0.75))
		})
	})
	a.scrubber(c.Key("bar-scrub"), &a.barScrub, p.press, p.accent, 16).
		Absolute().Left(0).Right(0).Bottom(playerBarHeight - 8)

}
