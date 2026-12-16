// Package report aggregates local playback history into a year-end listening
// report and defines the built-in pre-Spring-Festival annual campaigns shipped
// with app releases.
package report

import "time"

// Campaign describes an annual report release shipped inside the client.
// Each year's pre-Spring-Festival app update adds or updates an entry in
// BuiltInCampaigns, so no external hosting or cloud upload is required.
type Campaign struct {
	ID          string
	Year        int
	Title       string
	Subtitle    string
	Badge       string
	ActiveFrom  time.Time // Inclusive start of the in-app campaign banner window
	ActiveUntil time.Time // Inclusive end of the in-app campaign banner window
	DataFrom    time.Time // Inclusive start of the listening data window
	DataUntil   time.Time // Exclusive end of the listening data window
}

// Active reports whether c is open for display at now.
func (c Campaign) Active(now time.Time) bool {
	return !now.Before(c.ActiveFrom) && !now.After(c.ActiveUntil)
}

// BuiltInCampaigns returns the annual report campaigns bundled with this
// version of the app, evaluated in loc (defaults to time.Local).
//
// Updating for a new year's pre-Spring-Festival release only requires adding
// the new year's entry here before cutting the release.
func BuiltInCampaigns(loc *time.Location) []Campaign {
	if loc == nil {
		loc = time.Local
	}
	return []Campaign{
		{
			ID:       "annual-2026",
			Year:     2026,
			Title:    "2026 年度听歌报告",
			Subtitle: "岁末回响 · 全部来自你本机的这一年声音记忆",
			Badge:    "新春限定",
			// 2027 年春节为 2027-02-06（农历丁未年正月初一），活动窗口覆盖节前三周至元宵节后。
			ActiveFrom:  time.Date(2027, 1, 16, 0, 0, 0, 0, loc),
			ActiveUntil: time.Date(2027, 2, 22, 23, 59, 59, 0, loc),
			DataFrom:    time.Date(2026, 1, 1, 0, 0, 0, 0, loc),
			DataUntil:   time.Date(2027, 1, 1, 0, 0, 0, 0, loc),
		},
	}
}

// ActiveCampaign returns the campaign active at now, or nil if outside every
// bundled campaign window. When force is true (for local QA/preview), the
// latest bundled campaign is returned regardless of date.
func ActiveCampaign(now time.Time, force bool, loc *time.Location) *Campaign {
	all := BuiltInCampaigns(loc)
	for i := len(all) - 1; i >= 0; i-- {
		if all[i].Active(now) {
			c := all[i]
			return &c
		}
	}
	if force && len(all) > 0 {
		c := all[len(all)-1]
		return &c
	}
	return nil
}

// LatestCampaign returns the newest bundled campaign, even outside its active
// window (used for showing status in Settings).
func LatestCampaign(loc *time.Location) *Campaign {
	all := BuiltInCampaigns(loc)
	if len(all) == 0 {
		return nil
	}
	c := all[len(all)-1]
	return &c
}
