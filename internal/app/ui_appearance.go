package app

import "github.com/egoist/mygo/ui"

// appearanceSettingFields lists every settings struct field owned by the
// dedicated "界面" (Appearance) dialog. Add any future UI beautification
// setting here and render its control in ui_appearance.go; TestAppearanceGate
// enforces that these fields stay exclusively in ui_appearance.go and never
// leak back into ui_settings.go.
var appearanceSettingFields = []string{
	"Appearance",
	"AccentColor",
	"ClassicIcon",
	"IconColor",
	"PlaylistBackdrop",
	"TopEdgeStyle",
	"NowPlayingStyle",
}

// openAppearance shows the dedicated UI beautification dialog in the center of
// the main window, closing Settings if it was open.
func (a *app) openAppearance() {
	a.settingsOpen = false
	a.appearanceOpen = true
	a.showMain()
	a.redraw()
}

func (a *app) appearanceDialog(c *ui.Context) {
	w, h := c.Size()
	p := a.pal
	// A lighter scrim keeps the main canvas legible around the edges while
	// switching theme, cover backdrop, or scrolling top-edge styles.
	appDialog(c, "appearance", &a.appearanceOpen, ui.RGBA(0, 0, 0, 0.24), func(panel ui.Element) {
		panel.Width(min(580, w-48)).Height(min(610, h-64)).Radius(radiusPanel).Clip().
			Background(p.sidebar).Border(1, p.hairline).Label("界面").
			Focusable().AutoFocus().FocusRing(false).
			Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.36))
		if panel.OverlayShortcut(ui.Cmd, ui.KeyW) {
			a.appearanceOpen = false
		}
		panel.Children(func() {
			ui.Row(c).Height(56).PaddingX(24).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "界面").FontSize(20).FontWeight(700).Grow(1)
				if iconButton(c, iconX, 16, p.muted, "关闭界面").Clicked() {
					a.appearanceOpen = false
				}
			})
			ui.Box(c).Grow(1).MinHeight(0).Children(func() { a.appearanceView(c) })
		})
	})
}

