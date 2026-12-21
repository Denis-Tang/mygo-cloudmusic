package app

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
	"netease-music-mygo/internal/trackfilter"
)

// Radios play on without end: the personal FM, in one of its modes, as
// "fm:<mode>", and the heart mode of the liked songs, as "heart".

const heartRadio = "heart"

var fmModes = []struct {
	mode  string
	label string
	desc  string
}{
	{netease.FMDefault, "推荐", "按日常口味无限漫游，发现合拍旋律"},
	{netease.FMFamiliar, "熟悉", "重温常听偏爱旋律，回到安心氛围"},
	{netease.FMExplore, "探索", "走出舒适圈发现新声，邂逅意外惊喜"},
}

func fmRadio(mode string) string { return "fm:" + mode }

// radioLabel names a radio as the listener knows it.
func radioLabel(name string) string {
	if name == heartRadio {
		return "心动模式"
	}
	for _, m := range fmModes {
		if name == fmRadio(m.mode) {
			return "私人 FM · " + m.label
		}
	}
	return "私人 FM"
}

func playable(tracks []netease.Track) []netease.Track {
	var out []netease.Track
	for _, t := range tracks {
		if t.Playable() {
			out = append(out, t)
		}
	}
	return out
}

// likedPlaylist returns the ID of the listener's liked songs, or 0.
func (a *app) likedPlaylist() int64 {
	for _, pl := range a.mine {
		if pl.SpecialType == 5 {
			return pl.ID
		}
	}
	return 0
}

var personalFM = netease.PersonalFM
var heartMode = netease.HeartMode

// radioFeed returns what gives the radio name more tracks: it loads them
// on a goroutine, and gives them to got on the main thread, none if it
// cannot.
func (a *app) radioFeed(name string) func(got func([]netease.Track)) {
	return func(got func([]netease.Track)) {
		var fetch func() ([]netease.Track, error)
		options := trackfilter.Options{ByDate: a.settings.FilterOther}
		switch {
		case strings.HasPrefix(name, "fm:"):
			options = trackfilter.Options{ByDate: a.settings.FilterFM, ByAI: a.settings.FilterAI, Blocked: a.blockedArtists()}
			mode := strings.TrimPrefix(name, "fm:")
			fm := personalFM
			fetch = func() ([]netease.Track, error) { return fm(mode) }
		case name == heartRadio:
			// More like the last song queued, from the song it began with.
			q, pid := a.pl.Queue(), a.likedPlaylist()
			if len(q) == 0 || pid == 0 {
				got(nil)
				return
			}
			start, last := q[0].ID, q[len(q)-1].ID
			heart := heartMode
			fetch = func() ([]netease.Track, error) { return heart(last, start, pid) }
		default:
			got(nil)
			return
		}
		go func() {
			// The FM gives a few songs at a time, so ask again if none can play.
			var tracks []netease.Track
			for tries := 0; tries < 3 && len(tracks) == 0; tries++ {
				more, err := fetch()
				if err != nil {
					break
				}
				tracks = a.filter.Apply(playable(more), options)
			}
			a.post(func() {
				got(tracks)
				if options.ByAI && len(tracks) > 0 {
					go a.filter.ResolveAI(tracks)
				}
			})
		}()
	}
}

// playFM plays the personal FM in the mode chosen, or goes on playing it.
func (a *app) playFM() {
	name := fmRadio(fmModes[a.fmMode].mode)
	r := route{page: pageFM, query: name}
	a.requestPlay(r)
	if a.pl.Radio() == name {
		if !a.pl.Playing() {
			a.pl.TogglePlay()
		}
		return
	}
	a.radioStarting = name
	feed := a.radioFeed(name)
	feed(func(tracks []netease.Track) {
		if !a.takePlay(r) {
			if a.radioStarting == name {
				a.radioStarting = ""
			}
			return
		}
		a.radioStarting = ""
		if len(tracks) == 0 {
			a.toast = "私人 FM 暂时无法播放，请稍后再试"
			return
		}
		a.pl.PlayRadio(name, tracks, feed)
	})
}

// exitRadio stops the radio playing, but not the song it plays.
func (a *app) exitRadio() {
	name := a.pl.Radio()
	if name == "" {
		return
	}
	a.pl.EndRadio()
	label := radioLabel(name)
	if name != heartRadio {
		label = "私人 FM"
	}
	a.toast = "已退出" + label
}

// trashFM skips the song playing on the FM, which plays it no more.
func (a *app) trashFM() {
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	id := tr.ID
	a.pl.Next()
	go netease.FMTrash(id)
}

