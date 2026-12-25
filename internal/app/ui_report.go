package app

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/history"
	"netease-music-mygo/internal/report"
)

// Festive New Year color palette for the pre-Spring-Festival annual report.
var (
	reportAmber  = ui.Hex("#F2B866")
	reportGold   = ui.Hex("#FFE2A8")
	reportInk    = ui.RGB(255, 248, 240)
	reportMuted  = ui.RGBA(255, 236, 218, 0.72)
	reportFaint  = ui.RGBA(255, 236, 218, 0.45)
	reportCardBG = ui.RGBA(255, 244, 232, 0.08)
	reportCardEd = ui.RGBA(255, 224, 178, 0.18)
)

// homeCampaignBanner draws a restrained, dismissible festive entry banner at
// the top of the Home page during the pre-Spring-Festival annual campaign.
func (a *app) homeCampaignBanner(c *ui.Context) {
	camp, show := a.showCampaignBanner()
	if !show || camp == nil {
		return
	}
	accent, _ := accentColors(a.settings.AccentColor, true)
	base := ui.Hex("#161416")
	card := ui.Box(c.Key("annual-campaign-banner")).Margin(0, 0, 18, 0).Radius(radiusCard).Clip().
		Border(1, ui.RGBA(242, 184, 102, 0.35)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(r, ui.LinearGradient{
				Angle: 125,
				Stops: []ui.GradientStop{
					{At: 0, Color: base.Mix(accent, 0.10)},
					{At: 0.65, Color: base.Mix(accent, 0.22)},
					{At: 1, Color: base.Mix(reportAmber, 0.08)},
				},
			}, radiusCard)
			softGlowOrb(p, r.X+r.W*0.86, r.Y+r.H*0.35, r.H*0.7, accent.Alpha(0.35))
			softGlowOrb(p, r.X+r.W*0.16, r.Y+r.H*0.95, r.H*0.55, ui.RGBA(242, 184, 102, 0.20))
		})
	card.Children(func() {
		ui.Row(c).Padding(18, 24).Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(44, 44).Radius(12).Background(ui.RGBA(242, 184, 102, 0.16)).
				Border(1, ui.RGBA(242, 184, 102, 0.35)).Center().Shrink(0).Children(func() {
				ui.Icon(c, iconSparkle).Size(22, 22).TextColor(reportGold)
			})
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, camp.Title).FontSize(18).FontWeight(700).TextColor(reportInk).SingleLine()
					if camp.Badge != "" {
						ui.Box(c).Padding(2, 8).Radius(radiusPill).Background(ui.RGBA(242, 184, 102, 0.22)).Children(func() {
							ui.Text(c, camp.Badge).FontSize(11).FontWeight(600).TextColor(reportGold)
						})
					}
				})
				ui.Text(c, camp.Subtitle).FontSize(13).TextColor(reportMuted).SingleLine()
			})
			openBtn := ui.ButtonBase(c.Key("open-annual-report")).Height(36).PaddingX(18).Radius(radiusPill).
				Center().FocusRing(false).Label("查看年度报告").TextColor(ui.Hex("#2A1015"))
			bg := reportAmber
			if openBtn.Hovered() {
				bg = reportGold
			}
			openBtn.Background(openBtn.AnimateColor("bg", bg, hoverFade)).Children(func() {
				ui.Text(c, "开启报告").FontSize(14).FontWeight(700).SingleLine()
			})
			if openBtn.Clicked() {
				a.openAnnualReport()
			}
			closeBtn := ui.ButtonBase(c.Key("dismiss-annual-report")).Size(32, 32).Radius(radiusPill).
				Center().FocusRing(false).Label("关闭年度报告入口")
			cbg := ui.Transparent
			if closeBtn.Hovered() {
				cbg = ui.RGBA(255, 255, 255, 0.12)
			}
			closeBtn.Background(closeBtn.AnimateColor("bg", cbg, hoverFade)).Children(func() {
				ui.Icon(c, iconX).Size(15, 15).TextColor(reportMuted)
			})
			if closeBtn.Clicked() {
				a.dismissCampaign(camp.ID)
			}
		})
	})
}

// sidebarCampaignItem reserves a compact annual report shortcut pinned at the
// bottom of the sidebar and only displays it during the active pre-Spring-Festival
// campaign window (when not dismissed).
func (a *app) sidebarCampaignItem(c *ui.Context) {
	camp, show := a.showCampaignBanner()
	if !show || camp == nil {
		return
	}
	b := ui.ButtonBase(c.Key("sidebar-annual-report")).Label(camp.Title).
		Width(a.sidebarRowWidth()).Height(42).Margin(4, 0, 0, 0).PaddingX(12).Gap(11).Radius(radiusRow).
		AlignItems(ui.Center).Justify(ui.Start).Shrink(0).FocusRing(false)
	accent := a.pal.accent
	bg := accent.Alpha(0.14)
	if b.Hovered() {
		bg = accent.Alpha(0.24)
	}
	b.Background(b.AnimateColor("bg", bg, hoverFade)).Border(1, ui.RGBA(242, 184, 102, 0.28)).Children(func() {
		ui.Icon(c, iconSparkle).Size(20, 20).TextColor(accent)
		ui.Text(c, camp.Title).FontSize(sideFont(13)).FontWeight(600).TextColor(a.pal.text).Grow(1).Shrink(1).MinWidth(0).SingleLine()
	})
	if b.Clicked() {
		a.openAnnualReport()
	}
}

