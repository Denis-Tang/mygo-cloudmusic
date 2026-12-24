package app

import (
	"errors"
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

// Daily shows an unknown album after its retries and prunes it when the follow-up finds a recent date.
func TestDailyPrunesAfterLateAlbumDate(t *testing.T) {
	old := dailySongs
	t.Cleanup(func() { dailySongs = old })
	dailySongs = func() ([]netease.Track, error) {
		return []netease.Track{{ID: 1, Album: netease.Album{ID: 10}}, {ID: 2}}, nil
	}
	a := newTestApp()
	a.settings.FilterDaily = true
	a.filter.RetryDelays = []time.Duration{0, 0}
	calls := 0
	a.filter.FetchAlbumTime = func(id int64) (int64, error) {
		calls++
		if id != 10 || calls <= 3 {
			return 0, errors.New("temporary failure")
		}
		return blockCutoff.UnixMilli(), nil
	}
	posts := make(chan func(), 2)
	a.post = func(fn func()) { posts <- fn }
	a.loadHome()
	wait(t, posts, "daily list")()
	before := a.daily
	if len(before) != 2 || before[0].ID != 1 {
		t.Fatalf("daily list before the follow-up: %v", before)
	}
	wait(t, posts, "late album time")()
	if len(a.daily) != 1 || a.daily[0].ID != 2 || before[0].ID != 1 || calls != 4 {
		t.Fatalf("daily list %v, previous list %v, lookup calls %d", a.daily, before, calls)
	}
}

// Late pruning leaves daily playback marked as ours, and a queue with a different middle song clears it.
func TestDailyPlayingFollowsTheQueue(t *testing.T) {
	a := newTestApp()
	a.daily = []netease.Track{{ID: 1}, {ID: 2}, {ID: 3}}
	a.pl.Blocked = func(netease.Track) bool {
		if !a.queueIsDaily() {
			t.Error("the player checked its first song before the daily queue was marked")
		}
		return true
	}
	a.playDaily(a.daily, 0)
	a.pruneDaily(func(s netease.Track) bool { return s.ID == 2 })
	if ours, _ := a.dailyPlaying(); !ours {
		t.Fatal("pruning the daily list cleared its playback state")
	}
	a.pl.Cue([]netease.Track{{ID: 1}, {ID: 4}, {ID: 3}})
	if ours, _ := a.dailyPlaying(); ours {
		t.Fatal("a different queue was marked daily")
	}
}

// Daily recommendation playback checks FilterDaily for the publish-date cutoff
// instead of falling through to FilterOther.
func TestBlockedUsesFilterDailyForDailyQueue(t *testing.T) {
	a := newTestApp()
	a.filter.Store.SetAlbumTime(50, blockCutoff.UnixMilli())
	song := netease.Track{ID: 1, Album: netease.Album{ID: 50}}
	a.daily = []netease.Track{song}
	a.pl.Cue(a.daily)
	a.dailyQueue = []int64{1}

	a.settings.FilterDaily = true
	a.settings.FilterOther = false
	if !a.blocked(song) {
		t.Fatal("daily queue song was not blocked when FilterDaily=true and FilterOther=false")
	}

	a.settings.FilterDaily = false
	a.settings.FilterOther = true
	if a.blocked(song) {
		t.Fatal("daily queue song was blocked by FilterOther even though FilterDaily=false")
	}
}
