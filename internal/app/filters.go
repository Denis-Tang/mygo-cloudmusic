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

var aiEraCutoff = time.Date(2024, 1, 1, 0, 0, 0, 0, beijing)

type blockedArtist struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func newFilter() *trackfilter.Filter {
	dir, _ := mygo.App.Path(mygo.PathCache)
	return &trackfilter.Filter{
		Store:          trackfilter.NewStore(dir),
		FetchAlbumTime: netease.AlbumPublishTime,
		FetchArtist:    netease.ArtistReleaseSnapshot,
		Cutoff:         blockCutoff,
		AIEra:          aiEraCutoff,
		RetryDelays:    []time.Duration{400 * time.Millisecond, 1200 * time.Millisecond},
		Now:            time.Now,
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
				if t == 0 {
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

// blocked applies the recommendation filters and the date cutoff for the playback scope.
func (a *app) blocked(t netease.Track) bool {
	if t.ProgramID != 0 || t.ID < 0 {
		return false
	}
	radio := a.pl.Radio()
	if radio == "" {
		radio = a.restoringRadio
	}
	inFM := strings.HasPrefix(radio, "fm:")
	inDaily := a.queueIsDaily()
	if inFM || inDaily {
		if a.hasBlockedArtist(t) || (a.settings.FilterAI && a.filter.IsAI(t)) {
			return true
		}
	}
	enabled := a.settings.FilterOther
	switch {
	case inFM:
		enabled = a.settings.FilterFM
	case inDaily:
		enabled = a.settings.FilterDaily
	}
	if !enabled {
		return false
	}
	t0, known := a.albumTime(t.Album.ID)
	return known && t0 >= blockCutoff.UnixMilli()
}

func (a *app) isArtistBlocked(id int64) bool {
	return id > 0 && slices.ContainsFunc(a.settings.BlockedArtists, func(ar blockedArtist) bool { return ar.ID == id })
}

func (a *app) hasBlockedArtist(t netease.Track) bool {
	return t.ProgramID == 0 && t.ID >= 0 &&
		slices.ContainsFunc(t.Artists, func(ar netease.Artist) bool { return a.isArtistBlocked(ar.ID) })
}

// blockedArtists snapshots the settings for a recommendation worker.
func (a *app) blockedArtists() func(int64) bool {
	if len(a.settings.BlockedArtists) == 0 {
		return nil
	}
	ids := make(map[int64]bool, len(a.settings.BlockedArtists))
	for _, ar := range a.settings.BlockedArtists {
		if ar.ID > 0 {
			ids[ar.ID] = true
		}
	}
	return func(id int64) bool { return ids[id] }
}

func (a *app) blockArtist(id int64, name string) {
	if id <= 0 || a.isArtistBlocked(id) {
		return
	}
	a.settings.BlockedArtists = append(a.settings.BlockedArtists, blockedArtist{ID: id, Name: name})
	a.settings.save()
	a.pruneDaily(a.hasBlockedArtist)
	cur := a.pl.Current()
	rec := strings.HasPrefix(a.pl.Radio(), "fm:") || a.queueIsDaily()
	if rec && cur != nil && cur.ProgramID == 0 && cur.ID >= 0 &&
		slices.ContainsFunc(cur.Artists, func(ar netease.Artist) bool { return ar.ID == id }) {
		a.pl.Next()
	}
	a.toast = "已不再推荐「" + name + "」：每日推荐和私人 FM 不会再出现 TA 的歌"
}

func (a *app) unblockArtist(id int64) {
	a.settings.BlockedArtists = slices.DeleteFunc(a.settings.BlockedArtists, func(ar blockedArtist) bool { return ar.ID == id })
	a.settings.save()
	a.loadHome()
}