// annualReportLayer renders the full-screen native annual report story overlay
// on top of the app window. Its background is painted into a cached ui.Canvas
// only when dimensions or slide change, keeping idle frame usage at zero.
func (a *app) annualReportLayer(c *ui.Context) {
	if !a.reportOpen {
		return
	}
	w, h := c.Size()
	layer := ui.Box(c.Key("annual-report-layer")).Absolute().Left(0).Top(0).Right(0).Bottom(0).
		Focusable().AutoFocus().FocusRing(false).Label("年度听歌报告")

	layer.OnShortcut(0, ui.KeyEscape, a.closeAnnualReport)
	layer.OnShortcut(0, ui.KeyRight, a.reportNext)
	layer.OnShortcut(0, ui.KeyLeft, a.reportPrev)
	// Put Enter on the window so focused buttons inside the report handle Enter
	// themselves while unfocused slides still advance on Enter.
	c.OnShortcut(0, ui.KeyEnter, a.reportNext)

	slide := a.reportSlide
	layer.Draw(func(p *ui.Painter, r ui.Rect) {
		a.drawReportBackdrop(p, r, slide)
	})

	layer.Children(func() {
		// Top bar: story progress segments + privacy tag + close button.
		topPad := float32(20)
		if c.TitleBar().Left > 0 || windowControlsRight(c) > 0 {
			topPad = topBar(c) + 8
		}
		// Frameless top drag strip placed behind the chrome so the window stays
		// draggable while the annual report covers the main top bar.
		ui.Box(c.Key("report-drag")).Absolute().Top(0).Left(0).Right(0).Height(max(topPad, topBar(c))).DragWindow()
		ui.Column(c).Fill().Padding(topPad, 40, 28, 40).Gap(20).Children(func() {
			a.reportTopChrome(c)
			ui.Box(c).Grow(1).MinHeight(0).Center().Children(func() {
				switch {
				case a.reportLoading:
					ui.Column(c).Center().Gap(12).Children(func() {
						ui.Icon(c, iconSparkle).Size(36, 36).TextColor(reportGold)
						ui.Text(c, "正在整理你的本机年度声音记忆…").FontSize(18).FontWeight(600).TextColor(reportInk)
					})
				case a.reportErr != "":
					ui.Column(c).Center().Gap(12).Children(func() {
						ui.Text(c, a.reportErr).FontSize(18).FontWeight(600).TextColor(reportInk)
						a.reportGhostButton(c, "retry-report", "重试", a.openAnnualReport)
					})
				case a.reportData != nil:
					maxW := min(float32(820), w-80)
					maxH := max(float32(360), h-topPad-160)
					ui.Box(c.Key(a.reportSlide)).Width(maxW).MaxHeight(maxH).Center().
						Transition(paneMotion).Children(func() {
						a.reportSlideBody(c, a.reportData, a.reportSlide)
					})
				}
			})
			a.reportBottomNav(c)
		})
	})
}

func (a *app) drawReportBackdrop(p *ui.Painter, r ui.Rect, slide int) {
	cw := max(1, int(math.Ceil(float64(r.W/4))))
	ch := max(1, int(math.Ceil(float64(r.H/4))))
	if a.reportBackdrop == nil || a.reportBgW != cw || a.reportBgH != ch || a.reportBgSlide != slide {
		cv := ui.NewCanvas(cw, ch)
		cv.Draw(p, func(cp *ui.Painter) {
			paintReportBackdrop(cp, ui.Rect{W: float32(cw), H: float32(ch)}, slide)
		})
		a.reportBackdrop = cv
		a.reportBgW, a.reportBgH, a.reportBgSlide = cw, ch, slide
	}
	p.Image(a.reportBackdrop.Bitmap(), r, ui.FillBox)
}

func paintReportBackdrop(p *ui.Painter, r ui.Rect, slide int) {
	// Deep crimson-obsidian gradients shifted subtly per slide for visual rhythm.
	bases := []ui.Color{
		ui.Hex("#1A0B0F"),
		ui.Hex("#180D14"),
		ui.Hex("#1D0B10"),
		ui.Hex("#130E18"),
		ui.Hex("#0F111B"),
		ui.Hex("#190E12"),
		ui.Hex("#1E0A0E"),
	}
	base := bases[slide%len(bases)]
	p.FillGradient(r, ui.LinearGradient{
		Angle: 145,
		Stops: []ui.GradientStop{
			{At: 0, Color: base},
			{At: 0.55, Color: base.Mix(ui.Hex("#3D121B"), 0.45)},
			{At: 1, Color: base.Mix(ui.Hex("#26170F"), 0.55)},
		},
	}, 0)

	phase := float32(slide) * 0.7
	gx1 := r.X + r.W*(0.24+0.12*float32(math.Sin(float64(phase))))
	gy1 := r.Y + r.H*(0.24+0.08*float32(math.Cos(float64(phase))))
	softGlowOrb(p, gx1, gy1, max(r.W, r.H)*0.28, ui.RGBA(196, 40, 52, 0.34))

	gx2 := r.X + r.W*(0.78-0.10*float32(math.Cos(float64(phase))))
	gy2 := r.Y + r.H*(0.76-0.08*float32(math.Sin(float64(phase))))
	softGlowOrb(p, gx2, gy2, max(r.W, r.H)*0.24, ui.RGBA(242, 184, 102, 0.22))
}

