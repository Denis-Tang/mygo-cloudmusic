package app

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// playTracks builds a playlist of n songs, the page the edges over.
func playTracks(n int) *netease.Playlist {
	pl := &netease.Playlist{ID: 7, Name: "每日精选歌单"}
	for i := range n {
		pl.Tracks = append(pl.Tracks, netease.Track{
			ID:        int64(i + 1),
			Name:      "测试歌曲",
			Artists:   []netease.Artist{{Name: "测试歌手"}},
			Album:     netease.Album{Name: "测试专辑"},
			Duration:  215000,
			Privilege: &netease.Privilege{Pl: 320000},
		})
	}
	return pl
}

func seedCoverArt(a *app, url string, c color.RGBA) {
	img := image.NewRGBA(image.Rect(0, 0, 128, 128))
	draw.Draw(img, img.Bounds(), &image.Uniform{c}, image.Point{}, draw.Src)
	art := &artwork{bmp: ui.NewBitmap(img), arcImg: arcBlur(img), backdrop: ui.NewBitmap(blurImage(img)), used: time.Now()}
	for _, k := range []string{url, netease.Sized(url, 600), netease.Sized(url, 120), netease.Sized(url, 400)} {
		a.art.art[k] = art
		a.art.art[k+"#backdrop"] = art
	}
}

func setupTopEdgeTestApp(style string, dark, backdrop bool, coverColor color.RGBA) (*app, *ui.Tester) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Sidebar = true
	a.settings.SidebarWidth = 260
	a.settings.PlaylistBackdrop = backdrop
	a.settings.TopEdgeStyle = style

	const coverURL = "https://preview.local/top-edge-cover"
	seedCoverArt(a, coverURL, coverColor)

	pl := playTracks(30)
	pl.CoverURL = coverURL
	a.playlists[7] = pl
	// Seed home -> playlist history so the back button is present in top-edge checks.
	a.route = route{page: pageHome}
	a.open(route{page: pagePlaylist, id: 7})

	tt := ui.NewTester(a.view, 1200, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.SetDark(dark)
	tt.Frame()
	tt.Advance(1500 * time.Millisecond)
	tt.Frame()
	return a, tt
}

