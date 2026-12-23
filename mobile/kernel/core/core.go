// Package core is what the phone app asks of the desktop's kernel: one call
// taking a method and JSON, giving JSON, so that Kotlin and Swift need the
// same few lines to reach it.
package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"rsc.io/qr"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/trackfilter"
)

type reply struct {
	OK    any    `json:"ok"`
	Error string `json:"error,omitempty"`
	// Unavailable says the song cannot be played by this listener, which
	// skips to the next one; other errors do not.
	Unavailable bool `json:"unavailable,omitempty"`
}

var beijing = time.FixedZone("CST", 8*3600)

var (
	filterMu sync.Mutex
	filter   *trackfilter.Filter
)

// Setup readies the kernel and reports whether a login was kept.
func Setup(userData, cache string, key []byte) (bool, error) {
	if err := mygo.Setup(userData, key); err != nil {
		return false, err
	}
	filterMu.Lock()
	// The desktop's cutoffs, as internal/app/filters.go has them.
	filter = &trackfilter.Filter{
		Store:          trackfilter.NewStore(cache),
		FetchAlbumTime: netease.AlbumPublishTime,
		FetchArtist:    netease.ArtistReleaseSnapshot,
		Cutoff:         time.Date(2026, 2, 27, 0, 0, 0, 0, beijing),
		AIEra:          time.Date(2024, 1, 1, 0, 0, 0, 0, beijing),
		RetryDelays:    []time.Duration{400 * time.Millisecond, 1200 * time.Millisecond},
		Now:            time.Now,
	}
	filterMu.Unlock()
	return netease.RestoreSession(), nil
}

// Call runs method with JSON args. It never panics into the host.
func Call(method string, args []byte) (out []byte) {
	defer func() {
		if r := recover(); r != nil {
			out, _ = json.Marshal(reply{Error: fmt.Sprintf("内部错误：%v\n%s", r, debug.Stack())})
		}
	}()
	run, ok := methods[method]
	if !ok {
		out, _ = json.Marshal(reply{Error: "unknown method " + method})
		return out
	}
	var a request
	if len(args) > 0 {
		if err := json.Unmarshal(args, &a); err != nil {
			out, _ = json.Marshal(reply{Error: err.Error()})
			return out
		}
	}
	v, err := run(a)
	r := reply{OK: v}
	if err != nil {
		r = reply{Error: err.Error(), Unavailable: errors.Is(err, netease.ErrUnavailable)}
	}
	out, err = json.Marshal(r)
	if err != nil {
		out, _ = json.Marshal(reply{Error: err.Error()})
	}
	return out
}

type request struct {
	ID    int64  `json:"id"`
	Key   string `json:"key"`
	Query string `json:"query"`
	Level string `json:"level"`
	Limit int    `json:"limit"`
	Like  bool   `json:"like"`
	// On keeps, follows or saves; off undoes it.
	On     bool   `json:"on"`
	Song   int64  `json:"song"`
	Offset int    `json:"offset"`
	Kind   string `json:"kind"`
	// What an agent asks to hear: see find.
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Playlist string `json:"playlist"`
	Source   string `json:"source"`
	ByDate   bool   `json:"byDate"`
	ByAI     bool   `json:"byAI"`
}

var methods = map[string]func(request) (any, error){
	"qrStart":   qrStart,
	"qrCheck":   qrCheck,
	"account":   func(request) (any, error) { return account() },
	"logout":    logout,
	"daily":     daily,
	"recommend": func(request) (any, error) { return playlists(netease.RecommendedPlaylists()) },
	"featured":  func(a request) (any, error) { return playlists(netease.FeaturedPlaylists(max(a.Limit, 12))) },
	"mine":      mine,
	"playlist":  playlist,
	"search":    func(a request) (any, error) { return tracks(netease.Search(a.Query, max(a.Limit, 30))) },
	"liked":     func(a request) (any, error) { return netease.LikedIDs(a.ID) },
	"like":      func(a request) (any, error) { return a.Like, netease.Like(a.ID, a.Like) },
	"lyrics":    lyric,
	"stream":    stream,
	"find":      find,
}

func account() (any, error) {
	p, err := netease.Account()
	if err != nil || p == nil {
		return nil, err
	}
	netease.KeepSession()
	return p, nil
}

