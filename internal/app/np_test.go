package app

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// Fixed polling skipped visible lyric tints and scheduled extra builds in gaps.
func TestLyricWordWake(t *testing.T) {
	start := 5 * time.Second
	for _, ink := range []ui.Color{white, white.Alpha(0.63), white.Alpha(0)} {
		word := lyrics.Word{Start: start, End: start + 4*time.Second}
		pos := time.Second
		for range 257 {
			color, delay := lyricWordColor(ink, word, pos, true)
			if color.A == ink.A {
				if delay != 0 {
					t.Fatalf("lit word still wakes after %v", delay)
				}
				break
			}
			if delay <= 0 || pos+delay <= start || pos+delay > word.End {
				t.Fatalf("word at %v scheduled outside its fade: %v", pos, delay)
			}
			// Sample on either side of the boundary with room for float32 rounding.
			pos += delay
			before, _ := lyricWordColor(ink, word, pos-time.Microsecond, true)
			after, _ := lyricWordColor(ink, word, pos+time.Microsecond, true)
			if before != color || after.A != color.A+1 {
				t.Fatalf("at %v, alpha jumped from %d via %d to %d", pos, color.A, before.A, after.A)
			}
			pos += time.Microsecond
		}
	}

	// A zero-length timestamp still gets the original 50 ms minimum fade.
	instant := lyrics.Word{Start: start, End: start}
	mid, _ := lyricWordColor(white, instant, start+25*time.Millisecond, true)
	end, delay := lyricWordColor(white, instant, start+50*time.Millisecond, true)
	if mid != white.Alpha(0.69) || end != white || delay != 0 {
		t.Errorf("short word at half and full duration: %v %v, wake %v", mid, end, delay)
	}
}

// The cached poster must show both late cover loads, then cover the new
// window when rotating from landscape to portrait at fractional DPI.
func TestPosterRefreshesBothLayers(t *testing.T) {
	var cache npHeroCache
	red := ui.NewBitmap(solidRGBA(8, 8, color.RGBA{R: 255, A: 255}))
	blue := ui.NewBitmap(solidRGBA(8, 8, color.RGBA{B: 255, A: 255}))
	sharp, soft := red, red
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
			cache.draw(p, r, sharp, soft)
		})
	}, 95, 55)
	tt.SetScale(1.25)
	tt.Advance(200 * time.Millisecond)
	if cache.canvas == nil {
		t.Fatal("the settled cover was not cached")
	}
	soft = blue
	tt.Frame()
	if img := tt.Image(); img.RGBAAt(5, 30).R < 250 || img.RGBAAt(110, 30).B < 250 {
		t.Fatal("the defocused extension did not replace the placeholder")
	}
	sharp = blue
	tt.Frame()
	if tt.Image().RGBAAt(5, 30).B < 250 {
		t.Fatal("the sharp image did not replace the placeholder")
	}
	soft = red
	tt.SetSize(55, 95)
	tt.Advance(200 * time.Millisecond)
	if cache.canvas == nil {
		t.Fatal("the cover stayed uncached after resizing")
	}
	if img := tt.Image(); img.RGBAAt(30, 5).R < 250 || img.RGBAAt(30, 60).B < 250 || img.RGBAAt(30, 110).R < 250 {
		t.Fatal("portrait poster did not fill the top, center and bottom")
	}
}