func pixelLuma(c color.RGBA) float64 {
	return (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255.0
}

func TestScrollEdgesFollowContent(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.playlists[7] = playTracks(40)
	a.open(route{page: pagePlaylist, id: 7})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if a.underTop {
		t.Error("top edge shows before scrolling")
	}
	tt.Scroll(800, 400, 0, 100000)
	tt.Advance(time.Second)
	tt.Frame()
	tt.Frame()
	if !a.underTop {
		t.Error("no top edge after scrolling")
	}
}

func TestShortPageHasNoEdges(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.playlists[7] = playTracks(3)
	a.open(route{page: pagePlaylist, id: 7})
	tt := ui.NewTester(a.view, 1200, 1400)
	tt.Frame()
	if a.underTop {
		t.Error("top edge shows on a page that fits")
	}
}

// Both top scroll edge styles track continuous scroll distance smoothly from 0
// without binary popping and request zero idle frames once scrolling settles.
func TestTopEdgeContinuityAndZeroIdleRest(t *testing.T) {
	for _, style := range []string{topEdgeMist, topEdgeIslands} {
		t.Run(style, func(t *testing.T) {
			a, tt := setupTopEdgeTestApp(style, false, true, color.RGBA{122, 125, 130, 255})
			if a.scrollY != 0 || a.underTop {
				t.Fatalf("at rest: scrollY=%v underTop=%v, want 0/false", a.scrollY, a.underTop)
			}

			// Incremental scroll advances scrollY continuously rather than snapping to a single constant.
			tt.Scroll(800, 400, 0, 38)
			tt.Frame()
			tt.Frame()
			midY := a.scrollY
			if midY <= 5 || midY >= 120 {
				t.Fatalf("after 38px scroll: scrollY=%v, want intermediate value in (5,120)", midY)
			}

			tt.Scroll(800, 400, 0, 300)
			tt.Frame()
			tt.Frame()
			if a.scrollY <= midY {
				t.Fatalf("after deeper scroll: scrollY=%v should exceed %v", a.scrollY, midY)
			}

			// Settle animations and verify zero idle frame budget.
			tt.Advance(500 * time.Millisecond)
			tt.Frame()
			tt.Advance(200 * time.Millisecond)
			if tt.FramePending() {
				t.Fatalf("style %s kept requesting frames after scroll settled", style)
			}
		})
	}
}

// Neither Progressive Mist nor Liquid Glass Islands creates a hard vertical
// seam across the sidebar boundary when scrolled over a cover backdrop.
func TestTopEdgeNoSidebarVerticalSeam(t *testing.T) {
	for _, style := range []string{topEdgeMist, topEdgeIslands} {
		for _, dark := range []bool{false, true} {
			for _, backdrop := range []bool{true, false} {
				a, tt := setupTopEdgeTestApp(style, dark, backdrop, color.RGBA{220, 62, 96, 255})
				tt.Scroll(800, 400, 0, 38)
				tt.Advance(300 * time.Millisecond)
				tt.Frame()
				tt.Frame()

				img := tt.Image()
				sw := int(a.sidebarWidth())
				var sumDiff float64
				samples := 0
				for y := 8; y <= 58; y += 2 {
					left := pixelLuma(img.RGBAAt(sw-5, y))
					right := pixelLuma(img.RGBAAt(sw+5, y))
					sumDiff += math.Abs(right - left)
					samples++
				}
				avgDiff := sumDiff / float64(samples)
				if avgDiff > 0.045 {
					t.Errorf("style=%s dark=%v backdrop=%v: sidebar seam avg luma delta=%.4f exceeds 0.045",
						style, dark, backdrop, avgDiff)
				}
			}
		}
	}
}

// Scrolled top edges feather smoothly without a hard bottom cut or hairline.
func TestTopEdgeNoHardBottomCut(t *testing.T) {
	for _, style := range []string{topEdgeMist, topEdgeIslands} {
		for _, dark := range []bool{false, true} {
			_, tt := setupTopEdgeTestApp(style, dark, true, color.RGBA{45, 108, 223, 255})
			tt.Scroll(800, 400, 0, 38)
			tt.Advance(300 * time.Millisecond)
			tt.Frame()
			tt.Frame()

			img := tt.Image()
			// Sample a clean open vertical column clear of the cover art, text,
			// and the right-hand Liquid Glass capsule (x=990..1192 on Windows).
			x := 820
			maxStep := 0.0
			for y := 48; y <= 112; y++ {
				l0 := pixelLuma(img.RGBAAt(x, y))
				l1 := pixelLuma(img.RGBAAt(x, y+1))
				if d := math.Abs(l1 - l0); d > maxStep {
					maxStep = d
				}
			}
			if maxStep > 0.025 {
				t.Errorf("style=%s dark=%v: max vertical luma step=%.4f at y=48..112 exceeds 0.025 (hard cut detected)",
					style, dark, maxStep)
			}
		}
	}
}

// Enabling PlaylistBackdrop preserves the cover's OKLCH hue across the scrolled
// top area instead of bleaching it to dead neutral white.
func TestTopEdgePreservesBackdropHue(t *testing.T) {
	cases := []struct {
		name  string
		cover color.RGBA
		check func(c color.RGBA) bool
	}{
		{
			name:  "crimson",
			cover: color.RGBA{235, 50, 110, 255},
			check: func(c color.RGBA) bool { return int(c.R)-int(c.G) >= 5 },
		},
		{
			name:  "cobalt",
			cover: color.RGBA{35, 95, 225, 255},
			check: func(c color.RGBA) bool { return int(c.B)-int(c.R) >= 5 },
		},
	}
	for _, style := range []string{topEdgeMist, topEdgeIslands} {
		for _, tc := range cases {
			_, tt := setupTopEdgeTestApp(style, false, true, tc.cover)
			tt.Scroll(800, 400, 0, 38)
			tt.Advance(300 * time.Millisecond)
			tt.Frame()
			tt.Frame()

			c := tt.Image().RGBAAt(680, 18)
			if !tc.check(c) {
				t.Errorf("style=%s cover=%s: top pixel (680,18)=%v lost backdrop hue (bleached)", style, tc.name, c)
			}
		}
	}
}

// Top navigation controls stay interactive and unblocked across extreme cover
// colors, both themes, and both top edge styles when scrolled.
func TestTopEdgeControlsRemainClickableAcrossExtremeCovers(t *testing.T) {
	covers := []color.RGBA{
		{18, 20, 26, 255},   // near black
		{245, 246, 249, 255}, // near white
		{230, 45, 72, 255},  // vivid crimson
		{122, 125, 130, 255}, // warm neutral gray
		{35, 98, 220, 255},  // deep cobalt
	}
	for _, style := range []string{topEdgeMist, topEdgeIslands} {
		for _, dark := range []bool{false, true} {
			for _, cov := range covers {
				a, tt := setupTopEdgeTestApp(style, dark, true, cov)
				tt.Scroll(800, 400, 0, 260)
				tt.Advance(300 * time.Millisecond)
				tt.Frame()
				tt.Frame()

				if err := tt.Click("返回"); err != nil {
					t.Fatalf("style=%s dark=%v: back button missing or unclickable after deep scroll: %v", style, dark, err)
				}
				tt.Frame()
				if a.route.page != pageHome {
					t.Fatalf("style=%s dark=%v: clicking back while scrolled navigated to %v, want home", style, dark, a.route.page)
				}
			}
		}
	}
}

// Switching the top scroll edge style in Appearance updates settings live and
// changes the rendered top edge mode.
func TestTopEdgeSettingSwitchesLive(t *testing.T) {
	a, tt := setupTopEdgeTestApp(topEdgeMist, false, true, color.RGBA{122, 125, 130, 255})
	a.appearanceOpen = true
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	if err := tt.Click("液态玻璃浮岛"); err != nil {
		t.Fatalf("appearance missing 液态玻璃浮岛 option: %v", err)
	}
	tt.Frame()
	if a.settings.TopEdgeStyle != topEdgeIslands {
		t.Fatalf("TopEdgeStyle = %q, want %q", a.settings.TopEdgeStyle, topEdgeIslands)
	}

	if err := tt.Click("渐进雾幕"); err != nil {
		t.Fatalf("appearance missing 渐进雾幕 option: %v", err)
	}
	tt.Frame()
	if a.settings.TopEdgeStyle != topEdgeMist {
		t.Fatalf("TopEdgeStyle = %q, want %q", a.settings.TopEdgeStyle, topEdgeMist)
	}
}

// With NM_FRAMES set, saves visual audit screenshots of Progressive Mist,
// Liquid Glass Islands, Settings switcher, and active Play/Shuffle controls.
func TestTopEdgeVisualAuditFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	save := func(name string, img image.Image) {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}

	shots := []struct {
		name   string
		style  string
		dark   bool
		scroll float32
		cover  color.RGBA
	}{
		{"mist-light-38px", topEdgeMist, false, 38, color.RGBA{122, 125, 130, 255}},
		{"mist-light-260px", topEdgeMist, false, 260, color.RGBA{220, 62, 96, 255}},
		{"mist-dark-38px", topEdgeMist, true, 38, color.RGBA{45, 108, 223, 255}},
		{"islands-light-38px", topEdgeIslands, false, 38, color.RGBA{122, 125, 130, 255}},
		{"islands-light-260px", topEdgeIslands, false, 260, color.RGBA{220, 62, 96, 255}},
		{"islands-dark-260px", topEdgeIslands, true, 260, color.RGBA{45, 108, 223, 255}},
	}
	for _, s := range shots {
		a, tt := setupTopEdgeTestApp(s.style, s.dark, true, s.cover)
		if s.scroll > 0 {
			tt.Scroll(800, 400, 0, s.scroll)
			tt.Advance(300 * time.Millisecond)
			tt.Frame()
			tt.Frame()
		}
		// Activate playback + shuffle on one shot to audit active button states too.
		if s.name == "mist-light-38px" {
			a.pl.ToggleShuffle()
			a.pl.PlayQueue(a.playlists[7].Tracks, 2)
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			tt.Frame()
		}
		save(s.name, tt.Image())
	}

	// Appearance dialog audit shot.
	a, tt := setupTopEdgeTestApp(topEdgeMist, false, true, color.RGBA{122, 125, 130, 255})
	a.appearanceOpen = true
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	save("settings-top-edge", tt.Image())
}

