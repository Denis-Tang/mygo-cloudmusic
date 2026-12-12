package app

import (
	"math/rand/v2"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// randIntN is swapped in tests that verify deterministic random track selection.
var randIntN = rand.IntN

// sameTrackIDs reports whether the player's queue matches tracks by track ID.
func sameTrackIDs(q, tracks []netease.Track) bool {
	if len(q) == 0 || len(q) != len(tracks) {
		return false
	}
	for i := range tracks {
		if q[i].ID != tracks[i].ID {
			return false
		}
	}
	return true
}

// queueState reports whether tracks is the currently loaded static queue and
// whether playback is actively running.
func (a *app) queueState(tracks []netease.Track) (ours, playing bool) {
	if a.pl.Current() == nil || len(tracks) == 0 || a.pl.Radio() != "" {
		return false, false
	}
	if !sameTrackIDs(a.pl.Queue(), tracks) {
		return false, false
	}
	return true, a.pl.Playing()
}

// programQueueState reports whether programs is the currently loaded podcast
// queue and whether playback is actively running.
func (a *app) programQueueState(programs []netease.Program) (ours, playing bool) {
	if a.pl.Current() == nil || len(programs) == 0 || a.pl.Radio() != "" {
		return false, false
	}
	q := a.pl.Queue()
	if len(q) != len(programs) {
		return false, false
	}
	for i := range programs {
		if q[i].ProgramID != programs[i].ID {
			return false, false
		}
	}
	return true, a.pl.Playing()
}

// randomPlayable picks a random playable track index from tracks. When at least
// two tracks are playable and avoidID is non-zero, it excludes avoidID so
// repeated shuffle clicks always jump to a different song.
func randomPlayable(tracks []netease.Track, avoidID int64) int {
	var all, other []int
	for i := range tracks {
		if !tracks[i].Playable() {
			continue
		}
		all = append(all, i)
		if avoidID != 0 && tracks[i].ID != avoidID {
			other = append(other, i)
		}
	}
	if len(other) > 0 {
		return other[randIntN(len(other))]
	}
	if len(all) > 0 {
		return all[randIntN(len(all))]
	}
	return 0
}

// playShuffled enables shuffle mode and starts tracks from a genuinely random
// playable song rather than always beginning at track 0.
func (a *app) playShuffled(tracks []netease.Track, ours bool, playAt func(start int)) {
	if len(tracks) == 0 {
		return
	}
	var avoidID int64
	if ours {
		if cur := a.pl.Current(); cur != nil {
			avoidID = cur.ID
		}
	}
	start := randomPlayable(tracks, avoidID)
	if !a.pl.Shuffle() {
		a.pl.ToggleShuffle()
	}
	playAt(start)
}

// collectionPlayButton is the primary Play / Playing / Pause / Resume pill
// shared across playlist, daily recommendation, album, artist, Bilibili
// playlist, and podcast headers.
func (a *app) collectionPlayButton(c *ui.Context, idleLabel string, ours, playing bool, onStart func()) {
	p := a.pal
	b := ui.ButtonBase(c).Height(40).PaddingX(18).Gap(8).Radius(radiusPill).AlignItems(ui.Center).Justify(ui.Center).TextColor(p.onAccent)
	hovered := b.Hovered()

	fill := p.accent
	rim := ui.Transparent
	switch {
	case ours && playing && hovered:
		fill = p.accent.Mix(ui.RGB(255, 255, 255), 0.10)
		rim = white.Alpha(0.28)
	case ours && playing:
		fill = p.accent.Mix(ui.RGB(0, 0, 0), 0.08)
		rim = white.Alpha(0.22)
	case hovered:
		fill = p.accent.Mix(ui.RGB(255, 255, 255), 0.12)
	}
	b.Background(b.AnimateColor("bg", fill, hoverFade)).
		Border(1, b.AnimateColor("rim", rim, hoverFade))
	if ours && playing {
		b.Shadow(0, 6, 18, -6, p.accent.Alpha(0.42))
	}

	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.96
	}
	b.AnimatePose(pose, ui.Snappy)

	label := idleLabel
	switch {
	case ours && playing && hovered:
		label = "暂停播放"
	case ours && playing:
		label = "正在播放"
	case ours:
		label = "继续播放"
	}
	b.Label(label)

	b.Children(func() {
		ui.Box(c).Size(18, 18).Center().Children(func() {
			if ours && playing && !hovered {
				ui.Box(c).Size(15, 14).Draw(func(pt *ui.Painter, r ui.Rect) {
					lv, live := a.pl.Levels()
					a.headerBars.step(pt.Now(), lv, live)
					if live || a.headerBars.group(0, player.Bands) > 0.01 {
						drawBars(pt, r, &a.headerBars, 4, p.onAccent, 2.5)
						pt.AnimationFrameRate(dailyRate)
					} else {
						// Clean balanced equalizer glyph while buffering or in
						// headless tests without audio levels (zero idle frames).
						drawStaticBars(pt, r, p.onAccent)
					}
				})
			} else {
				icon := iconPlay
				if ours && playing {
					icon = iconPause
				}
				ui.Icon(c, icon).Size(18, 18)
			}
		})
		ui.Text(c, label).FontSize(17).FontWeight(600).SingleLine()
	})

	if b.Clicked() {
		if ours {
			a.pl.TogglePlay()
		} else {
			if a.pl.Shuffle() {
				a.pl.ToggleShuffle()
			}
			onStart()
		}
	}
}

