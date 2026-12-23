package app

import (
	"fmt"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/report"
)

const githubRepoURL = "https://github.com/Denis-Tang/mygo-cloudmusic"

// openExternal opens a URL in the system browser; tests replace it.
var openExternal = mygo.Shell.OpenExternal

// openSettings shows settings in the middle of the main window.
func (a *app) openSettings() {
	a.appearanceOpen = false
	a.settingsOpen = true
	a.showMain()
	a.measureCache()
	a.measureHistory()
	a.redraw()
}

func (a *app) settingsDialog(c *ui.Context) {
	w, h := c.Size()
	p := a.pal
	appDialog(c, "settings", &a.settingsOpen, ui.RGBA(0, 0, 0, 0.35), func(panel ui.Element) {
		panel.Width(min(640, w-48)).Height(min(780, h-64)).Radius(radiusPanel).Clip().
			Background(p.sidebar).Border(1, p.hairline).Label("设置").
			Focusable().AutoFocus().FocusRing(false).
			Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4))
		if panel.OverlayShortcut(ui.Cmd, ui.KeyW) {
			a.settingsOpen = false
		}
		panel.Children(func() {
			ui.Row(c).Height(56).PaddingX(24).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "设置").FontSize(20).FontWeight(700).Grow(1)
				if iconButton(c, iconX, 16, p.muted, "关闭设置").Clicked() {
					a.settingsOpen = false
				}
			})
			ui.Box(c).Grow(1).MinHeight(0).Children(func() { a.settingsView(c) })
		})
	})
}

// changed applies the settings everywhere and keeps them.
func (a *app) changed() {
	a.settings.save()
	if a.win != nil {
		a.settings.applyAppearance()
	}
	if a.notch != nil {
		a.notch.setEnabled(a.settings.Notch)
	}
	a.redraw()
}