// softGlowOrb paints a smooth radial ambient glow using layered translucent
// circles (drawn onto the cached quarter-res backdrop canvas so bilinear
// upscaling blends it seamlessly with zero dark cutout).
func softGlowOrb(p *ui.Painter, cx, cy, rad float32, c ui.Color) {
	if rad <= 0 || c.A == 0 {
		return
	}
	const rings = 10
	baseA := float32(c.A) / 255.0
	perRing := baseA / float32(rings) * 1.35
	for i := rings; i >= 1; i-- {
		frac := float32(i) / float32(rings)
		d := rad * 2 * frac
		alpha := perRing * (1.15 - 0.65*frac)
		box := ui.Rect{X: cx - d*0.5, Y: cy - d*0.5, W: d, H: d}
		p.Fill(box, c.Alpha(alpha), d*0.5)
	}
}

func (a *app) reportTopChrome(c *ui.Context) {
	n := a.reportSlideCount()
	ui.Column(c).Gap(14).Children(func() {
		// Story progress bars.
		ui.Row(c).Gap(8).Children(func() {
			for i := range n {
				seg := ui.ButtonBase(c.Key(fmt.Sprintf("seg-%d", i))).Grow(1).Height(4).Radius(2).
					FocusRing(false).Label(fmt.Sprintf("第 %d 页", i+1))
				col := ui.RGBA(255, 240, 224, 0.22)
				if i <= a.reportSlide {
					col = reportAmber
				}
				seg.Background(col)
				if seg.Clicked() {
					a.reportSlide = i
					a.redraw()
				}
			}
		})
		// Title, privacy badge, and close button.
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			title := "年度听歌报告"
			if a.reportData != nil {
				title = a.reportData.Campaign.Title
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Grow(1).Children(func() {
				ui.Icon(c, iconSparkle).Size(18, 18).TextColor(reportGold)
				ui.Text(c, title).FontSize(15).FontWeight(700).TextColor(reportInk)
				ui.Box(c).Padding(3, 10).Radius(radiusPill).Background(ui.RGBA(255, 240, 224, 0.1)).Children(func() {
					ui.Text(c, "纯本机数据生成 · 零云端上传").FontSize(12).TextColor(reportMuted)
				})
			})
			closeBtn := ui.ButtonBase(c.Key("close-annual-report")).Size(36, 36).Radius(radiusPill).
				Center().FocusRing(false).Label("关闭年度报告")
			cbg := ui.RGBA(255, 255, 255, 0.08)
			if closeBtn.Hovered() {
				cbg = ui.RGBA(255, 255, 255, 0.18)
			}
			closeBtn.Background(closeBtn.AnimateColor("bg", cbg, hoverFade)).Children(func() {
				ui.Icon(c, iconX).Size(16, 16).TextColor(reportInk)
			})
			if closeBtn.Clicked() {
				a.closeAnnualReport()
			}
		})
	})
}

func (a *app) reportBottomNav(c *ui.Context) {
	n := a.reportSlideCount()
	ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		if a.reportSlide > 0 {
			a.reportGhostButton(c, "report-prev", "上一页", a.reportPrev)
		} else {
			ui.Box(c).Width(84)
		}
		ui.Text(c, fmt.Sprintf("%d / %d", a.reportSlide+1, n)).FontSize(13).TextColor(reportFaint).FontFeatures("tnum")
		if a.reportSlide < n-1 {
			a.reportGoldButton(c, "report-next", "下一页", a.reportNext)
		} else {
			a.reportGhostButton(c, "report-done", "完成", a.closeAnnualReport)
		}
	})
}

func (a *app) reportSlideBody(c *ui.Context, rep *report.Report, slide int) {
	switch rep.Tier {
	case report.TierEmpty:
		if slide == 0 {
			a.reportSlideCover(c, rep)
		} else {
			a.reportSlideEmpty(c, rep)
		}
	case report.TierLite:
		switch slide {
		case 0:
			a.reportSlideCover(c, rep)
		case 1:
			a.reportSlideOverview(c, rep)
		case 2:
			a.reportSlideAnnualTrack(c, rep)
		default:
			a.reportSlideSummary(c, rep)
		}
	default:
		switch slide {
		case 0:
			a.reportSlideCover(c, rep)
		case 1:
			a.reportSlideOverview(c, rep)
		case 2:
			a.reportSlideAnnualTrack(c, rep)
		case 3:
			a.reportSlideTopList(c, rep)
		case 4:
			a.reportSlideClock(c, rep)
		case 5:
			a.reportSlideMonthsAndSources(c, rep)
		default:
			a.reportSlideSummary(c, rep)
		}
	}
}

func (a *app) reportSlideCover(c *ui.Context, rep *report.Report) {
	ui.Column(c).Center().Gap(18).Padding(24).Children(func() {
		if rep.Campaign.Badge != "" {
			ui.Box(c).Padding(5, 14).Radius(radiusPill).Background(ui.RGBA(242, 184, 102, 0.2)).
				Border(1, ui.RGBA(242, 184, 102, 0.4)).Children(func() {
				ui.Text(c, rep.Campaign.Badge).FontSize(13).FontWeight(600).TextColor(reportGold)
			})
		}
		ui.Text(c, fmt.Sprintf("%d", rep.Campaign.Year)).FontSize(88).FontWeight(800).
			TextColor(reportGold).LetterSpacing(-2).LineHeight(1.05).FontFeatures("tnum")
		ui.Text(c, rep.Campaign.Title).FontSize(34).FontWeight(800).LetterSpacing(-0.6).LineHeight(1.18).TextColor(reportInk)
		ui.Text(c, rep.Campaign.Subtitle).FontSize(16).TextColor(reportMuted)
		ui.Box(c).Height(12)
		a.reportGoldButton(c, "report-start", "翻开这一年的声音", a.reportNext)
	})
}