func qrStart(request) (any, error) {
	key, err := netease.QRKey()
	if err != nil {
		return nil, err
	}
	code, err := qr.Encode(netease.LoginURL(key), qr.M)
	if err != nil {
		return nil, err
	}
	rows := make([]string, code.Size)
	for y := range rows {
		var b strings.Builder
		for x := range code.Size {
			if code.Black(x, y) {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		}
		rows[y] = b.String()
	}
	return map[string]any{"key": key, "rows": rows}, nil
}

func qrCheck(a request) (any, error) {
	code, msg, name, avatar, err := netease.QRCheck(a.Key)
	if err != nil {
		return nil, err
	}
	if code == netease.QRConfirmed {
		if err := netease.SaveSession(); err != nil {
			return nil, err
		}
	}
	return map[string]any{"code": code, "message": msg, "nickname": name, "avatar": avatar}, nil
}

// Track is a song as the phone's lists and player need it.
type Track struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Artist   string `json:"artist"`
	Album    string `json:"album"`
	Cover    string `json:"cover"`
	Duration int64  `json:"duration"`
	Playable bool   `json:"playable"`
	Reason   string `json:"reason,omitempty"`
	// Who sings it and where it is from, to go to.
	Artists []netease.Artist `json:"artists"`
	AlbumID int64            `json:"albumId"`
}

func tracks(in []netease.Track, err error) (any, error) {
	out := make([]Track, len(in))
	for i := range in {
		t := &in[i]
		out[i] = Track{t.ID, t.Name, t.ArtistNames(), t.Album.Name,
			secure(t.Album.PicURL), t.Duration, t.Playable(), t.Reason, t.Artists, t.Album.ID}
	}
	return out, err
}

type Playlist struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Cover      string `json:"cover"`
	TrackCount int    `json:"trackCount"`
	Liked      bool   `json:"liked"`
	Saved      bool   `json:"saved"`
	Creator    string `json:"creator"`
	CreatorID  int64  `json:"creatorId"`
	Updated    int64  `json:"updated"` // when its songs last changed
}

func card(p *netease.Playlist, saved bool) Playlist {
	return Playlist{p.ID, p.Name, secure(p.Cover()), p.TrackCount, p.SpecialType == 5, saved, p.Creator.Nickname, p.Creator.UserID, p.TrackUpdateTime}
}

func playlists(in []netease.Playlist, err error) (any, error) {
	out := make([]Playlist, len(in))
	for i := range in {
		out[i] = card(&in[i], false)
	}
	return out, err
}

func mine(a request) (any, error) {
	made, saved, err := netease.UserPlaylists(a.ID)
	out := make([]Playlist, 0, len(made)+len(saved))
	for i := range made {
		out = append(out, card(&made[i], false))
	}
	for i := range saved {
		out = append(out, card(&saved[i], true))
	}
	return out, err
}

func playlist(a request) (any, error) {
	p, err := netease.PlaylistDetail(a.ID)
	if err != nil {
		return nil, err
	}
	list, _ := tracks(p.Tracks, nil)
	return map[string]any{"playlist": card(p, p.Subscribed), "description": p.Description, "tracks": list}, nil
}

func daily(a request) (any, error) {
	songs, err := netease.DailySongs()
	if err != nil {
		return nil, err
	}
	return tracks(filtered(songs, a), nil)
}

func lyric(a request) (any, error) {
	lrc, trans, yrc, err := netease.Lyrics(a.ID)
	if err != nil {
		return nil, err
	}
	type word struct {
		T string `json:"t"`
		S int64  `json:"s"`
		E int64  `json:"e"`
	}
	type line struct {
		At    int64  `json:"at"`
		End   int64  `json:"end"`
		Text  string `json:"text"`
		Trans string `json:"trans,omitempty"`
		Timed bool   `json:"timed"`
		Words []word `json:"words,omitempty"`
	}
	built := lyrics.Build(lrc, trans, yrc)
	out := make([]line, len(built))
	for i, l := range built {
		out[i] = line{At: l.At.Milliseconds(), End: l.End.Milliseconds(), Text: l.Text, Trans: l.Translation, Timed: l.Timed}
		for _, w := range l.Words {
			out[i].Words = append(out[i].Words, word{w.Text, w.Start.Milliseconds(), w.End.Milliseconds()})
		}
	}
	return out, nil
}

// stream answers where a song streams from. The player asks as it opens the
// song, as the addresses expire.
func stream(a request) (any, error) {
	s, err := netease.SongURL(a.ID, a.Level)
	if err != nil {
		return nil, err
	}
	return map[string]any{"url": s.URL, "size": s.Size, "type": s.Type, "level": s.Level, "gain": s.Gain, "peak": s.Peak}, nil
}

// logout forgets the kept login before telling NetEase, which may take long
// or fail: an app closed meanwhile must not come back signed in.
func logout(request) (any, error) {
	if err := mygo.Secrets.Clear(); err != nil {
		return nil, err
	}
	netease.Logout()
	return true, mygo.Secrets.Clear()
}
