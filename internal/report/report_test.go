package report

import (
	"fmt"
	"testing"
	"time"

	"netease-music-mygo/internal/history"
)

// ActiveCampaign matches the bundled pre-Spring-Festival window and respects force preview mode.
func TestActiveCampaignWindow(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	before := time.Date(2027, 1, 10, 12, 0, 0, 0, loc)
	during := time.Date(2027, 1, 25, 18, 0, 0, 0, loc)
	after := time.Date(2027, 3, 1, 0, 0, 0, 0, loc)

	if c := ActiveCampaign(before, false, loc); c != nil {
		t.Errorf("before window got campaign %q, want nil", c.ID)
	}
	if c := ActiveCampaign(during, false, loc); c == nil || c.ID != "annual-2026" {
		t.Errorf("during window got %+v, want annual-2026", c)
	}
	if c := ActiveCampaign(after, false, loc); c != nil {
		t.Errorf("after window got campaign %q, want nil", c.ID)
	}
	if c := ActiveCampaign(before, true, loc); c == nil || c.ID != "annual-2026" {
		t.Errorf("force preview got %+v, want annual-2026", c)
	}
}

// Build handles empty, lite, and full datasets with accurate streaks, late-night ordering, source shares, and playlist candidates.
func TestBuildReportMetrics(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	camp := *LatestCampaign(loc)

	empty := Build(camp, nil, loc)
	if empty.Tier != TierEmpty || empty.TotalPlays != 0 {
		t.Fatalf("empty dataset got tier=%v plays=%d", empty.Tier, empty.TotalPlays)
	}

	var evs []history.Event
	// Out-of-range 2025 event must be excluded from 2026 report.
	evs = append(evs, history.Event{
		StartedAt:  time.Date(2025, 12, 31, 23, 59, 0, 0, loc).UnixMilli(),
		ListenedMs: 180000,
		Source:     history.SourceNetEase,
		TrackKey:   "netease:999",
		TrackID:    999,
		Name:       "2025 Song",
	})

	// 4 consecutive days in May + single-day repeat of 5 plays on May 2 + multi-source plays.
	for d := 1; d <= 4; d++ {
		evs = append(evs, history.Event{
			StartedAt:  time.Date(2026, 5, d, 21, 0, 0, 0, loc).UnixMilli(),
			ListenedMs: 200000,
			Source:     history.SourceNetEase,
			TrackKey:   "netease:100",
			TrackID:    100,
			Name:       "晴天",
			Artists:    []string{"周杰伦"},
			Album:      "叶惠美",
			Cover:      "https://example.com/100.jpg",
		})
	}
	// 4 extra plays on May 2 -> 5 total on 2026-05-02.
	for i := range 4 {
		evs = append(evs, history.Event{
			StartedAt:  time.Date(2026, 5, 2, 22, i*5, 0, 0, loc).UnixMilli(),
			ListenedMs: 200000,
			Source:     history.SourceNetEase,
			TrackKey:   "netease:100",
			TrackID:    100,
			Name:       "晴天",
			Artists:    []string{"周杰伦"},
			Album:      "叶惠美",
		})
	}
	// Late-night plays: 03:42 must win over 01:15 as the latest after-midnight play.
	evs = append(evs,
		history.Event{
			StartedAt:  time.Date(2026, 7, 10, 1, 15, 0, 0, loc).UnixMilli(),
			ListenedMs: 180000,
			Source:     history.SourceLocal,
			TrackKey:   history.LocalTrackKey("夜曲", "周杰伦", 226000),
			Name:       "夜曲",
			Artists:    []string{"周杰伦"},
			Album:      "十一月的萧邦",
		},
		history.Event{
			StartedAt:  time.Date(2026, 8, 18, 3, 42, 0, 0, loc).UnixMilli(),
			ListenedMs: 190000,
			Source:     history.SourceBili,
			TrackKey:   "bili:BV1test",
			Name:       "凌晨翻唱",
			Artists:    []string{"翻唱UP"},
		},
	)
	// Add 12 more distinct NetEase plays across July-September to reach TierFull.
	for i := range 12 {
		evs = append(evs, history.Event{
			StartedAt:  time.Date(2026, 9, 1+i, 15, 0, 0, 0, loc).UnixMilli(),
			ListenedMs: 150000,
			Source:     history.SourceNetEase,
			TrackKey:   fmt.Sprintf("netease:%d", 200+i),
			TrackID:    int64(200 + i),
			Name:       fmt.Sprintf("Track %d", i),
			Artists:    []string{"林俊杰"},
		})
	}

	rep := Build(camp, evs, loc)
	if rep.Tier != TierFull {
		t.Fatalf("tier = %v, want TierFull", rep.Tier)
	}
	if rep.TotalPlays != 22 {
		t.Errorf("total plays = %d, want 22", rep.TotalPlays)
	}
	if rep.LongestStreakDays != 12 {
		t.Errorf("longest streak = %d, want 12", rep.LongestStreakDays)
	}
	if rep.AnnualTrack == nil || rep.AnnualTrack.Name != "晴天" || rep.AnnualTrack.Plays != 8 {
		t.Errorf("unexpected annual track: %+v", rep.AnnualTrack)
	}
	if rep.SingleDayRepeat == nil || rep.SingleDayRepeat.Date != "2026-05-02" || rep.SingleDayRepeat.Plays != 5 {
		t.Errorf("unexpected single-day repeat: %+v", rep.SingleDayRepeat)
	}
	if rep.LatestNightPlay == nil || rep.LatestNightPlay.Clock != "03:42" || rep.LatestNightPlay.Track.Name != "凌晨翻唱" {
		t.Errorf("unexpected latest night play: %+v", rep.LatestNightPlay)
	}
	if len(rep.Sources) != 3 {
		t.Errorf("sources = %d, want 3", len(rep.Sources))
	}
	ids := rep.NetEaseTopTrackIDs(5)
	if len(ids) != 5 || ids[0] != 100 {
		t.Errorf("NetEaseTopTrackIDs = %v, want 5 IDs starting with 100", ids)
	}
}