func (a *app) reportSlideEmpty(c *ui.Context, rep *report.Report) {
	ui.Column(c).Center().Gap(16).Padding(32).Radius(radiusPanel).
		Background(reportCardBG).Border(1, reportCardEd).Children(func() {
		ui.Icon(c, iconHeadset).Size(42, 42).TextColor(reportGold)
		ui.Text(c, fmt.Sprintf("本机还没有 %d 年的听歌足迹", rep.Campaign.Year)).
			FontSize(24).FontWeight(700).LetterSpacing(-0.4).LineHeight(1.2).TextColor(reportInk)
		ui.Text(c, "MyGo 云音乐严格只在本机记录本客户端内播放的曲目，绝不上传云端。\n从现在起，你听过的每一首歌都会安安静静保存在你的硬盘里，明年春节前为你呈现完整的年度回响。").
			FontSize(15).TextColor(reportMuted).LineHeight(1.6).MaxWidth(640)
		ui.Box(c).Height(6)
		a.reportGoldButton(c, "report-empty-close", "去听几首歌", a.closeAnnualReport)
	})
}

func (a *app) reportSlideOverview(c *ui.Context, rep *report.Report) {
	ui.Column(c).Gap(22).Width(760).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, fmt.Sprintf("%d 年，你与音乐相伴了", rep.Campaign.Year)).FontSize(18).TextColor(reportMuted)
			ui.Text(c, report.FormatDurationCN(rep.TotalDuration)).FontSize(50).FontWeight(800).
				LetterSpacing(-1.0).LineHeight(1.1).TextColor(reportGold).FontFeatures("tnum")
		})
		ui.Row(c).Gap(16).Children(func() {
			a.reportStatTile(c, "累计播放", fmt.Sprintf("%d 次", rep.TotalPlays), fmt.Sprintf("涵盖 %d 首不同曲目", rep.UniqueTracks))
			a.reportStatTile(c, "有音乐陪伴", fmt.Sprintf("%d 天", rep.ActiveDays), fmt.Sprintf("最长连续 %d 天", rep.LongestStreakDays))
			a.reportStatTile(c, "遇见歌手", fmt.Sprintf("%d 位", rep.UniqueArtists), fmt.Sprintf("最常在%s听歌", rep.PeakPeriodLabel))
		})
		if rep.FirstPlay != nil {
			ui.Row(c).Padding(16, 20).Radius(radiusCard).Background(reportCardBG).Border(1, reportCardEd).
				AlignItems(ui.Center).Gap(14).Children(func() {
				ui.Icon(c, iconNote).Size(22, 22).TextColor(reportAmber).Shrink(0)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, fmt.Sprintf("%s %s · 这一年在本客户端听的第一首歌", rep.FirstPlay.Date, rep.FirstPlay.Clock)).
						FontSize(13).FontFeatures("tnum").TextColor(reportFaint)
					ui.Text(c, fmt.Sprintf("《%s》— %s", rep.FirstPlay.Track.Name, rep.FirstPlay.Track.Artist)).
						FontSize(16).FontWeight(600).TextColor(reportInk).SingleLine()
				})
			})
		}
	})
}

func (a *app) reportSlideAnnualTrack(c *ui.Context, rep *report.Report) {
	if rep.AnnualTrack == nil {
		a.reportSlideEmpty(c, rep)
		return
	}
	tr := *rep.AnnualTrack
	ui.Column(c).Gap(22).Width(760).Children(func() {
		ui.Text(c, "年度单曲").FontSize(16).FontWeight(600).TextColor(reportAmber)
		ui.Row(c).Padding(26).Radius(radiusPanel).Background(reportCardBG).Border(1, reportCardEd).
			Gap(28).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(172, 172).Radius(16).Clip().Shrink(0).
				Background(ui.RGBA(255, 255, 255, 0.08)).Children(func() {
				if tr.Cover != "" {
					a.coverFill(c, tr.Cover, 400, 16)
				} else {
					ui.Box(c).Fill().Center().Children(func() {
						ui.Icon(c, iconNote).Size(52, 52).TextColor(reportGold)
					})
				}
			})
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(10).Children(func() {
				ui.Text(c, tr.Name).FontSize(30).FontWeight(800).LetterSpacing(-0.6).TextColor(reportInk).MaxLines(2).LineHeight(1.2)
				if tr.Artist != "" {
					ui.Text(c, tr.Artist).FontSize(17).TextColor(reportMuted).SingleLine()
				}
				ui.Text(c, fmt.Sprintf("这一年一共听了 %d 次，累计 %s", tr.Plays, report.FormatDurationCN(tr.Duration))).
					FontSize(15).FontFeatures("tnum").TextColor(reportGold)
				if tr.MaxOneDay >= 3 {
					ui.Text(c, fmt.Sprintf("%s 那天循环了 %d 遍，大概是很特别的一天吧", tr.MaxDayDate, tr.MaxOneDay)).
						FontSize(13).FontFeatures("tnum").TextColor(reportMuted)
				}
				ui.Row(c).Margin(6, 0, 0, 0).Children(func() {
					a.reportGoldButton(c, "play-annual-track", "重温这首歌", func() {
						a.playReportTrack(tr)
					})
				})
			})
		})
		if rep.SingleDayRepeat != nil && rep.SingleDayRepeat.Track.TrackKey != tr.TrackKey {
			sr := rep.SingleDayRepeat
			ui.Row(c).Padding(14, 18).Radius(radiusCard).Background(reportCardBG).Border(1, reportCardEd).
				AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Icon(c, iconRepeat1).Size(18, 18).TextColor(reportAmber)
				ui.Text(c, fmt.Sprintf("单日最高单曲循环：%s 循环了 %d 遍《%s》", sr.Date, sr.Plays, sr.Track.Name)).
					FontSize(14).FontFeatures("tnum").TextColor(reportInk).SingleLine()
			})
		}
	})
}

