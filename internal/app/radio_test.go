package app

import (
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/trackfilter"
)

func TestCommentTime(t *testing.T) {
	now := time.Date(2026, 10, 25, 22, 0, 0, 0, time.Local)
	for _, c := range []struct {
		t    time.Time
		want string
	}{
		{now.Add(-20 * time.Second), "刚刚"},
		{now.Add(-42 * time.Minute), "42分钟前"},
		{now.Add(-5 * time.Hour), "17:00"},
		{now.Add(-23 * time.Hour), "昨天 23:00"},
		{time.Date(2026, 3, 8, 9, 0, 0, 0, time.Local), "3月8日"},
		{time.Date(2021, 4, 10, 9, 0, 0, 0, time.Local), "2021年4月10日"},
	} {
		if got := commentTime(c.t, now); got != c.want {
			t.Errorf("%v: %q, want %q", c.t, got, c.want)
		}
	}
}

// Heart mode playing, its card and Now Playing offer to leave it, which
// keeps the song playing.
func TestExitHeartMode(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "听众"}
	a.pl.Cue([]netease.Track{{ID: 1, Name: "晚风"}, {ID: 2, Name: "推荐的歌"}})
	a.pl.AttachRadio(heartRadio, func(got func([]netease.Track)) {})
	a.route = route{page: pageFM}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("退出心动模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pl.Radio() != "" || a.pl.Current().ID != 1 || len(a.pl.Queue()) != 1 {
		t.Fatalf("radio %q, current %v, queue %d", a.pl.Radio(), a.pl.Current(), len(a.pl.Queue()))
	}
	if !tt.HasText("开启心动模式") {
		t.Errorf("card still on: %q", tt.Texts())
	}

	a.pl.AttachRadio(heartRadio, func(got func([]netease.Track)) {})
	a.nowPlaying = true
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("退出心动模式"); err != nil {
		t.Fatal(err)
	}
	if a.pl.Radio() != "" || a.pl.Current().ID != 1 {
		t.Fatalf("from Now Playing: radio %q, current %v", a.pl.Radio(), a.pl.Current())
	}
}

// An FM batch filtered down to nothing asks again and delivers the next batch through the UI post.
func TestBlockedFMBatchRetries(t *testing.T) {
	a := newTestApp()
	a.settings.BlockedArtists = []blockedArtist{{ID: 10, Name: "已屏蔽"}}
	old := personalFM
	t.Cleanup(func() { personalFM = old })
	calls := 0
	personalFM = func(string) ([]netease.Track, error) {
		calls++
		if calls == 1 {
			return []netease.Track{{ID: 1, Artists: []netease.Artist{{ID: 10}}}}, nil
		}
		return []netease.Track{{ID: 2}}, nil
	}
	posts := make(chan func(), 1)
	a.post = func(fn func()) { posts <- fn }
	a.radioFeed(fmRadio(netease.FMDefault))(func(tracks []netease.Track) {
		if len(tracks) != 1 || tracks[0].ID != 2 || calls != 2 {
			t.Errorf("FM yielded %v after %d requests", tracks, calls)
		}
	})
	wait(t, posts, "FM feed")()
}

// Heart mode keeps blocked and cached AI artists on its first feed and refills while applying its date filter.
func TestHeartModeIgnoresRecommendationFilters(t *testing.T) {
	a := newTestApp()
	a.profile = &netease.Profile{UserID: 1}
	a.mine = []netease.Playlist{{ID: 11, SpecialType: 5}}
	a.liked = map[int64]bool{1: true}
	a.settings.FilterAI, a.settings.FilterOther = true, true
	a.settings.BlockedArtists = []blockedArtist{{ID: 10, Name: "已屏蔽"}}
	a.filter.Store.SetVerdict(20, trackfilter.Verdict{AI: true, CheckedAt: a.filter.Now().Unix()})
	a.filter.Store.SetAlbumTime(30, blockCutoff.UnixMilli())
	a.pl.Blocked = a.blocked
	a.pl.Cue([]netease.Track{{ID: 1}})
	old := heartMode
	t.Cleanup(func() { heartMode = old })
	heartMode = func(last, seed, pid int64) ([]netease.Track, error) {
		return []netease.Track{
			{ID: 2, Artists: []netease.Artist{{ID: 10}}},
			{ID: 3, Artists: []netease.Artist{{ID: 20}}},
			{ID: 4, Album: netease.Album{ID: 30}},
		}, nil
	}
	posts := make(chan func(), 2)
	a.post = func(fn func()) { posts <- fn }

	assertFeed := func(tracks []netease.Track) {
		t.Helper()
		if len(tracks) != 2 || tracks[0].ID != 2 || tracks[1].ID != 3 {
			t.Fatalf("heart mode kept %v, want tracks 2 and 3", tracks)
		}
		if a.blocked(tracks[0]) || a.blocked(tracks[1]) {
			t.Fatal("the player still filters the heart mode songs")
		}
	}

	a.startHeartMode()
	wait(t, posts, "first heart mode feed")()
	if a.pl.Radio() != heartRadio {
		t.Fatalf("radio %q, want heart mode", a.pl.Radio())
	}
	assertFeed(a.pl.Queue()[1:])
	a.radioFeed(heartRadio)(assertFeed)
	wait(t, posts, "heart mode refill")()
}

