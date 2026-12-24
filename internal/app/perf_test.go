package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/report"
)

// A settled home page must neither schedule continuous redraws nor reload its covers after a long idle.
func TestHomeIdleFrameBudget(t *testing.T) {
	a, tt := loadHomeCovers(t, homeCoverDir(t, 260), 260)
	// The logo's deliberate Painter.After timer is not a continuous frame request.
	tt.Advance(time.Second)
	tt.Frame()
	now := a.art.asked.Add(artKeep + time.Minute)
	a.art.now = func() time.Time { return now }
	for i := range 60 {
		tt.Advance(time.Second / 60)
		tt.Frame()
		if tt.FramePending() || len(a.art.busy) != 0 || a.crashed != "" {
			t.Fatalf("idle frame %d: pending=%t, reloads=%d, crash=%q", i, tt.FramePending(), len(a.art.busy), a.crashed)
		}
	}
}

// playingApp is an app playing a track with lyrics, at a position the test
// sets with pl.Seek, and the number of times its view was built.
func playingApp() (*app, *ui.Tester, *int) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 7, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}
	a.pl.Cue([]netease.Track{tr})
	// A line every 10 seconds, sung over the first 5 of them.
	var lrc string
	for i := range 12 {
		lrc += "[0" + string(rune('0'+i*10/60)) + ":" + string(rune('0'+i*10%60/10)) + "0.00]一二三四五六\n"
	}
	lines := lyrics.Build(lrc, "", "")
	for i := range lines {
		l := &lines[i]
		l.End = l.At + 5*time.Second
		l.Words = lyrics.SpreadWords(l.Text, l.At, l.End)
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(0)
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) { builds++; a.view(c) }, 1200, 800)
	return a, tt, &builds
}

// framesAt counts the frames the view asks for over a second, at 60 a
// second, with playback held at pos.
func framesAt(a *app, tt *ui.Tester, pos time.Duration) int {
	a.pl.Seek(pos)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	asked := 0
	for range 60 {
		tt.Advance(time.Second / 60)
		if tt.FramePending() {
			asked++
			tt.Frame()
		}
	}
	return asked
}

// Now Playing asks for frames only as fast as what it shows changes. The
// Tester runs timers as it settles a frame, so this counts only what does
// not change for a while: a frame log of the app (MYGO_FRAME_STATS) measures
// the rest.
func TestNowPlayingFrameBudget(t *testing.T) {
	a, tt, _ := playingApp()
	if n := framesAt(a, tt, 12*time.Second); n > 3 {
		t.Errorf("a page under the player: %d frames a second", n)
	}
	// The lyrics still, they ask for no more than the scroll asks.
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.nowPlaying, a.npPane = true, paneLyrics
	if n := framesAt(a, tt, 12*time.Second); n > 3 {
		t.Errorf("the lyrics, still: %d frames a second", n)
	}
	// The cover on its own, as the app shows it, and under the pointer:
	// neither asks for more than a still song's share.
	a.npPane = paneCover
	if n := framesAt(a, tt, 12*time.Second); n > 3 {
		t.Errorf("the cover, still: %d frames a second", n)
	}
}

// Once the idle timeout passed, a pinned bar used to rebuild the lyrics every millisecond.
func TestNowPlayingTimerBudget(t *testing.T) {
	a, tt, builds := playingApp()
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.nowPlaying, a.npPane = true, paneCover
	a.pl.Hold(12 * time.Second)
	tt.Frame()
	tt.Advance(npIdle + time.Second)
	count := func(d time.Duration) int {
		before := *builds
		tt.Advance(d)
		return *builds - before
	}
	if n := count(240 * time.Millisecond); n > 1 {
		t.Errorf("the plain cover line rebuilt %d times within a line", n)
	}

	a.npPane = paneLyrics
	tt.Frame()
	tt.Advance(time.Second) // let the controls and the scroll come to rest
	if n := count(120 * time.Millisecond); n < 2 || n > 5 {
		t.Errorf("singing with the bar pinned: %d builds in 120 ms, want about 3", n)
	}
	a.pl.Hold(17 * time.Second) // the last word ends at 15s
	tt.Frame()
	if n := count(120 * time.Millisecond); n > 1 {
		t.Errorf("the finished line rebuilt %d times", n)
	}
}

// Another song's backdrop fades in over the last one's, which is then let
// go, so that the backdrop stops asking for frames.
func TestBackdropFadeEnds(t *testing.T) {
	a, tt, _ := coverApp(t)
	a.art.art[netease.Sized("a", 600)+"#backdrop"] = &artwork{tint: ui.RGB(200, 40, 40)}
	a.art.art[netease.Sized("b", 600)+"#backdrop"] = &artwork{tint: ui.RGB(40, 40, 200)}
	q := a.pl.Queue()
	q[1].Album.PicURL, q[2].Album.PicURL = "a", "b"
	tt.Frame()
	a.pl.Next()
	tt.Frame()
	if a.backdropCache.before == nil {
		t.Fatal("the backdrop changed songs without fading")
	}
	tt.Advance(backdropFade + 100*time.Millisecond)
	tt.Frame()
	if a.backdropCache.before != nil {
		t.Error("the last song's backdrop still fades after the fade")
	}
}