// startHeartMode plays songs like one the listener likes: the one playing,
// if they like it, or else one of their liked songs at random.
func (a *app) startHeartMode() {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	pid := a.likedPlaylist()
	if pid == 0 {
		a.toast = "喜欢一些歌曲后，即可开启心动模式"
		return
	}
	if a.pl.Radio() == heartRadio {
		a.nowPlaying = true
		return
	}
	var seed *netease.Track
	fromPlaying := false
	if cur := a.pl.Current(); cur != nil && a.liked[cur.ID] {
		s := *cur
		seed, fromPlaying = &s, true
	}
	liked := a.playlists[pid]
	r := route{page: pageFM, query: heartRadio}
	a.requestPlay(r)
	a.radioStarting = heartRadio
	options := trackfilter.Options{ByDate: a.settings.FilterOther}
	fetch := heartMode
	go func() {
		if seed == nil {
			if liked == nil {
				liked, _ = netease.PlaylistDetail(pid)
			}
			if liked != nil {
				if ok := playable(liked.Tracks); len(ok) > 0 {
					seed = &ok[rand.IntN(len(ok))]
				}
			}
		}
		var more []netease.Track
		var err error
		if seed != nil {
			more, err = fetch(seed.ID, seed.ID, pid)
			if err == nil {
				more = a.filter.Apply(playable(more), options)
			}
		}
		a.post(func() {
			if !a.takePlay(r) {
				if a.radioStarting == heartRadio {
					a.radioStarting = ""
				}
				return
			}
			a.radioStarting = ""
			if seed == nil || err != nil {
				a.toast = "心动模式暂时无法开启，请稍后再试"
				return
			}
			if fromPlaying && a.pl.Current() != nil && a.pl.Current().ID == seed.ID {
				a.pl.RadioFrom(heartRadio, more, a.radioFeed(heartRadio))
				return
			}
			a.pl.PlayRadio(heartRadio, append([]netease.Track{*seed}, more...), a.radioFeed(heartRadio))
		})
	}()
}

// fmPreviewCovers picks up to two distinct cover URLs from already-loaded
// in-memory app data so the idle FM cover stage never looks hollow.
func (a *app) fmPreviewCovers() (primary, secondary string) {
	add := func(url string) {
		url = strings.TrimSpace(url)
		if url == "" || url == primary || url == secondary {
			return
		}
		if primary == "" {
			primary = url
		} else if secondary == "" {
			secondary = url
		}
	}
	if cur := a.pl.Current(); cur != nil {
		add(cur.Album.PicURL)
	}
	for i := range a.daily {
		add(a.daily[i].Album.PicURL)
		if secondary != "" {
			return primary, secondary
		}
	}
	for i := range a.mine {
		add(a.mine[i].Cover())
		if secondary != "" {
			return primary, secondary
		}
	}
	for i := range a.recPlaylists {
		add(a.recPlaylists[i].Cover())
		if secondary != "" {
			return primary, secondary
		}
	}
	return primary, secondary
}

// The page owns the full-resolution card and its committed position. The
// simulation lives longer so returning to the page resumes the same song.
type fmStage struct {
	card     ui.Handle
	opaqueAt time.Time
	layer    fmASCIILayer
}

func (a *app) fmMotion() (active, frozen bool) {
	pl := a.pl
	frozen = a.nowPlaying || a.npOpen
	active = (strings.HasPrefix(pl.Radio(), "fm:") || pl.Radio() == heartRadio) &&
		pl.Current() != nil && pl.Playing() && !pl.Loading() && !frozen
	return active, frozen
}

