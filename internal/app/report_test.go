package app

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/history"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/report"
)

func seedAnnualHistory(t *testing.T, dir string) *history.Store {
	t.Helper()
	st := history.NewStore(dir)
	loc := time.FixedZone("CST", 8*3600)
	for i := range 22 {
		src := history.SourceNetEase
		key := fmt.Sprintf("netease:%d", 100+i%6)
		id := int64(100 + i%6)
		name := fmt.Sprintf("年度金曲 %d", i%6+1)
		if i%5 == 0 {
			src = history.SourceLocal
			key = history.LocalTrackKey("本地珍藏", "独立乐队", 210000)
			id = 0
			name = "本地珍藏"
		} else if i%7 == 0 {
			src = history.SourceBili
			key = "bili:BV1annual"
			id = 0
			name = "B站翻唱"
		}
		ev := history.Event{
			StartedAt:  time.Date(2026, time.Month(1+i%12), 1+i%20, (i*3)%24, 15, 0, 0, loc).UnixMilli(),
			ListenedMs: 185000,
			TrackDurMs: 210000,
			Completed:  true,
			Source:     src,
			TrackKey:   key,
			TrackID:    id,
			Name:       name,
			Artists:    []string{fmt.Sprintf("歌手 %d", i%3+1)},
			Album:      fmt.Sprintf("专辑 %d", i%4+1),
		}
		if err := st.Append(ev); err != nil {
			t.Fatalf("seed event: %v", err)
		}
	}
	return st
}

// Clicking the pre-Spring-Festival campaign banner opens the annual report, navigates slides with clicks and keyboard, and closes on Escape.
func TestAnnualReportCampaignFlowAndNavigation(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	dir := t.TempDir()
	st := seedAnnualHistory(t, dir)

	a := newTestApp()
	a.settings = defaultSettings()
	a.playHistory = st
	a.tracker = history.NewTracker(st, true)
	a.reportNow = func() time.Time { return time.Date(2027, 1, 25, 12, 0, 0, 0, loc) }

	// Run post synchronously on test thread so async report loading completes deterministically.
	done := make(chan struct{}, 1)
	a.post = func(fn func()) {
		fn()
		select {
		case done <- struct{}{}:
		default:
		}
	}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	if err := tt.Click("查看年度报告"); err != nil {
		t.Fatalf("click campaign banner: %v", err)
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for local annual report build")
	}
	tt.Frame()

	if !a.reportOpen || a.reportData == nil {
		t.Fatalf("report did not open cleanly: open=%v data=%v", a.reportOpen, a.reportData)
	}
	if a.reportData.Tier != report.TierFull {
		t.Fatalf("report tier = %v, want TierFull", a.reportData.Tier)
	}

	// Advance via button click and keyboard Right, step back via Left, close via Escape.
	if err := tt.Click("翻开这一年的声音"); err != nil {
		t.Fatalf("click start button: %v", err)
	}
	tt.Frame()
	if a.reportSlide != 1 {
		t.Fatalf("slide after start = %d, want 1", a.reportSlide)
	}

	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if a.reportSlide != 2 {
		t.Fatalf("slide after Right = %d, want 2", a.reportSlide)
	}

	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if a.reportSlide != 1 {
		t.Fatalf("slide after Left = %d, want 1", a.reportSlide)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.reportOpen {
		t.Fatal("report stayed open after Escape")
	}
}

// Dismissing the campaign banner hides it from Home and records the dismissed campaign ID in settings.
func TestAnnualReportBannerDismiss(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	a := newTestApp()
	a.settings = defaultSettings()
	a.reportNow = func() time.Time { return time.Date(2027, 1, 25, 12, 0, 0, 0, loc) }

	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	if err := tt.Click("关闭年度报告入口"); err != nil {
		t.Fatalf("dismiss banner: %v", err)
	}
	tt.Frame()

	if !slices.Contains(a.settings.DismissedCampaigns, "annual-2026") {
		t.Fatalf("dismissed campaigns = %v, want annual-2026", a.settings.DismissedCampaigns)
	}
	if _, show := a.showCampaignBanner(); show {
		t.Fatal("campaign banner still showing after dismissal")
	}
	if err := tt.Click("查看年度报告"); err == nil {
		t.Fatal("dismissed campaign banner button is still clickable on Home")
	}
}

// Saving the annual report poster writes a valid 900x1600 PNG, and creating the annual playlist submits NetEase track IDs.
func TestAnnualReportPosterAndPlaylistExport(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	dir := t.TempDir()
	st := seedAnnualHistory(t, dir)
	evs, err := st.LoadAll()
	if err != nil {
		t.Fatal(err)
	}
	camp := *report.LatestCampaign(loc)
	built := report.Build(camp, evs, loc)

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 42, Nickname: "测试听友"}
	a.reportOpen = true
	a.reportData = &built
	a.reportSlide = a.reportSlideCount() - 1

	postCh := make(chan func(), 4)
	a.post = func(fn func()) { postCh <- fn }

	// Swap save dialog and shell reveal hooks for poster PNG export.
	posterPath := filepath.Join(dir, "annual-poster.png")
	oldSave, oldReveal := saveFileDialog, showItemInFolder
	saveFileDialog = func(mygo.SaveDialogOptions) (string, error) { return posterPath, nil }
	showItemInFolder = func(string) {}
	defer func() {
		saveFileDialog = oldSave
		showItemInFolder = oldReveal
	}()

	// Swap NetEase playlist write hooks.
	oldCreate, oldAdd := createPlaylist, addToPlaylist
	var createdName string
	var addedIDs []int64
	createPlaylist = func(name string) (*netease.Playlist, error) {
		createdName = name
		return &netease.Playlist{ID: 777, Name: name}, nil
	}
	addToPlaylist = func(pid int64, songs ...int64) error {
		if pid != 777 {
			t.Errorf("added to playlist %d, want 777", pid)
		}
		addedIDs = append(addedIDs, songs...)
		return nil
	}
	defer func() {
		createPlaylist = oldCreate
		addToPlaylist = oldAdd
	}()

	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	if err := tt.Click("保存年度海报"); err != nil {
		t.Fatalf("click export poster: %v", err)
	}
	select {
	case fn := <-postCh:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for poster export")
	}

	raw, err := os.ReadFile(posterPath)
	if err != nil {
		t.Fatalf("read exported poster: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode exported PNG: %v", err)
	}
	if img.Bounds().Dx() != 900 || img.Bounds().Dy() != 1600 {
		t.Errorf("poster dimensions = %dx%d, want 900x1600", img.Bounds().Dx(), img.Bounds().Dy())
	}

	tt.Frame()
	if err := tt.Click("生成网易云年度歌单"); err != nil {
		t.Fatalf("click create playlist: %v", err)
	}
	select {
	case fn := <-postCh:
		fn()
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for playlist creation")
	}
	if createdName == "" || len(addedIDs) == 0 {
		t.Fatalf("playlist creation failed: name=%q ids=%v", createdName, addedIDs)
	}
}

