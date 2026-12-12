package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

func playableTracks(n int) []netease.Track {
	out := make([]netease.Track, n)
	for i := range n {
		out[i] = netease.Track{
			ID:        int64(100 + i),
			Name:      "曲目",
			Artists:   []netease.Artist{{Name: "歌手"}},
			Duration:  180000,
			Privilege: &netease.Privilege{Pl: 320000},
		}
	}
	return out
}

// Clicking Play All in a playlist transitions the button into an active playing
// state, shows Pause on hover, pauses without restarting on click, and resumes
// on the next click.
func TestCollectionPlayButtonStateTransitions(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.daily = playableTracks(12)
	a.open(route{page: pageDaily})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	if _, ok := tt.Find("播放全部"); !ok {
		t.Fatal("missing initial 播放全部 button")
	}

	// Click starts playback and switches button to active playing state.
	if err := tt.Click("播放全部"); err != nil {
		t.Fatalf("click 播放全部: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if !a.pl.Playing() || a.pl.Current() == nil {
		t.Fatalf("expected active playback after clicking 播放全部")
	}

	// Move pointer away so resting state reads 正在播放.
	tt.Move(10, 10)
	tt.Frame()
	playingBtn, ok := tt.Find("正在播放")
	if !ok {
		t.Fatal("expected button to show 正在播放 while collection is playing")
	}

	// Hovering over the active button invites pausing.
	tt.Move(playingBtn.X+playingBtn.W/2, playingBtn.Y+playingBtn.H/2)
	tt.Frame()
	if _, ok := tt.Find("暂停播放"); !ok {
		t.Fatal("expected button to show 暂停播放 when hovered while playing")
	}

	// Clicking while playing pauses instead of restarting from track 0.
	firstID := a.pl.Current().ID
	if err := tt.Click("暂停播放"); err != nil {
		t.Fatalf("click 暂停播放: %v", err)
	}
	tt.Frame()
	if a.pl.Playing() {
		t.Fatal("expected playback to pause on second click")
	}
	if a.pl.Current() == nil || a.pl.Current().ID != firstID {
		t.Fatal("pausing should keep the current track")
	}
	if _, ok := tt.Find("继续播放"); !ok {
		t.Fatal("expected button to show 继续播放 while paused")
	}

	// Clicking while paused resumes playback cleanly.
	if err := tt.Click("继续播放"); err != nil {
		t.Fatalf("click 继续播放: %v", err)
	}
	tt.Move(10, 10)
	tt.Frame()
	if !a.pl.Playing() {
		t.Fatal("expected playback to resume on click")
	}
	if _, ok := tt.Find("正在播放"); !ok {
		t.Fatal("expected button to return to 正在播放 after resume")
	}
}

// Clicking Shuffle Play starts from a random playable song rather than always
// locking to track 0, lights up the shuffle button as active, and jumps to a
// different random song when clicked again.
func TestCollectionShuffleButtonRandomizesAndHighlights(t *testing.T) {
	origRand := randIntN
	seq := []int{5, 8}
	idx := 0
	randIntN = func(n int) int {
		v := seq[idx%len(seq)] % n
		idx++
		return v
	}
	defer func() { randIntN = origRand }()

	a := newTestApp()
	a.settings = defaultSettings()
	pl := &netease.Playlist{ID: 42, Name: "随机测试歌单", Tracks: playableTracks(12)}
	a.playlists[42] = pl
	a.open(route{page: pagePlaylist, id: 42})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	if _, ok := tt.Find("随机播放"); !ok {
		t.Fatal("missing initial 随机播放 button")
	}

	// First shuffle click picks a random non-first track and activates both buttons.
	if err := tt.Click("随机播放"); err != nil {
		t.Fatalf("click 随机播放: %v", err)
	}
	tt.Move(10, 10)
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	if !a.pl.Shuffle() || !a.pl.Playing() {
		t.Fatalf("shuffle=%v playing=%v, want true/true", a.pl.Shuffle(), a.pl.Playing())
	}
	first := a.pl.Current()
	if first == nil || first.ID == pl.Tracks[0].ID {
		t.Fatalf("first shuffled track = %v, should not lock onto track 0", first)
	}
	if _, ok := tt.Find("正在播放"); !ok {
		t.Fatal("play button should switch to 正在播放 when started via shuffle")
	}
	activeShuf, ok := tt.Find("随机播放中")
	if !ok {
		t.Fatal("shuffle button should show active state 随机播放中")
	}

	// Hovering active shuffle offers jumping to another random song.
	tt.Move(activeShuf.X+activeShuf.W/2, activeShuf.Y+activeShuf.H/2)
	tt.Frame()
	if _, ok := tt.Find("换一首随机"); !ok {
		t.Fatal("hovered active shuffle button should show 换一首随机")
	}

	// Clicking again jumps immediately to a different track.
	if err := tt.Click("换一首随机"); err != nil {
		t.Fatalf("click 换一首随机: %v", err)
	}
	tt.Frame()
	second := a.pl.Current()
	if second == nil || second.ID == first.ID {
		t.Fatalf("second shuffle click picked %v, want different track from %v", second, first)
	}
}