func stubHeavyFMShaders(t *testing.T) {
	t.Helper()
	oldASCII := drawLivingASCIILayer
	drawLivingASCIILayer = func(*ui.Painter, ui.Rect, float32, float32, *ui.Bitmap, *ui.Bitmap, *ui.Bitmap) {}
	t.Cleanup(func() { drawLivingASCIILayer = oldASCII })
}

// Switching the FM mode while another FM mode is playing keeps the newly
// chosen mode selected while the new feed loads instead of snapping back.
func TestFMModeSelectorKeepsPendingModeWhileLoading(t *testing.T) {
	stubHeavyFMShaders(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageFM}
	a.pl.Cue([]netease.Track{{ID: 1, Name: "当前歌曲"}})
	a.pl.AttachRadio(fmRadio(netease.FMDefault), func(got func([]netease.Track)) {})

	oldFM := personalFM
	t.Cleanup(func() { personalFM = oldFM })
	release := make(chan struct{})
	personalFM = func(mode string) ([]netease.Track, error) {
		<-release
		return []netease.Track{{ID: 99, Name: "探索新声"}}, nil
	}
	posts := make(chan func(), 2)
	a.post = func(fn func()) { posts <- fn }

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("探索"); err != nil {
		t.Fatal(err)
	}
	// Multiple rebuilds while the request is still in-flight must preserve fmMode=2.
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	if a.radioStarting != fmRadio(netease.FMExplore) {
		t.Fatalf("radioStarting = %q, want %q", a.radioStarting, fmRadio(netease.FMExplore))
	}
	if a.fmMode != 2 {
		t.Fatalf("fmMode snapped back to %d while loading, want 2", a.fmMode)
	}

	close(release)
	wait(t, posts, "FM explore feed")()
	tt.Frame()
	if a.pl.Radio() != fmRadio(netease.FMExplore) || a.fmMode != 2 {
		t.Fatalf("after load: radio=%q fmMode=%d, want fm:explore and 2", a.pl.Radio(), a.fmMode)
	}
}

