package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/history"
	"netease-music-mygo/internal/netease"
)

// Local-only listening history integration. Only playback that happens inside
// MyGo 云音乐 (NetEase, local folders, and Bilibili) is recorded to
// PathUserData/history/plays-YYYY.jsonl; nothing is ever uploaded.

const historyTickEvery = 2 * time.Second

// Package-level hooks replaced in tests.
var (
	historyAfter = func(d time.Duration, fn func()) {
		time.AfterFunc(d, func() { mygo.RunOnMain(fn) })
	}
	saveFileDialog = func(opts mygo.SaveDialogOptions) (string, error) {
		return mygo.Dialog.Save(opts)
	}
	openLocalPath    = mygo.Shell.OpenPath
	showItemInFolder = mygo.Shell.ShowItemInFolder
)

func historyDir() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "history"), nil
}

// initHistory opens the local JSONL history store and playback tracker.
func (a *app) initHistory() {
	dir := ""
	if d, err := historyDir(); err == nil {
		dir = d
	}
	a.playHistory = history.NewStore(dir)
	a.tracker = history.NewTracker(a.playHistory, a.settings.RecordHistory)
	a.historyUsedReady = false
}

// setRecordHistory applies the user's privacy choice immediately.
func (a *app) setRecordHistory(enabled bool) {
	a.settings.RecordHistory = enabled
	if a.tracker != nil {
		a.tracker.SetEnabled(enabled)
	}
	if enabled {
		a.toast = "已开启本机听歌记录（仅存于本机）"
		a.syncHistory()
	} else {
		a.toast = "已关闭本机听歌记录，不会再记录新的播放"
	}
}

// activelyPlaying reports whether audio is decoded and actually playing,
// excluding buffering/loading states so slow networks never inflate duration.
func (a *app) activelyPlaying() bool {
	return a.pl != nil && a.pl.Playing() && !a.pl.Loading() && a.pl.Ready()
}

// syncHistory feeds the player's current state into the local tracker and keeps
// a quiet heartbeat running only while audio is actively playing.
func (a *app) syncHistory() {
	if a.tracker == nil || a.pl == nil {
		return
	}
	a.tracker.Update(a.historySnapshot())
	if a.tracker.Enabled() && a.activelyPlaying() {
		a.keepHistoryTick()
	}
}

// keepHistoryTick schedules a periodic heartbeat while playing without asking
// the window for UI frames.
func (a *app) keepHistoryTick() {
	if a.historyTickDue || a.tracker == nil || !a.tracker.Enabled() {
		return
	}
	a.historyTickDue = true
	historyAfter(historyTickEvery, func() {
		a.historyTickDue = false
		if a.quitting || a.tracker == nil || a.pl == nil {
			return
		}
		a.tracker.Update(a.historySnapshot())
		if a.tracker.Enabled() && a.activelyPlaying() {
			a.keepHistoryTick()
		}
	})
}

// flushHistory writes out any qualified in-progress listen before exit.
func (a *app) flushHistory() {
	if a.tracker == nil {
		return
	}
	if a.pl != nil {
		a.tracker.Update(a.historySnapshot())
	}
	a.tracker.Flush()
}

func (a *app) historySnapshot() history.Snapshot {
	if a.pl == nil {
		return history.Snapshot{}
	}
	tr := a.pl.Current()
	if tr == nil {
		return history.Snapshot{}
	}
	source, key, trackID, progID, cover, mode := a.classifyTrack(tr)
	artists := make([]string, 0, len(tr.Artists))
	artistIDs := make([]int64, 0, len(tr.Artists))
	for _, ar := range tr.Artists {
		if name := strings.TrimSpace(ar.Name); name != "" {
			artists = append(artists, name)
		}
		if ar.ID > 0 {
			artistIDs = append(artistIDs, ar.ID)
		}
	}
	dur := a.pl.Duration()
	if dur <= 0 && tr.Duration > 0 {
		dur = time.Duration(tr.Duration) * time.Millisecond
	}
	return history.Snapshot{
		HasTrack:  true,
		Playing:   a.activelyPlaying(),
		Position:  a.pl.Position(),
		Duration:  dur,
		Source:    source,
		TrackKey:  key,
		TrackID:   trackID,
		ProgramID: progID,
		Name:      tr.Name,
		Artists:   artists,
		ArtistIDs: artistIDs,
		Album:     tr.Album.Name,
		AlbumID:   tr.Album.ID,
		Cover:     cover,
		Mode:      mode,
	}
}

