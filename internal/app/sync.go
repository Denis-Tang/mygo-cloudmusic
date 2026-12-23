package app

import (
	"slices"
	"time"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/netease"
)

// The listener's account changes elsewhere too: on their phone, or on the
// site. What the sidebar shows of it is asked for again as the window comes
// to the front, and now and then while it stays there.

const (
	// syncLeast is the least time between two looks, and after a change
	// made here, which NetEase's lists may take a moment to show.
	syncLeast = 15 * time.Second
	// syncEvery is how often a window that stays in front looks.
	syncEvery = 2 * time.Minute
)

// playlistDetail loads a playlist's songs; tests replace it.
var playlistDetail = netease.PlaylistDetail

// accountSync is how the look at the account stands.
type accountSync struct {
	at     time.Time // when it last looked, or a change was made here
	asking bool
	edits  int // changes on their way to NetEase
	gen    int // goes up with each change: an answer from before one is old
}

// edit marks a change of the account on its way to NetEase, until the
// func returned is called.
func (a *app) edit() (done func()) {
	a.sync.edits++
	a.sync.gen++
	return func() {
		a.sync.edits--
		a.sync.gen++
		a.sync.at = time.Now()
	}
}

// syncAccount looks at what changed of the listener's playlists elsewhere.
func (a *app) syncAccount() {
	s := &a.sync
	if a.profile == nil || a.quitting || s.asking || s.edits > 0 || time.Since(s.at) < syncLeast {
		return
	}
	s.asking, s.at = true, time.Now()
	profile, gen := a.profile, s.gen
	go func() {
		made, saved, err := userPlaylists(profile.UserID)
		a.post(func() {
			s.asking = false
			// Everyone has their liked songs: none made is a failure.
			if err != nil || len(made) == 0 || a.profile != profile || s.gen != gen {
				return
			}
			a.takePlaylists(made, saved)
		})
	}()
}

// takePlaylists shows the playlists NetEase has now, and what changed in
// them. What did not change stays as it is.
func (a *app) takePlaylists(made, saved []netease.Playlist) {
	was := map[int64]netease.Playlist{}
	for _, pl := range slices.Concat(a.mine, a.saved) {
		was[pl.ID] = pl
	}
	gone := map[int64]bool{}
	for _, pl := range a.mine {
		gone[pl.ID] = true
	}
	for _, pl := range slices.Concat(made, saved) {
		delete(gone, pl.ID)
		old, had := was[pl.ID]
		if had && (old.TrackCount != pl.TrackCount || old.TrackUpdateTime != pl.TrackUpdateTime) {
			a.refreshPlaylist(pl.ID)
			if pl.SpecialType == 5 {
				a.loadLiked(a.profile.UserID)
			}
		}
		if have := a.playlists[pl.ID]; have != nil {
			have.Name = pl.Name
			have.Subscribed = pl.Subscribed
		}
	}
	for _, pl := range a.saved {
		if have := a.playlists[pl.ID]; have != nil && !slices.ContainsFunc(saved, func(p netease.Playlist) bool { return p.ID == pl.ID }) {
			have.Subscribed = false
		}
	}
	for id := range gone {
		delete(a.playlists, id)
		if a.leavePlaylist(id) {
			a.toast = "这个歌单已在其他设备上删除"
		}
	}
	a.mine, a.saved = orderPlaylists(made, a.settings.MineOrder), orderPlaylists(saved, a.settings.SavedOrder)
	// The albums collected are asked for again once a page shows them.
	a.collectedLoaded = false
}

// refreshPlaylist loads the songs of a playlist that changed: in place of
// those shown once they are there, or else when it is opened.
func (a *app) refreshPlaylist(id int64) {
	if a.route.page != pagePlaylist || a.route.id != id || a.playlists[id] == nil {
		delete(a.playlists, id)
		return
	}
	was, gen := a.playlists[id], a.sync.gen
	go func() {
		pl, err := playlistDetail(id)
		a.post(func() {
			if a.playlists[id] != was {
				return
			}
			if err != nil || a.sync.gen != gen {
				// Shown as it was, and loaded anew when next opened.
				if a.route.page != pagePlaylist || a.route.id != id {
					delete(a.playlists, id)
				}
				return
			}
			a.mergeLocalAdds(pl)
			a.playlists[id] = pl
		})
	}()
}

// leavePlaylist leaves no way back to the page of a playlist deleted, and
// leaves it for the page before, reporting whether it was shown.
func (a *app) leavePlaylist(id int64) bool {
	gone := func(r route) bool { return r.page == pagePlaylist && r.id == id }
	a.history = slices.DeleteFunc(a.history, gone)
	a.forward = slices.DeleteFunc(a.forward, gone)
	if !gone(a.route) {
		return false
	}
	r := route{page: pageHome}
	if n := len(a.history); n > 0 {
		r, a.history = a.history[n-1], a.history[:n-1]
	}
	a.show(r)
	return true
}

// keepSyncing looks again every syncEvery while the window is in front.
func (a *app) keepSyncing() {
	time.AfterFunc(syncEvery, func() {
		mygo.RunOnMain(func() {
			if a.quitting {
				return
			}
			if a.win.IsVisible() && a.win.IsFocused() {
				a.syncAccount()
			}
			a.keepSyncing()
		})
	})
}