// collectionShuffleButton is the secondary Shuffle Play pill beside Play: it
// highlights cleanly in accent tint when this collection is actively playing in
// shuffle mode, animates its shuffle glyph on each click, and jumps to a fresh
// random playable song every time it is clicked.
func (a *app) collectionShuffleButton(c *ui.Context, ours bool, onShuffle func()) {
	p := a.pal
	active := ours && a.pl.Shuffle()

	b := ui.ButtonBase(c).Height(40).PaddingX(18).Gap(8).Radius(radiusPill).AlignItems(ui.Center).Justify(ui.Center)
	hovered := b.Hovered()

	fill := p.hover.Over(p.bg)
	border := p.hairline
	fg := p.text
	switch {
	case active && hovered:
		alpha := float32(0.18)
		if p.dark {
			alpha = 0.28
		}
		fill = p.accent.Alpha(alpha).Over(p.bg)
		border = p.accent.Alpha(0.62)
		fg = p.accent
	case active:
		alpha := float32(0.12)
		if p.dark {
			alpha = 0.20
		}
		fill = p.accent.Alpha(alpha).Over(p.bg)
		border = p.accent.Alpha(0.42)
		fg = p.accent
	case hovered:
		fill = p.press.Alpha(0.75).Over(p.bg)
		border = p.faint.Alpha(0.28)
	}

	b.Background(b.AnimateColor("bg", fill, hoverFade)).
		Border(1, b.AnimateColor("rim", border, hoverFade)).
		TextColor(b.AnimateColor("fg", fg, hoverFade))

	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.96
	}
	b.AnimatePose(pose, ui.Snappy)

	spins := ui.Local(b, "spins", func() int { return 0 })
	if b.Clicked() {
		*spins++
		onShuffle()
	}
	rot := b.AnimateTo("spin", float32(*spins)*180, ui.Animation{Spring: ui.SpringOptions{Duration: 360 * time.Millisecond, Bounce: 0.18}})

	label := "随机播放"
	if active {
		if hovered {
			label = "换一首随机"
		} else {
			label = "随机播放中"
		}
	}
	b.Label(label)

	b.Children(func() {
		ui.Icon(c, iconShuffle).Size(18, 18).Rotate(rot)
		ui.Text(c, label).FontSize(17).FontWeight(600).SingleLine()
	})
}

func drawStaticBars(p *ui.Painter, r ui.Rect, color ui.Color) {
	heights := [...]float32{0.45, 0.90, 0.58, 0.76}
	n := len(heights)
	gap := r.W / float32(n) * 0.38
	w := (r.W - gap*float32(n-1)) / float32(n)
	for i, frac := range heights {
		h := max(2.5, r.H*frac)
		x := r.X + float32(i)*(w+gap)
		p.Fill(ui.Rect{X: x, Y: r.Y + (r.H-h)/2, W: w, H: h}, color, w/2)
	}
}
