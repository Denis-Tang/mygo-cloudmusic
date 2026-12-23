package app

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/netease"
)

// A long sidebar and the recommendation grid used to evict one another's covers on every redraw.
func TestHomeArtSettles(t *testing.T) {
	data, err := os.ReadFile("testdata/animated.webp")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	a := newTestApp()
	a.settings = defaultSettings()
	posts := make(chan func(), 300)
	a.art = newArtCache(func(fn func()) { posts <- fn })
	for i := range 260 {
		name := strconv.Itoa(i + 1)
		path := filepath.Join(dir, name+".webp")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		pl := netease.Playlist{ID: int64(i + 1), Name: name, CoverURL: local.CoverURL(path)}
		if i < 200 {
			a.mine = append(a.mine, pl)
		} else {
			a.recPlaylists = append(a.recPlaylists, pl)
		}
	}
	tt := ui.NewTester(a.view, 1200, 800)
	loads := 0
	for range 45 {
		tt.Frame()
		if a.crashed != "" {
			t.Fatal(a.crashed)
		}
		for len(a.art.busy) > 0 {
			wait(t, posts, "home cover")()
			loads++
		}
	}
	t.Logf("260 covers: %d loads, %d retained", loads, len(a.art.art))
	if loads != 260 || len(a.art.art) != 260 {
		t.Fatal("unchanged home page did not settle after loading every cover")
	}
	a.mineListCollapsed = true
	tt.Frame()
	if len(a.art.art) > artMaxEntries || len(a.art.busy) != 0 {
		t.Fatal("hidden covers did not yield space to the recommendation grid")
	}
}
