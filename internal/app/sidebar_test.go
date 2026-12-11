package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The sidebar toggle stays under the pointer in both states; its two
// previous containers put it at different window coordinates.
func TestSidebarToggleStaysUnderPointer(t *testing.T) {
	for _, width := range []int{880, 1180} {
		a := catalogApp()
		a.route = route{page: pageAlbum, id: 8}
		a.history = []route{{page: pageHome}}
		tt := ui.NewTester(a.view, width, 780)
		tt.Frame()
		r, ok := tt.Find("收起侧栏")
		if !ok {
			t.Fatal("no sidebar toggle")
		}
		x, y := r.X+r.W/2, r.Y+r.H/2
		for i := range 4 {
			tt.ClickAt(x, y)
			tt.Advance(time.Second)
			tt.Frame()
			want := i%2 != 0
			if a.settings.Sidebar != want {
				t.Fatalf("width %d: click %d did not toggle the sidebar", width, i)
			}
			label := "展开侧栏"
			if want {
				label = "收起侧栏"
			}
			got, ok := tt.Find(label)
			if !ok || got.X+got.W/2 != x || got.Y+got.H/2 != y {
				t.Fatalf("width %d: toggle moved from (%g,%g) to %+v", width, x, y, got)
			}
		}
	}
}

// Changing an artist's tab keeps the header in place; track pages
// previously started 12 points left of the album and event pages.
func TestArtistTabsKeepHeaderPosition(t *testing.T) {
	a := catalogApp()
	a.artists[7].profile.Name = "test artist header"
	a.route = route{page: pageArtist, id: 7}
	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()
	before, ok := tt.Find("test artist header")
	if !ok {
		t.Fatal("no artist header")
	}
	for _, tab := range []string{"专辑", "动态", "热门"} {
		if err := tt.Click(tab); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		got, ok := tt.Find("test artist header")
		if !ok || got.X != before.X || got.Y != before.Y {
			t.Fatalf("tab %s moved the header from %+v to %+v", tab, before, got)
		}
	}
}

// The playlists of 我的歌单 hide when its header is clicked, and come back
// with Enter, without changing the page or the queue.
func TestSidebarPlaylistCollapse(t *testing.T) {
	a := editTestApp()
	a.playlists[11] = &netease.Playlist{ID: 11, Name: "睡前"}
	a.pl.Cue(a.playlists[10].Tracks)
	before := a.route
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.Click("创建的歌单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("睡前"); ok {
		t.Error("the collapsed section still builds its rows")
	}
	if a.route != before || len(a.pl.Queue()) != 2 || len(a.mine) != 3 {
		t.Error("collapsing the section changed the page, queue or playlists")
	}

	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if err := tt.Click("睡前"); err != nil {
		t.Fatalf("the restored playlist cannot be opened: %v", err)
	}
	tt.Frame()
	if a.route != (route{page: pagePlaylist, id: 11}) {
		t.Errorf("opened %+v, want playlist 11", a.route)
	}
}

// 我的歌单 switches between the playlists of the site and the ones made
// here.
func TestSidebarSwitchesToBiliPlaylists(t *testing.T) {
	a := editTestApp()
	a.playlists[11] = &netease.Playlist{ID: 11, Name: "睡前"}
	a.biliPlaylists = []biliPlaylist{
		{ID: 900, Name: "从视频来的", Mode: "songs", Collected: true},
		{ID: 901, Name: "只看过的", Mode: "songs"},
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.Find("从视频来的"); ok {
		t.Fatal("the Bilibili playlists show before the switch")
	}
	if err := tt.Click("看哔哩哔哩歌单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("从视频来的"); !ok {
		t.Fatal("the Bilibili playlists did not show")
	}
	if _, ok := tt.Find("只看过的"); ok {
		t.Fatal("a playlist only looked at stays out of the sidebar")
	}
	if _, ok := tt.Find("睡前"); ok {
		t.Fatal("the site's playlists stayed beside them")
	}
	if err := tt.Click("看网易云歌单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("睡前"); !ok {
		t.Fatal("the site's playlists did not come back")
	}
}

// The plus still opens the naming dialog with the section collapsed, without expanding it.
func TestNewPlaylistInCollapsedSidebar(t *testing.T) {
	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("创建的歌单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.mineListCollapsed {
		t.Fatal("the section did not collapse")
	}
	if err := tt.Click("新建歌单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.naming.open {
		t.Error("the plus did not open the naming dialog")
	}
	if !a.mineListCollapsed {
		t.Error("the plus also toggled the section")
	}
}

// Sidebar rows, group headings and playlist rows all start on one left edge.
func TestSidebarLeftEdgeAligned(t *testing.T) {
	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	var left float32
	for i, label := range []string{"为你推荐", "创建的歌单", "睡前"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q in the sidebar", label)
		}
		if i == 0 {
			left = r.X
			continue
		}
		if r.X != left {
			t.Errorf("%q starts at x=%g, the nav's rows at %g", label, r.X, left)
		}
	}
}

