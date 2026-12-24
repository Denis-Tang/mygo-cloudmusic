package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
)

// A dragged playlist moves within its own group: an imported collection
// stays above the ones collected here.
func TestMoveBiliPlaylistStaysInItsGroup(t *testing.T) {
	playlistFile(t)
	a := newTestApp()
	a.biliPlaylists = []biliPlaylist{
		{ID: 1, Name: "导入甲", Remote: 100, Collected: true},
		{ID: 2, Name: "收藏甲", Collected: true},
		{ID: 3, Name: "收藏乙", Collected: true},
	}
	a.moveBiliPlaylist(3, -1, false)
	got := [3]int64{a.biliPlaylists[0].ID, a.biliPlaylists[1].ID, a.biliPlaylists[2].ID}
	if got != [3]int64{1, 3, 2} {
		t.Fatalf("order %v, want the two collected swapped", got)
	}
	a.moveBiliPlaylist(3, -1, false)
	if a.biliPlaylists[0].ID != 1 {
		t.Fatalf("a collected playlist went above one imported: %+v", a.biliPlaylists)
	}
	a.moveBiliPlaylist(1, 1, true)
	if a.biliPlaylists[0].ID != 1 {
		t.Fatalf("the only imported playlist moved: %+v", a.biliPlaylists)
	}
}

// The site's playlists keep the order they were dragged to, on this
// machine alone; the one the site keeps apart stays at the head.
func TestMoveSitePlaylistKeepsOrderHere(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.mine = []netease.Playlist{
		{ID: 10, Name: "我喜欢的音乐", SpecialType: 5},
		{ID: 11, Name: "甲"},
		{ID: 12, Name: "乙"},
	}
	a.moveSitePlaylist(true, 12, -1)
	if a.mine[1].ID != 12 || a.mine[2].ID != 11 {
		t.Fatalf("order %+v, want 12 before 11", a.mine)
	}
	if a.mine[0].ID != 10 {
		t.Fatalf("the liked songs left the head: %+v", a.mine)
	}
	if len(a.settings.MineOrder) != 3 || a.settings.MineOrder[1] != 12 {
		t.Fatalf("kept order %v", a.settings.MineOrder)
	}
	// Loaded from the site afresh, the order kept here is put back.
	fromSite := []netease.Playlist{{ID: 11}, {ID: 10, SpecialType: 5}, {ID: 12}}
	ordered := orderPlaylists(fromSite, a.settings.MineOrder)
	if ordered[0].ID != 10 || ordered[1].ID != 12 || ordered[2].ID != 11 {
		t.Fatalf("ordered %+v, want the kept order above the site's", ordered)
	}
}

// A playlist newer than the order kept here comes right below the liked songs:
// it went to the end, out of sight, so one made on a phone seemed not to come.
func TestNewSitePlaylistComesFirst(t *testing.T) {
	fromSite := []netease.Playlist{{ID: 10, SpecialType: 5}, {ID: 13}, {ID: 11}, {ID: 12}}
	var got []int64
	for _, pl := range orderPlaylists(fromSite, []int64{10, 12, 11}) {
		got = append(got, pl.ID)
	}
	if !slices.Equal(got, []int64{10, 13, 12, 11}) {
		t.Fatalf("ordered %v, want 10, the new 13, then 12 and 11 as kept", got)
	}
}