// Opening a trackRows page does not flash scrollY=260 on the first frame
// before startMark has measured bounds.
func TestTrackRowsFirstFrameDoesNotFlashScrollY(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.playlists[7] = playTracks(30)
	a.route = route{page: pagePlaylist, id: 7}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if a.scrollY != 0 || a.underTop {
		t.Fatalf("first frame flashed scrolled state: scrollY=%v underTop=%v", a.scrollY, a.underTop)
	}
}

// Opening 我的收藏 while signed out skips NetEase's CollectedAlbums API and
// offers a working sign-in button instead of showing a network error.
func TestCollectedPageSignedOutSkipsAPIAndOffersLogin(t *testing.T) {
	oldCollected, oldQR := collectedAlbums, qrKey
	defer func() { collectedAlbums, qrKey = oldCollected, oldQR }()
	apiCalled := false
	collectedAlbums = func() ([]netease.AlbumProfile, error) {
		apiCalled = true
		return nil, nil
	}
	qrKey = func() (string, error) { return "test-key", nil }

	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageCollected}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if apiCalled {
		t.Fatal("collectedPage called CollectedAlbums while signed out")
	}
	if err := tt.Click("扫码登录"); err != nil {
		t.Fatalf("signed-out collected page missing 扫码登录 button: %v", err)
	}
	tt.Frame()
	if !a.login.open {
		t.Fatal("clicking 扫码登录 on collected page did not open login dialog")
	}
}