// The sidebar logo toggle centers on the nav icons' axis, the search field
// starts on the nav labels' edge, and the playlist source switch spans the
// inner content width symmetrically.
func TestSidebarTopAlignmentAndSourceSwitch(t *testing.T) {
	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	toggle, ok := tt.Find("收起侧栏")
	if !ok {
		t.Fatal("no sidebar toggle")
	}
	nav, ok := tt.Find("为你推荐")
	if !ok {
		t.Fatal("no nav row")
	}
	wantCenter := nav.X + 12 + 21.0/2
	if got := toggle.X + toggle.W/2; got != wantCenter {
		t.Errorf("logo center x=%g, want %g (nav icon axis)", got, wantCenter)
	}

	leftTab, ok := tt.Find("看网易云歌单")
	if !ok {
		t.Fatal("no NetEase playlist switch")
	}
	rightTab, ok := tt.Find("看哔哩哔哩歌单")
	if !ok {
		t.Fatal("no Bilibili playlist switch")
	}
	if leftTab.W != rightTab.W {
		t.Errorf("switch halves have unequal widths %g and %g", leftTab.W, rightTab.W)
	}
	if leftTab.X != nav.X+12 {
		t.Errorf("switch starts at x=%g, want %g", leftTab.X, nav.X+12)
	}
	if got, want := rightTab.X+rightTab.W, nav.X+nav.W-12; got != want {
		t.Errorf("switch ends at x=%g, want %g", got, want)
	}

	biliNav, ok := tt.Find("哔哩哔哩")
	if !ok {
		t.Fatal("no Bilibili nav item")
	}
	group, ok := tt.Find("创建的歌单")
	if !ok {
		t.Fatal("no playlist group heading")
	}
	above := leftTab.Y - (biliNav.Y + biliNav.H)
	below := group.Y - (leftTab.Y + leftTab.H)
	if below <= above {
		t.Errorf("gap below switch (%g) should exceed gap above (%g) to clear the underline", below, above)
	}
}

// The sidebar logo breathes smoothly between the original gold and warm
// amber-gold, and rests on warm amber-gold when motion is reduced.
func TestSidebarLogoBreathColor(t *testing.T) {
	base := time.Unix(0, 0)
	if got := sidebarLogoColor(base, false); got != logoGold {
		t.Errorf("phase 0 color = %+v, want %+v", got, logoGold)
	}
	if got := sidebarLogoColor(base.Add(logoBreathPeriod/2), false); got != logoWarm {
		t.Errorf("half-period color = %+v, want %+v", got, logoWarm)
	}
	if got := sidebarLogoColor(base, true); got != logoWarm {
		t.Errorf("reduced-motion color = %+v, want %+v", got, logoWarm)
	}
}

// The player bar's album cover aligns on the same left edge as the sidebar's
// icons and playlist covers.
func TestPlayerBarCoverAlignedWithSidebar(t *testing.T) {
	a := editTestApp()
	a.pl.Cue(a.playlists[10].Tracks)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	nav, ok := tt.Find("为你推荐")
	if !ok {
		t.Fatal("no nav row")
	}
	cov, ok := tt.Find("播放栏封面")
	if !ok {
		t.Fatal("no player bar cover")
	}
	if want := nav.X + 12; cov.X != want {
		t.Errorf("player bar cover starts at x=%g, want %g (sidebar content axis)", cov.X, want)
	}
}

