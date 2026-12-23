package core

import (
	"errors"
	"strings"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/trackfilter"
)

// What the listener keeps and browses: albums, artists, playlists, the
// radio and comments. Calls that write to their account say so.

func init() {
	for name, run := range map[string]func(request) (any, error){
		"song":     song,
		"album":    album,
		"artist":   artist,
		"albums":   func(request) (any, error) { return albums(netease.CollectedAlbums()) },
		"artists":  func(request) (any, error) { return artists(netease.FollowedArtists()) },
		"recent":   recent,
		"fm":       fm,
		"comments": comments,
		"look":     look,
		// These write.
		"collectAlbum": func(a request) (any, error) { return a.On, netease.CollectAlbum(a.ID, a.On) },
		"followArtist": func(a request) (any, error) { return a.On, netease.FollowArtist(a.ID, a.On) },
		"savePlaylist": func(a request) (any, error) { return a.On, netease.SubscribePlaylist(a.ID, a.On) },
		"makePlaylist": makePlaylist,
		"namePlaylist": func(a request) (any, error) { return true, netease.RenamePlaylist(a.ID, a.Title) },
		"dropPlaylist": func(a request) (any, error) { return true, netease.DeletePlaylist(a.ID) },
		"addSong":      addSong,
		"takeSongAway": func(a request) (any, error) { return true, netease.RemoveFromPlaylist(a.ID, a.Song) },
	} {
		methods[name] = run
	}
}

func secure(pic string) string { return strings.Replace(pic, "http://", "https://", 1) }

func song(a request) (any, error) { return tracks(netease.SongDetails([]int64{a.ID})) }

type Album struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Artist string `json:"artist"`
	Cover  string `json:"cover"`
	At     int64  `json:"at"` // when it came out, Unix milliseconds
	Size   int    `json:"size"`
}

func albumCard(al *netease.AlbumProfile) Album {
	return Album{al.ID, al.Name, al.ArtistNames(), secure(al.PicURL), al.PublishTime, al.Size}
}

func albums(in []netease.AlbumProfile, err error) (any, error) {
	out := make([]Album, len(in))
	for i := range in {
		out[i] = albumCard(&in[i])
	}
	return out, err
}

func album(a request) (any, error) {
	al, err := netease.AlbumDetail(a.ID)
	if err != nil {
		return nil, err
	}
	list, _ := tracks(al.Songs, nil)
	return map[string]any{"album": albumCard(al), "tracks": list}, nil
}

type Artist struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Cover string `json:"cover"`
}

func artistCard(ar *netease.ArtistProfile) Artist {
	pic := ar.Avatar
	if pic == "" {
		pic = ar.PicURL
	}
	return Artist{ar.ID, ar.Name, secure(pic)}
}

func artists(in []netease.ArtistProfile, err error) (any, error) {
	out := make([]Artist, len(in))
	for i := range in {
		out[i] = artistCard(&in[i])
	}
	return out, err
}

func artist(a request) (any, error) {
	ar, err := netease.ArtistDetail(a.ID)
	if err != nil {
		return nil, err
	}
	list, _ := tracks(ar.Songs, nil)
	got, _, err := netease.ArtistAlbums(a.ID, 60, 0)
	if err != nil {
		return nil, err
	}
	made, _ := albums(got, nil)
	return map[string]any{"artist": artistCard(ar), "followed": ar.Followed, "tracks": list, "albums": made}, nil
}

// recent are the songs played last on any device, each once.
func recent(request) (any, error) {
	plays, err := netease.RecentPlays(100)
	if err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	var songs []netease.Track
	for _, p := range plays {
		if !seen[p.Track.ID] {
			seen[p.Track.ID] = true
			songs = append(songs, p.Track)
		}
	}
	return tracks(songs, nil)
}

// personalFM is replaced in tests.
var personalFM = func() ([]netease.Track, error) { return netease.PersonalFM(netease.FMDefault) }

// fm gives the radio's next songs, filtered as the day's are. It asks again
// a few times where a filter leaves none.
func fm(a request) (any, error) {
	var songs []netease.Track
	for range 4 {
		got, err := personalFM()
		if err != nil {
			return nil, err
		}
		got = filtered(got, a)
		songs = append(songs, got...)
		if len(songs) >= 2 {
			break
		}
	}
	if len(songs) == 0 {
		return nil, errors.New("私人 FM 暂时没有合适的歌，请稍后再试")
	}
	return tracks(songs, nil)
}

// filtered leaves out what the listener chose not to hear.
func filtered(songs []netease.Track, a request) []netease.Track {
	filterMu.Lock()
	f := filter
	filterMu.Unlock()
	if f == nil || !a.ByDate && !a.ByAI {
		return songs
	}
	if a.ByAI {
		f.ResolveAI(songs)
	}
	songs = f.Apply(songs, trackfilter.Options{ByDate: a.ByDate, ByAI: a.ByAI})
	_ = f.Store.Save()
	return songs
}

type Comment struct {
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
	Text   string `json:"text"`
	To     string `json:"to,omitempty"` // what it replies to
	At     int64  `json:"at"`
	Likes  int    `json:"likes"`
}

func comments(a request) (any, error) {
	got, err := netease.ThreadComments((&netease.Track{ID: a.ID}).Thread(), a.Offset, 30)
	if err != nil {
		return nil, err
	}
	list := func(in []netease.Comment) []Comment {
		out := make([]Comment, len(in))
		for i, c := range in {
			out[i] = Comment{Name: c.User.Nickname, Avatar: secure(c.User.AvatarURL), Text: c.Content, At: c.Time, Likes: c.LikedCount}
			if len(c.BeReplied) > 0 && c.BeReplied[0].Content != "" {
				out[i].To = c.BeReplied[0].User.Nickname + "：" + c.BeReplied[0].Content
			}
		}
		return out
	}
	return map[string]any{"hot": list(got.Hot), "latest": list(got.Latest), "total": got.Total, "more": got.More}, nil
}

// look searches for something other than songs.
func look(a request) (any, error) {
	kind, ok := map[string]netease.SearchType{
		"playlist": netease.SearchPlaylists, "album": netease.SearchAlbums, "artist": netease.SearchArtists,
	}[a.Kind]
	if !ok {
		return nil, errors.New("unknown kind " + a.Kind)
	}
	got, err := netease.SearchPage(a.Query, kind, 40, 0)
	switch a.Kind {
	case "playlist":
		return playlists(got.Playlists, err)
	case "album":
		return albums(got.Albums, err)
	}
	return artists(got.Artists, err)
}

func makePlaylist(a request) (any, error) {
	p, err := netease.CreatePlaylist(a.Title)
	if err != nil {
		return nil, err
	}
	return card(p, false), nil
}

func addSong(a request) (any, error) {
	err := netease.AddToPlaylist(a.ID, a.Song)
	if errors.Is(err, netease.ErrInPlaylist) {
		return nil, errors.New("这首歌已经在歌单里了")
	}
	return true, err
}
