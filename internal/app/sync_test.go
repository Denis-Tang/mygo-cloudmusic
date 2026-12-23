package app

import (
	"errors"
	"slices"
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

// syncTestApp is editTestApp whose posts are run by the func returned, as
// each comes, and whose NetEase has the playlists the test gives it.
func syncTestApp(t *testing.T, made, saved *[]netease.Playlist, fail *error) (*app, func()) {
	old := userPlaylists
	userPlaylists = func(int64) ([]netease.Playlist, []netease.Playlist, error) {
		return slices.Clone(*made), slices.Clone(*saved), *fail
	}
	t.Cleanup(func() { userPlaylists = old })
	a := editTestApp()
	posts := make(chan func(), 8)
	a.post = func(f func()) { posts <- f }
	return a, func() {
		t.Helper()
		select {
		case f := <-posts:
			f()
		case <-time.After(5 * time.Second):
			t.Fatal("nothing came back")
		}
	}
}

func ids(list []netease.Playlist) (out []int64) {
	for _, pl := range list {
		out = append(out, pl.ID)
	}
	return out
}

// A playlist deleted on another device leaves the sidebar, its page and the
// way back to it: it stayed, and opened, until the app was started again.
func TestSyncDropsDeletedPlaylist(t *testing.T) {
	made := []netease.Playlist{{ID: 5, SpecialType: 5}, {ID: 11, Name: "睡前"}, {ID: 12, Name: "手机上建的"}}
	saved, fail := []netease.Playlist{}, error(nil)
	a, next := syncTestApp(t, &made, &saved, &fail)
	a.playlists[20] = &netease.Playlist{ID: 20, Subscribed: true}
	a.history = []route{{page: pageHome}, {page: pagePlaylist, id: 10}, {page: pagePlaylist, id: 11}}
	a.syncAccount()
	next()
	if got := ids(a.mine); !slices.Equal(got, []int64{5, 11, 12}) || len(a.saved) != 0 {
		t.Fatalf("sidebar has %v and %v", got, ids(a.saved))
	}
	if a.route != (route{page: pagePlaylist, id: 11}) || a.playlists[10] != nil || a.toast == "" {
		t.Fatalf("still on %+v, toast %q", a.route, a.toast)
	}
	if slices.Contains(a.history, route{page: pagePlaylist, id: 10}) {
		t.Fatal("the way back still leads to it")
	}
	if a.playlists[20].Subscribed {
		t.Fatal("a playlist let go of elsewhere still says it is saved")
	}
}

// A song added on another device shows on the page that is open, whose songs
// stay until the new ones are there, and a renamed playlist has its new name.
func TestSyncRefreshesOpenPlaylist(t *testing.T) {
	old := playlistDetail
	playlistDetail = func(id int64) (*netease.Playlist, error) {
		return &netease.Playlist{ID: id, Name: "上班", Tracks: make([]netease.Track, 3)}, nil
	}
	defer func() { playlistDetail = old }()
	made := []netease.Playlist{{ID: 5, SpecialType: 5}, {ID: 10, Name: "上班", TrackCount: 3}, {ID: 11, Name: "睡前"}}
	saved, fail := []netease.Playlist{}, error(nil)
	a, next := syncTestApp(t, &made, &saved, &fail)
	a.syncAccount()
	next()
	if pl := a.playlists[10]; pl == nil || len(pl.Tracks) != 2 || pl.Name != "上班" {
		t.Fatalf("shown meanwhile: %+v", pl)
	}
	next()
	if n := len(a.playlists[10].Tracks); n != 3 {
		t.Fatalf("shows %d songs", n)
	}
	// Nothing changed since: the page keeps what it has.
	was := a.playlists[10]
	a.sync.at = time.Time{}
	a.syncAccount()
	next()
	if a.playlists[10] != was {
		t.Fatal("loaded again for nothing")
	}
}

// An answer from before a change made here, one that failed and an empty one
// leave the sidebar as it is, and looks do not follow each other closely.
func TestSyncKeepsWhatIsNewer(t *testing.T) {
	made := []netease.Playlist{{ID: 5, SpecialType: 5}, {ID: 10}, {ID: 11}}
	saved, fail := []netease.Playlist{}, error(nil)
	a, next := syncTestApp(t, &made, &saved, &fail)
	want := []int64{5, 30, 10, 11}

	a.syncAccount()
	a.insertMinePlaylist(netease.Playlist{ID: 30})
	next()
	if got := ids(a.mine); !slices.Equal(got, want) {
		t.Fatalf("an old answer left %v", got)
	}
	a.syncAccount()
	if a.sync.asking {
		t.Fatal("asked right after a change")
	}
	a.sync.at = time.Time{}
	done := a.edit()
	a.syncAccount()
	if a.sync.asking {
		t.Fatal("asked while a change was on its way")
	}
	done()
	for _, c := range []struct {
		made []netease.Playlist
		err  error
	}{{nil, errors.New("offline")}, {nil, nil}} {
		made, fail = c.made, c.err
		a.sync.at = time.Time{}
		a.syncAccount()
		next()
		if got := ids(a.mine); !slices.Equal(got, want) {
			t.Fatalf("%v left %v", c.err, got)
		}
	}
}