func (a *app) reportSlideTopList(c *ui.Context, rep *report.Report) {
	ui.Row(c).Gap(22).Width(780).AlignItems(ui.Stretch).Children(func() {
		// Left: Top 5 tracks
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Padding(22).Radius(radiusPanel).
			Background(reportCardBG).Border(1, reportCardEd).Gap(12).Children(func() {
			ui.Text(c, "年度最爱 Top 5 单曲").FontSize(17).FontWeight(700).TextColor(reportGold)
			limit := min(5, len(rep.TopTracks))
			maxPlays := 1
			if limit > 0 {
				maxPlays = max(1, rep.TopTracks[0].Plays)
			}
			for i := range limit {
				tr := rep.TopTracks[i]
				ratio := float32(tr.Plays) / float32(maxPlays)
				ui.Column(c.Key(tr.TrackKey)).Gap(5).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Text(c, fmt.Sprintf("%d", i+1)).Width(18).FontSize(14).FontWeight(700).
							TextColor(reportAmber).FontFeatures("tnum")
						ui.Text(c, tr.Name).FontSize(15).FontWeight(600).TextColor(reportInk).
							Grow(1).Shrink(1).MinWidth(0).SingleLine()
						ui.Text(c, fmt.Sprintf("%d 次", tr.Plays)).FontSize(13).TextColor(reportMuted).FontFeatures("tnum")
					})
					ui.Box(c).Height(5).Radius(3).Background(ui.RGBA(255, 240, 224, 0.1)).Draw(func(p *ui.Painter, r ui.Rect) {
						p.Fill(ui.Rect{X: r.X, Y: r.Y, W: max(8, r.W*ratio), H: r.H}, reportAmber, 3)
					})
				})
			}
		})
		// Right: Top artists
		ui.Column(c).Width(280).Shrink(0).Padding(22).Radius(radiusPanel).
			Background(reportCardBG).Border(1, reportCardEd).Gap(12).Children(func() {
			ui.Text(c, "年度最常听歌手").FontSize(17).FontWeight(700).TextColor(reportGold)
			if len(rep.TopArtists) == 0 {
				ui.Text(c, "暂无歌手统计").FontSize(14).TextColor(reportMuted)
			}
			for i, ar := range rep.TopArtists {
				ui.Row(c.Key(ar.Name)).AlignItems(ui.Center).Gap(10).Padding(6, 0).Children(func() {
					ui.Box(c).Size(28, 28).Radius(14).Background(ui.RGBA(242, 184, 102, 0.18)).Center().Shrink(0).Children(func() {
						ui.Text(c, fmt.Sprintf("%d", i+1)).FontSize(13).FontWeight(700).TextColor(reportGold).FontFeatures("tnum")
					})
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, ar.Name).FontSize(15).FontWeight(600).TextColor(reportInk).SingleLine()
						ui.Text(c, fmt.Sprintf("%d 次 · %s", ar.Plays, report.FormatDurationCN(ar.Duration))).
							FontSize(12).TextColor(reportMuted).SingleLine()
					})
				})
			}
		})
	})
}

