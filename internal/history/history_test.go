package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Store shards events by year, skips corrupted lines, filters by range, exports, and clears cleanly.
func TestStoreRoundTripAndRecovery(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)

	t2025 := time.Date(2025, 12, 31, 23, 50, 0, 0, time.Local)
	t2026a := time.Date(2026, 3, 15, 14, 0, 0, 0, time.Local)
	t2026b := time.Date(2026, 11, 20, 2, 30, 0, 0, time.Local)

	for _, ev := range []Event{
		{StartedAt: t2025.UnixMilli(), ListenedMs: 120000, Source: SourceNetEase, TrackKey: "netease:1", TrackID: 1, Name: "旧年歌"},
		{StartedAt: t2026a.UnixMilli(), ListenedMs: 210000, Source: SourceLocal, TrackKey: LocalTrackKey("晴天", "周杰伦", 269000), Name: "晴天", Cover: "/Users/secret/cover.jpg"},
		{StartedAt: t2026b.UnixMilli(), ListenedMs: 180000, Source: SourceBili, TrackKey: "bili:BV1xx", Name: "翻唱", Cover: "https://i0.hdslb.com/a.jpg"},
	} {
		if err := st.Append(ev); err != nil {
			t.Fatalf("append: %v", err)
		}
	}

	// Inject a truncated crash line into the 2026 shard to verify crash resilience.
	f, err := os.OpenFile(filepath.Join(dir, "plays-2026.jsonl"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"v":1,"ts":1770000000000,"broken` + "\n")
	f.Close()

	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)
	to := time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local)
	evs, err := st.LoadRange(from, to)
	if err != nil {
		t.Fatalf("load range: %v", err)
	}
	if len(evs) != 2 {
		t.Fatalf("got %d events in 2026, want 2", len(evs))
	}
	if evs[0].Cover != "" {
		t.Errorf("local disk path leaked into cover: %q", evs[0].Cover)
	}
	if evs[1].Cover != "https://i0.hdslb.com/a.jpg" {
		t.Errorf("remote cover was dropped: %q", evs[1].Cover)
	}

	stats, err := st.Stats()
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if stats.Files != 2 || stats.Events != 3 || stats.Bytes == 0 {
		t.Errorf("unexpected stats: %+v", stats)
	}

	exportPath := filepath.Join(dir, "backup.jsonl")
	n, err := st.Export(exportPath)
	if err != nil || n != 3 {
		t.Fatalf("export got (%d, %v), want (3, nil)", n, err)
	}
	if err := st.Clear(); err != nil {
		t.Fatalf("clear: %v", err)
	}
	after, err := st.LoadAll()
	if err != nil || len(after) != 0 {
		t.Fatalf("after clear got (%d, %v), want (0, nil)", len(after), err)
	}
}

// Tracker ignores quick skips, paused idle time, sleep gaps, and scrub jumps, while counting real listening and single-track loops.
func TestTrackerRules(t *testing.T) {
	now := time.Date(2026, 6, 1, 20, 0, 0, 0, time.Local)
	var written []Event
	tr := NewTracker(nil, true)
	tr.SetNow(func() time.Time { return now })
	tr.SetOnWrite(func(ev Event) { written = append(written, ev) })

	songA := Snapshot{
		HasTrack: true, Playing: true, Duration: 240 * time.Second,
		Source: SourceNetEase, TrackKey: "netease:101", TrackID: 101,
		Name: "Song A", Artists: []string{"Artist A"},
	}

	// 1. Quick skip after 12s does not record.
	tr.Update(songA)
	for range 6 {
		now = now.Add(2 * time.Second)
		songA.Position += 2 * time.Second
		tr.Update(songA)
	}
	tr.Flush()
	if len(written) != 0 {
		t.Fatalf("quick skip recorded %d events, want 0", len(written))
	}

	// 2. Scrubbing to 220s without playing 30s does not record.
	songA.Position = 0
	tr.Update(songA)
	now = now.Add(4 * time.Second)
	songA.Position = 220 * time.Second
	tr.Update(songA)
	tr.Flush()
	if len(written) != 0 {
		t.Fatalf("scrub jump recorded %d events, want 0", len(written))
	}

	// 3. Play 34s, pause for 2 hours, simulate 10-minute OS sleep jump: only ~34s counts.
	songA.Position = 0
	tr.Update(songA)
	for range 17 {
		now = now.Add(2 * time.Second)
		songA.Position += 2 * time.Second
		tr.Update(songA)
	}
	songA.Playing = false
	tr.Update(songA)
	now = now.Add(2 * time.Hour)
	songA.Playing = true
	tr.Update(songA)
	now = now.Add(10 * time.Minute) // exceeds MaxTickGap -> ignored
	songA.Position += 2 * time.Second
	tr.Update(songA)
	tr.Flush()
	if len(written) != 1 {
		t.Fatalf("got %d events, want 1", len(written))
	}
	if got := time.Duration(written[0].ListenedMs) * time.Millisecond; got != 34*time.Second {
		t.Errorf("listened duration = %v, want 34s", got)
	}

	// 4. Single-track repeat wrapping back to 0s emits a separate event for each loop.
	written = nil
	songB := Snapshot{
		HasTrack: true, Playing: true, Duration: 40 * time.Second,
		Source: SourceLocal, TrackKey: LocalTrackKey("Interlude", "Band", 40000),
		Name: "Interlude", Artists: []string{"Band"},
	}
	tr.Update(songB)
	for range 18 { // 36s (>= 50% of 40s, >= 85% position)
		now = now.Add(2 * time.Second)
		songB.Position += 2 * time.Second
		tr.Update(songB)
	}
	// Wrap back to start of same track.
	now = now.Add(2 * time.Second)
	songB.Position = 1 * time.Second
	tr.Update(songB)
	if len(written) != 1 || !written[0].Completed {
		t.Fatalf("first loop got %+v, want 1 completed event", written)
	}
	for range 12 { // 24s (>= 20s half of 40s short track)
		now = now.Add(2 * time.Second)
		songB.Position += 2 * time.Second
		tr.Update(songB)
	}
	tr.Flush()
	if len(written) != 2 {
		t.Fatalf("second loop got %d events, want 2", len(written))
	}

	// 5. Disabled tracker writes nothing.
	written = nil
	tr.SetEnabled(false)
	songA.Position = 0
	songA.Playing = true
	tr.Update(songA)
	for range 20 {
		now = now.Add(2 * time.Second)
		songA.Position += 2 * time.Second
		tr.Update(songA)
	}
	tr.Flush()
	if len(written) != 0 {
		t.Fatalf("disabled tracker wrote %d events, want 0", len(written))
	}
}