func (a *app) appearanceView(c *ui.Context) {
	t := *c.Theme()
	p := paletteFor(&t)
	t.Accent, t.AccentText = p.accent, p.onAccent
	t.Text, t.TextMuted = p.text, p.muted
	t.FontSize, t.Spacing, t.Radius = 16, 5, radiusField
	c.SetTheme(&t)
	s := &a.settings

	ui.Scroll(c).Fill().Background(p.sidebar).Padding(16, 24, 28, 24).Gap(24).Children(func() {
		settingsGroup(c, p, "外观与质感", func() {
			settingsRow(c, p, "主题外观", "", func() {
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
			colorPicker(c, p, "主题色", accentOptions, &s.AccentColor, a.changed)
			settingsRow(c, p, "应用图标", "", func() {
				i, mark := 0, iconLogo
				if s.ClassicIcon {
					i, mark = 1, iconClassicLogo
				}
				ui.Icon(c, mark).Size(24, 24).TextColor(s.iconTint(p.dark))
				if segmented(c.Key("app-icon-style"), &i, "还原号", "经典唱片") {
					s.ClassicIcon = i == 1
					a.iconChanged()
				}
			})
			colorPicker(c, p, "图标颜色", iconColorOptions, &s.IconColor, a.iconChanged)
			settingsRow(c, p, "歌单封面背景", "在歌单、每日推荐、专辑和哔哩哔哩歌单顶部柔和显示虚化封面背景", func() {
				if ui.Switch(c.Key("playlist-backdrop"), &s.PlaylistBackdrop).Label("歌单封面背景").Changed() {
					a.changed()
				}
			})
			settingsRow(c, p, "滚动顶栏样式", "渐进雾幕在顶部自然虚化融入背景；液态玻璃浮岛取消整行顶栏，仅在按钮周围凝结通透胶囊", func() {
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
		settingsGroup(c, p, "播放页设计", func() {
			cur := s.nowPlayingStyle()
			ui.Column(c.Key("np-style-grid")).Padding(16, 18, 18, 18).Gap(12).Children(func() {
				ui.Text(c, "选择正在播放页面的视觉语言，也可在播放页工具栏随时实时切换").FontSize(13).TextColor(p.muted).LineHeight(1.45)
				ui.Row(c.Key("np-style-row")).Gap(10).AlignItems(ui.Stretch).Children(func() {
					for _, opt := range npStyleOptions {
						selected := cur == opt.id
						card := ui.ButtonBase(c.Key("np-card-"+opt.id)).Column().Grow(1).Basis(0).MinWidth(0).
							Padding(10, 10, 12, 10).Gap(9).Radius(radiusCard).AlignItems(ui.Stretch).FocusRing(false).
							Label("播放页样式：" + opt.name).Checked(selected)
						bg := p.hover.Alpha(0.55)
						edge := p.hairline
						if selected {
							bg = p.accent.Alpha(0.11)
							edge = p.accent
						} else if card.Hovered() {
							bg = p.hover
						}
						card.Background(card.AnimateColor("bg", bg, hoverFade)).
							Border(1.2, card.AnimateColor("edge", edge, hoverFade))
						card.Children(func() {
							npStyleThumb(c, opt.id, 0, 68, p.accent, selected)
							ui.Column(c).Gap(3).AlignItems(ui.Start).Children(func() {
								ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
									ui.Text(c, opt.name).FontSize(14).FontWeight(600).TextColor(p.text).SingleLine()
									if selected {
										ui.Icon(c, iconCheck).Size(14, 14).TextColor(p.accent)
									}
								})
								ui.Text(c, opt.en).FontSize(10).FontWeight(600).LetterSpacing(0.6).TextColor(p.faint).SingleLine()
								ui.Text(c, opt.subtitle).FontSize(11.5).TextColor(p.muted).LineHeight(1.38).MaxLines(2).Margin(2, 0, 0, 0)
							})
						})
						if card.Clicked() && !selected {
							s.NowPlayingStyle = opt.id
							a.changed()
						}
					}
				})
			})
		})
	})
}

func (a *app) iconChanged() {
	a.changed()
	if a.win != nil {
		a.applyAppIcon()
	}
}

func colorPicker(c *ui.Context, p palette, label string, options []accentOption, id *string, changed func()) {
	current := paletteOption(options, *id)
	settingsRow(c, p, label, "", func() {
		ui.Text(c, current.label).FontSize(13).TextColor(p.muted)
		ui.Row(c).Children(func() {
			for _, option := range options {
				color, ink := option.colors(p.dark)
				selected := current.id == option.id
				name := label + "：" + option.label
				b := roundButton(c.Key(name), 19, ink, name).Tooltip(option.label).Checked(selected)
				if selected {
					b.Border(1.5, color)
				}
				b.Children(func() {
					ui.Box(c).Size(25, 25).Radius(radiusPill).Background(color).Center().Children(func() {
						if selected {
							ui.Icon(c, iconCheck).Size(17, 17).TextColor(ink)
						}
					})
				})
				if b.Clicked() && !selected {
					*id = option.id
					changed()
				}
			}
		})
	})
}

func settingsGroup(c *ui.Context, p palette, title string, rows func()) {
	ui.Column(c.Key(title)).Gap(8).Children(func() {
		ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(p.muted).MarginX(4)
		ui.Column(c).Radius(radiusCard).Background(p.bg).Border(1, p.hairline).Dividers(1, p.hairline).Children(rows)
	})
}

func settingsRow(c *ui.Context, p palette, label, desc string, control func()) {
	ui.Column(c.Key(label)).Padding(15, 20).Gap(5).Children(func() {
		ui.Row(c).Gap(16).AlignItems(ui.Center).MinHeight(34).Children(func() {
			ui.Text(c, label).Grow(1).Shrink(1).MinWidth(0).FontSize(15).FontWeight(500)
			control()
		})
		if desc != "" {
			ui.Text(c, desc).FontSize(13.5).TextColor(p.muted).LineHeight(1.5)
		}
	})
}