// fmPage is the personal FM: a full-bleed Gemini Neural Expressive iridescent
// aurora canvas behind the Living ASCII hero card, translucent glass Heart Mode
// companion card, and upcoming radio track deck while playing.
func (a *app) fmPage(c *ui.Context) {
	p := a.pal
	pl := a.pl
	top, bottom := a.insets(c)
	reduceMotion := c.Preferences().ReduceMotion
	now := c.Now()

	// Drive the full-pane aurora dynamically from the currently playing radio
	// track's cover (FM or Heart Mode), or softly from the idle preview cover.
	auroraURL := ""
	if pl.Radio() != "" {
		if cur := pl.Current(); cur != nil {
			auroraURL = cur.Album.PicURL
		}
	} else {
		auroraURL, _ = a.fmPreviewCovers()
	}
	var auroraArt *artwork
	if auroraURL != "" {
		auroraArt = a.art.get(netease.Sized(auroraURL, 600), true)
	}
	accent, _ := accentColors(a.settings.AccentColor, true)
	switch {
	case auroraURL == "":
		a.fmAurora.setTarget(now, "", p.dark, fmAuroraDefaultPalette(p.dark, accent), reduceMotion)
	case auroraArt != nil:
		a.fmAurora.setTarget(now, auroraURL, p.dark, fmAuroraPaletteFor(auroraArt, p.dark, accent), reduceMotion)
	case !a.fmAurora.inited:
		a.fmAurora.setTarget(now, "", p.dark, fmAuroraDefaultPalette(p.dark, accent), reduceMotion)
	}

	stage := ui.Column(c.Key("fm-stage")).Grow(1).MinHeight(0)
	surface := ui.Local(stage, "surface", func() fmStage { return fmStage{opaqueAt: now.Add(pageEnterDuration)} })
	if active, _ := a.fmMotion(); (!active || reduceMotion) && now.Before(surface.opaqueAt) {
		// A paused page can open without any subsequent input or redraws.
		c.After(surface.opaqueAt.Sub(now))
	}
	stage.Draw(func(painter *ui.Painter, r ui.Rect) {
		curActive, curFrozen := a.fmMotion()
		var energy float32
		if curActive {
			lv, live := pl.Levels()
			energy = fmEnergy(lv[:], live)
		}
		var card ui.Rect
		if !painter.Now().Before(surface.opaqueAt) {
			card = surface.card.Bounds(c)
		}
		a.fmAurora.drawPane(painter, r, card, p.dark, curActive, curFrozen, reduceMotion, energy)
	}).Children(func() {
		ui.Scroll(c.Key("fm")).TrackScroll(&a.pageScroll).Grow(1).MinHeight(0).
			Padding(top+pageGap, a.pagePadX(c), bottom+48, a.pagePadX(c)).
			ScrollbarInsets(top, 0, bottom, 0).Children(func() {
			a.startMark(c)
			// Follow the pending FM mode while switching so the segmented pill
			// never snaps back to the previous playing mode mid-fetch.
			activeRadio := pl.Radio()
			if strings.HasPrefix(a.radioStarting, "fm:") {
				activeRadio = a.radioStarting
			}
			for i, m := range fmModes {
				if activeRadio == fmRadio(m.mode) {
					a.fmMode = i
				}
			}
			ui.Row(c).AlignItems(ui.End).Children(func() {
				ui.Box(c).Grow(1).Children(func() { a.heading(c, "私人 FM", "") })
				mode := a.fmMode
				ui.Box(c).Margin(0, 0, 22, 0).Children(func() {
					labels := make([]string, len(fmModes))
					for i, m := range fmModes {
						labels[i] = m.label
					}
					if segmented(c.Key("fm-mode"), &mode, labels...) {
						a.fmMode = mode
						// Playing or starting the FM, switch to the newly chosen mode at once.
						if strings.HasPrefix(pl.Radio(), "fm:") || strings.HasPrefix(a.radioStarting, "fm:") {
							a.playFM()
						}
					}
				})
			})
			ui.Column(c).Gap(24).Children(func() {
				a.fmCard(c, surface)
				a.heartCard(c, p)
				if upcoming := a.fmUpcomingTracks(5); len(upcoming) > 0 {
					a.fmUpNext(c, p, upcoming)
				}
			})
		})
	})
}

// fmLyricPreview returns a concise 1-line synced lyric preview for the
// currently playing FM track, or a subtle calm tagline when unavailable.
func fmLyricPreview(pl *player.Player) (string, bool) {
	lines, _ := pl.Lyrics()
	if len(lines) == 0 {
		return "随心调频 · 沉浸此刻旋律", false
	}
	pos := pl.Position()
	idx := lyrics.Index(lines, pos)
	if idx >= 0 && idx < len(lines) {
		if txt := strings.TrimSpace(lines[idx].Text); txt != "" && !lyrics.IsCredit(txt) {
			return txt, true
		}
	}
	// Before the first sung line (or over credits), show the upcoming lyric line.
	for i := max(idx+1, 0); i < len(lines); i++ {
		if txt := strings.TrimSpace(lines[i].Text); txt != "" && !lyrics.IsCredit(txt) {
			return txt, true
		}
	}
	return "随心调频 · 沉浸此刻旋律", false
}