// Idle Private FM omits redundant channel cards, starting playback shows
// upcoming radio tracks, and clicking an upcoming track jumps directly to it.
func TestFMIdleCleanAndUpNextJump(t *testing.T) {
	stubHeavyFMShaders(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageFM}

	oldFM := personalFM
	t.Cleanup(func() { personalFM = oldFM })
	gotMode := make(chan string, 1)
	personalFM = func(mode string) ([]netease.Track, error) {
		gotMode <- mode
		return []netease.Track{
			{ID: 10, Name: "第一首", Duration: 180000},
			{ID: 11, Name: "下一首候选", Duration: 210000},
		}, nil
	}
	posts := make(chan func(), 2)
	a.post = func(fn func()) { posts <- fn }

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if tt.HasText("调频频道") {
		t.Fatalf("idle FM page still showed duplicate 调频频道 section")
	}
	if err := tt.Click("探索"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("开始收听"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if mode := wait(t, gotMode, "FM start request"); mode != netease.FMExplore {
		t.Fatalf("requested mode %q, want %q", mode, netease.FMExplore)
	}
	wait(t, posts, "FM start tracks")()
	tt.Frame()
	if err := tt.Click("下一首候选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if cur := a.pl.Current(); cur == nil || cur.ID != 11 {
		t.Fatalf("current track = %v, want ID 11 after clicking up-next row", cur)
	}
}

// The full-pane FM aurora retargets A -> B -> C smoothly from the blended
// midpoint, snaps cleanly on dark/light switch, stops requesting frames and
// redrawing its canvas at rest or under ReduceMotion, and previews the synced
// non-credit lyric line.
func TestFMAuroraRetargetIdleAndLyricPreview(t *testing.T) {
	var st fmAuroraState
	t0 := time.Date(2026, 12, 11, 16, 0, 0, 0, time.UTC)
	palA := fmAuroraPaletteFromTint(ui.RGB(220, 50, 60), true)
	palB := fmAuroraPaletteFromTint(ui.RGB(40, 110, 235), true)
	palC := fmAuroraPaletteFromTint(ui.RGB(50, 190, 110), true)
	palCLight := fmAuroraPaletteFromTint(ui.RGB(50, 190, 110), false)

	st.setTarget(t0, "a", true, palA, false)
	st.setTarget(t0, "b", true, palB, false)
	mid := t0.Add(fmAuroraFade / 2)
	if !st.step(mid, false, false, false, 0) {
		t.Fatal("mid-fade should request frames")
	}
	blended := st.curPal
	st.setTarget(mid, "c", true, palC, false)
	if st.fromPal != blended {
		t.Fatalf("retarget A->B->C snapped fromPal, want blended midpoint")
	}
	done := mid.Add(fmAuroraFade + 10*time.Millisecond)
	if st.step(done, false, false, false, 0) {
		t.Fatal("settled fade while paused should stop requesting frames")
	}
	if st.curPal != palC {
		t.Fatalf("settled palette did not reach palC")
	}
	// Theme flip (dark -> light) snaps immediately without flashing an inverted canvas.
	st.setTarget(done, "c", false, palCLight, false)
	if st.fading || st.curPal != palCLight {
		t.Fatalf("dark->light switch should settle immediately")
	}
	if st.step(done.Add(33*time.Millisecond), true, true, false, 0.5) {
		t.Fatal("frozen state should not request frames")
	}
	if st.step(done.Add(66*time.Millisecond), true, false, true, 0.5) {
		t.Fatal("ReduceMotion should not request frames")
	}

	// Idle FM page asks for zero aurora frames and zero extra shader draws.
	stubHeavyFMShaders(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageFM}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	a.fmAurora.frameAsks = 0
	drawsBefore := a.fmAurora.shaderDraws
	tt.Advance(time.Second)
	if a.fmAurora.frameAsks != 0 || a.fmAurora.shaderDraws != drawsBefore {
		t.Fatalf("idle FM aurora kept working: asks=%d draws=%d->%d", a.fmAurora.frameAsks, drawsBefore, a.fmAurora.shaderDraws)
	}

	// Lyric preview skips credit lines and follows playback position.
	a.pl.Cue([]netease.Track{{ID: 1, Name: "夜航船", Duration: 200000}})
	lines := lyrics.Build("[00:01.00]作词 : 林夕\n[00:10.00]星光照亮海面\n[00:25.00]风吹过甲板\n", "", "")
	a.pl.SetLyrics(lines)
	a.pl.Hold(2 * time.Second)
	if txt, ok := fmLyricPreview(a.pl); !ok || txt != "星光照亮海面" {
		t.Fatalf("over credits got (%q, %v), want first sung line", txt, ok)
	}
	a.pl.Seek(26 * time.Second)
	if txt, ok := fmLyricPreview(a.pl); !ok || txt != "风吹过甲板" {
		t.Fatalf("at 26s got (%q, %v), want second sung line", txt, ok)
	}
}

// Active Heart Mode populates fmCard with its track, omits FM-only trash, and
// drives live Living ASCII and full-pane aurora animation frames.
func TestFMCardShowsActiveHeartModeWithLiveMotion(t *testing.T) {
	stubHeavyFMShaders(t)
	roseArt := syntheticCoverArt(color.RGBA{228, 78, 118, 255})
	a := newFMTestApp(nil, map[string]*artwork{"rose": roseArt}, false)
	a.profile = &netease.Profile{UserID: 1, Nickname: "听众"}
	a.pl.Cue([]netease.Track{
		{ID: 50, Name: "心动夜曲", Artists: []netease.Artist{{Name: "落日飞车"}}, Album: netease.Album{Name: "红心专辑", PicURL: "rose"}, Duration: 210000},
		{ID: 51, Name: "心动下一首", Album: netease.Album{PicURL: "rose"}, Duration: 195000},
	})
	a.pl.AttachRadio(heartRadio, func(got func([]netease.Track)) {})
	a.pl.Hold(time.Second)

	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(true)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()

	if !tt.HasText("心动夜曲") {
		t.Fatalf("fmCard did not display active Heart Mode track: %q", tt.Texts())
	}
	if _, ok := tt.Find("不喜欢"); ok {
		t.Fatal("FM-only 不喜欢 button should be hidden during Heart Mode")
	}
	if a.fmASCII.targetKey != "rose" || a.fmAurora.targetKey != "rose" {
		t.Fatalf("targets ascii=%q aurora=%q, want rose", a.fmASCII.targetKey, a.fmAurora.targetKey)
	}
	a.fmASCII.frameAsks, a.fmAurora.frameAsks = 0, 0
	tt.Advance(400 * time.Millisecond)
	if a.fmASCII.frameAsks == 0 || a.fmAurora.frameAsks == 0 {
		t.Fatalf("Heart Mode failed to animate fmCard/aurora: asciiAsks=%d auroraAsks=%d", a.fmASCII.frameAsks, a.fmAurora.frameAsks)
	}
}

// Idle Private FM selects preview covers in priority order (current > daily >
// mine > recommended), tints ambient surfaces from the preview cover, and
// stays completely idle with zero frame asks at rest.
func TestFMIdlePreviewCoverPriorityAndIdleBudget(t *testing.T) {
	stubHeavyFMShaders(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageFM}

	// Priority order check: recPlaylists -> mine -> daily -> current player track.
	a.recPlaylists = []netease.Playlist{{ID: 1, CoverURL: "rec1"}, {ID: 2, CoverURL: "rec2"}}
	if p1, p2 := a.fmPreviewCovers(); p1 != "rec1" || p2 != "rec2" {
		t.Fatalf("rec fallback = (%q, %q), want (rec1, rec2)", p1, p2)
	}
	a.mine = []netease.Playlist{{ID: 3, CoverURL: "mine1"}}
	if p1, p2 := a.fmPreviewCovers(); p1 != "mine1" || p2 != "rec1" {
		t.Fatalf("mine priority = (%q, %q), want (mine1, rec1)", p1, p2)
	}
	a.daily = []netease.Track{{ID: 4, Album: netease.Album{PicURL: "daily1"}}, {ID: 5, Album: netease.Album{PicURL: "daily1"}}}
	if p1, p2 := a.fmPreviewCovers(); p1 != "daily1" || p2 != "mine1" {
		t.Fatalf("daily priority + dedupe = (%q, %q), want (daily1, mine1)", p1, p2)
	}
	a.pl.Cue([]netease.Track{{ID: 6, Name: "当前非电台", Album: netease.Album{PicURL: "cur1"}}})
	if p1, p2 := a.fmPreviewCovers(); p1 != "cur1" || p2 != "daily1" {
		t.Fatalf("current priority = (%q, %q), want (cur1, daily1)", p1, p2)
	}

	// Seed artwork for the preview cover and verify ambient tint + zero idle frames.
	curArt := syntheticCoverArt(color.RGBA{42, 130, 218, 255})
	a.art.art[netease.Sized("cur1", 600)+"#backdrop"] = curArt
	a.art.art[netease.Sized("cur1", 600)] = curArt
	a.art.art[netease.Sized("daily1", 400)] = curArt
	for range cap(a.art.sem) {
		a.art.sem <- struct{}{}
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(true)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if a.fmASCII.targetKey != "cur1" || a.fmAurora.targetKey != "cur1" {
		t.Fatalf("idle preview cover did not tint surfaces: ascii=%q aurora=%q", a.fmASCII.targetKey, a.fmAurora.targetKey)
	}
	a.fmASCII.frameAsks, a.fmAurora.frameAsks = 0, 0
	drawsBefore := a.fmAurora.shaderDraws
	tt.Advance(time.Second)
	if a.fmASCII.frameAsks != 0 || a.fmAurora.frameAsks != 0 || a.fmAurora.shaderDraws != drawsBefore {
		t.Fatalf("idle FM with preview cover kept animating: asciiAsks=%d auroraAsks=%d draws=%d->%d",
			a.fmASCII.frameAsks, a.fmAurora.frameAsks, drawsBefore, a.fmAurora.shaderDraws)
	}
}