// BenchmarkBuild20k ensures a full heavy year (20,000 plays) aggregates quickly off-thread.
func BenchmarkBuild20k(b *testing.B) {
	loc := time.FixedZone("CST", 8*3600)
	camp := *LatestCampaign(loc)
	evs := make([]history.Event, 20000)
	base := time.Date(2026, 1, 1, 8, 0, 0, 0, loc)
	for i := range evs {
		evs[i] = history.Event{
			StartedAt:  base.Add(time.Duration(i) * 25 * time.Minute).UnixMilli(),
			ListenedMs: 210000,
			Source:     history.SourceNetEase,
			TrackKey:   fmt.Sprintf("netease:%d", i%500+1),
			TrackID:    int64(i%500 + 1),
			Name:       fmt.Sprintf("Song %d", i%500+1),
			Artists:    []string{fmt.Sprintf("Artist %d", i%80+1)},
			Album:      fmt.Sprintf("Album %d", i%120+1),
		}
	}
	b.ResetTimer()
	for range b.N {
		_ = Build(camp, evs, loc)
	}
}

// NetEaseTopTrackIDs scans beyond TopTracks[:20] so local/Bilibili/podcast heavy
// listeners still get their NetEase annual playlist, and albums with the same
// AlbumID aggregate together even when track artists differ.
func TestNetEaseTopTrackIDsBeyondTop20AndAlbumID(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	camp := *LatestCampaign(loc)
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, loc)
	var evs []history.Event

	// 25 local tracks with 5 plays each fill all of TopTracks[:20].
	for i := range 25 {
		for p := range 5 {
			evs = append(evs, history.Event{
				StartedAt:  base.Add(time.Duration(i*10+p) * time.Minute).UnixMilli(),
				ListenedMs: 180000,
				Source:     history.SourceLocal,
				TrackKey:   fmt.Sprintf("local:song%02d||180", i),
				Name:       fmt.Sprintf("Local %d", i),
				Artists:    []string{"Local Artist"},
			})
		}
	}
	// 5 NetEase tracks with 2 plays each sit at ranks 26..30, sharing AlbumID 777
	// with different featuring artists.
	for i := range 5 {
		for p := range 2 {
			evs = append(evs, history.Event{
				StartedAt:  base.Add(time.Duration(500+i*10+p) * time.Minute).UnixMilli(),
				ListenedMs: 200000,
				Source:     history.SourceNetEase,
				TrackKey:   fmt.Sprintf("netease:%d", 1000+i),
				TrackID:    int64(1000 + i),
				Name:       fmt.Sprintf("Cloud %d", i),
				Artists:    []string{fmt.Sprintf("Singer %d", i)},
				Album:      "Shared Compilation",
				AlbumID:    777,
			})
		}
	}

	rep := Build(camp, evs, loc)
	ids := rep.NetEaseTopTrackIDs(5)
	if len(ids) != 5 {
		t.Fatalf("NetEaseTopTrackIDs(5) = %v, want 5 IDs beyond TopTracks[:20]", ids)
	}
	if len(rep.TopAlbums) != 1 || rep.TopAlbums[0].Name != "Shared Compilation" || rep.TopAlbums[0].Plays != 10 {
		t.Fatalf("TopAlbums = %+v, want 1 merged album with 10 plays", rep.TopAlbums)
	}
}

