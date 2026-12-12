package app

import (
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// openSettings shows settings in the middle of the main window.
func (a *app) openSettings() {
	a.settingsOpen = true
	a.showMain()
	a.measureCache()
	a.redraw()
}

func (a *app) settingsDialog(c *ui.Context) {
	w, h := c.Size()
	p := a.pal
	appDialog(c, "settings", &a.settingsOpen, ui.RGBA(0, 0, 0, 0.35), func(panel ui.Element) {
		panel.Width(min(640, w-48)).Height(min(780, h-64)).Radius(radiusPanel).Clip().
			Background(p.sidebar).Border(1, p.hairline).Label("设置").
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

	ui.Scroll(c).Fill().Background(p.sidebar).Padding(24, 24, 32, 24).Gap(24).Children(func() {
		group := func(title string, rows func()) {
			ui.Column(c.Key(title)).Gap(10).Children(func() {
				ui.Text(c, title).FontSize(14).TextColor(p.muted).MarginX(4)
				ui.Column(c).Radius(radiusCard).Background(p.bg).Border(1, p.hairline).Dividers(1, p.hairline).Children(rows)
			})
		}
		row := func(label, desc string, control func()) {
			ui.Column(c.Key(label)).Padding(16, 20).Gap(6).Children(func() {
				ui.Row(c).Gap(16).AlignItems(ui.Center).MinHeight(36).Children(func() {
					ui.Text(c, label).Grow(1).Shrink(1).MinWidth(0).FontSize(15)
					control()
				})
				if desc != "" {
					ui.Text(c, desc).FontSize(16).TextColor(p.muted).LineHeight(1.5)
				}
			})
		}

		group("外观", func() {
			row("外观", "", func() {
				modes := []string{"system", "light", "dark"}
				i := 0
				for k, m := range modes {
					if m == s.Appearance {
						i = k
					}
				}
				if segmented(c.Key("appearance"), &i, "跟随系统", "浅色", "深色") {
					s.Appearance = modes[i]
					a.changed()
				}
			})
			row("歌单封面背景", "在歌单、每日推荐、专辑和哔哩哔哩歌单顶部柔和显示虚化封面背景", func() {
				if ui.Switch(c.Key("playlist-backdrop"), &s.PlaylistBackdrop).Label("歌单封面背景").Changed() {
					a.changed()
				}
			})
			row("滚动顶栏样式", "渐进雾幕在顶部自然虚化融入背景；液态玻璃浮岛取消整行顶栏，仅在按钮周围凝结通透胶囊", func() {
				i := 0
				if s.topEdgeStyle() == topEdgeIslands {
					i = 1
				}
				if segmented(c.Key("top-edge-style"), &i, "渐进雾幕", "液态玻璃浮岛") {
					if i == 1 {
						s.TopEdgeStyle = topEdgeIslands
					} else {
						s.TopEdgeStyle = topEdgeMist
					}
					a.changed()
				}
			})
		})

		// Only on macOS: elsewhere the icon is always in the notification
		// area.
		if runtime.GOOS == "darwin" {
			group("通用", func() {
				row("应用图标", "显示在菜单栏时，关闭窗口后可从菜单栏图标打开", func() {
					labels := make([]string, len(appIcons))
					chosen := appIcons[0].label
					for i, ic := range appIcons {
						labels[i] = ic.label
						if ic.id == s.AppIcon {
							chosen = ic.label
						}
					}
					if selectField(c.Key("app-icon"), &chosen, labels).Label("应用图标").Width(180).Shrink(0).Changed() {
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

		// Only on macOS, the one with a notch player.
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
			row("间奏时显示热评", "前奏、间奏与尾奏时，歌词处换成这首歌的热门评论", func() {
				if ui.Switch(c.Key("hot-comments"), &s.HotComments).Label("间奏时显示热评").Changed() {
					a.changed()
				}
			})
			row("封面歌词显示翻译", "", func() {
				if ui.Switch(c.Key("cover-translation"), &s.CoverTranslation).Label("封面歌词显示翻译").Changed() {
					a.changed()
				}
			})
			row("音量均衡", "按网易云音乐测得的响度调整每首歌的音量，让歌曲听起来一样响", func() {
				if ui.Switch(c.Key("normalize"), &s.Normalize).Label("音量均衡").Changed() {
					a.pl.SetVolume(a.volume)
					a.changed()
				}
			})
		})

		group("收藏", func() {
			row("收藏方式", "哔哩哔哩歌单收藏时保存在本机，或在网易云新建同名歌单；本机收藏不限制名称长度", func() {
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
		})

		group("本地音乐", func() {
			row("音乐文件夹", "添加存放音乐的文件夹，其中的 MP3 和 FLAC 会出现在侧栏的「本地音乐」中，封面与同名 .lrc 歌词一并读取", func() {
				if softButton(c, "添加…").Clicked() {
					a.addLocalFolders()
				}
			})
			for _, folder := range s.LocalFolders {
				folder := folder
				row(filepath.Base(folder), folder, func() {
					if iconButton(c.Key("remove-local-"+folder), iconX, 16, p.muted, "移除文件夹："+folder).Clicked() {
						a.removeLocalFolder(folder)
					}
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

		group("AI 歌曲过滤", func() {
			ui.Column(c.Key("filter-ai")).Padding(16, 20).Gap(4).Children(func() {
				if checkboxRow(c, &s.FilterAI, "智能识别并拦截 AI 批量歌手（每日推荐、私人 FM）").Changed() {
					s.save()
					a.loadHome()
				}
				ui.Text(c, "自动检查 2024 年后发行的新歌，按歌手发片频率、无厂牌单曲占比与 AI 标记识别，不影响正常真人新歌").
					FontSize(12).TextColor(p.faint).Padding(0, 0, 0, 26)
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

		group("发行日期过滤（2026-02-27 起）", func() {
			ui.Box(c.Key("filter-daily")).Padding(16, 20).Children(func() {
				if checkboxRow(c, &s.FilterDaily, "每日推荐").Changed() {
					s.save()
					a.loadHome()
				}
			})
			ui.Box(c.Key("filter-fm")).Padding(16, 20).Children(func() {
				if checkboxRow(c, &s.FilterFM, "私人 FM").Changed() {
					s.save()
				}
			})
			ui.Box(c.Key("filter-other")).Padding(16, 20).Children(func() {
				if checkboxRow(c, &s.FilterOther, "其他播放（搜索、歌单等）").Changed() {
					s.save()
				}
			})
		})

		group("缓存", func() {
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

		group("账号", func() {
			if a.profile == nil {
				row("未登录", "登录后，每日推荐与歌单将根据你的口味生成", func() {
					if accentButton(c.Key("login"), "扫码登录").Clicked() {
						a.settingsOpen = false
						a.showMain()
						a.openLogin()
						a.win.Invalidate()
					}
				})
				return
			}
			prof := a.profile
			ui.Row(c).Padding(16, 20).Gap(12).AlignItems(ui.Center).Children(func() {
				a.avatar(c, prof.AvatarURL, 44, p.press)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
					ui.Text(c, prof.Nickname).FontSize(15).SingleLine()
					ui.Text(c, "已登录网易云音乐").FontSize(16).TextColor(p.muted)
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
	})
}
