package report

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"netease-music-mygo/internal/history"
)

// Tier classifies how rich the user's local listening dataset is for a campaign,
// so the report UI degrades gracefully for new or light listeners.
type Tier int

const (
	TierEmpty Tier = iota // 0 qualified plays
	TierLite              // 1..9 qualified plays or fewer than 7 active days
	TierFull              // Rich enough for the full multi-slide story
)

// TrackRank summarizes one track's listening stats over the report window.
type TrackRank struct {
	TrackKey   string
	TrackID    int64
	ProgramID  int64
	Source     string
	Name       string
	Artist     string
	Album      string
	Cover      string
	Plays      int
	Duration   time.Duration
	MaxOneDay  int
	MaxDayDate string
}

// ArtistRank summarizes one artist's listening stats over the report window.
type ArtistRank struct {
	Name      string
	Plays     int
	Duration  time.Duration
	TopTrack  string
	Cover     string
}

// AlbumRank summarizes one album's listening stats over the report window.
type AlbumRank struct {
	Name     string
	Artist   string
	Cover    string
	Plays    int
	Duration time.Duration
}

// DayMoment captures a notable single-day or single-play milestone.
type DayMoment struct {
	Date     string // YYYY-MM-DD
	Clock    string // HH:MM
	Track    TrackRank
	Plays    int
	Duration time.Duration
}

// MonthStat summarizes listening activity for one calendar month (1..12).
type MonthStat struct {
	Month    int
	Plays    int
	Duration time.Duration
}

// SourceStat breaks down listening across NetEase, local files, and Bilibili.
type SourceStat struct {
	Source   string
	Label    string
	Plays    int
	Duration time.Duration
	Share    float64 // 0..1 by play count
}

// Persona is the listener's annual music archetype derived locally.
type Persona struct {
	Title   string
	Tagline string
	Tags    []string
}

// Report is the fully aggregated annual listening report computed strictly on
// the user's local machine.
type Report struct {
	Campaign          Campaign
	Tier              Tier
	TotalPlays        int
	TotalDuration     time.Duration
	UniqueTracks      int
	UniqueArtists     int
	ActiveDays        int
	LongestStreakDays int

	FirstPlay        *DayMoment
	BusiestDay       *DayMoment
	AnnualTrack      *TrackRank
	SingleDayRepeat  *DayMoment
	LateNightCount   int
	LatestNightPlay  *DayMoment
	EarliestMorning  *DayMoment

	TopTracks  []TrackRank
	TopArtists []ArtistRank
	TopAlbums  []AlbumRank

	Hourly          [24]int
	PeakHour        int
	PeakPeriodLabel string

	Monthly   [12]MonthStat
	PeakMonth int // 1..12, 0 if none

	Sources []SourceStat
	Persona Persona

	netEaseTopIDs []int64
}

// NetEaseTopTrackIDs returns up to limit unique NetEase song IDs from the
// listener's top tracks (skipping local files, Bilibili items, and podcast
// episodes) for creating an annual NetEase playlist.
func (r *Report) NetEaseTopTrackIDs(limit int) []int64 {
	if r == nil || limit <= 0 {
		return nil
	}
	if len(r.netEaseTopIDs) > 0 {
		n := min(limit, len(r.netEaseTopIDs))
		return append([]int64(nil), r.netEaseTopIDs[:n]...)
	}
	var ids []int64
	seen := map[int64]bool{}
	for _, tr := range r.TopTracks {
		if tr.Source != history.SourceNetEase || tr.TrackID <= 0 || tr.ProgramID > 0 {
			continue
		}
		if seen[tr.TrackID] {
			continue
		}
		seen[tr.TrackID] = true
		ids = append(ids, tr.TrackID)
		if len(ids) >= limit {
			break
		}
	}
	return ids
}