// Toggling the sidebar animates its width nonlinearly rather than snapping
// away or back in one frame.
func TestSidebarCollapseAnimatesSmoothly(t *testing.T) {
	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.Click("收起侧栏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	midClose := a.sidebarWidth()
	if midClose <= 0 || midClose >= fullSidebar {
		t.Fatalf("mid-collapse width=%g, want strictly between 0 and %d", midClose, fullSidebar)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if got := a.sidebarWidth(); got != 0 {
		t.Fatalf("settled collapsed width=%g, want 0", got)
	}

	if err := tt.Click("展开侧栏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	midOpen := a.sidebarWidth()
	if midOpen <= 0 || midOpen >= fullSidebar {
		t.Fatalf("mid-expand width=%g, want strictly between 0 and %d", midOpen, fullSidebar)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if got := a.sidebarWidth(); got != fullSidebar {
		t.Fatalf("settled expanded width=%g, want %d", got, fullSidebar)
	}
}

// Dragging the sidebar's right border resizes it within [minSidebar, maxSidebar]
// and stretches the nav rows with it.
func TestSidebarDragResize(t *testing.T) {
	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	h, ok := tt.Find("调整侧栏宽度")
	if !ok {
		t.Fatal("no sidebar resize handle")
	}
	x0, y0 := h.X+h.W/2, h.Y+h.H/2
	tt.Press(x0, y0)
	tt.Frame()

	tt.Move(x0+50, y0)
	tt.Frame()
	tt.Frame()
	if got, want := a.sidebarWidth(), float32(fullSidebar+50); got != want {
		t.Fatalf("after +50 drag width=%g, want %g", got, want)
	}
	nav, ok := tt.Find("为你推荐")
	if !ok || nav.W != float32(fullSidebar+50-38) {
		t.Fatalf("nav row did not stretch with sidebar: got %+v", nav)
	}

	// Clamp at maxSidebar and minSidebar.
	tt.Move(x0+240, y0)
	tt.Frame()
	tt.Frame()
	if got := a.sidebarWidth(); got != maxSidebar {
		t.Fatalf("over-widened width=%g, want clamped %d", got, maxSidebar)
	}

	tt.Move(x0-240, y0)
	tt.Frame()
	tt.Frame()
	if got := a.sidebarWidth(); got != minSidebar {
		t.Fatalf("over-narrowed width=%g, want clamped %d", got, minSidebar)
	}

	tt.Release(x0-240, y0)
	tt.Frame()
	if a.sidebarResizing {
		t.Error("sidebarResizing stayed true after release")
	}
}

// The "创建的歌单" and "收藏的歌单" disclosure buttons share the same width so
// their right-side expand chevrons align vertically even though only the first
// row has a "+" button beside it, and clicking the right gutter beside
// "收藏的歌单" toggles the section instead of falling through to DragWindow.
func TestSidebarGroupChevronsAligned(t *testing.T) {
	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	mine, ok := tt.Find("创建的歌单")
	if !ok {
		t.Fatal("no 创建的歌单 heading")
	}
	saved, ok := tt.Find("收藏的歌单")
	if !ok {
		t.Fatal("no 收藏的歌单 heading")
	}
	if mine.X != saved.X || mine.W != saved.W {
		t.Errorf("group headings misaligned: 创建的歌单=(x=%g,w=%g) 收藏的歌单=(x=%g,w=%g)", mine.X, mine.W, saved.X, saved.W)
	}
	// Clicking in the 32px right gutter next to "收藏的歌单" toggles it instead
	// of falling through to the sidebar's DragWindow area.
	gutterX, gutterY := saved.X+saved.W+16, saved.Y+saved.H/2
	tt.ClickAt(gutterX, gutterY)
	tt.Frame()
	if !a.savedCollapsed {
		t.Error("clicking the right gutter of 收藏的歌单 did not collapse the section")
	}
	tt.ClickAt(gutterX, gutterY)
	tt.Frame()
	if a.savedCollapsed {
		t.Error("clicking the right gutter of 收藏的歌单 a second time did not expand the section")
	}
}

// Hovering the sidebar search bar starts its subtle lift and breathing glow,
// settles cleanly with zero pending frames once unhovered, and skips motion
// loops when ReduceMotion is enabled.
func TestSidebarSearchFieldHoverBreathAndSettle(t *testing.T) {
	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("idle sidebar requested a frame before hover")
	}

	search, ok := tt.Find("搜索")
	if !ok {
		t.Fatal("no sidebar search input")
	}
	cx, cy := search.X+search.W/2, search.Y+search.H/2

	// Hovering over the search bar animates continuously for its breathing glow.
	tt.Move(cx, cy)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("hovered search field did not keep animating its breathing glow")
	}

	// Leaving the search bar eases back to rest and stops requesting frames.
	tt.Move(600, 400)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("unhovered search field still has pending frames after settling")
	}

	// ReduceMotion suppresses the breathing loop while hovered once color fades settle.
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Move(cx, cy)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("hovered search field kept requesting frames under ReduceMotion")
	}
}

// With NM_FRAMES set, saves sidebar renders in light and dark mode for visual
// inspection of logo tint, top alignment, and the playlist source switch.
func TestSidebarFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	save := func(name string, tt *ui.Tester) {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}

	a := editTestApp()
	a.pl.Cue(a.playlists[10].Tracks)
	a.biliPlaylists = []biliPlaylist{
		{ID: 900, Name: "日系翻唱与 Live 收藏", Mode: "songs", Collected: true},
		{ID: 901, Name: "纯音乐 BGM 精选", Mode: "songs", Collected: true},
	}
	tt := ui.NewTester(a.view, 960, 720)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	save("sidebar-light-aligned", tt)

	// Widened sidebar (360px).
	a.settings.SidebarWidth = 360
	tt.Frame()
	save("sidebar-light-wide", tt)

	// Reset and capture mid-collapse nonlinear frame.
	a.settings.SidebarWidth = 0
	tt.SetPreferences(ui.Preferences{ReduceMotion: false})
	tt.Frame()
	if err := tt.Click("收起侧栏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(110 * time.Millisecond)
	tt.Frame()
	save("sidebar-mid-collapse", tt)

	// Dark-mode sidebar with search bar hovered at peak breath glow.
	aDark := editTestApp()
	aDark.pl.Cue(aDark.playlists[10].Tracks)
	ttDark := ui.NewTester(aDark.view, 960, 720)
	ttDark.SetDark(true)
	ttDark.Frame()
	if s, ok := ttDark.Find("搜索"); ok {
		ttDark.Move(s.X+s.W/2, s.Y+s.H/2)
		ttDark.Frame()
		ttDark.Advance(1200 * time.Millisecond)
		ttDark.Frame()
		save("sidebar-dark-search-hover", ttDark)
	}
}
