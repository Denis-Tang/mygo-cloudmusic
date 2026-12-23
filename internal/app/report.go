package app

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/history"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/report"
)

// Built-in annual listening report lifecycle: campaign activation (pre-Spring
// Festival releases), off-thread local aggregation, slide navigation, BGM
// preview playback, poster PNG export, and one-click NetEase annual playlist
// creation.

// reportTime returns the time used to evaluate built-in campaigns. In QA or
// local preview, MYGO_REPORT_NOW (YYYY-MM-DD or RFC3339) overrides the clock.
func (a *app) reportTime() time.Time {
	if a.reportNow != nil {
		return a.reportNow()
	}
	if raw := strings.TrimSpace(os.Getenv("MYGO_REPORT_NOW")); raw != "" {
		if t, err := time.Parse(time.RFC3339, raw); err == nil {
			return t
		}
		if t, err := time.ParseInLocation("2006-01-02", raw, time.Local); err == nil {
			return t.Add(12 * time.Hour)
		}
	}
	return time.Now()
}

func reportForceEnabled() bool {
	v := strings.TrimSpace(os.Getenv("MYGO_REPORT_FORCE"))
	return v != "" && v != "0" && strings.ToLower(v) != "false"
}

// activeCampaign returns the built-in pre-Spring-Festival annual campaign when
// inside its active window (or forced for local QA preview).
func (a *app) activeCampaign() *report.Campaign {
	now := a.reportTime()
	return report.ActiveCampaign(now, reportForceEnabled(), now.Location())
}

// showCampaignBanner reports whether the restrained promotional card should
// show on Home and Sidebar (active campaign and not dismissed by the user).
func (a *app) showCampaignBanner() (*report.Campaign, bool) {
	c := a.activeCampaign()
	if c == nil {
		return nil, false
	}
	if slices.Contains(a.settings.DismissedCampaigns, c.ID) {
		return c, false
	}
	return c, true
}

// dismissCampaign hides the promotional card for campaign id while keeping the
// report accessible from Settings during the active window.
func (a *app) dismissCampaign(id string) {
	if id == "" || slices.Contains(a.settings.DismissedCampaigns, id) {
		return
	}
	a.settings.DismissedCampaigns = append(a.settings.DismissedCampaigns, id)
	a.settings.save()
	a.redraw()
}

// openAnnualReport opens the full-screen native annual report overlay and
// computes the report strictly from local JSONL history off the UI thread.
func (a *app) openAnnualReport() {
	camp := a.activeCampaign()
	if camp == nil {
		camp = report.LatestCampaign(a.reportTime().Location())
	}
	if camp == nil {
		return
	}
	// Flush any completed/paused qualified play so the report includes what the
	// listener just listened to, without splitting an actively playing song
	// (whose 2s heartbeat would otherwise restart a second pass for the same play).
	if !a.activelyPlaying() {
		a.flushHistory()
	}
	a.settingsOpen = false
	a.appearanceOpen = false
	a.nowPlaying = false
	a.reportOpen = true
	a.reportSlide = 0
	a.reportErr = ""
	a.reportLoading = true
	a.reportGen++
	gen := a.reportGen

	st := a.playHistory
	c := *camp
	loc := a.reportTime().Location()
	go func() {
		var evs []history.Event
		var err error
		if st != nil {
			evs, err = st.LoadRange(c.DataFrom, c.DataUntil)
		}
		if err != nil {
			a.post(func() {
				if a.reportGen != gen {
					return
				}
				a.reportLoading = false
				a.reportErr = "读取本机听歌记录失败"
			})
			return
		}
		built := report.Build(c, evs, loc)
		a.post(func() {
			if a.reportGen != gen {
				return
			}
			a.reportLoading = false
			a.reportData = &built
			a.reportSlide = 0
			a.reportBgSlide = -1
		})
	}()
	a.redraw()
}

func (a *app) closeAnnualReport() {
	a.reportGen++
	a.reportLoading = false
	a.reportOpen = false
	a.redraw()
}

func (a *app) reportSlideCount() int {
	if a.reportData == nil {
		return 1
	}
	switch a.reportData.Tier {
	case report.TierEmpty:
		return 2
	case report.TierLite:
		return 4
	default:
		return 7
	}
}

func (a *app) reportNext() {
	n := a.reportSlideCount()
	if a.reportSlide < n-1 {
		a.reportSlide++
		a.redraw()
	}
}

func (a *app) reportPrev() {
	if a.reportSlide > 0 {
		a.reportSlide--
		a.redraw()
	}
}