// fmCard shows the active Private FM or Heart Mode song over its Living ASCII
// field, or an editorial prompt backed by real preview cover art when idle.
func (a *app) fmCard(c *ui.Context, surface *fmStage) {
	pl := a.pl
	onFM := strings.HasPrefix(pl.Radio(), "fm:")
	onHeart := pl.Radio() == heartRadio && pl.Current() != nil
	onRadio := onFM || onHeart
	var tr *netease.Track
	if onRadio {
		tr = pl.Current()
	}
	coverURL := ""
	previewPrimary, previewSecondary := "", ""
	if tr != nil {
		coverURL = tr.Album.PicURL
	} else {
		previewPrimary, previewSecondary = a.fmPreviewCovers()
		coverURL = previewPrimary
	}
	var art *artwork
	if coverURL != "" {
		art = a.art.get(netease.Sized(coverURL, 600), true)
	}
	card := ui.Box(c.Key("fm-card")).Height(340).Radius(radiusPanel).Bind(&surface.card).TextColor(white).
		Shadow(0, 22, 48, -14, a.pal.cardShade)
	base := ui.Hex("#232328")
	card.Draw(func(p *ui.Painter, r ui.Rect) {
		// Once opaque, the ASCII layer covers all but the antialiased edge.
		if p.Now().Before(surface.opaqueAt) {
			p.Fill(r, base, radiusPanel)
		} else {
			p.Stroke(r, base, radiusPanel, 2/p.Scale())
		}
	})
	reduceMotion := c.Preferences().ReduceMotion
	highlight, _ := accentColors(a.settings.AccentColor, true)
	if reduceMotion && a.fmASCII.windVel != 0 && a.fmASCII.energy == 0 {
		// windVel does not affect the rendered ASCII grid; clearing it during
		// build avoids a redundant recompute if the route container fades in
		// from opacity 0 on its first frame.
		a.fmASCII.windVel = 0
	}
	fallback := fmDefaultPalette()
	fallback.accent = toRGB3(highlight)
	switch {
	case coverURL == "":
		a.fmASCII.setTarget(c.Now(), "", fallback, nil, reduceMotion)
	case art != nil:
		pal, wash := fallback, (*coverWash)(nil)
		if !art.failed {
			pal, wash = livingASCIIPaletteFor(art), art.wash
		}
		a.fmASCII.setTarget(c.Now(), coverURL, pal, wash, reduceMotion)
	case !a.fmASCII.inited:
		a.fmASCII.setTarget(c.Now(), "", fallback, nil, reduceMotion)
	}
	card.Children(func() {
		bg := ui.Box(c.Key("fm-ascii-bg")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough()
		bg.Draw(func(p *ui.Painter, r ui.Rect) {
			curActive, curFrozen := a.fmMotion()
			var energy float32
			if curActive {
				lv, live := pl.Levels()
				energy = fmEnergy(lv[:], live)
			}
			var layer *fmASCIILayer
			if !tracksShaderImages(c) && !p.Now().Before(surface.opaqueAt) {
				layer = &surface.layer
			}
			a.fmASCII.draw(p, r, layer, radiusPanel, curActive, curFrozen, reduceMotion, energy)
		})
		// Subtle readability scrim and crisp translucent glass rim over the Living ASCII card.
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radiusPanel).PassThrough().
			Border(1, white.Alpha(0.14)).
			LinearGradient(ui.LinearGradient{
				Angle: 90,
				From:  ui.RGBA(0, 0, 0, 0.34),
				To:    ui.RGBA(0, 0, 0, 0.14),
			})
		ui.Row(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Padding(32, 44).Gap(42).AlignItems(ui.Center).Children(func() {
			a.fmCovers(c, tr, art, previewPrimary, previewSecondary, reduceMotion)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(12).Children(func() {
				label := "私人 FM · " + fmModes[a.fmMode].label
				if onRadio {
					label = radioLabel(pl.Radio())
				}
				playingRadio := onRadio && tr != nil && pl.Playing() && !pl.Loading()
				pillBg := white.Alpha(0.12)
				pillBorder := white.Alpha(0.18)
				if onHeart {
					pillBg = highlight.Alpha(0.24)
					pillBorder = highlight.Alpha(0.34)
				}
				// Liquid-glass translucent status pill.
				ui.Row(c).AlignSelf(ui.Start).Padding(6, 14).Gap(8).Radius(radiusPill).
					Background(pillBg).Border(1, pillBorder).AlignItems(ui.Center).Children(func() {
					switch {
					case onHeart:
						if playingRadio {
							ui.Box(c).Size(7, 7).Radius(radiusPill).Background(highlight).
								Shadow(0, 0, 8, 1, highlight.Alpha(0.8))
						}
						ui.Icon(c, iconHeartFill).Size(13, 13).TextColor(highlight)
					case playingRadio:
						ui.Box(c).Size(7, 7).Radius(radiusPill).Background(ui.Hex("#7CF7D4")).
							Shadow(0, 0, 8, 1, ui.Hex("#7CF7D4").Alpha(0.75))
					default:
						ui.Icon(c, iconRadio).Size(13, 13).TextColor(white.Alpha(0.88))
					}
					ui.Text(c, label).FontSize(13).FontWeight(600).LetterSpacing(0.3).TextColor(white.Alpha(0.94)).SingleLine()
					if playingRadio {
						a.fmStatusBars(c, reduceMotion)
					}
				})
				if tr == nil {
					ui.Text(c, "专属私人电台").FontSize(headTitle).FontWeight(800).LetterSpacing(-0.6).LineHeight(1.2)
					ui.Text(c, fmModes[a.fmMode].desc).FontSize(15).TextColor(white.Alpha(0.78)).LineHeight(1.45).MaxLines(2)
					ui.Row(c).Margin(10, 0, 0, 0).Children(func() {
						startLabel := "开始收听"
						if a.radioStarting != "" && strings.HasPrefix(a.radioStarting, "fm:") {
							startLabel = "正在调频…"
						}
						if pillButton(c.Key("start"), iconPlay, startLabel, white, a.pal.ink).Clicked() {
							a.playFM()
						}
					})
					return
				}
				ui.Text(c, tr.Name).FontSize(headTitle).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.18)
				switch {
				case pl.Loading():
					ui.Text(c, "正在缓冲…").FontSize(16).TextColor(white.Alpha(0.84)).SingleLine()
				case pl.Err() != "":
					ui.Text(c, pl.Err()).FontSize(16).TextColor(white).SingleLine()
				default:
					a.artistLinks(c, tr, white.Alpha(0.84), white, true).FontSize(16).SingleLine()
				}
				// Live 1-line synced lyric preview.
				lyricText, hasLyric := fmLyricPreview(pl)
				ui.Row(c).Margin(2, 0, 0, 0).Gap(8).AlignItems(ui.Center).MinWidth(0).Children(func() {
					ui.Box(c).Width(2.5).Height(13).Radius(radiusPill).Background(white.Alpha(0.42)).Shrink(0)
					ly := ui.Box(c.Key(lyricText)).Grow(1).Shrink(1).MinWidth(0)
					if !reduceMotion {
						ly.Transition(ui.ElementTransition{
							Duration: 220 * time.Millisecond,
							Enter:    &ui.Motion{Y: 4},
						})
					}
					ly.Children(func() {
						alpha := float32(0.58)
						if hasLyric {
							alpha = 0.80
						}
						ui.Text(c, lyricText).FontSize(14).TextColor(white.Alpha(alpha)).SingleLine()
					})
				})
				// Liquid-glass translucent control capsule.
				ui.Row(c).Margin(8, 0, 0, 0).AlignSelf(ui.Start).Padding(7, 14).Gap(10).Radius(radiusPill).
					Background(white.Alpha(0.11)).Border(1, white.Alpha(0.17)).AlignItems(ui.Center).Children(func() {
					if onFM && a.profile != nil {
						if iconButton(c.Key("trash"), iconTrash, 19, white.Alpha(0.88), "不喜欢").Clicked() {
							a.trashFM()
						}
					}
					a.likeButton(c.Key("like"), tr, 20, white, highlight)
					play := ui.ButtonBase(c.Key("play")).Size(54, 54).Center().Radius(radiusPill).
						Background(white).TextColor(a.pal.ink).
						Shadow(0, 8, 22, -6, white.Alpha(0.35)).Label("播放/暂停")
					pose := ui.Pose{}
					if play.Pressed() {
						pose.Scale = 0.92
					} else if play.Hovered() {
						pose.Scale = 1.06
					}
					play.AnimatePose(pose, ui.Snappy)
					play.Children(func() { playPause(c, play, pl.Playing(), 22) })
					if play.Clicked() {
						pl.TogglePlay()
					}
					if iconButton(c.Key("next"), iconNext, 20, white.Alpha(0.92), "下一首").Clicked() {
						pl.Next()
					}
				})
			})
		})
	})
}

