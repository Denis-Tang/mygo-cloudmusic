//go:build windows

package app

import (
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"

	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

type taskbarTestOutput struct {
	decoder audio.Decoder
	closed  sync.Once
	pos     time.Duration
	playing bool
	end     func()
}

func (o *taskbarTestOutput) Play()                         { o.playing = true }
func (o *taskbarTestOutput) Pause()                        { o.playing = false }
func (o *taskbarTestOutput) Playing() bool                 { return o.playing }
func (o *taskbarTestOutput) Position() time.Duration       { return o.pos }
func (o *taskbarTestOutput) Seek(pos time.Duration)        { o.pos = pos }
func (*taskbarTestOutput) Duration() time.Duration         { return time.Minute }
func (*taskbarTestOutput) SetVolume(float64) *audio.Player { return nil }
func (o *taskbarTestOutput) Close() {
	o.closed.Do(func() {
		if c, ok := o.decoder.(io.Closer); ok {
			_ = c.Close()
		}
	})
}
func (o *taskbarTestOutput) OnEnd(fn func()) func() {
	o.end = fn
	return func() { o.end = nil }
}

const (
	testPlayIcon  = 12
	testPauseIcon = 13
	testEmptyIcon = 15
	testLikedIcon = 16
)

var (
	testRed   = color.RGBA{R: 220, A: 255}
	testBlue  = color.RGBA{B: 220, A: 255}
	testGreen = color.RGBA{G: 220, A: 255}
)

type taskbarTestButtons struct {
	title    string
	bitmap   color.RGBA
	added    bool
	playIcon uintptr
	likeIcon uintptr
}

type taskbarTestTimer struct {
	fire func()
	stop bool
}

type taskbarSyncGate struct {
	a         *app
	posted    chan func()
	loads     []func()
	covers    []func()
	outputs   []*taskbarTestOutput
	timers    []*taskbarTestTimer
	command   func(mygo.MediaCommand, time.Duration)
	system    mygo.NowPlayingInfo
	mainTitle string
	tabTitle  string
	bitmaps   []color.RGBA
	buttons   []taskbarTestButtons
	titles    []string
	tabOps    []int
	fail      bool
}

func newTaskbarSyncGate(t *testing.T) *taskbarSyncGate {
	t.Helper()
	g := &taskbarSyncGate{posted: make(chan func(), 32)}
	t.Cleanup(player.FixturePlayback(
		func(info mygo.NowPlayingInfo) { g.system = info },
		func(state mygo.PlaybackState, pos time.Duration) {
			g.system.State, g.system.Position = state, pos
		},
		func(fn func(mygo.MediaCommand, time.Duration)) func() {
			g.command = fn
			return func() {}
		},
		func(fn func()) { g.loads = append(g.loads, fn) },
		func(d audio.Decoder) player.FixtureOutput {
			out := &taskbarTestOutput{decoder: d}
			g.outputs = append(g.outputs, out)
			return out
		},
	))
	oldApp, oldMsg := taskbarApp, taskbarButtonCreatedMsg
	oldMain, oldProxy := taskbarWriteMainTitle, taskbarWriteProxyTitle
	oldCOM, oldButtons := taskbarCOM, taskbarSubmitButtons
	oldBitmap, oldInvalidate := taskbarSubmitBitmap, taskbarInvalidate
	oldRetry, oldDecode, oldSession := taskbarRetryAfter, taskbarCoverAsync, sessionAfter
	t.Cleanup(func() {
		taskbarApp, taskbarButtonCreatedMsg = oldApp, oldMsg
		taskbarWriteMainTitle, taskbarWriteProxyTitle = oldMain, oldProxy
		taskbarCOM, taskbarSubmitButtons = oldCOM, oldButtons
		taskbarSubmitBitmap, taskbarInvalidate = oldBitmap, oldInvalidate
		taskbarRetryAfter, taskbarCoverAsync, sessionAfter = oldRetry, oldDecode, oldSession
	})
	taskbarWriteMainTitle = func(_ *app, title string) bool { g.mainTitle = title; return true }
	taskbarWriteProxyTitle = func(_ uintptr, title string) bool {
		g.tabTitle = title
		g.titles = append(g.titles, title)
		return true
	}
	taskbarCOM = func(_ uintptr, method int, _ ...uintptr) uintptr {
		if method == taskbarRegisterTab || method == taskbarUnregisterTab {
			g.tabOps = append(g.tabOps, method)
		}
		return 0
	}
	taskbarSubmitButtons = func(_, _ uintptr, added bool, buttons []taskbarButton) bool {
		g.buttons = append(g.buttons, taskbarTestButtons{
			title: g.tabTitle, bitmap: g.bitmap(), added: added,
			playIcon: buttons[1].Icon, likeIcon: buttons[3].Icon,
		})
		return !g.fail
	}
	taskbarSubmitBitmap = func(_ uintptr, bitmap *image.RGBA) bool {
		g.bitmaps = append(g.bitmaps, bitmap.RGBAAt(0, 0))
		return true
	}
	taskbarInvalidate = func(uintptr) {}
	taskbarRetryAfter = func(_ time.Duration, fn func()) func() {
		timer := &taskbarTestTimer{fire: fn}
		g.timers = append(g.timers, timer)
		return func() { timer.stop = true }
	}
	taskbarCoverAsync = func(fn func()) { g.covers = append(g.covers, fn) }
	sessionAfter = func(time.Duration, func()) {}

	g.a = newTestApp()
	a := g.a
	a.post = func(fn func()) { g.posted <- fn }
	a.pl = player.New(a.post)
	a.pl.LocalOf = func(int64) (player.Local, bool) {
		return player.Local{File: filepath.Join("..", "player", "testdata", "seek.flac")}, true
	}
	a.profile = &netease.Profile{UserID: 1}
	a.bindPlayer()
	a.taskbar = taskbarControls{
		app: a, hwnd: 1, list: 1, showing: true,
		thumb: taskbarThumbnail{hwnd: 2},
		icons: taskbarIcons{made: true, prev: 11, play: testPlayIcon, pause: testPauseIcon,
			next: 14, heart: testEmptyIcon, heartOn: testLikedIcon},
	}
	taskbarApp, taskbarButtonCreatedMsg = a, 0xc001
	taskbarTabWndProc(a.taskbar.thumb.hwnd, wmSendIconicThumbnail, 0, 64<<16|64)
	t.Cleanup(func() {
		a.pl.Changed = nil
		a.pl.Cue(nil)
		for _, out := range g.outputs {
			out.Close()
		}
	})
	return g
}

func (g *taskbarSyncGate) bitmap() color.RGBA { return g.bitmaps[len(g.bitmaps)-1] }

func (g *taskbarSyncGate) drain() {
	for {
		select {
		case fn := <-g.posted:
			fn()
		default:
			return
		}
	}
}

func (g *taskbarSyncGate) takeLoads() []func() {
	work := g.loads
	g.loads = nil
	return work
}

func (g *taskbarSyncGate) takeCovers() []func() {
	work := g.covers
	g.covers = nil
	return work
}

func (g *taskbarSyncGate) run(work []func()) {
	for _, fn := range work {
		fn()
	}
	g.drain()
}

func (g *taskbarSyncGate) complete() {
	g.run(g.takeLoads())
	g.run(g.takeCovers())
}

func (g *taskbarSyncGate) thumb(id uintptr) {
	taskbarTabWndProc(g.a.taskbar.thumb.hwnd, wmCommand, thbnClicked<<16|id, 0)
}

func (g *taskbarSyncGate) tray(t *testing.T, label string) {
	t.Helper()
	for _, item := range g.a.trayMenu().Items() {
		if item.Label == label {
			item.Click(item, nil)
			return
		}
	}
	t.Fatalf("missing tray action %q", label)
}

func (g *taskbarSyncGate) want(t *testing.T, tr netease.Track, playing, liked bool, cover color.RGBA) {
	t.Helper()
	title := taskbarTitle(&tr)
	if g.system.Title != tr.Name || g.mainTitle != title || g.tabTitle != title || g.bitmap() != cover {
		t.Fatalf("SMTC=%q, main=%q, proxy=%q, bitmap=%v, want %q / %q / %v",
			g.system.Title, g.mainTitle, g.tabTitle, g.bitmap(), tr.Name, title, cover)
	}
	state, playIcon, likeIcon := mygo.PlaybackPaused, uintptr(testPlayIcon), uintptr(testEmptyIcon)
	if playing {
		state, playIcon = mygo.PlaybackPlaying, testPauseIcon
	}
	if liked {
		likeIcon = testLikedIcon
	}
	buttons := g.buttons[len(g.buttons)-1]
	if g.system.State != state || buttons.playIcon != playIcon || buttons.likeIcon != likeIcon {
		t.Fatalf("SMTC state=%v, buttons=%+v, want state=%v play=%d like=%d", g.system.State, buttons, state, playIcon, likeIcon)
	}
}

func writeTestCover(t *testing.T, path string, c color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.SetRGBA(0, 0, c)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func taskbarTestTracks(t *testing.T) []netease.Track {
	t.Helper()
	dir := t.TempDir()
	var tracks []netease.Track
	for i, c := range []color.RGBA{testRed, testBlue, testGreen} {
		name := string(rune('A' + i))
		path := filepath.Join(dir, name+" %.png")
		writeTestCover(t, path, c)
		tracks = append(tracks, netease.Track{ID: int64(i + 1), Name: name, Duration: 60000,
			Album: netease.Album{PicURL: local.CoverURL(path)}})
	}
	return tracks
}

// SMTC, WM_COMMAND, tray actions and audio EOF update the external surfaces without a rendered frame.
func TestTaskbarBackgroundPlaybackSync(t *testing.T) {
	g := newTaskbarSyncGate(t)
	tracks := taskbarTestTracks(t)
	oldLike := likeSong
	t.Cleanup(func() { likeSong = oldLike })
	answers := make(chan error, 2)
	likeSong = func(int64, bool) error { return <-answers }

	g.a.pl.PlayQueue(tracks, 0)
	g.complete()
	g.want(t, tracks[0], true, false, testRed)
	g.command(mygo.MediaNext, 0)
	g.want(t, tracks[1], true, false, taskbarCardBackground)
	g.complete()
	g.want(t, tracks[1], true, false, testBlue)

	g.thumb(1)
	g.complete()
	g.want(t, tracks[0], true, false, testRed)
	g.thumb(3)
	g.thumb(2)
	g.want(t, tracks[1], false, false, taskbarCardBackground)
	g.tray(t, "播放/暂停")
	g.complete()
	g.want(t, tracks[1], true, false, testBlue)

	g.thumb(4)
	g.want(t, tracks[1], true, true, testBlue)
	answers <- nil
	(<-g.posted)()
	g.tray(t, "喜欢/取消喜欢")
	g.want(t, tracks[1], true, false, testBlue)
	answers <- errors.New("like request failed")
	(<-g.posted)()
	g.want(t, tracks[1], true, true, testBlue)

	g.tray(t, "下一首")
	g.complete()
	g.want(t, tracks[2], true, false, testGreen)
	g.tray(t, "上一首")
	g.complete()
	g.want(t, tracks[1], true, true, testBlue)
	out := g.outputs[len(g.outputs)-1]
	out.playing = false
	out.end()
	g.drain()
	g.want(t, tracks[2], true, false, taskbarCardBackground)
	g.complete()
	g.want(t, tracks[2], true, false, testGreen)
}

// Visibility and Explorer restarts replay the latest card, and a failed button write wakes up once on its timer.
func TestTaskbarReplaysHiddenStateAndRetries(t *testing.T) {
	g := newTaskbarSyncGate(t)
	tracks := taskbarTestTracks(t)
	pl, tb := g.a.pl, &g.a.taskbar
	pl.PlayQueue(tracks, 0)
	g.complete()
	tb.handleMessage(wmShowWindow, 0, 0)
	if tb.tabRegistered || g.tabOps[len(g.tabOps)-1] != taskbarUnregisterTab {
		t.Fatal("hiding did not unregister the proxy")
	}
	submitted := len(g.buttons)
	pl.Next()
	g.complete()
	pl.Next()
	g.complete()
	if len(g.buttons) != submitted {
		t.Fatal("buttons submitted while hidden")
	}
	wantTitle := taskbarTitle(&tracks[2])
	if g.mainTitle != wantTitle || g.tabTitle != wantTitle || g.bitmap() != testGreen {
		t.Fatalf("hidden state lagged: main=%q proxy=%q bitmap=%v", g.mainTitle, g.tabTitle, g.bitmap())
	}
	for _, msg := range []uintptr{wmShowWindow, uintptr(taskbarButtonCreatedMsg)} {
		bitmaps, titles := len(g.bitmaps), len(g.titles)
		tb.handleMessage(msg, 1, 0)
		if len(g.buttons) == submitted || len(g.bitmaps) == bitmaps || len(g.titles) == titles {
			t.Fatalf("message %#x did not replay the title, bitmap, and buttons", msg)
		}
		first := g.buttons[submitted]
		if !tb.tabRegistered || first.added || first.title != wantTitle || first.bitmap != testGreen ||
			first.playIcon != testPauseIcon || first.likeIcon != testEmptyIcon ||
			g.bitmaps[bitmaps] != testGreen || g.titles[titles] != wantTitle {
			t.Fatalf("message %#x first replay: %+v, tabRegistered=%v", msg, first, tb.tabRegistered)
		}
		submitted = len(g.buttons)
	}
	g.want(t, tracks[2], true, false, testGreen)

	g.fail = true
	oldState := tb.state
	g.a.liked = map[int64]bool{}
	g.a.setLiked(tracks[2].ID, true)
	if tb.state != oldState || tb.ready || len(g.timers) != 1 || g.buttons[len(g.buttons)-1].likeIcon != testLikedIcon {
		t.Fatalf("failed submission: state=%+v ready=%v timers=%d", tb.state, tb.ready, len(g.timers))
	}
	g.fail = false
	g.timers[0].fire()
	g.drain()
	g.want(t, tracks[2], true, true, testGreen)
	if !tb.state.liked || !tb.ready || len(g.timers) != 1 || !g.timers[0].stop {
		t.Fatalf("retry did not commit once: state=%+v ready=%v timers=%d", tb.state, tb.ready, len(g.timers))
	}
	g.fail = true
	g.a.setLiked(tracks[2].ID, false)
	pending := g.timers[1]
	pending.fire()
	g.drain()
	if len(g.timers) != 2 || !tb.state.liked || tb.ready {
		t.Fatal("a failed retry rescheduled itself or replaced the last successful submission")
	}
	g.fail = false
	tb.handleMessage(uintptr(taskbarButtonCreatedMsg), 0, 0)
	g.want(t, tracks[2], true, false, testGreen)
}

// Rapid selection immediately clears the bitmap and rejects late cover decodes, opens and EOFs across A-B-A and A-B-C.
func TestTaskbarDropsStalePlaybackArtwork(t *testing.T) {
	for _, tc := range []struct {
		name string
		last int
	}{{"A-B-A", 0}, {"A-B-C", 2}} {
		t.Run(tc.name, func(t *testing.T) {
			g := newTaskbarSyncGate(t)
			tracks := taskbarTestTracks(t)
			pl := g.a.pl
			// Cue has no player-owned bytes and reads the local URL via the fallback.
			pl.Cue(tracks)
			g.run(g.takeCovers())
			g.want(t, tracks[0], false, false, testRed)
			pl.PlayQueue(tracks, 0)
			g.complete()
			oldEnd := g.outputs[0].end
			pl.Jump(0)
			a := g.takeLoads()
			g.run(a[:1])
			oldDecode := g.takeCovers()
			pl.Next()
			g.want(t, tracks[1], true, false, taskbarCardBackground)
			b := g.takeLoads()
			pl.Jump(tc.last)
			g.want(t, tracks[tc.last], true, false, taskbarCardBackground)
			if tc.last == 0 {
				path, _ := local.CoverPath(tracks[0].Album.PicURL)
				writeTestCover(t, path, testGreen)
			}
			g.complete()
			g.want(t, tracks[tc.last], true, false, testGreen)
			bitmaps := len(g.bitmaps)
			g.run(b)
			g.run(a[1:])
			g.run(oldDecode)
			g.run([]func(){oldEnd})
			g.want(t, tracks[tc.last], true, false, testGreen)
			if len(g.bitmaps) != bitmaps || len(g.covers) != 0 || len(g.system.Artwork) == 0 {
				t.Fatal("a stale result reached the system artwork boundary")
			}
			tracks[1].Album.PicURL = local.CoverURL(filepath.Join(t.TempDir(), "missing.png"))
			tracks[2].Album.PicURL = ""
			pl.PlayQueue(tracks, 1)
			g.complete()
			g.want(t, tracks[1], true, false, taskbarCardBackground)
			pl.Next()
			g.complete()
			g.want(t, tracks[2], true, false, taskbarCardBackground)
		})
	}
}

// Clearing the taskbar toolbar hides existing buttons with ThumbBarUpdateButtons
// instead of calling ThumbBarAddButtons again, which Windows only allows once per HWND.
func TestTaskbarClearHidesButtonsWithoutReAdding(t *testing.T) {
	g := newTaskbarSyncGate(t)
	tracks := taskbarTestTracks(t)
	var seen []struct {
		added bool
		flags uint32
	}
	origSubmit := taskbarSubmitButtons
	taskbarSubmitButtons = func(list, target uintptr, added bool, buttons []taskbarButton) bool {
		seen = append(seen, struct {
			added bool
			flags uint32
		}{added: added, flags: buttons[0].Flags})
		return origSubmit(list, target, added, buttons)
	}
	g.a.pl.PlayQueue(tracks, 0)
	g.complete()
	g.a.pl.Cue(nil)
	if !g.a.taskbar.added {
		t.Fatal("clear() reset taskbar.added; next track would illegally call ThumbBarAddButtons twice")
	}
	if len(seen) < 2 {
		t.Fatalf("expected add + hide updates, got %+v", seen)
	}
	last := seen[len(seen)-1]
	if !last.added || last.flags != thbfHidden {
		t.Fatalf("clear() submitted added=%v flags=%#x, want added=true flags=%#x", last.added, last.flags, thbfHidden)
	}
}