func (a *app) settingsView(c *ui.Context) {
	t := *c.Theme()
	p := paletteFor(&t)
	t.Accent, t.AccentText = p.accent, p.onAccent
	t.Text, t.TextMuted = p.text, p.muted
	t.FontSize, t.Spacing, t.Radius = 16, 5, radiusField
	c.SetTheme(&t)
	s := &a.settings

	// Groups are ordered from daily listening essentials at the top down to
	// library sources, storage maintenance, account identity, and updates.
	ui.Scroll(c).Fill().Background(p.sidebar).Padding(16, 24, 32, 24).Gap(22).Children(func() {
		group := func(title string, rows func()) { settingsGroup(c, p, title, rows) }
		row := func(label, desc string, control func()) { settingsRow(c, p, label, desc, control) }

		group("播放", func() {
			row("音质", "无损与 Hi-Res 需要黑胶 VIP，没有时播放所能播放的最高音质；下一首歌曲开始生效", func() {
				labels := make([]string, len(qualityLevels))
				chosen := qualityLevels[2].label
				for i, q := range qualityLevels {
					labels[i] = q.label
					if q.level == s.Quality {
						chosen = q.label
					}
				}
				if selectField(c.Key("quality"), &chosen, labels).Label("音质").Width(180).Shrink(0).Changed() {
					for _, q := range qualityLevels {
						if q.label == chosen {
							s.Quality = q.level
						}
					}
					a.changed()
				}
			})
			row("音量均衡", "按网易云音乐测得的响度调整每首歌的音量，让歌曲听起来一样响", func() {
				if ui.Switch(c.Key("normalize"), &s.Normalize).Label("音量均衡").Changed() {
					a.pl.SetVolume(a.volume)
					a.changed()
				}
			})
			row("封面歌词显示翻译", "在正在播放页的封面歌词下方显示译文", func() {
				if ui.Switch(c.Key("cover-translation"), &s.CoverTranslation).Label("封面歌词显示翻译").Changed() {
					a.changed()
				}
			})
			row("间奏时显示热评", "前奏、间奏与尾奏时，歌词处换成这首歌的热门评论", func() {
				if ui.Switch(c.Key("hot-comments"), &s.HotComments).Label("间奏时显示热评").Changed() {
					a.changed()
				}
			})
		})

		group("内容过滤", func() {
			row("拦截 AI 批量歌手", "在每日推荐与私人 FM 中自动识别 2024 年后发行的新歌，按发片频率、无厂牌占比与 AI 标记拦截，不影响真人新歌", func() {
				if ui.Switch(c.Key("filter-ai"), &s.FilterAI).Label("拦截 AI 批量歌手").Changed() {
					s.save()
					a.loadHome()
				}
			})
			ui.Column(c.Key("filter-date")).Padding(15, 20).Gap(10).Children(func() {
				ui.Column(c).Gap(3).Children(func() {
					ui.Text(c, "发行日期过滤（2026-02-27 起）").FontSize(15).FontWeight(500)
					ui.Text(c, "选择需要按发行日期过滤新歌的播放场景").FontSize(13.5).TextColor(p.muted).LineHeight(1.5)
				})
				ui.Row(c).Gap(20).Wrap().AlignItems(ui.Center).Children(func() {
					ui.Box(c.Key("filter-daily")).Children(func() {
						if checkboxRow(c, &s.FilterDaily, "每日推荐").Changed() {
							s.save()
							a.loadHome()
						}
					})
					ui.Box(c.Key("filter-fm")).Children(func() {
						if checkboxRow(c, &s.FilterFM, "私人 FM").Changed() {
							s.save()
						}
					})
					ui.Box(c.Key("filter-other")).Children(func() {
						if checkboxRow(c, &s.FilterOther, "其他播放（搜索、歌单等）").Changed() {
							s.save()
						}
					})
				})
			})
			for _, ba := range s.BlockedArtists {
				ui.Box(c.Key(ba.ID)).Children(func() {
					row("已不再推荐："+ba.Name, "每日推荐和私人 FM 中不再出现", func() {
						iconButton(c.Key("restore"), iconX, 16, p.muted, "恢复推荐："+ba.Name).
							OnClick(func() { a.unblockArtist(ba.ID) })
					})
				})
			}
		})

		group("曲库与收藏", func() {
			row("哔哩哔哩收藏方式", "收藏歌单时保存在本机，或在网易云新建同名歌单；本机收藏不限制名称长度", func() {
				i := 0
				if s.CollectTo == collectCloud {
					i = 1
				}
				if segmented(c.Key("collect-to"), &i, "收藏到本机", "创建到网易云") {
					if i == 1 {
						s.CollectTo = collectCloud
					} else {
						s.CollectTo = collectHere
					}
					a.changed()
				}
			})
			row("本地音乐文件夹", "添加存放音乐的文件夹，其中的 MP3、FLAC 和 M4A 会出现在侧栏的「本地音乐」中，封面与同名 .lrc 歌词一并读取", func() {
				if softButton(c, "添加…").Clicked() {
					a.addLocalFolders()
				}
			})
			for _, folder := range s.LocalFolders {
				folder := folder
				ui.Box(c.Key("local-folder-" + folder)).Children(func() {
					row(filepath.Base(folder), folder, func() {
						if iconButton(c.Key("remove-local-"+folder), iconX, 16, p.muted, "移除文件夹："+folder).Clicked() {
							a.removeLocalFolder(folder)
						}
					})
				})
			}
			if len(s.LocalFolders) > 0 {
				row("重新扫描", "文件夹中的歌曲有变动时，重新读取一次", func() {
					if softButton(c, "重新扫描").Clicked() {
						a.loadLibrary()
					}
				})
			}
		})

		// macOS-only system integration.
		if runtime.GOOS == "darwin" {
			group("系统集成", func() {
				row("图标显示位置", "显示在菜单栏时，关闭窗口后可从菜单栏图标打开", func() {
					labels := make([]string, len(appIcons))
					chosen := appIcons[0].label
					for i, ic := range appIcons {
						labels[i] = ic.label
						if ic.id == s.AppIcon {
							chosen = ic.label
						}
					}
					if selectField(c.Key("app-icon"), &chosen, labels).Label("图标显示位置").Width(180).Shrink(0).Changed() {
						for _, ic := range appIcons {
							if ic.label == chosen {
								s.AppIcon = ic.id
							}
						}
						a.changed()
						a.changeAppIcon()
					}
				})
			})
		}

		// macOS-only notch mini player.
		if a.notch != nil {
			group("刘海播放器", func() {
				row("显示刘海播放器", "在屏幕顶部的刘海处显示迷你播放器，鼠标悬停即可展开", func() {
					if ui.Switch(c.Key("notch"), &s.Notch).Label("显示刘海播放器").Changed() {
						a.changed()
					}
				})
				row("播放时显示实时活动", "在刘海两侧显示封面与音频波形，可能遮挡刘海旁的菜单栏图标", func() {
					if ui.Switch(c.Key("activity"), &s.NotchActivity).Label("播放时显示实时活动").Disabled(!s.Notch).Changed() {
						a.changed()
					}
				})
				row("在无刘海的屏幕上常驻显示", "关闭时，将鼠标移至屏幕顶部中央即可唤出，不会遮挡菜单栏", func() {
					if ui.Switch(c.Key("virtual"), &s.NotchVirtual).Label("在无刘海的屏幕上常驻显示").Disabled(!s.Notch).Changed() {
						a.changed()
					}
				})
			})
		}

		group("缓存与存储", func() {
			row("歌曲缓存", "听过的歌曲保存在本机，再次播放无需等待，也不耗流量；"+a.cacheUsage(), func() {
				labels := make([]string, len(cacheLimits))
				chosen := cacheLimits[2].label
				for i, l := range cacheLimits {
					labels[i] = l.label
					if l.mb == s.CacheMB {
						chosen = l.label
					}
				}
				if selectField(c.Key("cache"), &chosen, labels).Label("歌曲缓存").Width(180).Shrink(0).Changed() {
					for _, l := range cacheLimits {
						if l.label == chosen {
							s.CacheMB = l.mb
						}
					}
					a.changed()
					a.applyCacheLimit()
				}
			})
			row("清除缓存", "删除保存在本机的全部歌曲", func() {
				if softButton(c.Key("clear-cache"), "清除").Disabled(a.cacheUsed <= 0).Clicked() {
					a.clearCache()
				}
			})
		})

		group("听歌记录与年度报告", func() {
			row("记录本机听歌历史", "仅统计本客户端内播放的曲目与时长，全部保存在本机文件，绝不上传云端；"+a.historyUsage(), func() {
				if ui.Switch(c.Key("record-history"), &s.RecordHistory).Label("开关：记录本机听歌历史").Changed() {
					a.setRecordHistory(s.RecordHistory)
					a.changed()
				}
			})
			row("本机记录文件", "纯文本 JSONL 按年存放在用户数据目录，可随时查看、备份或彻底清空", func() {
				ui.Row(c).Gap(8).Children(func() {
					if softButton(c.Key("open-history-dir"), "打开目录").Label("打开听歌记录目录").Clicked() {
						a.openHistoryFolder()
					}
					if softButton(c.Key("export-history"), "导出备份").Label("导出听歌记录").Disabled(a.historyStats.Events <= 0).Clicked() {
						a.exportHistory()
					}
					if softButton(c.Key("clear-history"), "清空").Label("清空听歌记录").Disabled(a.historyStats.Events <= 0).Clicked() {
						a.historyClearOpen = true
					}
				})
			})
			if camp := a.activeCampaign(); camp != nil {
				row(camp.Title, camp.Subtitle, func() {
					if accentButton(c.Key("settings-open-report"), "查看报告").Label("打开年度听歌报告").Clicked() {
						a.openAnnualReport()
					}
				})
			} else if latest := report.LatestCampaign(a.reportTime().Location()); latest != nil {
				desc := fmt.Sprintf("每年春节前随版本活动开启（本期窗口：%s 至 %s），届时将仅使用你的本机数据生成报告",
					latest.ActiveFrom.Format("2006-01-02"), latest.ActiveUntil.Format("2006-01-02"))
				row(latest.Title, desc, func() {})
			}
		})

		group("账号", func() {
			if a.profile == nil {
				row("未登录", "登录后，每日推荐与歌单将根据你的口味生成", func() {
					if accentButton(c.Key("login"), "扫码登录").Clicked() {
						a.settingsOpen = false
						a.showMain()
						a.openLogin()
						a.redraw()
					}
				})
				return
			}
			prof := a.profile
			ui.Row(c).Padding(16, 20).Gap(12).AlignItems(ui.Center).Children(func() {
				a.avatar(c, prof.AvatarURL, 44, p.press)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, prof.Nickname).FontSize(15).FontWeight(600).SingleLine()
					ui.Text(c, "已登录网易云音乐").FontSize(13).TextColor(p.muted)
				})
				if softButton(c.Key("logout"), "退出登录").Clicked() {
					a.signOut()
				}
			})
		})

		if a.updates {
			group("更新", func() {
				desc := "每天检查一次是否有新版本"
				if t := lastUpdateCheck(); !t.IsZero() {
					desc += "；上次检查：" + commentTime(t, time.Now())
				}
				row("自动检查更新", desc, func() {
					on := updateChecks()
					if ui.Switch(c.Key("update-checks"), &on).Label("自动检查更新").Changed() {
						setUpdateChecks(on)
					}
				})
				row("自动下载并安装", "在后台下载新版本，下次打开时生效", func() {
					on := updateDownloads()
					if ui.Switch(c.Key("update-downloads"), &on).Label("自动下载并安装").Disabled(!updateChecks()).Changed() {
						setUpdateDownloads(on)
					}
				})
				row("当前版本 "+mygo.App.Version(), "", func() {
					if softButton(c.Key("check-updates"), "检查更新").Clicked() {
						checkForUpdates()
					}
				})
			})
		}

		group("关于", func() {
			row("GitHub 仓库", "如果觉得好用，欢迎去 GitHub 点个 Star 支持一下", func() {
				if softButton(c.Key("github-repo"), "前往 GitHub").Clicked() {
					_ = openExternal(githubRepoURL)
				}
			})
		})
	})
}