// fmStatusBars paints tiny subtle audio equalizer bars inside the FM status
// pill while playing, falling back to a calm sculpted waveform silhouette when
// live FFT bands are quiet or paused.
func (a *app) fmStatusBars(c *ui.Context, reduceMotion bool) {
	ui.Box(c.Key("fm-eq")).Size(14, 11).Draw(func(p *ui.Painter, r ui.Rect) {
		frozen := a.nowPlaying || a.npOpen || reduceMotion
		lv, live := a.pl.Levels()
		if frozen {
			live = false
		}
		a.fmAurora.bars.step(p.Now(), lv, live)
		if live || a.fmAurora.bars.group(0, player.Bands) > 0.01 {
			drawBars(p, r, &a.fmAurora.bars, 4, white.Alpha(0.90), 2.5)
			if !frozen {
				p.AnimationFrame()
			}
			return
		}
		// Sculpted resting waveform when audio levels are not streaming.
		rest := [4]float32{0.42, 0.85, 0.58, 0.72}
		const n = 4
		gap := r.W / n * 0.38
		w := (r.W - gap*(n-1)) / n
		for i, frac := range rest {
			h := max(2.5, r.H*frac)
			x := r.X + float32(i)*(w+gap)
			p.Fill(ui.Rect{X: x, Y: r.Y + (r.H-h)/2, W: w, H: h}, white.Alpha(0.86), w/2)
		}
	})
}