func (a *app) reportSlideClock(c *ui.Context, rep *report.Report) {
	ui.Column(c).Gap(20).Width(760).Children(func() {
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, "你的声音作息").FontSize(16).FontWeight(600).TextColor(reportAmber)
			ui.Text(c, fmt.Sprintf("最常在 %02d:00（%s）戴上耳机", rep.PeakHour, rep.PeakPeriodLabel)).
				FontSize(28).FontWeight(800).LetterSpacing(-0.5).LineHeight(1.2).FontFeatures("tnum").TextColor(reportInk)
		})
		// 24-hour distribution bar chart drawn directly on a Canvas/Painter.
		ui.Column(c).Padding(20, 22).Radius(radiusPanel).Background(reportCardBG).Border(1, reportCardEd).Gap(10).Children(func() {
			ui.Text(c, "24 小时听歌分布").FontSize(13).TextColor(reportMuted)
			hourly := rep.Hourly
			peak := rep.PeakHour
			ui.Box(c).Height(130).Draw(func(p *ui.Painter, r ui.Rect) {
				maxV := 1
				for _, v := range hourly {
					if v > maxV {
						maxV = v
					}
				}
				gap := float32(6)
				bw := (r.W - gap*23) / 24
				for h, v := range hourly {
					frac := float32(v) / float32(maxV)
					bh := max(4, (r.H-8)*frac)
					col := ui.RGBA(255, 224, 178, 0.32)
					if h == peak {
						col = reportGold
					} else if h < 5 && v > 0 {
						col = ui.Hex("#D9535F")
					}
					x := r.X + float32(h)*(bw+gap)
					p.Fill(ui.Rect{X: x, Y: r.Y + r.H - bh, W: max(2, bw), H: bh}, col, 3)
				}
			})
			ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
				for _, label := range []string{"00:00", "06:00", "12:00", "18:00", "23:00"} {
					ui.Text(c, label).FontSize(12).TextColor(reportFaint).FontFeatures("tnum")
				}
			})
		})
		if rep.LatestNightPlay != nil {
			ln := rep.LatestNightPlay
			ui.Row(c).Padding(16, 20).Radius(radiusCard).Background(reportCardBG).Border(1, reportCardEd).
				AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Icon(c, iconSparkle).Size(20, 20).TextColor(reportGold).Shrink(0)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, fmt.Sprintf("这一年有 %d 次深夜听歌 · 最晚的一次在 %s 凌晨 %s", rep.LateNightCount, ln.Date, ln.Clock)).
						FontSize(13).FontFeatures("tnum").TextColor(reportAmber)
					ui.Text(c, fmt.Sprintf("那天陪你到深夜的是《%s》— %s", ln.Track.Name, ln.Track.Artist)).
						FontSize(16).FontWeight(600).TextColor(reportInk).SingleLine()
				})
			})
		} else if rep.BusiestDay != nil {
			bd := rep.BusiestDay
			ui.Row(c).Padding(16, 20).Radius(radiusCard).Background(reportCardBG).Border(1, reportCardEd).
				AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Icon(c, iconHeadset).Size(20, 20).TextColor(reportGold)
				ui.Text(c, fmt.Sprintf("听歌最多的一天是 %s，一共听了 %d 次（%s）", bd.Date, bd.Plays, report.FormatDurationCN(bd.Duration))).
					FontSize(15).FontFeatures("tnum").TextColor(reportInk)
			})
		}
	})
}

func (a *app) reportSlideMonthsAndSources(c *ui.Context, rep *report.Report) {
	ui.Column(c).Gap(20).Width(760).Children(func() {
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, "四季足迹与多源版图").FontSize(16).FontWeight(600).TextColor(reportAmber)
			headline := "你的年度音乐版图"
			if rep.PeakMonth > 0 {
				headline = fmt.Sprintf("%d 月是你听歌最热烈的月份", rep.PeakMonth)
			}
			ui.Text(c, headline).FontSize(28).FontWeight(800).LetterSpacing(-0.5).LineHeight(1.2).TextColor(reportInk)
		})
		// 12-month bar chart
		ui.Column(c).Padding(18, 22).Radius(radiusPanel).Background(reportCardBG).Border(1, reportCardEd).Gap(10).Children(func() {
			monthly := rep.Monthly
			peakM := rep.PeakMonth
			ui.Box(c).Height(110).Draw(func(p *ui.Painter, r ui.Rect) {
				maxV := 1
				for _, m := range monthly {
					if m.Plays > maxV {
						maxV = m.Plays
					}
				}
				gap := float32(12)
				bw := (r.W - gap*11) / 12
				for i, m := range monthly {
					frac := float32(m.Plays) / float32(maxV)
					bh := max(4, (r.H-8)*frac)
					col := ui.RGBA(255, 224, 178, 0.30)
					if m.Month == peakM {
						col = reportGold
					}
					x := r.X + float32(i)*(bw+gap)
					p.Fill(ui.Rect{X: x, Y: r.Y + r.H - bh, W: max(4, bw), H: bh}, col, 4)
				}
			})
			ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
				for m := 1; m <= 12; m++ {
					ui.Text(c, fmt.Sprintf("%d月", m)).FontSize(12).TextColor(reportFaint).FontFeatures("tnum")
				}
			})
		})
		// Three-source breakdown (NetEase + Local + Bilibili)
		ui.Column(c).Padding(18, 22).Radius(radiusPanel).Background(reportCardBG).Border(1, reportCardEd).Gap(12).Children(func() {
			ui.Text(c, "本客户端音源构成").FontSize(14).FontWeight(600).TextColor(reportGold)
			sources := rep.Sources
			ui.Box(c).Height(12).Radius(6).Clip().Background(ui.RGBA(255, 255, 255, 0.08)).Draw(func(p *ui.Painter, r ui.Rect) {
				x := r.X
				for _, s := range sources {
					w := r.W * float32(s.Share)
					if w < 2 {
						continue
					}
					p.Fill(ui.Rect{X: x, Y: r.Y, W: w, H: r.H}, sourceColor(s.Source), 0)
					x += w
				}
			})
			ui.Row(c).Gap(20).Wrap().Children(func() {
				for _, s := range sources {
					ui.Row(c.Key(s.Source)).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Box(c).Size(10, 10).Radius(5).Background(sourceColor(s.Source))
						ui.Text(c, fmt.Sprintf("%s %.0f%%（%d 次）", s.Label, s.Share*100, s.Plays)).
							FontSize(14).TextColor(reportInk).FontFeatures("tnum")
					})
				}
			})
		})
	})
}

