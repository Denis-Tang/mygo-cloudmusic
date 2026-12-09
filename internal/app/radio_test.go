package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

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
