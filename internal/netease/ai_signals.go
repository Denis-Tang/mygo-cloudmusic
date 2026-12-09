package netease

import (
	"net/url"
	"strconv"
)

// ArtistSnapshot summarizes an artist's catalog size and most recent releases
// in a single /api/artist/albums call for AI-mill detection.
type ArtistSnapshot struct {
	ID        int64
	Name      string
	MusicSize int
	AlbumSize int
	BriefDesc string
	Albums    []AlbumRelease
}

// AlbumRelease is one entry from /api/artist/albums carrying cadence, size,
// and label metadata.
type AlbumRelease struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	PublishTime int64  `json:"publishTime"`
	Size        int    `json:"size"`
	Company     string `json:"company"`
	Type        string `json:"type"`
	Description string `json:"description"`
}

// ArtistReleaseSnapshot fetches an artist's summary counts and up to 15 of
// their newest releases in one request.
func ArtistReleaseSnapshot(id int64) (*ArtistSnapshot, error) {
	var res struct {
		Artist struct {
			ID        int64  `json:"id"`
			Name      string `json:"name"`
			MusicSize int    `json:"musicSize"`
			AlbumSize int    `json:"albumSize"`
			BriefDesc string `json:"briefDesc"`
		} `json:"artist"`
		Albums []AlbumRelease `json:"hotAlbums"`
	}
	q := url.Values{"limit": {"15"}, "offset": {"0"}}
	if err := get("/api/artist/albums/"+strconv.FormatInt(id, 10), q, &res); err != nil {
		return nil, err
	}
	return &ArtistSnapshot{
		ID:        res.Artist.ID,
		Name:      res.Artist.Name,
		MusicSize: res.Artist.MusicSize,
		AlbumSize: res.Artist.AlbumSize,
		BriefDesc: res.Artist.BriefDesc,
		Albums:    res.Albums,
	}, nil
}