func (a *app) reportSlideSummary(c *ui.Context, rep *report.Report) {
	ui.Column(c).Gap(20).Width(760).Children(func() {
		ui.Column(c).Padding(28).Radius(radiusPanel).Background(reportCardBG).Border(1, ui.RGBA(242, 184, 102, 0.35)).
			Gap(14).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, fmt.Sprintf("%d 年度音乐关键词", rep.Campaign.Year)).FontSize(14).FontWeight(600).TextColor(reportAmber)
				ui.Text(c, "MyGo 云音乐 · 纯本机统计").FontSize(12).TextColor(reportFaint)
			})
			ui.Text(c, rep.Persona.Title).FontSize(40).FontWeight(800).LetterSpacing(-0.8).LineHeight(1.15).TextColor(reportGold)
			ui.Text(c, rep.Persona.Tagline).FontSize(16).TextColor(reportInk).LineHeight(1.5)
			ui.Row(c).Gap(8).Wrap().Children(func() {
				for _, tag := range rep.Persona.Tags {
					ui.Box(c.Key(tag)).Padding(4, 12).Radius(radiusPill).
						Background(ui.RGBA(242, 184, 102, 0.16)).Border(1, ui.RGBA(242, 184, 102, 0.32)).Children(func() {
						ui.Text(c, tag).FontSize(13).FontWeight(600).TextColor(reportGold)
					})
				}
			})
			ui.Box(c).Height(1).Background(reportCardEd).Margin(4, 0)
			ui.Row(c).Gap(24).Children(func() {
				a.reportMiniMetric(c, "听歌时长", report.FormatDurationCN(rep.TotalDuration))
				a.reportMiniMetric(c, "累计播放", fmt.Sprintf("%d 次", rep.TotalPlays))
				if rep.AnnualTrack != nil {
					a.reportMiniMetric(c, "年度单曲", "《"+rep.AnnualTrack.Name+"》")
				}
				if len(rep.TopArtists) > 0 {
					a.reportMiniMetric(c, "最爱歌手", rep.TopArtists[0].Name)
				}
			})
		})
		ui.Row(c).Gap(12).Justify(ui.Center).Children(func() {
			exportLabel := "保存年度海报 PNG"
			if a.reportExporting {
				exportLabel = "正在生成海报…"
			}
			btnExport := ui.ButtonBase(c.Key("export-report-poster")).Height(40).PaddingX(20).Radius(radiusPill).
				Center().FocusRing(false).Disabled(a.reportExporting).Label("保存年度海报").TextColor(ui.Hex("#2A1015"))
			bg := reportAmber
			if btnExport.Hovered() {
				bg = reportGold
			}
			btnExport.Background(btnExport.AnimateColor("bg", bg, hoverFade)).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconDownload).Size(16, 16)
					ui.Text(c, exportLabel).FontSize(14).FontWeight(700)
				})
			})
			if btnExport.Clicked() {
				a.exportReportPoster()
			}

			if len(rep.NetEaseTopTrackIDs(20)) > 0 {
				plLabel := "生成网易云年度歌单"
				if a.reportSavingPL {
					plLabel = "正在创建歌单…"
				}
				btnPL := ui.ButtonBase(c.Key("create-report-playlist")).Height(40).PaddingX(20).Radius(radiusPill).
					Center().FocusRing(false).Disabled(a.reportSavingPL).Label("生成网易云年度歌单").TextColor(reportInk)
				pbg := ui.RGBA(255, 240, 224, 0.12)
				if btnPL.Hovered() {
					pbg = ui.RGBA(255, 240, 224, 0.22)
				}
				btnPL.Background(btnPL.AnimateColor("bg", pbg, hoverFade)).Border(1, reportCardEd).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, iconCollect).Size(16, 16)
						ui.Text(c, plLabel).FontSize(14).FontWeight(600)
					})
				})
				if btnPL.Clicked() {
					a.createReportPlaylist()
				}
			}
		})
	})
}