// Clearing local listening history through Settings confirmation removes all stored JSONL files and stops recording when toggled off.
func TestSettingsHistoryPrivacyControls(t *testing.T) {
	dir := t.TempDir()
	st := seedAnnualHistory(t, dir)
	stats, err := st.Stats()
	if err != nil || stats.Events == 0 {
		t.Fatalf("expected seeded stats, got %+v err=%v", stats, err)
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.playHistory = st
	a.tracker = history.NewTracker(st, true)
	a.historyStats = stats
	a.historyUsedReady = true
	a.settingsOpen = true

	postCh := make(chan func(), 4)
	a.post = func(fn func()) { postCh <- fn }

	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Scroll(600, 400, 0, 1100)
	tt.Frame()

	// Toggle privacy switch off.
	if err := tt.Click("开关：记录本机听歌历史"); err != nil {
		t.Fatalf("click record-history switch: %v", err)
	}
	tt.Frame()
	if a.settings.RecordHistory || a.tracker.Enabled() {
		t.Fatalf("history recording stayed enabled after toggle: setting=%v tracker=%v", a.settings.RecordHistory, a.tracker.Enabled())
	}

	// Open clear confirmation dialog and confirm deletion.
	if err := tt.Click("清空听歌记录"); err != nil {
		t.Fatalf("click clear history: %v", err)
	}
	tt.Frame()
	if !a.historyClearOpen {
		t.Fatal("clear confirmation dialog did not open")
	}
	if err := tt.Click("确认清空记录"); err != nil {
		t.Fatalf("click confirm clear: %v", err)
	}
	select {
	case fn := <-postCh:
		fn()
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for clearHistory")
	}

	after, err := st.LoadAll()
	if err != nil || len(after) != 0 {
		t.Fatalf("events remaining after clear: len=%d err=%v", len(after), err)
	}
}

// Outside the pre-Spring-Festival campaign window, annual report entry points stay hidden while the sidebar slot activates inside the window.
func TestAnnualReportHiddenOutsideCampaignWindow(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	dir := t.TempDir()
	st := seedAnnualHistory(t, dir)

	a := newTestApp()
	a.settings = defaultSettings()
	a.playHistory = st
	a.tracker = history.NewTracker(st, true)
	a.reportNow = func() time.Time { return time.Date(2026, 12, 16, 10, 0, 0, 0, loc) }

	done := make(chan struct{}, 2)
	a.post = func(fn func()) {
		fn()
		select {
		case done <- struct{}{}:
		default:
		}
	}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	if _, ok := tt.Find("2026 年度听歌报告"); ok {
		t.Fatal("sidebar annual report entry should stay hidden outside the campaign window")
	}
	if _, ok := tt.Find("查看年度报告"); ok {
		t.Fatal("Home annual report banner should stay hidden outside the campaign window")
	}

	// Settings should also not expose the open-report button outside the window.
	a.settingsOpen = true
	tt.Frame()
	tt.Scroll(600, 400, 0, 1100)
	tt.Frame()
	if _, ok := tt.Find("打开年度听歌报告"); ok {
		t.Fatal("Settings annual report button should stay hidden outside the campaign window")
	}
	a.settingsOpen = false

	// Inside the pre-Spring-Festival window, the reserved sidebar slot appears and opens the report.
	a.reportNow = func() time.Time { return time.Date(2027, 1, 25, 12, 0, 0, 0, loc) }
	tt.Frame()
	if err := tt.Click("2026 年度听歌报告"); err != nil {
		t.Fatalf("click active sidebar annual report entry: %v", err)
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for annual report build")
	}
	tt.Frame()
	if !a.reportOpen || a.reportData == nil || a.reportData.Tier != report.TierFull {
		t.Fatalf("expected open TierFull report inside campaign window, got open=%v data=%+v", a.reportOpen, a.reportData)
	}
}

// With NM_FRAMES set, saves visual audit screenshots of the pinned sidebar
// entry (inside the active campaign window) and annual report slides.
func TestAnnualReportVisualAuditFrames(t *testing.T) {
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

	loc := time.FixedZone("CST", 8*3600)
	for _, tc := range []struct {
		name string
		dark bool
	}{
		{"01-sidebar-light", false},
		{"02-sidebar-dark", true},
	} {
		a := editTestApp()
		a.reportNow = func() time.Time { return time.Date(2027, 1, 25, 12, 0, 0, 0, loc) }
		tt := ui.NewTester(a.view, 1200, 800)
		tt.SetDark(tc.dark)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		save(tc.name, tt)
	}

	// Empty report slide + full report slides from seeded local history.
	st := seedAnnualHistory(t, t.TempDir())
	evs, err := st.LoadAll()
	if err != nil {
		t.Fatal(err)
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.reportNow = func() time.Time { return time.Date(2027, 1, 25, 12, 0, 0, 0, loc) }
	camp := *report.LatestCampaign(loc)
	emptyRep := report.Build(camp, nil, loc)
	a.reportOpen = true
	a.reportData = &emptyRep
	a.reportSlide = 1

	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(true)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	save("03-report-empty", tt)

	fullRep := report.Build(camp, evs, loc)
	a.reportData = &fullRep
	for _, sc := range []struct {
		name  string
		slide int
	}{
		{"04-report-overview", 1},
		{"05-report-clock", 4},
		{"06-report-summary", 6},
	} {
		a.reportSlide = sc.slide
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		save(sc.name, tt)
	}
}

// Creating the annual playlist keeps Liked Songs at index 0, and playing a
// local track from the report matches its exact metadata key before falling back
// to title alone.
func TestReportPlaylistOrderAndExactLocalMatch(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 7, Nickname: "Test"}
	a.mine = []netease.Playlist{
		{ID: 1, Name: "我喜欢的音乐", SpecialType: 5},
		{ID: 2, Name: "旧歌单"},
	}
	loc := time.FixedZone("CST", 8*3600)
	camp := *report.LatestCampaign(loc)
	rep := report.Build(camp, []history.Event{{
		StartedAt:  time.Date(2026, 6, 1, 20, 0, 0, 0, loc).UnixMilli(),
		ListenedMs: 180000,
		Source:     history.SourceNetEase,
		TrackKey:   "netease:555",
		TrackID:    555,
		Name:       "Track 555",
	}}, loc)
	a.reportData = &rep

	oldCreate, oldAdd := createPlaylist, addToPlaylist
	createPlaylist = func(name string) (*netease.Playlist, error) {
		return &netease.Playlist{ID: 99, Name: name}, nil
	}
	addToPlaylist = func(pid int64, ids ...int64) error { return nil }
	defer func() {
		createPlaylist = oldCreate
		addToPlaylist = oldAdd
	}()

	done := make(chan struct{}, 1)
	a.post = func(fn func()) { fn(); done <- struct{}{} }
	a.createReportPlaylist()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for createReportPlaylist")
	}
	if len(a.mine) != 3 || a.mine[0].SpecialType != 5 || a.mine[1].ID != 99 {
		t.Fatalf("mine order = %+v, want Liked Songs at 0 and annual playlist 99 at 1", a.mine)
	}

	// Two local songs share the same title "晴天" with different artists/durations.
	a.locals = []netease.Track{
		{ID: -10, Name: "晴天", Artists: []netease.Artist{{Name: "翻唱"}}, Duration: 180000},
		{ID: -20, Name: "晴天", Artists: []netease.Artist{{Name: "周杰伦"}}, Duration: 269000},
	}
	a.playReportTrack(report.TrackRank{
		Source:   history.SourceLocal,
		TrackKey: history.LocalTrackKey("晴天", "周杰伦", 269000),
		Name:     "晴天",
		Artist:   "周杰伦",
	})
	if cur := a.pl.Current(); cur == nil || cur.ID != -20 {
		t.Fatalf("played local track = %+v, want exact match ID -20", cur)
	}
}