// FM should update both animated backgrounds on every repaint without a second composite.
func TestFMBackgroundFrameBudget(t *testing.T) {
	// Count real grid updates and canvas submissions without rasterizing the
	// shaders in software for every frame.
	oldASCII, oldAurora := drawLivingASCIILayer, renderAuroraCanvas
	defer func() { drawLivingASCIILayer, renderAuroraCanvas = oldASCII, oldAurora }()
	composites := 0
	drawLivingASCIILayer = func(*ui.Painter, ui.Rect, float32, float32, *ui.Bitmap, *ui.Bitmap, *ui.Bitmap) {
		composites++
	}
	renderAuroraCanvas = func(*ui.Painter, *ui.Canvas, float32, float32, float32, fmAuroraPalette) {}

	var card fmASCIIState
	var layer fmASCIILayer
	var pane fmAuroraState
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
			pane.drawPane(p, r, ui.Rect{}, true, true, false, false, 0.35)
			card.draw(p, r, &layer, 2, true, false, false, 0.35)
		})
	}, 80, 42)
	tt.Frame()
	grids, draws, layers := card.gridComputes, pane.shaderDraws, composites
	for range 6 {
		tt.Advance(4 * time.Millisecond)
		tt.Frame()
	}
	if card.gridComputes-grids != 6 || pane.shaderDraws-draws != 6 || composites-layers != 6 {
		t.Errorf("original motion on six repaints: %d grids, %d canvases, %d composites",
			card.gridComputes-grids, pane.shaderDraws-draws, composites-layers)
	}
}

// Opening a paused FM page used to leave its shader uncached until the next input event.
func TestQuietFMPageBudget(t *testing.T) {
	oldASCII, oldAurora := drawLivingASCIILayer, renderAuroraCanvas
	defer func() { drawLivingASCIILayer, renderAuroraCanvas = oldASCII, oldAurora }()
	composites := 0
	drawLivingASCIILayer = func(p *ui.Painter, _ ui.Rect, _ float32, _ float32, _, _, _ *ui.Bitmap) {
		if p.Scale() == 1 { // The canvas draws in device pixels, the page at 125%.
			composites++
		}
	}
	renderAuroraCanvas = func(*ui.Painter, *ui.Canvas, float32, float32, float32, fmAuroraPalette) {}
	a := newFMTestApp(nil, nil, false)
	var tracked bool
	tt := ui.NewTester(func(c *ui.Context) {
		tracked = tracksShaderImages(c)
		a.view(c)
	}, 960, 640)
	tt.SetScale(1.25)
	composites = 0
	tt.Advance(time.Second)
	if a.crashed != "" || a.fmASCII.gridComputes == 0 {
		t.Fatalf("missing FM page: %s", a.crashed)
	}
	want := 1
	if tracked {
		want = 0 // The renderer can reuse the frame directly.
	}
	if composites != want {
		t.Errorf("quiet page drew %d offscreen composites, want %d", composites, want)
	}
}

// Repainting a paused card used to run the full shader despite its grid being unchanged.
func TestPausedFMCompositeBudget(t *testing.T) {
	original := drawLivingASCIILayer
	defer func() { drawLivingASCIILayer = original }()
	draws := 0
	drawLivingASCIILayer = func(*ui.Painter, ui.Rect, float32, float32, *ui.Bitmap, *ui.Bitmap, *ui.Bitmap) {
		draws++
	}
	var s fmASCIIState
	var layer fmASCIILayer
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
			s.draw(p, r, &layer, 3, false, false, true, 0)
		})
	}, 83, 44)
	tt.Advance(200 * time.Millisecond)
	if layer.canvas == nil {
		t.Fatal("the card needed another input event to finish caching")
	}
	draws = 0
	for range 20 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	if draws != 0 {
		t.Fatalf("paused card repainted %d times", draws)
	}
	s.setTarget(tt.Now(), "red", livingASCIIPaletteFromTint(ui.RGB(225, 65, 45)), nil, true)
	tt.Frame()
	tt.Frame()
	if draws != 1 {
		t.Fatalf("new cover painted %d times, want 1", draws)
	}
	// One more pixel, but the same number of cells.
	grids := s.gridComputes
	tt.SetSize(84, 44)
	tt.Advance(200 * time.Millisecond)
	if draws == 1 || layer.canvas == nil || s.gridComputes != grids {
		t.Fatal("resizing within a cell should update the composite alone")
	}
}

