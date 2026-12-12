package app

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// TestArcBackdropCoverRoutes verifies which pages supply a cover URL for the
// global upper-header backdrop and that disabling PlaylistBackdrop turns it off.
func TestArcBackdropCoverRoutes(t *testing.T) {
	a := newTestApp()
	a.settings.PlaylistBackdrop = true
	a.playlists[1001] = &netease.Playlist{ID: 1001, CoverURL: "https://example.com/pl.jpg"}
	a.daily = []netease.Track{{ID: 1, Album: netease.Album{PicURL: "https://example.com/daily.jpg"}}}
	a.albums[2001] = &albumData{album: &netease.AlbumProfile{ID: 2001, PicURL: "https://example.com/al.jpg"}}
	a.biliPlaylists = []biliPlaylist{{ID: 3001, Cover: "https://example.com/bili.jpg"}}

	cases := []struct {
		r    route
		want string
		ok   bool
	}{
		{route{page: pageHome}, "", false},
		{route{page: pagePlaylist, id: 1001}, "https://example.com/pl.jpg", true},
		{route{page: pageDaily}, "https://example.com/daily.jpg", true},
		{route{page: pageAlbum, id: 2001}, "https://example.com/al.jpg", true},
		{route{page: pageBiliPlaylist, id: 3001}, "https://example.com/bili.jpg", true},
	}
	for _, tc := range cases {
		a.route = tc.r
		got, ok := a.arcBackdropCoverURL()
		if got != tc.want || ok != tc.ok {
			t.Fatalf("route %+v = (%q, %v), want (%q, %v)", tc.r, got, ok, tc.want, tc.ok)
		}
	}

	// Turning the setting off suppresses the backdrop on supported pages.
	a.settings.PlaylistBackdrop = false
	a.route = route{page: pagePlaylist, id: 1001}
	if a.arcBackdropActive() {
		t.Fatal("backdrop should be inactive when settings.PlaylistBackdrop is false")
	}
}

// TestArcBackdropDelayedEntranceAndVibrancy guards against regressions where
// Vibrancy=true hides the backdrop, verifies the delayed nonlinear entrance
// (silent pause before blooming, then settles cleanly with zero idle frames),
// and checks that toggling the settings switch hides the backdrop immediately.
func TestArcBackdropDelayedEntranceAndVibrancy(t *testing.T) {
	a := newTestApp()
	a.settings.Sidebar = true
	a.settings.SidebarWidth = 260
	a.settings.PlaylistBackdrop = true

	cover := image.NewRGBA(image.Rect(0, 0, 128, 128))
	draw.Draw(cover, cover.Bounds(), &image.Uniform{color.RGBA{235, 55, 130, 255}}, image.Point{}, draw.Src)
	const u = "https://preview.local/vibrancy-test"
	art := &artwork{bmp: ui.NewBitmap(cover), arcImg: arcBlur(cover), used: time.Now()}
	for _, k := range []string{u, netease.Sized(u, 600)} {
		a.art.art[k] = art
		a.art.art[k+"#backdrop"] = art
	}
	a.playlists[1001] = &netease.Playlist{ID: 1001, Name: "Test", CoverURL: u}
	a.route = route{page: pagePlaylist, id: 1001}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetVibrancy(true)

	// Immediately on open (during the 145ms pause), the backdrop hasn't appeared yet.
	tt.Frame()
	early := tt.Image().RGBAAt(960, 120)
	if int(early.R)-int(early.G) > 5 {
		t.Fatalf("during entrance pause pixel (960,120) = %v, expected clean background before bloom", early)
	}

	// After the 0.75x nonlinear entrance completes, the OKLCH tint is clearly visible
	// across both the main header and the sidebar, and idle animation stops.
	tt.Advance(1400 * time.Millisecond)
	tt.Frame()
	img := tt.Image()
	for _, pt := range [][2]int{{960, 120}, {180, 24}} {
		c := img.RGBAAt(pt[0], pt[1])
		if int(c.R)-int(c.G) < 8 {
			t.Fatalf("settled pixel (%d,%d) = %v under Vibrancy=true: expected visible OKLCH backdrop tint", pt[0], pt[1], c)
		}
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("backdrop continued requesting frames after entrance settled")
	}

	// Toggling the setting off restores clean white immediately.
	a.settings.PlaylistBackdrop = false
	tt.Frame()
	off := tt.Image().RGBAAt(960, 120)
	if int(off.R)-int(off.G) > 3 {
		t.Fatalf("with PlaylistBackdrop=false pixel (960,120) = %v, expected neutral background", off)
	}
}
