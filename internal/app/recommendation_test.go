package app

import (
	"path/filepath"
	"slices"
	"testing"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
	"netease-music-mygo/internal/trackfilter"
)

// Blocking an artist prunes daily and skips them in recommendations, while regular playback stays available.
func TestBlockArtistInRecommendations(t *testing.T) {
	a := newTestApp()
	a.pl.Blocked = a.blocked
	missing := filepath.Join(t.TempDir(), "missing")
	a.pl.LocalOf = func(int64) (player.Local, bool) { return player.Local{File: missing, LRC: missing}, true }
	song := netease.Track{ID: 1, Artists: []netease.Artist{{ID: 10}}}
	other := netease.Track{ID: 2}
	episode := netease.Track{ID: 3, ProgramID: 3, Artists: song.Artists}
	local := netease.Track{ID: -4, Artists: song.Artists}
	songs := []netease.Track{song, other, episode, local}

	a.daily = songs
	a.pl.Cue([]netease.Track{song})
	a.blockArtist(10, "听众的选择")
	if !slices.EqualFunc(a.daily, songs[1:], func(a, b netease.Track) bool { return a.ID == b.ID }) ||
		songs[0].ID != 1 || a.blocked(song) || a.pl.Current().ID != 1 {
		t.Fatalf("daily %v, original %v, playing %v, blocked %v", a.daily, songs, a.pl.Current(), a.blocked(song))
	}
	a.pl.AttachRadio(fmRadio(netease.FMDefault), func(func([]netease.Track)) {})
	if !a.blocked(song) || a.blocked(episode) || a.blocked(local) {
		t.Fatal("FM should block the artist's songs and keep episodes and local tracks")
	}
	a.playDaily(songs, 0)
	if !a.blocked(song) || a.pl.Err() != "这首歌已被过滤" {
		t.Fatalf("daily song was not filtered on load: %q", a.pl.Err())
	}
	a.pl.Cue([]netease.Track{song, other})
	if a.blocked(song) {
		t.Fatal("the same song was blocked in a different queue")
	}

	old := dailySongs
	t.Cleanup(func() { dailySongs = old })
	dailySongs = func() ([]netease.Track, error) { return songs, nil }
	posts := make(chan func(), 1)
	a.post = func(fn func()) { posts <- fn }
	a.unblockArtist(10)
	wait(t, posts, "daily reload after unblocking")()
	if len(a.daily) != len(songs) {
		t.Fatalf("restored daily list: %v", a.daily)
	}
	a.playDaily(a.daily, 0)
	if a.blocked(song) || a.pl.Err() != "" {
		t.Fatalf("unblocking did not restore playback: %q", a.pl.Err())
	}
	a.blockArtist(10, "听众的选择")
	if a.pl.Current() == nil || a.pl.Current().ID != other.ID {
		t.Fatalf("blocking the current daily song did not advance: %v", a.pl.Current())
	}
}

// The daily list appears before artist lookup and also prunes verdicts learned by another feed.
func TestDailyPrunesAIFromSharedCache(t *testing.T) {
	a := newTestApp()
	a.settings.FilterAI = true
	songs := []netease.Track{{ID: 1, Artists: []netease.Artist{{ID: 10}}}, {ID: 2}}
	old := dailySongs
	t.Cleanup(func() { dailySongs = old })
	dailySongs = func() ([]netease.Track, error) { return songs, nil }
	posts := make(chan func(), 2)
	a.post = func(fn func()) { posts <- fn }
	asked, release := make(chan int64, 1), make(chan struct{}, 1)
	t.Cleanup(func() { close(release) })
	a.filter.FetchArtist = func(id int64) (*netease.ArtistSnapshot, error) {
		asked <- id
		<-release
		return &netease.ArtistSnapshot{}, nil
	}

	a.loadHome()
	wait(t, posts, "daily list before artist lookup")()
	before := a.daily
	if len(before) != 2 {
		t.Fatalf("daily list before AI lookup: %v", before)
	}
	if id := wait(t, asked, "artist lookup"); id != 10 {
		t.Fatalf("asked for artist %d, want 10", id)
	}
	a.filter.Store.SetVerdict(10, trackfilter.Verdict{AI: true, CheckedAt: a.filter.Now().Unix()})
	release <- struct{}{}
	wait(t, posts, "daily AI follow-up")()
	if len(a.daily) != 1 || a.daily[0].ID != 2 || before[0].ID != 1 {
		t.Fatalf("daily list %v, previous list %v", a.daily, before)
	}
}

// A daily result drops artists blocked after its worker started, and older requests cannot replace it.
func TestDailyPublishesLatestRequestAndBlocklist(t *testing.T) {
	a := newTestApp()
	posts := make(chan func(), 2)
	a.post = func(fn func()) { posts <- fn }
	old := dailySongs
	t.Cleanup(func() { dailySongs = old })

	dailySongs = func() ([]netease.Track, error) { return []netease.Track{{ID: 1}}, nil }
	a.loadHome()
	stale := wait(t, posts, "first daily result")

	dailySongs = func() ([]netease.Track, error) {
		return []netease.Track{{ID: 2, Artists: []netease.Artist{{ID: 20}}}, {ID: 3}}, nil
	}
	a.loadHome()
	latest := wait(t, posts, "latest daily result")
	a.blockArtist(20, "刚刚隐藏的歌手")
	latest()
	stale()
	if len(a.daily) != 1 || a.daily[0].ID != 3 {
		t.Fatalf("daily list: %v", a.daily)
	}
}
