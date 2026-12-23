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

// Give the sidebar and grid distinct keys even though they share the same tiny image.
func homeCoverDir(t *testing.T, n int) string {
	t.Helper()
	data, err := os.ReadFile("testdata/animated.webp")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for i := range n {
		if err := os.WriteFile(filepath.Join(dir, strconv.Itoa(i)+".webp"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func homeWithCovers(dir string, n int) *app {
	a := newTestApp()
	a.settings = defaultSettings()
	for i := range n {
		name := strconv.Itoa(i)
		path := filepath.Join(dir, name+".webp")
		pl := netease.Playlist{ID: int64(i + 1), Name: name, CoverURL: local.CoverURL(path)}
		if i < 200 {
			a.mine = append(a.mine, pl)
		} else {
			a.recPlaylists = append(a.recPlaylists, pl)
		}
	}
	return a
}

func loadHomeCovers(t *testing.T, dir string, n int) (*app, *ui.Tester) {
	t.Helper()
	a := homeWithCovers(dir, n)
	posts := make(chan func(), n)
	a.art = newArtCache(func(fn func()) { posts <- fn })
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
	t.Logf("%d covers: %d loads, %d retained", n, loads, len(a.art.art))
	if loads != n || len(a.art.art) != n {
		t.Fatal("unchanged home page did not settle after loading every cover")
	}
	for _, art := range a.art.art {
		if bitmap(art) == nil {
			t.Fatal("a failed load left a placeholder instead of a cover")
		}
	}
	return a, tt
}

// A long sidebar and the recommendation grid used to evict one another's covers on every redraw.
func TestHomeArtSettles(t *testing.T) {
	dir := homeCoverDir(t, 260)
	for _, n := range []int{256, 257, 260} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			a, tt := loadHomeCovers(t, dir, n)
			if err := tt.Click("创建的歌单"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if !a.mineListCollapsed || len(a.art.art) > artMaxEntries || len(a.art.busy) != 0 {
				t.Fatal("hidden covers did not yield space to the recommendation grid")
			}
			for _, pl := range a.recPlaylists {
				if bitmap(a.art.art[pl.Cover()]) == nil {
					t.Fatal("collapsing the sidebar evicted a recommendation")
				}
			}
		})
	}
}
