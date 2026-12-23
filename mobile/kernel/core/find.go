package core

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"netease-music-mygo/internal/netease"
)

// found is what another app asked to hear: the songs to queue, and the one to
// begin with.
type found struct {
	Tracks []Track `json:"tracks"`
	Index  int     `json:"index"`
	// From names the playlist the songs are from, if one.
	From string `json:"from,omitempty"`
}

// find turns an agent's words into songs. It answers with an error rather than
// with something else than was asked for, so the agent can say so.
func find(a request) (any, error) {
	switch {
	case a.Source == "daily":
		v, err := daily(request{ByDate: true, ByAI: true})
		if err != nil {
			return nil, err
		}
		return whole(v.([]Track), "每日推荐")
	case a.Source == "liked" || a.Playlist != "":
		me, err := netease.Account()
		if err != nil {
			return nil, err
		}
		if me == nil {
			return nil, errors.New("还没有登录，先在云音乐里扫码登录")
		}
		v, err := mine(request{ID: me.UserID})
		if err != nil {
			return nil, err
		}
		p, err := pickList(v.([]Playlist), a.Playlist)
		if err != nil {
			return nil, err
		}
		detail, err := netease.PlaylistDetail(p.ID)
		if err != nil {
			return nil, err
		}
		list, _ := tracks(detail.Tracks, nil)
		return whole(list.([]Track), p.Name)
	case a.Source != "":
		return nil, fmt.Errorf("不认识的来源 %q，可用 daily 或 liked", a.Source)
	}
	query := strings.TrimSpace(a.Query)
	if a.Title != "" || a.Artist != "" {
		query = strings.TrimSpace(a.Title + " " + a.Artist)
	}
	if query == "" {
		return nil, errors.New("没有说要听什么")
	}
	v, err := tracks(netease.Search(query, 30))
	if err != nil {
		return nil, err
	}
	return pick(v.([]Track), a.Title, a.Artist, query)
}

// whole queues all of a list, from its first song that plays.
func whole(list []Track, from string) (any, error) {
	for i := range list {
		if list[i].Playable {
			return found{list, i, from}, nil
		}
	}
	return nil, fmt.Errorf("「%s」里没有能播放的歌", from)
}

// pick chooses among search results. A title or an artist named must match;
// free words are left to the search's own order.
func pick(list []Track, title, artist, query string) (any, error) {
	for _, s := range []string{title, artist} {
		if s != "" && plain(s) == "" {
			return nil, fmt.Errorf("「%s」不像歌名或歌手", s)
		}
	}
	title, artist = plain(title), plain(artist)
	best, bestScore, barred := -1, 0, ""
	var by []Track
	for _, t := range list {
		name, who := plain(t.Name), plain(t.Artist)
		// Names come with more to them, as "G.E.M.邓紫棋": part of one will do.
		if artist != "" && !strings.Contains(who, artist) {
			continue
		}
		score := 1
		switch {
		case title == "":
		case name == title:
			score = 3
		case base(t.Name) == title:
			score = 2
		default:
			continue
		}
		by = append(by, t)
		if !t.Playable {
			if barred == "" {
				barred = t.Name
			}
			continue
		}
		if score > bestScore {
			best, bestScore = len(by)-1, score
		}
	}
	if best < 0 {
		if barred != "" {
			return nil, fmt.Errorf("找到了《%s》，但当前账号放不了", barred)
		}
		return nil, fmt.Errorf("没有找到「%s」", query)
	}
	// A song named comes alone: the search has little but its other versions.
	if title != "" {
		return found{Tracks: by[best : best+1]}, nil
	}
	return found{Tracks: distinct(by[best:])}, nil
}

// distinct keeps one version of each song, the first that plays.
func distinct(list []Track) []Track {
	seen := map[string]bool{}
	var out []Track
	for _, t := range list {
		name := base(t.Name)
		if t.Playable && !seen[name] {
			seen[name] = true
			out = append(out, t)
		}
	}
	return out
}

// base is a song's name without what tells its versions apart, as "(Live)".
func base(name string) string {
	cut := name
	if i := strings.IndexAny(cut, "(（[【"); i > 0 {
		cut = cut[:i]
	}
	cut, _, _ = strings.Cut(cut, " - ")
	if s := plain(cut); s != "" {
		return s
	}
	return plain(name)
}

// pickList finds a listener's playlist by name, the same name before one that
// has it within. No name is the liked songs.
func pickList(lists []Playlist, name string) (*Playlist, error) {
	want := plain(name)
	if name != "" && want == "" {
		return nil, fmt.Errorf("你的歌单里没有「%s」", name)
	}
	var part *Playlist
	for i := range lists {
		p := &lists[i]
		if want == "" {
			if p.Liked {
				return p, nil
			}
			continue
		}
		have := plain(p.Name)
		if have == want {
			return p, nil
		}
		if part == nil && strings.Contains(have, want) {
			part = p
		}
	}
	if part != nil {
		return part, nil
	}
	if want == "" {
		return nil, errors.New("没有找到喜欢的音乐")
	}
	return nil, fmt.Errorf("你的歌单里没有「%s」", name)
}

// plain is s for comparing: no case, spaces or marks.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}