// The full-page cover used to stay blank until its separate high-resolution request finished.
func TestFullCoverShowsWhileHighResolutionLoads(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 1, Name: "宝船", Album: netease.Album{PicURL: "cover"}}
	a.pl.Cue([]netease.Track{tr})
	a.nowPlaying = true
	// Keep the high-resolution request pending without using the network.
	for range cap(a.art.sem) {
		a.art.sem <- struct{}{}
	}
	red := ui.NewBitmap(&image.RGBA{Pix: []byte{220, 0, 0, 255}, Stride: 4, Rect: image.Rect(0, 0, 1, 1)})
	a.art.art[netease.Sized("cover", 600)+"#backdrop"] = &artwork{bmp: red}
	tt := nowPlayingFrame(t, a)
	r, g, _, _ := tt.Image().At(200, 200).RGBA()
	if r <= g || r < 0x4000 {
		t.Fatal("ordinary cover did not fill the playing page while high resolution was pending")
	}
	green := ui.NewBitmap(&image.RGBA{Pix: []byte{0, 220, 0, 255}, Stride: 4, Rect: image.Rect(0, 0, 1, 1)})
	// A real load records its completion time. A zero timestamp let a
	// cache sweep evict this new cover on slow race-instrumented builds.
	a.art.art[netease.Sized("cover", 1536)] = &artwork{bmp: green, used: a.art.now()}
	tt.Frame()
	r, g, _, _ = tt.Image().At(200, 200).RGBA()
	if g <= r || g < 0x4000 {
		t.Fatal("high-resolution cover did not replace the ordinary cover")
	}
}