// Build aggregates events within campaign's data window into a deterministic
// Report using loc (defaults to time.Local).
func Build(campaign Campaign, events []history.Event, loc *time.Location) Report {
	if loc == nil {
		loc = time.Local
	}
	rep := Report{
		Campaign: campaign,
	}
	for m := range 12 {
		rep.Monthly[m].Month = m + 1
	}

	// Filter events strictly to the campaign's statistical window and sort chronologically.
	var filtered []history.Event
	fromMs := campaign.DataFrom.UnixMilli()
	toMs := campaign.DataUntil.UnixMilli()
	for _, ev := range events {
		if ev.StartedAt <= 0 || ev.ListenedMs <= 0 || ev.TrackKey == "" {
			continue
		}
		if !campaign.DataFrom.IsZero() && ev.StartedAt < fromMs {
			continue
		}
		if !campaign.DataUntil.IsZero() && ev.StartedAt >= toMs {
			continue
		}
		filtered = append(filtered, ev)
	}
	slices.SortFunc(filtered, func(a, b history.Event) int {
		return cmp.Compare(a.StartedAt, b.StartedAt)
	})

	if len(filtered) == 0 {
		rep.Tier = TierEmpty
		rep.Persona = Persona{
			Title:   "静候回响",
			Tagline: "本机还没有记录到这一年的听歌足迹，从现在开始，每首歌都会被温柔珍藏",
			Tags:    []string{"本机私密存储", "随时启程"},
		}
		return rep
	}

	type trackDayKey struct {
		trackKey string
		day      string
	}
	type dayAgg struct {
		plays int
		dur   time.Duration
	}

	tracks := map[string]*TrackRank{}
	artists := map[string]*ArtistRank{}
	artistTrackPlays := map[string]map[string]int{}
	albums := map[string]*AlbumRank{}
	days := map[string]*dayAgg{}
	trackDays := map[trackDayKey]int{}
	sourceAgg := map[string]*SourceStat{}

	var latestNightRank int = -1 // minutes past 00:00 in [0..299], higher is later
	var earliestMorningRank int = 24 * 60

	for _, ev := range filtered {
		t := time.UnixMilli(ev.StartedAt).In(loc)
		dur := time.Duration(ev.ListenedMs) * time.Millisecond
		dayStr := t.Format("2006-01-02")
		clockStr := t.Format("15:04")

		rep.TotalPlays++
		rep.TotalDuration += dur
		rep.Hourly[t.Hour()]++
		mi := int(t.Month()) - 1
		rep.Monthly[mi].Plays++
		rep.Monthly[mi].Duration += dur

		da := days[dayStr]
		if da == nil {
			da = &dayAgg{}
			days[dayStr] = da
		}
		da.plays++
		da.dur += dur

		tr := tracks[ev.TrackKey]
		if tr == nil {
			tr = &TrackRank{
				TrackKey:  ev.TrackKey,
				TrackID:   ev.TrackID,
				ProgramID: ev.ProgramID,
				Source:    ev.Source,
				Name:      ev.Name,
				Artist:    ev.ArtistText(),
				Album:     ev.Album,
				Cover:     ev.Cover,
			}
			tracks[ev.TrackKey] = tr
		}
		tr.Plays++
		tr.Duration += dur
		if tr.Cover == "" && ev.Cover != "" {
			tr.Cover = ev.Cover
		}
		if tr.Album == "" && ev.Album != "" {
			tr.Album = ev.Album
		}

		tdk := trackDayKey{trackKey: ev.TrackKey, day: dayStr}
		trackDays[tdk]++
		if trackDays[tdk] > tr.MaxOneDay {
			tr.MaxOneDay = trackDays[tdk]
			tr.MaxDayDate = dayStr
		}

		// First play of the year.
		if rep.FirstPlay == nil {
			rep.FirstPlay = &DayMoment{
				Date:  dayStr,
				Clock: clockStr,
				Track: *tr,
			}
		}

		// Late-night listening (00:00 - 04:59 local time).
		if t.Hour() >= 0 && t.Hour() < 5 {
			rep.LateNightCount++
			rank := t.Hour()*60 + t.Minute()
			if rank > latestNightRank {
				latestNightRank = rank
				rep.LatestNightPlay = &DayMoment{
					Date:  dayStr,
					Clock: clockStr,
					Track: *tr,
				}
			}
		}
		// Early morning listening (05:00 - 08:59 local time).
		if t.Hour() >= 5 && t.Hour() < 9 {
			rank := t.Hour()*60 + t.Minute()
			if rank < earliestMorningRank {
				earliestMorningRank = rank
				rep.EarliestMorning = &DayMoment{
					Date:  dayStr,
					Clock: clockStr,
					Track: *tr,
				}
			}
		}

		// Artist aggregation.
		for _, rawArtist := range ev.Artists {
			name := strings.TrimSpace(rawArtist)
			if name == "" {
				continue
			}
			ar := artists[name]
			if ar == nil {
				ar = &ArtistRank{Name: name, Cover: ev.Cover}
				artists[name] = ar
			}
			ar.Plays++
			ar.Duration += dur
			if ar.Cover == "" && ev.Cover != "" {
				ar.Cover = ev.Cover
			}
			m := artistTrackPlays[name]
			if m == nil {
				m = map[string]int{}
				artistTrackPlays[name] = m
			}
			m[ev.Name]++
		}

		// Album aggregation (skip blank album names).
		if albumName := strings.TrimSpace(ev.Album); albumName != "" {
			key := albumName + "|" + ev.ArtistText()
			if ev.AlbumID > 0 {
				key = fmt.Sprintf("id:%d", ev.AlbumID)
			}
			al := albums[key]
			if al == nil {
				al = &AlbumRank{
					Name:   albumName,
					Artist: ev.ArtistText(),
					Cover:  ev.Cover,
				}
				albums[key] = al
			}
			al.Plays++
			al.Duration += dur
			if al.Cover == "" && ev.Cover != "" {
				al.Cover = ev.Cover
			}
		}

		// Source breakdown.
		src := ev.Source
		if src == "" {
			src = history.SourceNetEase
		}
		sa := sourceAgg[src]
		if sa == nil {
			sa = &SourceStat{Source: src, Label: sourceLabel(src)}
			sourceAgg[src] = sa
		}
		sa.Plays++
		sa.Duration += dur
	}

	rep.UniqueTracks = len(tracks)
	rep.UniqueArtists = len(artists)
	rep.ActiveDays = len(days)
	rep.LongestStreakDays = longestStreak(days)

	// Busiest day.
	var busiestDay string
	var busiest *dayAgg
	for d, agg := range days {
		if busiest == nil || agg.plays > busiest.plays || (agg.plays == busiest.plays && agg.dur > busiest.dur) || (agg.plays == busiest.plays && agg.dur == busiest.dur && d < busiestDay) {
			busiestDay = d
			busiest = agg
		}
	}
	if busiest != nil {
		rep.BusiestDay = &DayMoment{Date: busiestDay, Plays: busiest.plays, Duration: busiest.dur}
	}

	// Top tracks (display top 20, while keeping up to 100 eligible NetEase song
	// IDs across the full ranking so local/Bilibili/podcast tracks never starve
	// annual playlist creation).
	allTracks := make([]TrackRank, 0, len(tracks))
	for _, tr := range tracks {
		allTracks = append(allTracks, *tr)
	}
	slices.SortFunc(allTracks, func(a, b TrackRank) int {
		if c := cmp.Compare(b.Plays, a.Plays); c != 0 {
			return c
		}
		if c := cmp.Compare(b.Duration, a.Duration); c != 0 {
			return c
		}
		return cmp.Compare(a.TrackKey, b.TrackKey)
	})
	seenNetEase := make(map[int64]bool, 32)
	for _, tr := range allTracks {
		if tr.Source != history.SourceNetEase || tr.TrackID <= 0 || tr.ProgramID > 0 {
			continue
		}
		if seenNetEase[tr.TrackID] {
			continue
		}
		seenNetEase[tr.TrackID] = true
		rep.netEaseTopIDs = append(rep.netEaseTopIDs, tr.TrackID)
		if len(rep.netEaseTopIDs) >= 100 {
			break
		}
	}
	if len(allTracks) > 20 {
		rep.TopTracks = allTracks[:20]
	} else {
		rep.TopTracks = allTracks
	}
	if len(rep.TopTracks) > 0 {
		top := rep.TopTracks[0]
		rep.AnnualTrack = &top
	}

	// Single-day repeat champion (must be played at least 3 times on one day).
	var repeatBest *TrackRank
	for i := range allTracks {
		tr := &allTracks[i]
		if tr.MaxOneDay < 3 {
			continue
		}
		if repeatBest == nil || tr.MaxOneDay > repeatBest.MaxOneDay || (tr.MaxOneDay == repeatBest.MaxOneDay && tr.Plays > repeatBest.Plays) {
			repeatBest = tr
		}
	}
	if repeatBest != nil {
		rep.SingleDayRepeat = &DayMoment{
			Date:  repeatBest.MaxDayDate,
			Track: *repeatBest,
			Plays: repeatBest.MaxOneDay,
		}
	}

	// Top artists.
	allArtists := make([]ArtistRank, 0, len(artists))
	for name, ar := range artists {
		bestSong, bestCount := "", 0
		for song, cnt := range artistTrackPlays[name] {
			if cnt > bestCount || (cnt == bestCount && song < bestSong) {
				bestSong, bestCount = song, cnt
			}
		}
		ar.TopTrack = bestSong
		allArtists = append(allArtists, *ar)
	}
	slices.SortFunc(allArtists, func(a, b ArtistRank) int {
		if c := cmp.Compare(b.Plays, a.Plays); c != 0 {
			return c
		}
		if c := cmp.Compare(b.Duration, a.Duration); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
	if len(allArtists) > 5 {
		rep.TopArtists = allArtists[:5]
	} else {
		rep.TopArtists = allArtists
	}

	// Top albums.
	allAlbums := make([]AlbumRank, 0, len(albums))
	for _, al := range albums {
		allAlbums = append(allAlbums, *al)
	}
	slices.SortFunc(allAlbums, func(a, b AlbumRank) int {
		if c := cmp.Compare(b.Plays, a.Plays); c != 0 {
			return c
		}
		if c := cmp.Compare(b.Duration, a.Duration); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return cmp.Compare(a.Artist, b.Artist)
	})
	if len(allAlbums) > 5 {
		rep.TopAlbums = allAlbums[:5]
	} else {
		rep.TopAlbums = allAlbums
	}

	// Peak hour & period.
	bestHourCount := -1
	for h, cnt := range rep.Hourly {
		if cnt > bestHourCount {
			bestHourCount = cnt
			rep.PeakHour = h
		}
	}
	rep.PeakPeriodLabel = hourPeriodLabel(rep.PeakHour)

	// Peak month.
	bestMonthCount := 0
	for _, ms := range rep.Monthly {
		if ms.Plays > bestMonthCount {
			bestMonthCount = ms.Plays
			rep.PeakMonth = ms.Month
		}
	}

	// Source breakdown sorted by plays desc.
	for _, sa := range sourceAgg {
		sa.Share = float64(sa.Plays) / float64(rep.TotalPlays)
		rep.Sources = append(rep.Sources, *sa)
	}
	slices.SortFunc(rep.Sources, func(a, b SourceStat) int {
		if c := cmp.Compare(b.Plays, a.Plays); c != 0 {
			return c
		}
		return cmp.Compare(a.Source, b.Source)
	})

	// Tier classification: Full when user has either >= 20 plays or (>= 10 plays and >= 7 active days).
	if rep.TotalPlays >= 20 || (rep.TotalPlays >= 10 && rep.ActiveDays >= 7) {
		rep.Tier = TierFull
	} else {
		rep.Tier = TierLite
	}

	rep.Persona = classifyPersona(&rep)
	return rep
}

func sourceLabel(src string) string {
	switch src {
	case history.SourceLocal:
		return "本地音乐"
	case history.SourceBili:
		return "哔哩哔哩"
	default:
		return "网易云音乐"
	}
}

func hourPeriodLabel(h int) string {
	switch {
	case h < 5:
		return "深夜"
	case h < 9:
		return "清晨"
	case h < 12:
		return "上午"
	case h < 14:
		return "午间"
	case h < 18:
		return "午后"
	case h < 22:
		return "傍晚与夜晚"
	default:
		return "晚间"
	}
}

func longestStreak[T any](days map[string]T) int {
	if len(days) == 0 {
		return 0
	}
	keys := make([]string, 0, len(days))
	for k := range days {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	best, cur := 0, 0
	var prev time.Time
	for _, k := range keys {
		t, err := time.Parse("2006-01-02", k)
		if err != nil {
			continue
		}
		if cur == 0 || t.Sub(prev) == 24*time.Hour {
			cur++
		} else {
			cur = 1
		}
		if cur > best {
			best = cur
		}
		prev = t
	}
	return best
}

func classifyPersona(r *Report) Persona {
	lateRatio := float64(r.LateNightCount) / float64(max(r.TotalPlays, 1))
	topTrackShare := 0.0
	if r.AnnualTrack != nil {
		topTrackShare = float64(r.AnnualTrack.Plays) / float64(max(r.TotalPlays, 1))
	}
	var localShare, biliShare float64
	activeSources := 0
	for _, s := range r.Sources {
		if s.Share >= 0.15 {
			activeSources++
		}
		switch s.Source {
		case history.SourceLocal:
			localShare = s.Share
		case history.SourceBili:
			biliShare = s.Share
		}
	}

	var tags []string
	if r.ActiveDays >= 30 {
		tags = append(tags, fmt.Sprintf("相伴 %d 天", r.ActiveDays))
	}
	if r.LateNightCount >= 10 {
		tags = append(tags, "深夜常客")
	}
	if len(r.Sources) >= 2 {
		tags = append(tags, "多源漫游")
	}
	if r.SingleDayRepeat != nil && r.SingleDayRepeat.Plays >= 5 {
		tags = append(tags, fmt.Sprintf("单日循环 %d 遍", r.SingleDayRepeat.Plays))
	}
	if len(tags) < 2 {
		tags = append(tags, r.PeakPeriodLabel+"听歌派")
	}
	if len(tags) < 3 {
		tags = append(tags, "本机私密珍藏")
	}
	if len(tags) > 3 {
		tags = tags[:3]
	}

	switch {
	case lateRatio >= 0.25 && r.LateNightCount >= 5:
		return Persona{
			Title:   "深夜拾音人",
			Tagline: "当城市归于安静，耳机里的旋律替你点亮了最私密的夜色",
			Tags:    tags,
		}
	case localShare >= 0.50:
		return Persona{
			Title:   "无损本地收藏家",
			Tagline: "比起算法的喧嚣，你更信任硬盘里自己亲手挑选的珍藏",
			Tags:    tags,
		}
	case biliShare >= 0.35:
		return Persona{
			Title:   "跨界声景掘金者",
			Tagline: "从翻唱、Live 到冷门二创，你在 B 站挖出了独一份的宝藏歌单",
			Tags:    tags,
		}
	case activeSources >= 2:
		return Persona{
			Title:   "多维声场漫游者",
			Tagline: "云端、本地与视频原声无缝切换，好听的音乐从不被平台边界限制",
			Tags:    tags,
		}
	case (r.SingleDayRepeat != nil && r.SingleDayRepeat.Plays >= 8) || (topTrackShare >= 0.18 && r.TotalPlays >= 15):
		return Persona{
			Title:   "单曲循环鉴赏家",
			Tagline: "遇到真正击中内心的那一首，听上十遍也依然像初次相遇",
			Tags:    tags,
		}
	case r.UniqueTracks >= 30 && float64(r.UniqueTracks)/float64(max(r.TotalPlays, 1)) >= 0.72:
		return Persona{
			Title:   "曲库探索家",
			Tagline: "总在向未知的旋律出发，这一年你的歌单版图一直在向外延展",
			Tags:    tags,
		}
	case r.ActiveDays >= 120 || r.LongestStreakDays >= 14:
		return Persona{
			Title:   "日日相伴听友",
			Tagline: "音乐早已成为呼吸般的日常，把平淡的日子悄悄镀上了温柔底色",
			Tags:    tags,
		}
	default:
		return Persona{
			Title:   "专注聆听者",
			Tagline: "不追喧闹的榜单，只把时间留给真正想听的那几首歌",
			Tags:    tags,
		}
	}
}

// FormatDurationCN formats a listening duration concisely in Chinese.
func FormatDurationCN(d time.Duration) string {
	totalMin := int(d / time.Minute)
	if totalMin < 1 {
		sec := int(d / time.Second)
		if sec <= 0 {
			return "0 分钟"
		}
		return fmt.Sprintf("%d 秒", sec)
	}
	hours := totalMin / 60
	mins := totalMin % 60
	if hours == 0 {
		return fmt.Sprintf("%d 分钟", mins)
	}
	if mins == 0 {
		return fmt.Sprintf("%d 小时", hours)
	}
	return fmt.Sprintf("%d 小时 %d 分钟", hours, mins)
}