// Settings renders duplicate local folder basenames without key collision and
// clicking 扫码登录 with a nil window does not panic.
func TestSettingsDuplicateLocalFoldersAndLoginNoPanic(t *testing.T) {
	oldQR := qrKey
	defer func() { qrKey = oldQR }()
	qrKey = func() (string, error) { return "test-key", nil }

	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.LocalFolders = []string{"/tmp/a/Music", "/tmp/b/Music"}
	a.settingsOpen = true
	tt := ui.NewTester(a.settingsView, 560, 1400)
	tt.Frame()
	if err := tt.Click("移除文件夹：/tmp/b/Music"); err != nil {
		t.Fatalf("second duplicate-basename local folder button missing: %v", err)
	}
	tt.Frame()
	if len(a.settings.LocalFolders) != 1 || a.settings.LocalFolders[0] != "/tmp/a/Music" {
		t.Fatalf("LocalFolders = %v, want [/tmp/a/Music]", a.settings.LocalFolders)
	}
	// Scroll down to the account group and click 扫码登录 with a.win == nil.
	tt.Scroll(280, 700, 0, 1600)
	tt.Frame()
	if err := tt.Click("扫码登录"); err != nil {
		t.Fatalf("Settings login button missing: %v", err)
	}
	if !a.login.open || a.settingsOpen {
		t.Fatalf("after clicking Settings login: login.open=%v settingsOpen=%v", a.login.open, a.settingsOpen)
	}
}

// Rendering the search page before searchData entries exist does not panic.
func TestSearchPageNilDataDoesNotPanic(t *testing.T) {
	oldSearch := searchResults
	defer func() { searchResults = oldSearch }()
	searchResults = func(string, netease.SearchType, int, int) (netease.SearchResult, error) {
		return netease.SearchResult{}, nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageSearch, query: "空数据", kind: 0}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	a.route = route{page: pageSearch, query: "空数据", kind: netease.SearchSongs}
	tt.Frame()
}