// classifyTrack determines the local source, privacy-safe TrackKey, and mode
// for a track currently loaded in the player.
func (a *app) classifyTrack(tr *netease.Track) (source, key string, trackID, progID int64, cover, mode string) {
	if tr == nil {
		return "", "", 0, 0, "", ""
	}
	switch {
	case tr.ID <= -int64(biliBase):
		source = history.SourceBili
		mode = "bili"
		if v, ok := a.biliVideos[tr.ID]; ok && v.Bvid != "" {
			switch {
			case tr.ID <= -int64(biliSliceBase):
				key = fmt.Sprintf("bili:%s#%d", v.Bvid, -tr.ID)
			case v.CID > 0:
				key = fmt.Sprintf("bili:%s:%d", v.Bvid, v.CID)
			default:
				key = "bili:" + v.Bvid
			}
		} else {
			key = fmt.Sprintf("bili:%d", -tr.ID)
		}
		if strings.HasPrefix(tr.Album.PicURL, "http://") || strings.HasPrefix(tr.Album.PicURL, "https://") {
			cover = tr.Album.PicURL
		}
	case tr.ID < 0:
		source = history.SourceLocal
		mode = "local"
		key = history.LocalTrackKey(tr.Name, tr.ArtistNames(), tr.Duration)
		cover = "" // never store local filesystem cover paths
	default:
		source = history.SourceNetEase
		trackID = tr.ID
		progID = tr.ProgramID
		if tr.ProgramID > 0 {
			key = fmt.Sprintf("netease:prog:%d", tr.ProgramID)
		} else {
			key = fmt.Sprintf("netease:%d", tr.ID)
		}
		if strings.HasPrefix(tr.Album.PicURL, "http://") || strings.HasPrefix(tr.Album.PicURL, "https://") {
			cover = tr.Album.PicURL
		}
		switch r := a.pl.Radio(); {
		case strings.HasPrefix(r, "fm"):
			mode = "fm"
		case r == "heart":
			mode = "heart"
		default:
			mode = "normal"
		}
	}
	return source, key, trackID, progID, cover, mode
}

// measureHistory reads disk stats for the local history store off the UI thread.
func (a *app) measureHistory() {
	st := a.playHistory
	if st == nil {
		return
	}
	go func() {
		stats, err := st.Stats()
		if err != nil {
			return
		}
		a.post(func() {
			a.historyStats = stats
			a.historyUsedReady = true
		})
	}()
}

// historyUsage formats the local history count and disk footprint for Settings.
func (a *app) historyUsage() string {
	prefix := ""
	if !a.settings.RecordHistory {
		prefix = "已关闭采集；"
	}
	if !a.historyUsedReady {
		return prefix + "正在读取本机记录…"
	}
	if a.historyStats.Events == 0 {
		return prefix + "本机暂未记录播放"
	}
	return fmt.Sprintf("%s本机已记录 %d 次播放（%s）", prefix, a.historyStats.Events, formatByteSize(a.historyStats.Bytes))
}

func formatByteSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func (a *app) openHistoryFolder() {
	if a.playHistory == nil || a.playHistory.Dir() == "" {
		a.toast = "未找到本机听歌记录目录"
		return
	}
	dir := a.playHistory.Dir()
	go func() {
		_ = os.MkdirAll(dir, 0o700)
		if err := openLocalPath(dir); err != nil {
			a.post(func() { a.toast = "无法打开记录目录" })
		}
	}()
}

func (a *app) exportHistory() {
	if a.playHistory == nil {
		return
	}
	st := a.playHistory
	parent := a.win
	go func() {
		dst, err := saveFileDialog(mygo.SaveDialogOptions{
			Parent:            parent,
			Title:             "导出本机听歌记录",
			DefaultPath:       "mygo-listening-history.jsonl",
			ButtonLabel:       "导出",
			CreateDirectories: true,
			Filters: []mygo.FileFilter{
				{Name: "JSON Lines", Extensions: []string{"jsonl"}},
			},
		})
		if err != nil || dst == "" {
			return
		}
		n, err := st.Export(dst)
		a.post(func() {
			if err != nil {
				a.toast = "导出听歌记录失败"
				return
			}
			a.toast = fmt.Sprintf("已导出 %d 条本机听歌记录", n)
			showItemInFolder(dst)
		})
	}()
}

func (a *app) clearHistory() {
	if a.playHistory == nil {
		return
	}
	a.historyClearOpen = false
	if a.tracker != nil {
		a.tracker.Reset()
	}
	a.reportGen++
	a.reportLoading = false
	st := a.playHistory
	a.reportData = nil
	a.historyStats = history.Stats{Available: true}
	a.historyUsedReady = true
	go func() {
		err := st.Clear()
		a.post(func() {
			if err != nil {
				a.toast = "清空本机听歌记录失败"
			} else {
				a.toast = "已清空全部本机听歌记录"
			}
			a.measureHistory()
		})
	}()
}

// historyClearDialog confirms before permanently deleting local listening files.
func (a *app) historyClearDialog(c *ui.Context) {
	p := a.pal
	appDialog(c, "history-clear", &a.historyClearOpen, ui.RGBA(0, 0, 0, 0.4), func(panel ui.Element) {
		panel.Width(400).Padding(24).Radius(radiusPanel).Background(p.sidebar).
			Border(1, p.hairline).Label("清空本机听歌记录").
			Focusable().AutoFocus().FocusRing(false).
			Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4))
		panel.Children(func() {
			ui.Column(c).Gap(14).Children(func() {
				ui.Text(c, "清空全部本机听歌记录？").FontSize(18).FontWeight(700)
				ui.Text(c, "这会删除保存在本机的全部听歌历史文件，无法恢复，且后续年度报告将从零重新统计。").
					FontSize(14).TextColor(p.muted).LineHeight(1.5)
				ui.Row(c).Justify(ui.End).Gap(10).Margin(6, 0, 0, 0).Children(func() {
					if softButton(c.Key("cancel-clear-history"), "取消").Label("取消清空记录").Clicked() {
						a.historyClearOpen = false
					}
					if accentButton(c.Key("confirm-clear-history"), "确认清空").Label("确认清空记录").Clicked() {
						a.clearHistory()
					}
				})
			})
		})
	})
}
