package app

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/trackfilter"
)

// blockCutoff is the first album publish date the listener chose to filter.
var blockCutoff = time.Date(2026, 2, 27, 0, 0, 0, 0, beijing)

func newFilter() *trackfilter.Filter {
	dir, _ := mygo.App.Path(mygo.PathCache)
	return &trackfilter.Filter{
		Store:          trackfilter.NewStore(dir),
		FetchAlbumTime: netease.AlbumPublishTime,
		Cutoff:         blockCutoff,
		RetryDelays:    []time.Duration{400 * time.Millisecond, 1200 * time.Millisecond},
	}
}

// albumTime starts one lookup if the player needs a date the cache does not have.
func (a *app) albumTime(id int64) (int64, bool) {
	store := a.filter.Store
	if t, ok := store.AlbumTime(id); ok {
		return t, true
	}
	if id > 0 && !a.pubAsked[id] {
		a.pubAsked[id] = true
		go func() {
			t, err := a.filter.FetchAlbumTime(id)
			a.post(func() {
				if err != nil {
					delete(a.pubAsked, id)
					return
				}
				if t <= 0 {
					return
				}
				store.SetAlbumTime(id, t)
				if !a.quitting {
					go func() { _ = store.Save() }()
				}
				if a.settings.FilterDaily && t >= blockCutoff.UnixMilli() {
					a.pruneDaily(func(s netease.Track) bool {
						return s.ProgramID == 0 && s.ID >= 0 && s.Album.ID == id
					})
				}
			})
		}()
	}
	return 0, false
}

// pruneDaily leaves the list handed to the player and any workers intact.
func (a *app) pruneDaily(drop func(netease.Track) bool) {
	a.daily = slices.DeleteFunc(slices.Clone(a.daily), drop)
}

// blocked applies the publish-date cutoff for the playback scope.
func (a *app) blocked(t netease.Track) bool {
	if t.ProgramID != 0 || t.ID < 0 {
		return false
	}
	enabled := a.settings.FilterOther
	if strings.HasPrefix(a.pl.Radio(), "fm:") {
		enabled = a.settings.FilterFM
	}
	if !enabled {
		return false
	}
	t0, known := a.albumTime(t.Album.ID)
	return known && t0 >= blockCutoff.UnixMilli()
}