type fmBackCoverKey struct{ id int64 }

// drawFMVinylFallback renders a layered glossy vinyl record artwork when the
// app has literally zero cached covers in memory (fresh logged-out state).
func drawFMVinylFallback(p *ui.Painter, r ui.Rect, accent ui.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	// Subtle dark studio sleeve background.
	p.FillGradient(r, ui.LinearGradient{
		Angle: 135,
		Oklab: true,
		From:  ui.Hex("#251D32"),
		To:    ui.Hex("#14121C"),
	}, radiusCard)
	// Glossy vinyl disc with subtle conic light reflection.
	discR := r.W * 0.41
	discRect := ui.Rect{X: cx - discR, Y: cy - discR, W: discR * 2, H: discR * 2}
	p.Fill(discRect, ui.Hex("#0F1016"), discR)
	p.FillConicGradient(discRect, ui.ConicGradient{
		Angle: 35,
		Stops: []ui.GradientStop{
			{Color: white.Alpha(0.02), At: 0.0},
			{Color: white.Alpha(0.14), At: 0.16},
			{Color: white.Alpha(0.01), At: 0.34},
			{Color: white.Alpha(0.03), At: 0.50},
			{Color: white.Alpha(0.12), At: 0.66},
			{Color: white.Alpha(0.01), At: 0.84},
			{Color: white.Alpha(0.02), At: 1.0},
		},
	}, discR)
	// Fine concentric vinyl grooves.
	for _, frac := range []float32{0.39, 0.34, 0.29, 0.24} {
		gr := r.W * frac
		p.Stroke(ui.Rect{X: cx - gr, Y: cy - gr, W: gr * 2, H: gr * 2}, white.Alpha(0.07), gr, 1)
	}
	// Luminous tinted center label.
	labR := r.W * 0.175
	p.FillGradient(ui.Rect{X: cx - labR, Y: cy - labR, W: labR * 2, H: labR * 2}, ui.LinearGradient{
		Angle: 135,
		Oklab: true,
		From:  accent,
		To:    accent.Mix(ui.Hex("#0F1016"), 0.32),
	}, labR)
	p.Stroke(ui.Rect{X: cx - labR, Y: cy - labR, W: labR * 2, H: labR * 2}, white.Alpha(0.24), labR, 1)
}