// A cued paused track records its start time when playback actually begins,
// short tracks and post-end replays split into separate events, clearing
// via Reset drops the active pass, and stopping counts the final tick.
func TestTrackerCuedTimestampReplayAndReset(t *testing.T) {
	base := time.Date(2026, 7, 1, 10, 0, 0, 0, time.Local)
	now := base
	var written []Event
	tr := NewTracker(nil, true)
	tr.SetNow(func() time.Time { return now })
	tr.SetOnWrite(func(ev Event) { written = append(written, ev) })

	// 1. Track restored paused at 10:00, started playing at 15:00 -> StartedAt must be 15:00.
	cued := Snapshot{
		HasTrack: true, Playing: false, Duration: 180 * time.Second,
		Source: SourceNetEase, TrackKey: "netease:501", TrackID: 501, Name: "Cued",
	}
	tr.Update(cued)
	now = base.Add(5 * time.Hour)
	playStart := now
	cued.Playing = true
	tr.Update(cued)
	for range 14 { // 28s
		now = now.Add(2 * time.Second)
		cued.Position += 2 * time.Second
		tr.Update(cued)
	}
	// Final 2s tick arrives as track is unloaded (!HasTrack) -> reaches 30s and flushes.
	now = now.Add(2 * time.Second)
	tr.Update(Snapshot{})
	if len(written) != 1 {
		t.Fatalf("cued play wrote %d events, want 1", len(written))
	}
	if written[0].StartedAt != playStart.UnixMilli() {
		t.Fatalf("StartedAt = %d, want %d (actual play start)", written[0].StartedAt, playStart.UnixMilli())
	}

	// 2. Short 16s track (< 20s) looping on RepeatOne splits into two plays.
	written = nil
	short := Snapshot{
		HasTrack: true, Playing: true, Duration: 16 * time.Second,
		Source: SourceLocal, TrackKey: "local:short||16", Name: "Short",
	}
	tr.Update(short)
	for range 7 { // 14s (>= 10s threshold)
		now = now.Add(2 * time.Second)
		short.Position += 2 * time.Second
		tr.Update(short)
	}
	now = now.Add(2 * time.Second)
	short.Position = 1 * time.Second
	tr.Update(short)
	if len(written) != 1 {
		t.Fatalf("short track wrap wrote %d events, want 1", len(written))
	}
	for range 6 { // 12s
		now = now.Add(2 * time.Second)
		short.Position += 2 * time.Second
		tr.Update(short)
	}
	tr.Flush()
	if len(written) != 2 {
		t.Fatalf("short track second pass wrote %d total events, want 2", len(written))
	}

	// 3. Track reaching natural end (!Playing at Position >= Duration) flushes so
	// replaying it later counts as a second distinct play.
	written = nil
	solo := Snapshot{
		HasTrack: true, Playing: true, Duration: 40 * time.Second,
		Source: SourceNetEase, TrackKey: "netease:502", TrackID: 502, Name: "Solo",
	}
	tr.Update(solo)
	for range 19 { // 38s
		now = now.Add(2 * time.Second)
		solo.Position += 2 * time.Second
		tr.Update(solo)
	}
	now = now.Add(2 * time.Second)
	solo.Position = 40 * time.Second
	solo.Playing = false
	tr.Update(solo)
	if len(written) != 1 {
		t.Fatalf("natural end wrote %d events, want 1", len(written))
	}
	// Replay from 0 after ending.
	now = now.Add(10 * time.Second)
	solo.Position = 0
	solo.Playing = true
	tr.Update(solo)
	for range 12 { // 24s (>= 20s threshold for 40s track)
		now = now.Add(2 * time.Second)
		solo.Position += 2 * time.Second
		tr.Update(solo)
	}
	tr.Flush()
	if len(written) != 2 {
		t.Fatalf("post-end replay wrote %d total events, want 2", len(written))
	}

	// 4. Reset drops a qualified in-progress pass so Flush writes nothing.
	written = nil
	solo.Position = 0
	solo.Playing = true
	tr.Update(solo)
	for range 15 {
		now = now.Add(2 * time.Second)
		solo.Position += 2 * time.Second
		tr.Update(solo)
	}
	tr.Reset()
	tr.Flush()
	if len(written) != 0 {
		t.Fatalf("Reset still wrote %d events on Flush, want 0", len(written))
	}
}

