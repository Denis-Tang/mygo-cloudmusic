package app

import (
	"errors"
	"time"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
	"netease-music-mygo/internal/trackfilter"
)

func newTestApp() *app {
	a := &app{
		playlists: map[int64]*netease.Playlist{}, loadingPl: map[int64]bool{}, plErr: map[int64]string{},
		artists: map[int64]*artistData{}, albums: map[int64]*albumData{}, users: map[int64]*userData{},
		podcasts: map[int64]*podcastData{}, podcastTab: &podcastTab{}, searches: map[route]*searchData{},
		biliLocals: map[int64]player.Local{},
		pubAsked:   map[int64]bool{},
		filter: &trackfilter.Filter{
			Store:          trackfilter.NewStore(""),
			Cutoff:         blockCutoff,
			AIEra:          aiEraCutoff,
			Now:            func() time.Time { return blockCutoff },
			FetchAlbumTime: func(int64) (int64, error) { return 0, errors.New("offline") },
			FetchArtist:    func(int64) (*netease.ArtistSnapshot, error) { return nil, errors.New("offline") },
		},
		post:       func(func()) {},
		reportNow:  func() time.Time { return blockCutoff },
		lyricAt:    -1, queueAt: -1,
	}
	a.art = newArtCache(func(func()) {})
	a.pl = player.New(func(func()) {})
	a.pl.SetVolume(0.5)
	return a
}