// playReportTrack previews a track from the annual report in the player when
// it is a playable NetEase track or a loaded local file.
func (a *app) playReportTrack(tr report.TrackRank) {
	switch tr.Source {
	case history.SourceNetEase:
		if tr.TrackID <= 0 {
			return
		}
		var artists []netease.Artist
		if tr.Artist != "" {
			for _, name := range strings.Split(tr.Artist, ",") {
				if n := strings.TrimSpace(name); n != "" {
					artists = append(artists, netease.Artist{Name: n})
				}
			}
		}
		track := netease.Track{
			ID:        tr.TrackID,
			ProgramID: tr.ProgramID,
			Name:      tr.Name,
			Artists:   artists,
			Album:     netease.Album{Name: tr.Album, PicURL: tr.Cover},
			Privilege: &netease.Privilege{ID: tr.TrackID, Pl: 320000},
		}
		a.pl.PlayQueue([]netease.Track{track}, 0)
		a.toast = "正在播放《" + tr.Name + "》"
	case history.SourceLocal:
		// First pass: exact metadata key match so same-titled songs don't collide.
		for i := range a.locals {
			cand := a.locals[i]
			if history.LocalTrackKey(cand.Name, cand.ArtistNames(), cand.Duration) == tr.TrackKey {
				a.pl.PlayQueue([]netease.Track{cand}, 0)
				a.toast = "正在播放本地歌曲《" + cand.Name + "》"
				return
			}
		}
		// Second pass: fall back to title match if tags/duration were edited later.
		for i := range a.locals {
			cand := a.locals[i]
			if cand.Name == tr.Name {
				a.pl.PlayQueue([]netease.Track{cand}, 0)
				a.toast = "正在播放本地歌曲《" + cand.Name + "》"
				return
			}
		}
		a.toast = "未在当前本地曲库中找到这首歌"
	default:
		a.toast = "请在哔哩哔哩页面重新打开该曲目"
	}
}

// createReportPlaylist creates a NetEase playlist containing the user's top
// NetEase songs from the annual report.
func (a *app) createReportPlaylist() {
	if a.reportData == nil || a.reportSavingPL {
		return
	}
	if a.profile == nil {
		a.toast = "请先登录网易云音乐账号后再生成歌单"
		return
	}
	ids := a.reportData.NetEaseTopTrackIDs(20)
	if len(ids) == 0 {
		a.toast = "本年度记录中暂无可加入网易云歌单的曲目"
		return
	}
	name := fmt.Sprintf("MyGo %d 年度听歌 Top %d", a.reportData.Campaign.Year, len(ids))
	a.reportSavingPL = true
	go func() {
		pl, err := createPlaylist(name)
		if err != nil {
			a.post(func() {
				a.reportSavingPL = false
				a.toast = writeFailed(err, "创建年度歌单失败")
			})
			return
		}
		if err := addToPlaylist(pl.ID, ids...); err != nil {
			a.post(func() {
				a.reportSavingPL = false
				a.insertMinePlaylist(*pl)
				a.toast = writeFailed(err, "歌单已创建，但添加歌曲失败")
			})
			return
		}
		a.post(func() {
			a.reportSavingPL = false
			a.insertMinePlaylist(*pl)
			a.toast = fmt.Sprintf("已创建网易云歌单《%s》", pl.Name)
		})
	}()
}

// renderReportPosterPNG renders a vertical 900x1600 commemorative annual
// summary poster off-screen using MyGo's native renderer and encodes it as PNG.
func (a *app) renderReportPosterPNG(rep *report.Report) ([]byte, error) {
	img := a.renderReportPosterImage(rep)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (a *app) renderReportPosterImage(rep *report.Report) image.Image {
	tt := ui.NewTester(func(c *ui.Context) {
		a.reportPosterView(c, rep)
	}, 900, 1600)
	tt.SetDark(true)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	return tt.Image()
}

// exportReportPoster renders the poster PNG and saves it to a user-chosen file.
func (a *app) exportReportPoster() {
	if a.reportData == nil || a.reportExporting {
		return
	}
	rep := *a.reportData
	a.reportExporting = true
	// Render image synchronously on the UI thread (single deterministic frame),
	// then open the save dialog and write PNG bytes off-thread.
	img := a.renderReportPosterImage(&rep)
	parent := a.win
	defaultName := fmt.Sprintf("MyGo-%d-年度听歌报告.png", rep.Campaign.Year)
	go func() {
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			a.post(func() {
				a.reportExporting = false
				a.toast = "生成年度海报失败"
			})
			return
		}
		dst, err := saveFileDialog(mygo.SaveDialogOptions{
			Parent:            parent,
			Title:             "保存年度听歌报告海报",
			DefaultPath:       defaultName,
			ButtonLabel:       "保存",
			CreateDirectories: true,
			Filters: []mygo.FileFilter{
				{Name: "PNG 图片", Extensions: []string{"png"}},
			},
		})
		if err != nil || dst == "" {
			a.post(func() { a.reportExporting = false })
			return
		}
		tmp := dst + ".part"
		if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
			a.post(func() {
				a.reportExporting = false
				a.toast = "保存海报失败"
			})
			return
		}
		if err := os.Rename(tmp, dst); err != nil {
			_ = os.Remove(tmp)
			a.post(func() {
				a.reportExporting = false
				a.toast = "保存海报失败"
			})
			return
		}
		a.post(func() {
			a.reportExporting = false
			a.toast = "已保存年度报告海报"
			showItemInFolder(dst)
		})
	}()
}
