package core

import "testing"

// An agent gets the song it named or a plain refusal, never a cover by someone
// else or a song the account cannot play, and what follows is other songs, not
// more versions of it.
func TestPick(t *testing.T) {
	list := []Track{
		{ID: 1, Name: "晴天", Artist: "别人", Playable: true},
		{ID: 2, Name: "晴天 (Live)", Artist: "周杰伦", Playable: true},
		{ID: 3, Name: "晴天", Artist: "周杰伦 / 某人", Playable: true},
		{ID: 4, Name: "七里香", Artist: "周杰伦"},
		{ID: 6, Name: "七里香味", Artist: "周杰伦", Playable: true},
		{ID: 5, Name: "Don't Stop", Artist: "A-Lin", Playable: true},
	}
	for _, c := range []struct {
		title, artist string
		want          int64
		queued        int
	}{
		{"晴天", "周杰伦", 3, 1},
		{"晴天", "", 1, 1},
		{"", "周杰伦", 2, 2},
		{"！！", "", 0, 0},
		{"dont stop", "a lin", 5, 1},
		{"", "", 1, 3},
		{"七里香", "周杰伦", 0, 0},
		{"晴天", "林俊杰", 0, 0},
	} {
		v, err := pick(list, c.title, c.artist, "x")
		if c.want == 0 {
			if err == nil {
				t.Errorf("%s %s: got %+v", c.title, c.artist, v)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s %s: %v", c.title, c.artist, err)
			continue
		}
		f := v.(found)
		if f.Tracks[f.Index].ID != c.want || len(f.Tracks) != c.queued {
			t.Errorf("%s %s: got %d of %d", c.title, c.artist, f.Tracks[f.Index].ID, len(f.Tracks))
		}
	}
}

// A playlist named in full wins over an earlier one that has the name within,
// and no name is the liked songs.
func TestPickList(t *testing.T) {
	lists := []Playlist{{ID: 1, Name: "我喜欢的音乐", Liked: true}, {ID: 2, Name: "学习 Jazz"}, {ID: 3, Name: "学习"}}
	for name, want := range map[string]int64{"": 1, "学习": 3, "jazz": 2, "跑步": 0, "!!!": 0} {
		p, err := pickList(lists, name)
		if (err != nil) != (want == 0) || err == nil && p.ID != want {
			t.Errorf("%q: got %+v, %v", name, p, err)
		}
	}
}