// Dragging the Now Playing drawer used to rebuild and lay out every track in
// the queue and every loaded comment on both build passes of each drag move.
func TestNowPlayingDrawerDragVirtualizesLists(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	const nTracks = 500
	tracks := make([]netease.Track, nTracks)
	for i := range tracks {
		tracks[i] = netease.Track{
			ID:       int64(i + 1),
			Name:     "宝船",
			Artists:  []netease.Artist{{ID: int64(i + 1), Name: "DOUDOU"}},
			Duration: 200000,
		}
	}
	a.pl.Cue(tracks)
	a.pl.SetLyrics(nil)
	hot := make([]netease.Comment, 15)
	for i := range hot {
		hot[i] = netease.Comment{ID: int64(1000 + i), Content: "热门评论测试内容"}
		hot[i].User.Nickname = "热评用户"
	}
	latest := make([]netease.Comment, 300)
	for i := range latest {
		latest[i] = netease.Comment{ID: int64(2000 + i), Content: "最新评论测试内容"}
		latest[i].User.Nickname = "最新用户"
	}
	a.comments = commentState{
		track:  tracks[0].ID,
		thread: tracks[0].Thread(),
		hot:    hot,
		latest: latest,
		total:  1499,
		more:   false,
		loaded: true,
	}
	a.nowPlaying, a.npPane = true, paneQueue
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	grip, ok := tt.Find("移动更多面板")
	if !ok {
		t.Fatal("no panel grip")
	}
	x, y := grip.X+grip.W/2, grip.Y+grip.H/2
	tt.Press(x, y)
	for i := 1; i <= 10; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Move(x+float32(i*10), y-float32(i*5))
	}
	tt.Release(x+100, y-50)
	tt.Advance(time.Second)
	tt.Frame()

	if a.npDrawer.position.X < 90 || a.npDrawer.position.Y > -40 {
		t.Fatalf("drawer did not follow drag: position = %+v", a.npDrawer.position)
	}
	qFirst, qLast := a.npDrawer.queueList.Visible()
	if qLast < qFirst || qLast-qFirst+1 > 12 {
		t.Fatalf("queue visible rows = [%d, %d], want a small virtualized window", qFirst, qLast)
	}
	cFirst, cLast := a.comments.list.Visible()
	if cLast < cFirst || cLast-cFirst+1 > 12 {
		t.Fatalf("comments visible rows = [%d, %d], want a small virtualized window", cFirst, cLast)
	}
	if n := framesAt(a, tt, 0); n > 3 {
		t.Errorf("settled drawer asked for %d frames a second", n)
	}
}

// Once settled on a slide, the annual report view asks for zero idle frames.
func TestAnnualReportIdleFrameBudget(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	dir := t.TempDir()
	st := seedAnnualHistory(t, dir)
	evs, err := st.LoadAll()
	if err != nil {
		t.Fatal(err)
	}
	built := report.Build(*report.LatestCampaign(loc), evs, loc)

	a := newTestApp()
	a.settings = defaultSettings()
	a.reportOpen = true
	a.reportData = &built
	a.reportSlide = 4 // 24-hour chart slide

	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	asked := 0
	for range 60 {
		tt.Advance(time.Second / 60)
		if tt.FramePending() {
			asked++
			tt.Frame()
		}
	}
	if asked > 0 {
		t.Errorf("settled annual report asked for %d idle frames/sec, want 0", asked)
	}
}

// playFrames runs d at 60 frames a second, as springs settle in the app.
func playFrames(tt *ui.Tester, d time.Duration) {
	for range int(d / (time.Second / 60)) {
		tt.Advance(time.Second / 60)
		tt.Frame()
	}
}

// Custom Now Playing styles must settle to zero idle frames when paused or
// under ReduceMotion, preventing idle GPU redraw leaks.
func TestNowPlayingStylesIdleFrameBudget(t *testing.T) {
	for _, style := range []string{npStyleGlass, npStyleCinema} {
		t.Run(style, func(t *testing.T) {
			a, tt, _ := playingApp()
			a.settings.NowPlayingStyle = style
			a.nowPlaying = true
			// 1. ReduceMotion while playing stays within the static lyric budget.
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			if n := framesAt(a, tt, 12*time.Second); n > 3 {
				t.Errorf("%s ReduceMotion while playing asked %d frames/sec, want <= 3", style, n)
			}
			// 2. Paused with full motion enabled must settle to 0 idle frames/sec.
			a2 := newTestApp()
			a2.settings = defaultSettings()
			a2.settings.NowPlayingStyle = style
			a2.pl.Cue([]netease.Track{{ID: 7, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}})
			a2.pl.SetLyrics(nil)
			a2.nowPlaying = true
			tt2 := ui.NewTester(a2.view, 1200, 800)
			tt2.SetPreferences(ui.Preferences{ReduceMotion: false})
			tt2.Frame()
			// The springs start over from the jump: a second in frames as
			// they come lets them settle before this counts.
			tt2.Advance(npIdle + time.Second)
			playFrames(tt2, time.Second)
			asked := 0
			for range 60 {
				tt2.Advance(time.Second / 60)
				if tt2.FramePending() {
					asked++
					tt2.Frame()
				}
			}
			if asked > 0 {
				t.Errorf("%s paused after settle asked %d idle frames/sec, want 0", style, asked)
			}
		})
	}
}

