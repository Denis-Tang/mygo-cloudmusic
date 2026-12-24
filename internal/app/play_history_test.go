package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/history"
	"netease-music-mygo/internal/netease"
)

// Toggling the privacy switch off in Settings immediately stops recording, and confirming Clear deletes all local JSONL files.
func TestSettingsPlayHistoryPrivacyControls(t *testing.T) {
	dir := t.TempDir()
	st := history.NewStore(dir)
	ts := time.Date(2026, 12, 15, 20, 0, 0, 0, time.Local).UnixMilli()
	if err := st.Append(history.Event{
		StartedAt:  ts,
		ListenedMs: 180000,
		Source:     history.SourceNetEase,
		TrackKey:   "netease:101",
		TrackID:    101,
		Name:       "晴天",
		Artists:    []string{"周杰伦"},
		ArtistIDs:  []int64{6452},
	}); err != nil {
		t.Fatalf("seed event: %v", err)
	}
	stats, err := st.Stats()
	if err != nil || stats.Events != 1 {
		t.Fatalf("expected 1 seeded event, got %+v err=%v", stats, err)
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

	// Turn off local listening history recording.
	if err := tt.Click("开关：记录本机听歌历史"); err != nil {
		t.Fatalf("click record-history switch: %v", err)
	}
	tt.Frame()
	if a.settings.RecordHistory || a.tracker.Enabled() {
		t.Fatalf("recording stayed enabled after opt-out: setting=%v tracker=%v", a.settings.RecordHistory, a.tracker.Enabled())
	}

	// Verify export writes a valid backup JSONL file before clearing.
	exportPath := filepath.Join(dir, "exported.jsonl")
	oldSave, oldReveal := saveFileDialog, showItemInFolder
	saveFileDialog = func(mygo.SaveDialogOptions) (string, error) { return exportPath, nil }
	showItemInFolder = func(string) {}
	defer func() {
		saveFileDialog = oldSave
		showItemInFolder = oldReveal
	}()

	if err := tt.Click("导出听歌记录"); err != nil {
		t.Fatalf("click export history: %v", err)
	}
	select {
	case fn := <-postCh:
		fn()
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for exportHistory")
	}
	if b, err := os.ReadFile(exportPath); err != nil || len(b) == 0 {
		t.Fatalf("exported backup missing or empty: len=%d err=%v", len(b), err)
	}

	// Open clear confirmation dialog and confirm deletion.
	tt.Frame()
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

// A cued or buffering track that is not ready does not count as actively playing in historySnapshot, and ArtistIDs are preserved.
func TestHistorySnapshotBufferingGuardAndArtistIDs(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{
		ID:       888,
		Name:     "夜曲",
		Artists:  []netease.Artist{{ID: 6452, Name: "周杰伦"}},
		Album:    netease.Album{ID: 123, Name: "十一月的萧邦", PicURL: "https://example.com/cover.jpg"},
		Duration: 226000,
	}
	a.pl.Cue([]netease.Track{tr})

	snap := a.historySnapshot()
	if !snap.HasTrack {
		t.Fatal("expected snapshot to carry cued track metadata")
	}
	if snap.Playing {
		t.Error("cued/unready track reported Playing=true, should stay false until audio output is ready")
	}
	if len(snap.ArtistIDs) != 1 || snap.ArtistIDs[0] != 6452 {
		t.Errorf("ArtistIDs = %v, want [6452]", snap.ArtistIDs)
	}
	if snap.Source != history.SourceNetEase || snap.TrackKey != "netease:888" {
		t.Errorf("unexpected source/key: %q / %q", snap.Source, snap.TrackKey)
	}
}

// Bilibili slices and multi-part pages produce distinct TrackKeys instead of
// colliding on one BV ID, and clearHistory resets any active qualified pass.
func TestClassifyTrackBiliSlicesAndClearResetsTracker(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	st := history.NewStore(t.TempDir())
	a.playHistory = st
	a.tracker = history.NewTracker(st, true)
	now := time.Date(2026, 8, 1, 12, 0, 0, 0, time.Local)
	a.tracker.SetNow(func() time.Time { return now })

	page1ID := -int64(biliBase) - 10
	page2ID := -int64(biliBase) - 11
	slice1ID := -int64(biliSliceBase) - 1
	slice2ID := -int64(biliSliceBase) - 2
	a.biliVideos = map[int64]bilibili.Video{
		page1ID:  {Bvid: "BV1multi", CID: 1001},
		page2ID:  {Bvid: "BV1multi", CID: 1002},
		slice1ID: {Bvid: "BV1live", CID: 2001},
		slice2ID: {Bvid: "BV1live", CID: 2001},
	}

	_, kPage1, _, _, _, _ := a.classifyTrack(&netease.Track{ID: page1ID, Name: "P1"})
	_, kPage2, _, _, _, _ := a.classifyTrack(&netease.Track{ID: page2ID, Name: "P2"})
	_, kSlice1, _, _, _, _ := a.classifyTrack(&netease.Track{ID: slice1ID, Name: "S1"})
	_, kSlice2, _, _, _, _ := a.classifyTrack(&netease.Track{ID: slice2ID, Name: "S2"})

	if kPage1 == kPage2 {
		t.Fatalf("multi-part Bilibili pages collided on TrackKey %q", kPage1)
	}
	if kSlice1 == kSlice2 {
		t.Fatalf("Bilibili slices from the same video collided on TrackKey %q", kSlice1)
	}

	// Build a qualified in-progress listen, then clearHistory(); flushing must
	// not resurrect the pre-clear listen back to disk.
	snap := history.Snapshot{
		HasTrack: true, Playing: true, Duration: 180 * time.Second,
		Source: history.SourceNetEase, TrackKey: "netease:42", TrackID: 42, Name: "Active",
	}
	a.tracker.Update(snap)
	for range 16 {
		now = now.Add(2 * time.Second)
		snap.Position += 2 * time.Second
		a.tracker.Update(snap)
	}
	done := make(chan struct{}, 1)
	a.post = func(fn func()) {
		fn()
		select {
		case done <- struct{}{}:
		default:
		}
	}
	a.clearHistory()
	<-done
	a.tracker.Flush()
	evs, err := st.LoadAll()
	if err != nil || len(evs) != 0 {
		t.Fatalf("pre-clear in-progress pass leaked after clearHistory: len=%d err=%v", len(evs), err)
	}
}