// fmCovers stacks the active cover (or real idle preview cover) over the next
// cover peeking out behind it with bilateral spring transitions and a cover halo.
func (a *app) fmCovers(c *ui.Context, tr *netease.Track, art *artwork, previewPrimary, previewSecondary string, reduceMotion bool) {
	const size = 228
	accent, _ := accentColors(a.settings.AccentColor, true)
	halo := accent.Alpha(0.28)
	if art != nil && !art.failed {
		halo = art.tint.Alpha(0.36)
	}
	ui.Box(c).Size(size+38, size).Shrink(0).Children(func() {
		// Subtle ambient glow halo anchored behind the cover stage.
		ui.Box(c).Absolute().Top(12).Left(12).Size(size-24, size-24).Radius(radiusCard).
			Background(halo.Alpha(0.16)).Shadow(0, 14, 48, 4, halo).PassThrough()

		var next *netease.Track
		if tr != nil {
			if order, at := a.pl.PlayOrder(); at >= 0 && at+1 < len(order) {
				next = &a.pl.Queue()[order[at+1]]
			}
		}
		if next != nil {
			backTrans := ui.ElementTransition{
				Animation: &coverSlide,
				Enter:     &ui.Motion{X: 20, Scale: 0.90},
				Exit:      &ui.Motion{X: -24, Scale: 0.92},
			}
			if reduceMotion {
				backTrans = ui.ElementTransition{Duration: 180 * time.Millisecond}
			}
			back := ui.Box(c.Key(fmBackCoverKey{id: next.ID})).Absolute().Top(18).Left(44).Size(size-34, size-34).Radius(radiusCard).
				Opacity(0.58).Background(white.Alpha(0.10)).Border(1, white.Alpha(0.14)).
				Shadow(0, 12, 28, -8, ui.RGBA(0, 0, 0, 0.44)).Rotate(5.5).Transition(backTrans)
			back.Children(func() { a.coverFill(c, next.Album.PicURL, 400, radiusCard) })
		} else if tr == nil && previewSecondary != "" {
			back := ui.Box(c.Key("fm-preview-back")).Absolute().Top(18).Left(44).Size(size-34, size-34).Radius(radiusCard).
				Opacity(0.56).Background(white.Alpha(0.10)).Border(1, white.Alpha(0.14)).
				Shadow(0, 12, 28, -8, ui.RGBA(0, 0, 0, 0.44)).Rotate(5.5)
			back.Children(func() { a.coverFill(c, previewSecondary, 400, radiusCard) })
		}

		front := ui.Box(c.Key("front")).Absolute().Top(0).Left(0).Size(size, size).Radius(radiusCard).
			Background(white.Alpha(0.10)).Shadow(0, 22, 48, -12, ui.RGBA(0, 0, 0, 0.58))
		if tr == nil {
			if previewPrimary != "" {
				front.Children(func() {
					ui.Box(c.Key("fm-preview-front")).Fill().Children(func() {
						a.coverFill(c, previewPrimary, 600, radiusCard)
						ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radiusCard).Border(1, white.Alpha(0.18)).PassThrough()
					})
				})
				return
			}
			front.Border(1, white.Alpha(0.16)).Center().Draw(func(p *ui.Painter, r ui.Rect) {
				drawFMVinylFallback(p, r, accent)
			}).Children(func() {
				ui.Icon(c, iconRadio).Size(34, 34).TextColor(white.Alpha(0.95))
			})
			return
		}
		scale := float32(1)
		if !a.pl.Playing() {
			scale = 0.95
		}
		if reduceMotion {
			front.Scale(scale, scale)
		} else {
			front.AnimatePose(ui.Pose{Scale: scale}, ui.Animation{Spring: ui.SpringOptions{Duration: 540 * time.Millisecond, Bounce: 0.22}})
		}
		frontTrans := ui.ElementTransition{
			Animation: &coverSlide,
			Enter:     &ui.Motion{X: 28, Scale: 0.92},
			Exit:      &ui.Motion{X: -36, Scale: 0.90},
		}
		if reduceMotion {
			frontTrans = ui.ElementTransition{Duration: 180 * time.Millisecond}
		}
		front.Children(func() {
			ui.Box(c.Key(tr.ID)).Fill().Transition(frontTrans).Children(func() {
				a.coverFill(c, tr.Album.PicURL, 600, radiusCard)
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radiusCard).Border(1, white.Alpha(0.18)).PassThrough()
			})
		})
	})
}

// heartCard starts heart mode: a sleek translucent frosted glass card letting
// the full-pane Gemini aurora glow organically through it.
func (a *app) heartCard(c *ui.Context, p palette) {
	on := a.pl.Radio() == heartRadio
	glassBg := ui.RGBA(255, 255, 255, 0.62)
	glassBorder := ui.RGBA(40, 50, 72, 0.09)
	glassShadow := ui.RGBA(40, 50, 72, 0.11)
	titleColor := p.text
	subColor := p.muted
	exitBg := ui.RGBA(40, 50, 72, 0.08)
	exitFg := p.text
	tagBg := p.accent.Alpha(0.12)
	if p.dark {
		glassBg = ui.RGBA(255, 255, 255, 0.065)
		glassBorder = ui.RGBA(255, 255, 255, 0.14)
		glassShadow = ui.RGBA(0, 0, 0, 0.48)
		titleColor = white
		subColor = white.Alpha(0.72)
		exitBg = white.Alpha(0.13)
		exitFg = white
		tagBg = p.accent.Alpha(0.22)
	}

	ui.Row(c.Key("heart-card")).Padding(20, 26).Gap(18).Radius(radiusPanel).AlignItems(ui.Center).
		Background(glassBg).Border(1, glassBorder).Shadow(0, 12, 32, -16, glassShadow).Children(func() {
		ui.Box(c).Size(52, 52).Radius(radiusCard).Center().Shrink(0).
			LinearGradient(ui.LinearGradient{Angle: 135, Oklab: true, From: p.accent, To: p.accent.Mix(p.bg, 0.10)}).
			Shadow(0, 8, 22, -4, p.accent.Alpha(0.45)).
			TextColor(p.onAccent).Children(func() { ui.Icon(c, iconHeartFill).Size(24, 24) })
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(5).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "心动模式").FontSize(17).FontWeight(700).TextColor(titleColor)
				tagText := "专属红心电台"
				if on {
					tagText = "正在收听"
				}
				ui.Text(c, tagText).FontSize(12).FontWeight(600).TextColor(p.accent).
					Padding(2, 8).Radius(radiusPill).Background(tagBg).SingleLine()
			})
			ui.Text(c, "从你喜欢的歌曲出发，交替推荐红心歌单与同风格好歌").
				FontSize(14).TextColor(subColor).SingleLine()
		})
		ui.Row(c).Gap(10).AlignItems(ui.Center).Shrink(0).Children(func() {
			if on {
				if pillButton(c.Key("exit-heart"), iconX, "退出心动模式", exitBg, exitFg).Clicked() {
					a.exitRadio()
				}
			}
			label := "开启心动模式"
			switch {
			case a.profile == nil:
				label = "登录后开启"
			case on:
				label = "正在播放"
			case a.radioStarting == heartRadio:
				label = "正在开启…"
			}
			if pillButton(c.Key("heart"), iconHeartFill, label, p.accent, p.onAccent).Clicked() {
				a.startHeartMode()
			}
		})
	})
}