// reportPosterView renders the standalone 900x1600 vertical PNG poster exported
// to disk for sharing.
func (a *app) reportPosterView(c *ui.Context, rep *report.Report) {
	ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
		paintReportBackdrop(p, r, 0)
		// Decorative subtle inner frame.
		p.Stroke(ui.Rect{X: 28, Y: 28, W: r.W - 56, H: r.H - 56}, ui.RGBA(242, 184, 102, 0.25), 24, 1.5)
	}).Children(func() {
		ui.Column(c).Fill().Padding(72, 64).Gap(32).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconSparkle).Size(28, 28).TextColor(reportGold)
					ui.Text(c, "MyGo 云音乐").FontSize(24).FontWeight(700).TextColor(reportInk)
				})
				ui.Box(c).Padding(6, 16).Radius(radiusPill).Background(ui.RGBA(242, 184, 102, 0.2)).Children(func() {
					ui.Text(c, rep.Campaign.Badge).FontSize(16).FontWeight(600).TextColor(reportGold)
				})
			})

			ui.Column(c).Gap(8).Children(func() {
				ui.Text(c, fmt.Sprintf("%d 年度听歌报告", rep.Campaign.Year)).FontSize(54).FontWeight(800).LetterSpacing(-1.2).LineHeight(1.12).TextColor(reportGold)
				ui.Text(c, rep.Persona.Title).FontSize(40).FontWeight(800).LetterSpacing(-0.8).LineHeight(1.15).TextColor(reportInk)
				ui.Text(c, rep.Persona.Tagline).FontSize(22).TextColor(reportMuted).LineHeight(1.5)
			})

			// Core stats card
			ui.Row(c).Gap(20).Children(func() {
				posterStatCard(c, "听歌总时长", report.FormatDurationCN(rep.TotalDuration))
				posterStatCard(c, "累计播放", fmt.Sprintf("%d 次", rep.TotalPlays))
				posterStatCard(c, "相伴天数", fmt.Sprintf("%d 天", rep.ActiveDays))
			})

			if rep.AnnualTrack != nil {
				ui.Column(c).Padding(30).Radius(24).Background(reportCardBG).Border(1.5, reportCardEd).Gap(10).Children(func() {
					ui.Text(c, "年度最爱单曲").FontSize(20).FontWeight(600).TextColor(reportAmber)
					ui.Text(c, rep.AnnualTrack.Name).FontSize(36).FontWeight(800).LetterSpacing(-0.7).LineHeight(1.18).TextColor(reportInk).MaxLines(2)
					ui.Text(c, fmt.Sprintf("%s · 全年循环 %d 次（%s）", rep.AnnualTrack.Artist, rep.AnnualTrack.Plays, report.FormatDurationCN(rep.AnnualTrack.Duration))).
						FontSize(20).FontFeatures("tnum").TextColor(reportMuted)
				})
			}

			if len(rep.TopTracks) > 0 {
				ui.Column(c).Padding(30).Radius(24).Background(reportCardBG).Border(1.5, reportCardEd).Gap(16).Children(func() {
					ui.Text(c, "年度 Top 5 单曲").FontSize(22).FontWeight(700).TextColor(reportGold)
					limit := min(5, len(rep.TopTracks))
					for i := range limit {
						tr := rep.TopTracks[i]
						ui.Row(c).AlignItems(ui.Center).Gap(14).Children(func() {
							ui.Text(c, fmt.Sprintf("%02d", i+1)).Width(36).FontSize(22).FontWeight(800).TextColor(reportAmber).FontFeatures("tnum")
							ui.Text(c, tr.Name).FontSize(22).FontWeight(600).TextColor(reportInk).Grow(1).Shrink(1).MinWidth(0).SingleLine()
							ui.Text(c, fmt.Sprintf("%d 次", tr.Plays)).FontSize(20).TextColor(reportMuted).FontFeatures("tnum")
						})
					}
				})
			}

			if len(rep.Sources) > 0 {
				ui.Column(c).Padding(26, 30).Radius(24).Background(reportCardBG).Border(1.5, reportCardEd).Gap(14).Children(func() {
					ui.Text(c, "音源版图").FontSize(20).FontWeight(700).TextColor(reportGold)
					ui.Row(c).Gap(28).Wrap().Children(func() {
						for _, s := range rep.Sources {
							ui.Text(c, fmt.Sprintf("%s %.0f%%", s.Label, s.Share*100)).FontSize(20).TextColor(reportInk).FontFeatures("tnum")
						}
					})
				})
			}

			ui.Box(c).Grow(1)
			ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "全部数据仅留存用户本机 · 不上传云端").FontSize(18).TextColor(reportFaint)
				ui.Text(c, "mygo-cloudmusic").FontSize(18).FontWeight(600).TextColor(reportAmber)
			})
		})
	})
}

func posterStatCard(c *ui.Context, label, value string) {
	ui.Column(c).Grow(1).Padding(24).Radius(20).Background(reportCardBG).Border(1.5, reportCardEd).Gap(8).Children(func() {
		ui.Text(c, label).FontSize(18).TextColor(reportMuted)
		ui.Text(c, value).FontSize(30).FontWeight(800).TextColor(reportGold).SingleLine().FontFeatures("tnum")
	})
}

func (a *app) reportStatTile(c *ui.Context, title, value, sub string) {
	ui.Column(c).Grow(1).Padding(20).Radius(radiusCard).Background(reportCardBG).Border(1, reportCardEd).Gap(6).Children(func() {
		ui.Text(c, title).FontSize(14).TextColor(reportMuted)
		ui.Text(c, value).FontSize(30).FontWeight(800).TextColor(reportInk).FontFeatures("tnum")
		ui.Text(c, sub).FontSize(13).TextColor(reportFaint).SingleLine()
	})
}

func (a *app) reportMiniMetric(c *ui.Context, label, value string) {
	ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(reportFaint)
		ui.Text(c, value).FontSize(15).FontWeight(700).TextColor(reportInk).SingleLine()
	})
}

func (a *app) reportGoldButton(c *ui.Context, key, label string, action func()) {
	b := ui.ButtonBase(c.Key(key)).Height(38).PaddingX(22).Radius(radiusPill).
		Center().FocusRing(false).Label(label).TextColor(ui.Hex("#2A1015"))
	bg := reportAmber
	if b.Hovered() {
		bg = reportGold
	}
	b.Background(b.AnimateColor("bg", bg, hoverFade)).Children(func() {
		ui.Text(c, label).FontSize(14).FontWeight(700).SingleLine()
	})
	if b.Clicked() && action != nil {
		action()
	}
}

func (a *app) reportGhostButton(c *ui.Context, key, label string, action func()) {
	b := ui.ButtonBase(c.Key(key)).Height(38).PaddingX(18).Radius(radiusPill).
		Center().FocusRing(false).Label(label).TextColor(reportInk)
	bg := ui.RGBA(255, 240, 224, 0.10)
	if b.Hovered() {
		bg = ui.RGBA(255, 240, 224, 0.20)
	}
	b.Background(b.AnimateColor("bg", bg, hoverFade)).Border(1, reportCardEd).Children(func() {
		ui.Text(c, label).FontSize(14).FontWeight(600).SingleLine()
	})
	if b.Clicked() && action != nil {
		action()
	}
}

func sourceColor(src string) ui.Color {
	switch src {
	case history.SourceLocal:
		return reportGold
	case history.SourceBili:
		return ui.Hex("#FB7299")
	default:
		return ui.Hex("#E64545")
	}
}