// A press that moves a playlist row drags it, with a copy above the rest,
// and letting it below the next row puts it there, without opening it.
func TestBiliPlaylistDragsToReorder(t *testing.T) {
	playlistFile(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.mineSrc = mineBili
	v := bilibili.Video{Bvid: "BV1xx411c7mD", Aid: 42, Title: "一首歌", Duration: 180000}
	for _, name := range []string{"甲歌单", "乙歌单"} {
		pl := a.makeBiliPlaylist(v, nil, false)
		pl.Name, pl.Collected = name, true
		a.biliPlaylists = append(a.biliPlaylists, pl)
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	r, ok := tt.Find("甲歌单")
	if !ok {
		t.Fatal("the playlist row is not listed")
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.Press(x, y)
	tt.Frame()
	tt.Move(x, y+rowPitch+6)
	tt.Frame()
	if a.drag == nil {
		t.Fatal("no copy of the row shows while it is dragged")
	}
	tt.Release(x, y+rowPitch+6)
	tt.Frame()
	if a.biliPlaylists[0].Name != "乙歌单" || a.biliPlaylists[1].Name != "甲歌单" {
		t.Fatalf("order %q, %q, want them swapped", a.biliPlaylists[0].Name, a.biliPlaylists[1].Name)
	}
	if a.route.page == pageBiliPlaylist {
		t.Fatal("dragging the row opened it")
	}
	if a.drag != nil {
		t.Fatal("the copy of the row stayed after it was let go")
	}
}

// A press that moves one of the site's playlists drags it too, and the
// order is kept here.
func TestSitePlaylistDragsToReorder(t *testing.T) {
	a := editTestApp()
	a.mine = []netease.Playlist{{ID: 11, Name: "甲歌单"}, {ID: 12, Name: "乙歌单"}}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	r, ok := tt.Find("甲歌单")
	if !ok {
		t.Fatal("the playlist row is not listed")
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.Press(x, y)
	tt.Frame()
	tt.Move(x, y+rowPitch+6)
	tt.Frame()
	tt.Release(x, y+rowPitch+6)
	tt.Frame()
	if a.mine[0].Name != "乙歌单" || a.mine[1].Name != "甲歌单" {
		t.Fatalf("order %q, %q, want them swapped", a.mine[0].Name, a.mine[1].Name)
	}
}

// A press that moves a row up puts it above the one it passed.
func TestPlaylistRowDragsUp(t *testing.T) {
	a := editTestApp()
	a.mine = []netease.Playlist{{ID: 11, Name: "甲歌单"}, {ID: 12, Name: "乙歌单"}}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	r, ok := tt.Find("乙歌单")
	if !ok {
		t.Fatal("the playlist row is not listed")
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.Press(x, y)
	tt.Frame()
	tt.Move(x, y-rowPitch-6)
	tt.Frame()
	tt.Release(x, y-rowPitch-6)
	tt.Frame()
	if a.mine[0].Name != "乙歌单" || a.mine[1].Name != "甲歌单" {
		t.Fatalf("order %q, %q, want it moved up", a.mine[0].Name, a.mine[1].Name)
	}
}

// A press that does not move a playlist row clicks it, and opens it.
func TestPlaylistRowClicksWhenStill(t *testing.T) {
	a := editTestApp()
	a.mine = []netease.Playlist{{ID: 11, Name: "甲歌单"}, {ID: 12, Name: "乙歌单"}}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("甲歌单"); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pagePlaylist || a.route.id != 11 {
		t.Fatalf("route %+v, want the playlist row opened", a.route)
	}
}

// The rows between a dragged row's place and where it would land move one
// way, and it, the other, so that the list shows where it goes before it is
// let go. Another group keeps still.
func TestDragShiftMakesRoom(t *testing.T) {
	a := newTestApp()
	a.dragMove = &dragMove{group: "mine", from: 2, to: 4, count: 5}
	for i, want := range []float32{0, 0, 0, -rowPitch, -rowPitch} {
		if got := a.dragShift("mine", i); got != want {
			t.Errorf("down, row %d: shift %v, want %v", i, got, want)
		}
	}
	a.dragMove = &dragMove{group: "mine", from: 3, to: 1, count: 5}
	for i, want := range []float32{0, rowPitch, rowPitch, 0, 0} {
		if got := a.dragShift("mine", i); got != want {
			t.Errorf("up, row %d: shift %v, want %v", i, got, want)
		}
	}
	if got := a.dragShift("saved", 1); got != 0 {
		t.Errorf("another group moved by %v", got)
	}
}