type fmUpcomingItem struct {
	queueIndex int
	track      netease.Track
}

// fmUpcomingTracks returns up to limit upcoming songs in the active radio queue.
func (a *app) fmUpcomingTracks(limit int) []fmUpcomingItem {
	if a.pl.Radio() == "" {
		return nil
	}
	order, at := a.pl.PlayOrder()
	q := a.pl.Queue()
	if at < 0 || at+1 >= len(order) || len(q) == 0 {
		return nil
	}
	var out []fmUpcomingItem
	for i := at + 1; i < len(order) && len(out) < limit; i++ {
		idx := order[i]
		if idx >= 0 && idx < len(q) {
			out = append(out, fmUpcomingItem{queueIndex: idx, track: q[idx]})
		}
	}
	return out
}

// fmUpNext shows the next 3–5 upcoming radio tracks in a translucent glass
// panel letting the full-pane aurora glow softly behind it.
func (a *app) fmUpNext(c *ui.Context, p palette, upcoming []fmUpcomingItem) {
	surface := ui.RGBA(255, 255, 255, 0.56)
	edge := ui.RGBA(40, 50, 72, 0.08)
	pillBg := ui.RGBA(40, 50, 72, 0.06)
	if p.dark {
		surface = ui.RGBA(255, 255, 255, 0.055)
		edge = ui.RGBA(255, 255, 255, 0.11)
		pillBg = ui.RGBA(255, 255, 255, 0.08)
	}
	ui.Column(c.Key("fm-up-next")).Gap(12).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, "接下来播放").FontSize(sectionAt).FontWeight(700).LetterSpacing(-0.3)
			ui.Text(c, radioLabel(a.pl.Radio())+" · 自动续播").FontSize(13).TextColor(p.faint).
				Padding(3, 10).Radius(radiusPill).Background(pillBg).SingleLine()
		})
		ui.Column(c).Radius(radiusCard).Background(surface).Border(1, edge).Padding(8, 8).Gap(2).Children(func() {
			for i, item := range upcoming {
				tr := item.track
				qIdx := item.queueIndex
				row := ui.ButtonBase(c.Key(tr.ID)).Height(60).PaddingX(14).Gap(14).Radius(radiusRow).
					AlignItems(ui.Center).FocusRing(false).Label(tr.Name)
				hovered := row.Hovered()
				bg := ui.Transparent
				if hovered {
					bg = p.hover
				}
				row.Background(row.AnimateColor("bg", bg, hoverFade))
				row.Children(func() {
					ui.Box(c).Width(24).Center().Shrink(0).Children(func() {
						if hovered {
							ui.Icon(c, iconPlay).Size(13, 13).TextColor(p.text)
						} else {
							ui.Text(c, fmt.Sprintf("%02d", i+1)).FontSize(14).FontFeatures("tnum").TextColor(p.faint)
						}
					})
					a.cover(c, tr.Album.PicURL, 120, 42, radiusTile)
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
						ui.Text(c, tr.Name).FontSize(15).FontWeight(600).TextColor(p.text).SingleLine()
						meta := tr.ArtistNames()
						if tr.Album.Name != "" {
							if meta != "" {
								meta += " · " + tr.Album.Name
							} else {
								meta = tr.Album.Name
							}
						}
						if meta != "" {
							ui.Text(c, meta).FontSize(13).TextColor(p.faint).SingleLine()
						}
					})
					ui.Text(c, clock(tr.Length())).FontSize(14).FontFeatures("tnum").TextColor(p.faint).Width(44).TextAlign(ui.End)
				})
				if row.Clicked() {
					a.pl.Jump(qIdx)
				}
			}
		})
	})
}