// A wide playing page keeps the left of the cover sharp and defocuses that
// same picture toward the right. A square window stays sharp across.
func TestWideCoverSoftensTowardTheRight(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	const n = 64
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			c := color.RGBA{0, 210, 220, 255}
			if x >= n/2 {
				c = color.RGBA{210, 0, 200, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	bmp := ui.NewBitmap(img)
	const pic = "split-cover"
	a.art.art[netease.Sized(pic, 600)+"#backdrop"] = &artwork{bmp: bmp, stage: ui.NewBitmap(stageBlur(img))}
	a.art.art[netease.Sized(pic, 1536)] = &artwork{bmp: bmp}
	for range cap(a.art.sem) {
		a.art.sem <- struct{}{}
	}
	a.pl.Cue([]netease.Track{{ID: 1, Name: "对照", Album: netease.Album{PicURL: pic}, Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true

	sample := func(tt *ui.Tester, xf, yf float64) (r, g, b uint32) {
		t.Helper()
		img := tt.Image()
		bounds := img.Bounds()
		r, g, b, _ = img.At(bounds.Min.X+int(float64(bounds.Dx())*xf), bounds.Min.Y+int(float64(bounds.Dy())*yf)).RGBA()
		return r, g, b
	}
	wide := nowPlayingFrameAt(t, a, 1280, 720)
	lr, lg, lb := sample(wide, 0.12, 0.28)
	if lg < 0x8000 || lb < 0x8000 || lr > lg/2 {
		t.Fatalf("left of a wide cover is not the sharp picture: rgb %d %d %d", lr, lg, lb)
	}
	// The full square cover sits flush-left (0..720px on 1280x720) and begins
	// feathering into its blur past 42% of its own width (~31% of window width).
	_, mg, _ := sample(wide, 0.31, 0.28)
	if mg < 0x800 {
		t.Fatalf("the cover did not soften toward its right edge: green %d", mg)
	}
	fr, fg, fb := sample(wide, 0.92, 0.28)
	if fr < 0x6000 || fb < 0x6000 || fg > fr/2 {
		t.Fatalf("the right edge is no longer the cover's right side: rgb %d %d %d", fr, fg, fb)
	}

	square := nowPlayingFrameAt(t, a, 800, 800)
	_, sg, _ := sample(square, 0.54, 0.28)
	if sg > 0x400 {
		t.Fatalf("a square cover softened toward the right: green %d", sg)
	}
}

// The more panel folds each list, resizes at its divider, moves, and closes on an outside click.
func TestDrawerCustomize(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.nowPlaying, a.npPane = true, paneQueue
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	shot := func(name string) {
		if dir := os.Getenv("NM_FRAMES"); dir != "" {
			f, err := os.Create(filepath.Join(dir, "drawer-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			png.Encode(f, tt.Image())
		}
	}
	shot("expanded")
	for _, name := range []string{"待播清单", "评论"} {
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	if a.npDrawer.collapsed != [2]bool{true, true} {
		t.Fatalf("collapsed = %v", a.npDrawer.collapsed)
	}
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	shot("collapsed")
	for _, name := range []string{"待播清单", "评论"} {
		tt.Click(name)
		tt.Frame()
	}
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	divider, ok := tt.Find("Divider")
	if !ok {
		t.Fatalf("no divider: %q", tt.Texts())
	}
	before := a.npDrawer.share
	x, y := divider.X+divider.W/2, divider.Y+divider.H/2
	tt.Press(x, y)
	tt.Move(x, y-55)
	tt.Release(x, y-55)
	tt.Frame()
	if a.npDrawer.share >= before || a.npDrawer.share <= 0 {
		t.Fatalf("divider moved share from %v to %v", before, a.npDrawer.share)
	}
	grip, ok := tt.Find("移动更多面板")
	if !ok {
		t.Fatal("no panel grip")
	}
	x, y = grip.X+grip.W/2, grip.Y+grip.H/2
	tt.Press(x, y)
	tt.Move(x+160, y-100)
	tt.Release(x+160, y-100)
	tt.Advance(time.Second)
	tt.Frame()
	if a.npDrawer.position.X < 150 || a.npDrawer.position.Y > -90 {
		t.Fatalf("panel position = %+v", a.npDrawer.position)
	}
	shot("moved")
	grip, _ = tt.Find("移动更多面板")
	x, y = grip.X+grip.W/2, grip.Y+grip.H/2
	tt.Press(x, y)
	tt.Move(x+3000, y-2000)
	tt.Release(x+3000, y-2000)
	tt.Advance(time.Second)
	tt.Frame()
	panel, _ := tt.Find("待播清单与评论")
	if panel.X < 12 || panel.Y < 8 || panel.X+panel.W > 1188 || panel.Y+panel.H > 792 {
		t.Fatalf("panel escaped the window: %+v", panel)
	}
	tt.ClickAt(100, 300)
	tt.Frame()
	if a.npDrawer.open || a.npPane != paneCover {
		t.Fatalf("outside click left drawer open on pane %d", a.npPane)
	}
}

func TestNowPlayingClosesAsOneLayer(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 1, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}
	a.pl.Cue([]netease.Track{tr})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(false)
	a.nowPlaying = true
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("更多") {
		t.Fatal("now playing did not open")
	}
	// Mid-way out, it still covers the page and the sidebar alike.
	a.nowPlaying = false
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	img := tt.Image()
	sx, sy := img.Bounds().Dx(), img.Bounds().Dy()
	dark := func(x, y float32) bool {
		r, g, b, _ := img.At(int(x*float32(sx)/1200), int(y*float32(sy)/800)).RGBA()
		return (r+g+b)/3 < 0x9000
	}
	if !dark(900, 400) || !dark(100, 400) {
		t.Errorf("page %v, sidebar %v: the closing layer should cover both", dark(900, 400), dark(100, 400))
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if tt.HasText("更多") {
		t.Error("now playing still shows after closing")
	}
}

func TestQueueStaysAsATrackIsPlayed(t *testing.T) {
	a := newTestApp()
	var tracks []netease.Track
	for i := range 12 {
		tracks = append(tracks, netease.Track{ID: int64(i + 1), Name: fmt.Sprintf("歌%02d", i), Duration: 200000})
	}
	a.pl.Cue(tracks)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Frame()
	tt.Move(600, 400) // the bar rises with the pointer
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("更多"); err != nil {
		t.Fatalf("the [...] opening the queue: %v", err)
	}
	for range 3 {
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
	}
	// The queue's rows, down the top list of the panel: one of them plays.
	row, ok := tt.Find("歌02")
	if !ok || row.H <= 0 {
		t.Fatalf("no row of the queue in the panel, over %q", tt.Texts())
	}
	tt.Press(600, row.Y+row.H/2)
	tt.Release(600, row.Y+row.H/2)
	tt.Frame()
	tt.Frame()
	if got := a.pl.Current().Name; got != "歌02" {
		t.Fatalf("playing %q, want 歌02", got)
	}
	// The tracks before it are still listed, as they were.
	for _, s := range []string{"歌01", "歌03", "歌04"} {
		if !tt.HasText(s) {
			t.Errorf("missing %q in %q", s, tt.Texts())
		}
	}
}

// The app chooses Now Playing's pane before it makes the player: it
// crashed on start when the choice asked the player what played.
func TestLyricsPaneBeforePlayer(t *testing.T) {
	a := &app{}
	if pane := a.lyricsPaneChosen(); pane != paneCover {
		t.Errorf("pane %d", pane)
	}
}

// 上一首 plays the song before, however far this one has played: a few
// seconds in, it went back to this one's start, and took a second click.
func TestPrevGoesBackASong(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "一", Duration: 200000}, {ID: 2, Name: "二", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.pl.Hold(30 * time.Second)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("上一首"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if id := a.pl.Current().ID; id != 2 {
		t.Errorf("playing %d, want the one before, 2", id)
	}
}

// Now Playing holds still as the quality's badge goes, while the next song
// loads, and comes back: the row of times grew with it, moving the column.
func TestNowPlayingHoldsStillWithoutBadge(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "一", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneCover
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	var at []float32
	for _, st := range []*netease.Stream{{Level: "lossless"}, nil} {
		a.pl.SetStream(st)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		r, ok := tt.Find("播放进度")
		if !ok {
			t.Fatal("no progress over the playing page")
		}
		at = append(at, r.Y)
	}
	if at[0] != at[1] {
		t.Errorf("the progress moved from %v to %v as the badge went", at[0], at[1])
	}
}

// The [...] of the playing page's bar opens the queue and the comments
// over the middle of the page, and a click on it again closes them, as a
// press outside them or the escape key does.
func TestDrawerOpensAndCloses(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Move(600, 400) // over the picture: the bar of it rises
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	tt.Move(1000, 756)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !a.npDrawer.open || a.npPane != paneQueue {
		t.Fatalf("the [...] left the panel %v, on pane %d", a.npDrawer.open, a.npPane)
	}
	// It opens over the middle of the page, its foot towards the button.
	q, ok := tt.Find("待播清单")
	if !ok {
		t.Fatalf("no queue in the panel, over %q", tt.Texts())
	}
	if q.X < 300 || q.X+q.W > 900 {
		t.Errorf("the queue's head at %.0f..%.0f: the panel should open over the middle", q.X, q.X+q.W)
	}
	// A click on it again closes it.
	tt.Move(1000, 756)
	tt.Advance(50 * time.Millisecond)
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.npDrawer.open || a.npPane != paneCover {
		t.Errorf("a second click left the panel %v, on pane %d", a.npDrawer.open, a.npPane)
	}
}

// Now Playing over a song at its start shows its name and singer without
// a line: reading the lyrics as the line before the first was there
// panicked, and opening the page over a song at 0:00 closed the app.
func TestNowPlayingBeforeTheFirstLine(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics([]lyrics.Line{{At: 5 * time.Second, Text: "第一句"}})
	a.pl.Hold(0)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.Find("宝船"); !ok {
		t.Fatal("the song's name is gone")
	}
	if _, ok := tt.Find("第一句"); ok {
		t.Error("a line shows before the song reaches it")
	}
	a.pl.Hold(5 * time.Second)
	tt.Frame()
	if _, ok := tt.Find("第一句"); !ok {
		t.Errorf("the first line does not show once reached: %q", tt.Texts())
	}
}

// Resting, the playing page hides the pointer with its controls, as a
// video does; moving it brings both back.
func TestNowPlayingHidesThePointerWhenItRests(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Move(600, 300) // over the picture
	tt.Frame()
	if got := tt.Cursor(); got != ui.CursorDefault {
		t.Fatalf("pointer %v over the picture, want the default", got)
	}
	tt.Advance(npIdle + 300*time.Millisecond)
	tt.Frame()
	if got := tt.Cursor(); got != ui.CursorNone {
		t.Errorf("pointer %v once the listener rested, want it hidden", got)
	}
	tt.Move(700, 320)
	tt.Frame()
	if got := tt.Cursor(); got != ui.CursorDefault {
		t.Errorf("pointer %v after the move, want the default", got)
	}
}

// The playing page's controls go once the listener rests, and come back
// when the pointer moves: the page drawing what plays is not the listener
// acting, which once woke it on every frame and kept it from ever resting.
func TestNowPlayingHidesItsControlsWhenTheListenerRests(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	// Now Playing keeps a single collapse button on the bottom bar, not a
	// duplicate top-left button over the cover.
	if _, ok := tt.Find("返回"); ok {
		t.Fatal("duplicate top-left leave button still appears over the cover")
	}
	if _, ok := tt.Find("收起正在播放"); !ok {
		t.Fatal("no way back over the picture")
	}
	if _, ok := tt.Find("更多"); !ok {
		t.Fatal("no controls over the picture")
	}
	tt.Advance(npIdle + 200*time.Millisecond)
	tt.Frame()
	if d := tt.Now().Sub(a.npActiveAt); d < npIdle {
		t.Errorf("the page woke %v ago, want it resting", d)
	}
	if _, ok := tt.Find("收起正在播放"); ok {
		t.Error("the way back stayed once the listener rested")
	}
	if _, ok := tt.Find("更多"); ok {
		t.Error("the controls stayed once the listener rested")
	}
	tt.Move(600, 400)
	// The move itself asks for the frame that brings them back: they must
	// not wait for another act.
	tt.Advance(50 * time.Millisecond)
	if _, ok := tt.Find("收起正在播放"); !ok {
		t.Error("the way back did not come with the pointer")
	}
	if _, ok := tt.Find("更多"); !ok {
		t.Error("the controls did not come with the pointer")
	}
}

// Now Playing must expose only the bottom-left collapse button (never a
// duplicate top-left button) in both cover and lyrics modes, and clicking it
// closes Now Playing.
func TestNowPlayingHasSingleCollapseButton(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics([]lyrics.Line{{At: 0, Text: "第一句"}})
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(npSettle + 50*time.Millisecond)
	tt.Frame()

	for _, pane := range []int{paneCover, paneLyrics} {
		a.npPane = pane
		tt.Frame()
		if _, ok := tt.Find("返回"); ok {
			t.Fatalf("pane %d still shows duplicate top-left leave button", pane)
		}
		if _, ok := tt.Find("收起正在播放"); !ok {
			t.Fatalf("pane %d is missing bottom-left collapse button", pane)
		}
	}
	if err := tt.Click("收起正在播放"); err != nil {
		t.Fatalf("click bottom-left collapse button: %v", err)
	}
	tt.Frame()
	if a.nowPlaying {
		t.Fatal("clicking bottom-left collapse button did not close Now Playing")
	}
}

// The line sung at sinks to the foot of the page once the bar hides, and
// comes back up as the pointer wakes it.
func TestCoverLineSinksWhenTheBarRests(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics([]lyrics.Line{{At: 0, Text: "第一句"}})
	a.pl.Hold(time.Second)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Move(600, 300)
	tt.Frame()
	awake, ok := tt.Find("宝船")
	if !ok {
		t.Fatal("the song's name is gone")
	}
	tt.Advance(npIdle)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	sunk, ok := tt.Find("宝船")
	if !ok {
		t.Fatal("the song's name is gone after the bar hid")
	}
	if sunk.Y <= awake.Y+40 {
		t.Fatalf("the name went from %v to %v: it did not sink", awake.Y, sunk.Y)
	}
	tt.Move(700, 320)
	tt.Advance(50 * time.Millisecond)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	back, ok := tt.Find("宝船")
	if !ok {
		t.Fatal("the song's name is gone after the pointer woke it")
	}
	if back.Y < awake.Y-2 || back.Y > awake.Y+2 {
		t.Fatalf("the name came back to %v, from %v", back.Y, awake.Y)
	}
}

// The cover's translation stays off until the setting asks for it.
func TestCoverTranslationIsOffUntilAsked(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics([]lyrics.Line{{At: 0, Text: "原文", Translation: "译文"}})
	a.pl.Hold(time.Second)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if tt.HasText("译文") {
		t.Fatal("the translation showed by default")
	}
	a.settings.CoverTranslation = true
	tt.Frame()
	if !tt.HasText("译文") {
		t.Fatal("the translation did not show once asked for")
	}
}

// The names in the playing page's bar put the page away, and the player
// bar's open it again.
func TestNowPlayingBarTogglesThePage(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.nowPlaying {
		t.Fatal("the player bar did not open the page")
	}
	tt.Advance(700 * time.Millisecond)
	tt.Move(600, 760)
	tt.Frame()
	if err := tt.Click("收起正在播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.nowPlaying {
		t.Fatal("the page's bar did not put it away")
	}
}

// The cover turns to where the page is going when the listener opens and
// closes it quickly, rather than jumping back to the bar or to the page.
func TestNowPlayingTurnsItsCoverWhenInterrupted(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1200, 800)
	// Closed and at rest first, as the app is when a listener opens it.
	tt.Frame()
	tt.Advance(npSettle)
	tt.Frame()
	a.nowPlaying = true
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	open, ok := tt.Find("播放页封面")
	if !ok {
		t.Fatal("the page's cover is gone")
	}
	if open.W <= npCoverSize+2 || open.W >= 1198 {
		t.Fatalf("the opening cover is %v wide, not on its way from the bar", open.W)
	}
	a.nowPlaying = false
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	shut, ok := tt.Find("播放页封面")
	if !ok {
		t.Fatal("the page's cover is gone as it closes")
	}
	if shut.W >= 1198 {
		t.Fatalf("the closing cover jumped to the page at %v", shut.W)
	}
	if shut.W <= npCoverSize+2 {
		t.Fatalf("the closing cover jumped to the bar at %v", shut.W)
	}
	// A spring keeps its speed as the target turns: the cover may go on a
	// little, then come back, but never jump.
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	back, ok := tt.Find("播放页封面")
	if !ok {
		t.Fatal("the page's cover is gone as it comes back")
	}
	if back.W > shut.W {
		t.Fatalf("the cover went from %v to %v: it did not come back", shut.W, back.W)
	}
	a.nowPlaying = true
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	again, ok := tt.Find("播放页封面")
	if !ok {
		t.Fatal("the page's cover is gone as it opens again")
	}
	if again.W <= back.W {
		t.Fatalf("the cover went from %v to %v: it did not turn again", back.W, again.W)
	}
	if again.W >= 1198 {
		t.Fatalf("the cover jumped to the page at %v", again.W)
	}
	tt.Advance(npSettle)
	tt.Frame()
	if !a.nowPlaying || !tt.HasText("更多") {
		t.Fatal("the page did not settle open after turning again")
	}
	a.nowPlaying = false
	tt.Frame()
	tt.Advance(npSettle)
	tt.Frame()
	if a.nowPlaying || tt.HasText("更多") {
		t.Fatal("the page did not settle closed after turning again")
	}
}

// The bar's cover waits for the page's cover to come back to its slot,
// rather than showing a second one before it lands.
func TestPlayerBarCoverWaitsForThePageToReturn(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(npSettle)
	tt.Frame()
	if _, ok := tt.Find("播放栏封面"); !ok {
		t.Fatal("no cover in the bar at rest")
	}
	a.nowPlaying = true
	tt.Frame()
	tt.Advance(npSettle)
	tt.Frame()
	a.nowPlaying = false
	tt.Frame()
	if _, ok := tt.Find("播放栏封面"); ok {
		t.Fatal("the bar's cover showed while the page's cover was coming back")
	}
	tt.Advance(npSettle)
	tt.Frame()
	if _, ok := tt.Find("播放栏封面"); !ok {
		t.Fatal("the bar's cover did not come back once the page had gone")
	}
}

// Bright and dark regions choose readable ink, and only sharp busy corners get a backing.
func TestNowPlayingAdaptiveInk(t *testing.T) {
	bright := regionTone{luma: 1}
	dark := regionTone{}
	busy := regionTone{luma: 0.75, spread: 0.18, contrast: 0.9}
	regions := npRegions(npCoverTone{valid: true, topLeft: busy, topRight: busy, foot: bright, rightMid: dark}, 1280, 720)
	if npTextStyle(white, regions.foot).ink != npDarkInk || npChromeStyle(bright).restFg != npDarkInk.Alpha(0.82) {
		t.Error("bright regions should use dark ink")
	}
	if npTextStyle(white, regions.lyrics).ink != white || npChromeStyle(dark).restFg != white.Alpha(0.86) {
		t.Error("dark regions should use light ink")
	}
	if npChromeStyle(regions.topLeft).restBg.A == 0 {
		t.Error("the busy top-left corner needs a backing")
	}
	if npChromeStyle(regions.topRight).restBg.A != 0 {
		t.Error("the blurred top-right corner should have no backing")
	}
}

// Collect sits to the right of Next in Now Playing and opens the playlist picker.
func TestNowPlayingCollectOnTheRight(t *testing.T) {
	a := playingTestApp()
	tt := nowPlayingFrame(t, a)
	next, hasNext := tt.Find("下一首")
	collect, hasCollect := tt.Find("收藏到歌单")
	if !hasNext || !hasCollect || collect.X < next.X+next.W {
		t.Fatalf("collect %v (found %v) should be to the right of next %v (found %v)", collect, hasCollect, next, hasNext)
	}
	if err := tt.Click("收藏到歌单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.collecting.open {
		t.Fatal("the playlist picker did not open")
	}
}

// Save Now Playing ink samples for visual review.
func TestNowPlayingInkFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to save ink samples")
	}
	makeSolid := func(c color.RGBA) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 64, 64))
		for y := range 64 {
			for x := range 64 {
				img.SetRGBA(x, y, c)
			}
		}
		return img
	}
	setup := func(pic string, img *image.RGBA, pane int) *ui.Tester {
		a := newTestApp()
		a.settings = defaultSettings()
		tint, tone := dominantColor(img), measureCoverTone(shrink(img, 32))
		bmp := ui.NewBitmap(img)
		stage := ui.NewBitmap(stageBlur(img))
		a.art.art[netease.Sized(pic, 600)+"#backdrop"] = &artwork{bmp: bmp, stage: stage, tint: tint, tone: tone}
		a.art.art[netease.Sized(pic, 1280)] = &artwork{bmp: bmp, tint: tint}
		for range cap(a.art.sem) {
			a.art.sem <- struct{}{}
		}
		a.pl.Cue([]netease.Track{{
			ID:       9,
			Name:     "New York",
			Artists:  []netease.Artist{{Name: "Jake Isaac"}},
			Album:    netease.Album{PicURL: pic},
			Duration: 200000,
		}})
		a.pl.SetLyrics([]lyrics.Line{
			{At: 0, Text: "I left my heart in NY"},
			{At: 5 * time.Second, Text: "How she loved me so"},
		})
		a.nowPlaying = true
		a.npPane = pane
		tt := nowPlayingFrameAt(t, a, 1280, 720)
		tt.Move(640, 360)
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
		return tt
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	save := func(name string, tester *ui.Tester) {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tester.Image()); err != nil {
			t.Fatal(err)
		}
	}
	save("np-bright.png", setup("white-cover", makeSolid(color.RGBA{252, 252, 252, 255}), paneCover))

	ttLyrics := setup("white-cover", makeSolid(color.RGBA{252, 252, 252, 255}), paneLyrics)
	save("np-bright-lyrics.png", ttLyrics)

	ttDark := setup("dark-cover", makeSolid(color.RGBA{118, 56, 42, 255}), paneCover)
	save("np-dark.png", ttDark)

	// High-contrast top-left corner (white strip + dark red artwork) to check
	// adaptive backing on the back button.
	busy := makeSolid(color.RGBA{132, 62, 46, 255})
	for y := range 64 {
		for x := range 10 {
			busy.SetRGBA(x, y, color.RGBA{248, 248, 248, 255})
		}
	}
	for y := 2; y < 10; y++ {
		for x := 2; x < 12; x++ {
			busy.SetRGBA(x, y, color.RGBA{18, 42, 34, 255})
		}
	}
	ttBusy := setup("busy-cover", busy, paneCover)
	save("np-busy-corner.png", ttBusy)
}
