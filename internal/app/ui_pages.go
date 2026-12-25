package app

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// pagePad is the room a page keeps at its sides, and the pages of cards,
// tracks and skeletons alike take it, that their content lines up as one
// goes from one page to another.
const pagePad = 40

// The type of a page's head: the line saying what it is, over its title.
// The pages of a song, an album and a person name them in the same size and
// weight, and the sections under them read as one smaller size.
const (
	headTitle = 30
	headSub   = 14
	sectionAt = 20
)

// columns returns how many cards of at least min DIPs fit across the page.
func (a *app) columns(c *ui.Context, min float32) int {
	return columnsOf(a.pageWidth(c), min)
}

// columnsOf returns how many cards of at least min DIPs fit in width.
func columnsOf(width, min float32) int {
	return max(2, int((width+20)/(min+20)))
}

// pageMaxWidth is how wide a page's column of content grows before it
// stops: on a window much wider than it is tall, a column as wide as the
// page would stretch every banner on it out of shape, a card five times as
// wide as it is tall.
const pageMaxWidth = 1680

// pageRoom is the height a page has to show what it lists: the window less
// the bar over it, the player's under it, and the page's own gaps.
func (a *app) pageRoom(c *ui.Context) float32 {
	_, h := c.Size()
	top, bottom := a.insets(c)
	return max(160, h-top-bottom-2*pageGap)
}

// pageWidth is how wide a page's content column is: the page's own width
// where the window has it, and there, where the window is much wider than
// it is tall, about twice its height: as wide as what it shows stays in
// shape. Between 1000 and pageMaxWidth, as wide pages with room for it.
func (a *app) pageWidth(c *ui.Context) float32 {
	w, _ := c.Size()
	room := w - a.sidebarWidth() - 2*pagePad
	// Whole DIPs: a column of half a pixel draws its letters blurry.
	return floor32(min(room, min(max(1.85*a.pageRoom(c), 1000), pageMaxWidth)))
}

// pagePadX is the room a page leaves at either side: pagePad, and more
// where the window is wide enough that the page's column stops growing,
// which centers the column in the page.
func (a *app) pagePadX(c *ui.Context) float32 {
	w, _ := c.Size()
	return max(pagePad, floor32((w-a.sidebarWidth()-a.pageWidth(c))/2))
}

// floor32 returns v rounded down to a whole DIP.
func floor32(v float32) float32 { return float32(math.Floor(float64(v))) }

func (a *app) heading(c *ui.Context, title, sub string) {
	ui.Column(c).Gap(4).Margin(0, 0, 18, 0).Children(func() {
		ui.Text(c, title).FontSize(headTitle).FontWeight(800).LetterSpacing(-0.6).LineHeight(1.2)
		if sub != "" {
			ui.Text(c, sub).FontSize(headSub).TextColor(a.pal.faint).LetterSpacing(0.4)
		}
	})
}

func (a *app) section(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(sectionAt).FontWeight(700).LetterSpacing(-0.3).Margin(32, 0, 12, 0)
}

func (a *app) homePage(c *ui.Context) {
	loading := a.homeLoading
	if !loading && a.homeErr != "" && len(a.recPlaylists) == 0 {
		a.centered(c, a.homeErr, a.loadHome)
		return
	}
	now := c.Now()
	top, bottom := a.insets(c)
	pad, width := a.pagePadX(c), a.pageWidth(c)
	// Padding top+pageGap (75px on Windows) aligns the Daily card's top edge
	// with the sidebar's first nav item ("为你推荐", at 74px).
	ui.Scroll(c.Key("home")).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, pad, bottom+48, pad).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		a.homeCampaignBanner(c)
		if loading && len(a.daily) == 0 {
			a.pageShimmer(c).bone(c.Key("daily"), dailyRadius).Height(a.dailyCardHeight(c))
		} else {
			a.dailyCard(c, now)
		}

		if len(a.recPlaylists) > 0 {
			a.section(c, "推荐歌单")
			ui.Grid(c).Columns(columnsOf(width, 168)).GapX(20).GapY(24).Children(func() {
				for i := range a.recPlaylists {
					a.playlistCard(c.Key(a.recPlaylists[i].ID), &a.recPlaylists[i])
				}
			})
		} else if loading && a.profile != nil {
			a.section(c, "推荐歌单")
			a.playlistCardsSkeleton(c.Key("rec"), a.pageShimmer(c), columnsOf(width, 168), 168, false)
		}

		a.homeBiliSection(c, width)
	})
}

// homeBiliSection fills the lower part of the Home page with one unified
// Bilibili section combining followed uploaders and a single row of their
// latest video playlists (or saved Bilibili playlists), with a single "更多"
// entry to avoid duplicate section actions.
func (a *app) homeBiliSection(c *ui.Context, width float32) {
	kept := a.biliKept()
	if len(a.follows) == 0 && len(a.biliFeed) == 0 && len(kept) == 0 {
		return
	}
	if len(a.follows) > 0 && len(a.biliFeed) == 0 && !a.biliLoadingFeed && a.biliPulled.IsZero() {
		a.refreshBiliFeed()
	}
	p := a.pal
	ui.Row(c).AlignItems(ui.Center).Margin(32, 0, 14, 0).Children(func() {
		ui.Text(c, "哔哩哔哩").FontSize(sectionAt).FontWeight(700).LetterSpacing(-0.3).Grow(1)
		btn := ui.ButtonBase(c.Key("more-bili")).Padding(4, 0, 4, 8).Radius(radiusRow).FocusRing(false).Label("查看全部哔哩哔哩")
		fg := p.faint
		if btn.Hovered() {
			fg = p.text
		}
		btn.TextColor(btn.AnimateColor("fg", fg, hoverFade)).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(2).Children(func() {
				ui.Text(c, "更多").FontSize(13)
				ui.Icon(c, iconForward).Size(13, 13)
			})
		})
		if btn.Clicked() {
			a.biliFilter = 0
			a.open(route{page: pageBili})
		}
	})
	if len(a.follows) > 0 {
		limit := min(len(a.follows), 12)
		// Offset by -5px so the 50px avatar inside each 60px cell aligns flush
		// with the left edge of the section title and the cards below.
		ui.Row(c).Wrap().Gap(16).Margin(0, 0, 18, -5).Children(func() {
			for _, f := range a.follows[:limit] {
				f := f
				a.biliFollowCell(c, fmt.Sprintf("home-up-%d", f.Mid), f.Name, f.Name, "查看 "+f.Name+" 的歌单", false, false,
					ui.Transparent, ui.Transparent, func(c *ui.Context, face ui.Element) {
						ui.Box(c).Size(50, 50).Radius(radiusPill).Shadow(0, 4, 12, -4, p.cardShade).Children(func() {
							a.coverFill(c, f.Face, 180, radiusPill)
						})
					}, func() {
						a.biliFilter = f.Mid
						a.open(route{page: pageBili})
					})
			}
		})
	}
	if len(a.biliFeed) > 0 {
		cols := columnsOf(width, 220)
		shown := min(len(a.biliFeed), cols)
		gridCols := cols
		// When we have 3+ items but fewer than the grid's max columns, match the
		// column count to the items so the row aligns flush with the right edge.
		if shown >= 3 && shown < cols {
			gridCols = shown
		}
		ui.Grid(c).Columns(gridCols).GapX(20).GapY(24).Children(func() {
			for _, v := range a.biliFeed[:shown] {
				a.biliSongCard(c, v)
			}
		})
	} else if len(kept) > 0 {
		cols := columnsOf(width, 168)
		shown := min(len(kept), cols)
		gridCols := cols
		if shown >= 4 && shown < cols {
			gridCols = shown
		}
		ui.Grid(c).Columns(gridCols).GapX(20).GapY(24).Children(func() {
			for i := range shown {
				pl := kept[i]
				if a.coverCard(c.Key(fmt.Sprintf("home-bili-pl-%d", pl.ID)), pl.Name, pl.Cover, 0, fmt.Sprintf("%d 首", len(pl.Items)), func() {
					tracks := biliPlayTracks(pl)
					a.pl.PlayQueue(tracks, firstPlayable(tracks))
				}) {
					a.open(route{page: pageBiliPlaylist, id: pl.ID})
				}
			}
		})
	}
}

func weekday(t time.Time) string {
	return [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}[t.Weekday()]
}

func (a *app) chartsPage(c *ui.Context) {
	loading := len(a.charts) == 0
	if loading && !a.homeLoading {
		a.centered(c, a.homeErr, a.loadHome)
		return
	}
	top, bottom := a.insets(c)
	ui.Scroll(c.Key("charts")).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, a.pagePadX(c), bottom+48, a.pagePadX(c)).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		a.heading(c, "排行榜", "每日更新")
		if loading {
			s := a.pageShimmer(c)
			a.chartCardsSkeleton(c, s)
			a.section(c, "全部榜单")
			a.playlistCardsSkeleton(c, s, a.columns(c, 168)*2, 168, true)
			return
		}
		official := a.charts[:min(4, len(a.charts))]
		cols := min(4, max(2, a.columns(c, 260)))
		ui.Grid(c).Columns(cols).Gap(20).Children(func() {
			for i := range official {
				a.chartCard(c.Key(official[i].ID), &official[i])
			}
		})
		if len(a.charts) > 4 {
			a.section(c, "全部榜单")
			rest := a.charts[4:]
			ui.Grid(c).Columns(a.columns(c, 168)).GapX(20).GapY(24).Children(func() {
				for i := range rest {
					a.playlistCard(c.Key(rest[i].ID), &rest[i])
				}
			})
		}
	})
}

// playlistCard is a square cover with the playlist's name below: it lifts
// under the pointer, where a play button shows on it.
func (a *app) playlistCard(c *ui.Context, pl *netease.Playlist) {
	if a.coverCard(c, pl.Name, pl.Cover(), pl.PlayCount, pl.UpdateFreq, func() { a.loadPlaylist(pl.ID, true) }) {
		a.open(route{page: pagePlaylist, id: pl.ID})
	}
}

// coverCard is a playlist's card, or a podcast's: its cover, with how many
// times it was played on it, over its name and a line under that. The
// button on the cover calls play; it reports whether the rest was clicked.
func (a *app) coverCard(c *ui.Context, name, cover string, playCount float64, sub string, play func()) bool {
	return a.mediaCard(c, name, cover, playCount, sub, 1, 15, 400, play)
}

// videoCard is a video's card: a wide cover over its title and the line
// under that, as the page of Bilibili lists what uploaders posted.
func (a *app) videoCard(c *ui.Context, name, cover, sub string, play func()) bool {
	return a.mediaCard(c, name, cover, 0, sub, 16.0/9.0, 15, 400, play)
}

// mediaCard lays out the cards of a cover above its name: the cover in the
// shape aspect takes, lifting under the pointer where its play button
// shows, then the name at titleSize and titleWeight and the line under it.
func (a *app) mediaCard(c *ui.Context, name, cover string, playCount float64, sub string, aspect float32, titleSize float32, titleWeight int, play func()) bool {
	p := a.pal
	// From the top: a grid stretches the cards of a row as tall as the
	// tallest, whose name or line under it takes two lines.
	card := ui.ButtonBase(c).Column().Gap(10).AlignItems(ui.Stretch).Justify(ui.Start).FocusRing(false).Label(name)
	hovered := card.Hovered()
	card.Children(func() {
		art := ui.Box(c).AspectRatio(aspect).Radius(radiusCover)
		lift := ui.Pose{}
		if hovered {
			lift = ui.Pose{Y: -3}
		}
		shadow := art.AnimateTo("shadow", b2f(hovered), ui.Snappy)
		art.Shadow(0, 2+10*shadow, 8+20*shadow, -2-4*shadow, p.cardShade)
		art.AnimatePose(lift, ui.Snappy)
		art.Children(func() {
			a.coverFill(c, cover, 400, radiusCover)
			if playCount > 0 {
				ui.Row(c).Absolute().Top(8).Right(8).Padding(2, 7).Radius(radiusPill).Gap(3).AlignItems(ui.Center).
					Background(ui.RGBA(0, 0, 0, 0.35)).TextColor(ui.RGB(255, 255, 255)).Children(func() {
					ui.Icon(c, iconHeadset).Size(10, 10)
					ui.Text(c, plays(playCount)).FontSize(12).FontFeatures("tnum")
				})
			}
			a.coverPlayButton(c, hovered, play)
		})
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, name).FontSize(titleSize).FontWeight(titleWeight).MaxLines(2).LineHeight(1.35)
			if sub != "" {
				ui.Text(c, sub).FontSize(14).TextColor(p.faint).SingleLine()
			}
		})
	})
	return card.Clicked()
}

// coverFill fills its parent with a cover, its corners rounded by radius.
// The cover rounds itself rather than its parent clipping it: a clip moved
// by a transform, as a card lifting under the pointer, is drawn on the CPU.
func (a *app) coverFill(c *ui.Context, url string, px int, radius float32) {
	bmp := bitmap(a.art.get(netease.Sized(url, px), false))
	box := ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius)
	in := artIn(box, bmp)
	if in < 1 {
		box.Background(a.pal.hover)
	}
	box.Children(func() { artImage(c, bmp, radius, in) })
}

// coverPlayButton plays a playlist or a podcast from its card, without
// opening it.
func (a *app) coverPlayButton(c *ui.Context, shown bool, play func()) {
	b := ui.ButtonBase(c.Key("play")).Absolute().Bottom(10).Right(10).Size(38, 38).Radius(radiusPill).Center().
		Background(a.pal.accent).TextColor(a.pal.onAccent).Label("播放").FocusRing(false).
		Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, 0.3))
	pose := ui.Pose{Fade: 1, Scale: 0.8, Y: 6}
	if shown || b.Hovered() {
		pose = ui.Pose{Scale: 1}
		if b.Hovered() {
			pose.Scale = 1.08
		}
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() { ui.Icon(c, iconPlay).Size(15, 15).Margin(0, 0, 0, 2) })
	if b.Clicked() {
		play()
	}
}

// chartCard shows a chart with its top three songs beside its cover.
func (a *app) chartCard(c *ui.Context, pl *netease.Playlist) {
	p := a.pal
	card := ui.ButtonBase(c).Gap(14).Padding(12).Radius(radiusCard).AlignItems(ui.Center).FocusRing(false).Label(pl.Name)
	hovered := card.Hovered()
	bg := p.hover
	if hovered {
		bg = p.press
	}
	card.Background(card.AnimateColor("bg", bg, ui.Animation{Duration: 140 * time.Millisecond}))
	card.Children(func() {
		ui.Box(c).Size(84, 84).Radius(radiusTile).Shadow(0, 3, 10, -2, p.cardShade).Children(func() {
			a.coverFill(c, pl.Cover(), 200, radiusTile)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(5).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Baseline).Children(func() {
				ui.Text(c, pl.Name).FontSize(17).FontWeight(700).SingleLine()
				ui.Text(c, pl.UpdateFreq).FontSize(12).TextColor(p.faint).SingleLine()
			})
			for i, line := range pl.Preview {
				ui.Row(c).Gap(7).Children(func() {
					ui.Textf(c, "%d", i+1).FontSize(14).FontWeight(700).Width(10).FontFeatures("tnum").TextColor(p.faint)
					ui.RichText(c,
						ui.Span{Text: line.First},
						ui.Span{Text: "  " + line.Second, Color: p.muted},
					).FontSize(14).SingleLine().Shrink(1).MinWidth(0)
				})
			}
		})
	})
	if card.Clicked() {
		a.open(route{page: pagePlaylist, id: pl.ID})
	}
}

func (a *app) playlistPage(c *ui.Context) {
	id := a.route.id
	pl := a.playlists[id]
	if pl == nil {
		if !a.loadingPl[id] {
			a.centered(c, a.plErr[id], func() { a.loadPlaylist(id, false) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, true, func(c *ui.Context) { a.playlistHeaderSkeleton(c, s) })
		return
	}
	a.trackRows(c, pl.Tracks, true, func(c *ui.Context) { a.playlistHeader(c, pl) })
}

func (a *app) playlistHeader(c *ui.Context, pl *netease.Playlist) {
	p := a.pal
	ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 24, 0).Children(func() {
		ui.Box(c).Size(212, 212).Radius(radiusCard).Shadow(0, 18, 40, -10, p.cardShade).Children(func() {
			a.coverFill(c, pl.Cover(), 600, radiusCard)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			kind := "歌单"
			if pl.UpdateFreq != "" {
				kind = "榜单 · " + pl.UpdateFreq
			}
			ui.Text(c, kind).FontSize(headSub).FontWeight(600).TextColor(p.accent)
			ui.Text(c, pl.Name).FontSize(headTitle).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
			var meta []string
			if pl.Creator.Nickname != "" {
				meta = append(meta, pl.Creator.Nickname)
			}
			meta = append(meta, fmt.Sprintf("%d 首", len(pl.Tracks)))
			if pl.PlayCount > 0 {
				meta = append(meta, plays(pl.PlayCount)+" 次播放")
			}
			ui.Text(c, strings.Join(meta, " · ")).FontSize(16).TextColor(p.faint)
			if d := strings.TrimSpace(pl.Description); d != "" {
				a.introduction(c, d)
			}
			ui.Row(c).Wrap().Gap(10).Margin(10, 0, 0, 0).Children(func() {
				ours, playing := a.queueState(pl.Tracks)
				a.collectionPlayButton(c.Key("play"), "播放", ours, playing, func() {
					a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
				})
				a.collectionShuffleButton(c.Key("shuffle"), ours, func() {
					a.playShuffled(pl.Tracks, ours, func(start int) {
						a.pl.PlayQueue(pl.Tracks, start)
					})
				})
				if mine := a.editable(pl.ID); mine != nil {
					more := iconButton(c.Key("more"), iconMore, 18, p.muted, "更多")
					a.playlistMenu(c.Key("playlist-more"), more, mine, true)
				}
				own := a.profile != nil && (pl.Creator.UserID == a.profile.UserID ||
					slices.ContainsFunc(a.mine, func(p netease.Playlist) bool { return p.ID == pl.ID }))
				if !own {
					icon, label := iconCollect, "收藏歌单"
					if pl.Subscribed {
						icon, label = iconCheck, "取消收藏歌单"
					}
					if pillButton(c.Key("subscribe"), icon, label, p.hover.Over(p.bg), p.text).Clicked() {
						a.togglePlaylistSubscription(pl)
					}
				}
				switch {
				case pl.SpecialType != 5:
				case a.pl.Radio() == heartRadio:
					if pillButton(c.Key("heart"), iconX, "退出心动模式", p.hover.Over(p.bg), p.text).Clicked() {
						a.exitRadio()
					}
				default:
					label := "心动模式"
					if a.radioStarting == heartRadio {
						label = "正在开启…"
					}
					if pillButton(c.Key("heart"), iconHeartFill, label, p.hover.Over(p.bg), p.text).Clicked() {
						a.startHeartMode()
					}
				}
			})
		})
	})
}

// trackRows lists tracks under a header, which scrolls with them; a click
// plays the list from the track clicked.
func (a *app) trackRows(c *ui.Context, tracks []netease.Track, covers bool, header func(c *ui.Context), footer ...func(c *ui.Context)) {
	cur := a.pl.Current()
	// A song's menu can take it out of the playlist it is listed in.
	var pid int64
	if a.route.page == pagePlaylist {
		pid = a.route.id
	}
	w, _ := c.Size()
	// An album's page has no column of the album its songs are on.
	wide := w-a.sidebarWidth() > 820 && a.route.page != pageAlbum
	top, bottom := a.insets(c)
	// Rows out of view are not built, their marks with them: only mark the
	// header as scrolled past when the list built rows and omitted row 0,
	// avoiding a first-frame flash before startMark has measured bounds.
	builtAny, seenStart := false, false
	rows := len(tracks) + 1 + len(footer)
	ui.List(c.Key(keyOf(a.route)), &a.trackList, rows, func(i int) {
		builtAny = true
		if i == 0 {
			seenStart = true
			ui.Column(c).PaddingX(12).Children(func() {
				a.startMark(c)
				header(c)
			})
			return
		}
		if i > len(tracks) {
			footer[i-len(tracks)-1](c)
			return
		}
		a.trackRow(c, tracks, i-1, covers, wide, pid, cur)
	}).Grow(1).Padding(top+pageGap, a.pagePadX(c)-12, bottom+32, a.pagePadX(c)-12).ScrollbarInsets(top, 0, bottom, 0)
	if builtAny && !seenStart {
		a.underTop = true
		a.scrollY = 260
	}
}

// trackRow renders a single track entry for both virtualized track lists and
// tabbed scroll pages, keeping identical spacing, hover feedback and actions.
func (a *app) trackRow(c *ui.Context, tracks []netease.Track, i int, covers, wide bool, pid int64, cur *netease.Track) {
	p := a.pal
	tr := &tracks[i]
	playing := cur != nil && cur.ID == tr.ID
	row := ui.ButtonBase(c.Key(tr.ID)).Height(64).PaddingX(12).Gap(14).Radius(radiusRow).AlignItems(ui.Center).FocusRing(false).Label(tr.Name)
	hovered := row.Hovered()
	bg := ui.Transparent
	switch {
	case playing:
		bg = p.accent.Alpha(0.09)
	case hovered:
		bg = p.hover
	}
	row.Background(row.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond}))
	if !tr.Playable() {
		row.Opacity(0.42)
	}
	row.Children(func() {
		ui.Box(c).Width(30).Center().Children(func() {
			switch {
			case playing:
				a.nowPlayingBars(c)
			case hovered && tr.Playable():
				ui.Icon(c, iconPlay).Size(13, 13).TextColor(p.text)
			default:
				ui.Textf(c, "%d", i+1).FontSize(16).FontFeatures("tnum").TextColor(p.faint)
			}
		})
		if covers {
			a.cover(c, tr.Album.PicURL, 120, 44, radiusTile)
		}
		ui.Column(c).Grow(3).Basis(0).MinWidth(0).Gap(3).Children(func() {
			name := p.text
			if playing {
				name = p.accent
			}
			spans := []ui.Span{{Text: tr.Name, Color: name}}
			if len(tr.Alias) > 0 {
				spans = append(spans, ui.Span{Text: "（" + tr.Alias[0] + "）", Color: p.faint})
			}
			ui.RichText(c, spans...).FontSize(17).SingleLine()
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				if !tr.Playable() {
					ui.Text(c, "VIP").FontSize(12).FontWeight(800).LetterSpacing(0.6).TextColor(p.accent).Padding(0, 4).Radius(radiusTile/2).Border(1, p.accent.Alpha(0.6))
				}
				a.artistLinks(c, tr, p.faint, p.text).FontSize(15).SingleLine().Shrink(1).MinWidth(0)
				if tr.ID < 0 {
					// A video of Bilibili's: the site was asked what it
					// has for the song, and the page says what it said.
					if src := a.biliSourceOf(tr.ID); src.done {
						label, ink := "网易云无音源", p.muted
						if src.track != nil {
							label, ink = "网易云有音源", p.muted
						}
						ui.Text(c, label).FontSize(12).TextColor(ink).Padding(1, 6).Radius(radiusPill).Background(ink.Alpha(0.12)).SingleLine()
					}
				}
				if tr.Reason != "" {
					ui.Text(c, tr.Reason).FontSize(12).TextColor(p.accent).Padding(1, 6).Radius(radiusPill).Background(p.accent.Alpha(0.1)).SingleLine()
				}
			})
		})
		if wide {
			album := ui.RichText(c).Grow(2).Basis(0).MinWidth(0).FontSize(15).TextColor(p.faint).SingleLine()
			album.Children(func() {
				if tr.Album.ID == 0 {
					ui.Text(c, tr.Album.Name)
				} else {
					a.link(c.Key("album"), tr.Album.Name, p.faint, p.text, route{page: pageAlbum, id: tr.Album.ID})
				}
			})
		}
		// A liked song's heart shows; the others' ease in as the pointer is on them.
		if tr.ID > 0 {
			ui.Box(c).Size(32, 32).Center().Children(func() {
				if a.liked[tr.ID] || hovered {
					a.likeButton(c.Key("like"), tr, 18, p.faint, p.accent).Transition(ui.ElementTransition{
						Duration: 140 * time.Millisecond,
						Colors:   true,
						Enter:    &ui.Motion{Scale: 0.85},
						Exit:     &ui.Motion{Scale: 0.85},
					})
				}
			})
		}
		ui.Text(c, clock(tr.Length())).FontSize(15).FontFeatures("tnum").TextColor(p.faint).Width(52).TextAlign(ui.End)
		a.songMenu(c, row, tr, pid, p.faint)
	})
	if row.Clicked() && tr.Playable() {
		a.pl.PlayQueue(tracks, i)
	}
}

// trackListInline renders tracks inside a scrollPage pane, bleeding its hover
// pills 12px into the page margin to match trackRows alignment while keeping
// the page header and segmented tabs mounted in the same scroll container.
func (a *app) trackListInline(c *ui.Context, tracks []netease.Track, covers bool) {
	w, _ := c.Size()
	wide := w-a.sidebarWidth() > 820 && a.route.page != pageAlbum
	cur := a.pl.Current()
	ui.Column(c).Margin(0, -12).Children(func() {
		for i := range tracks {
			a.trackRow(c, tracks, i, covers, wide, 0, cur)
		}
	})
}

// trackSkeletonInline renders placeholder track rows inside a scrollPage pane.
func (a *app) trackSkeletonInline(c *ui.Context, s shimmer, covers bool) {
	w, h := c.Size()
	wide := w-a.sidebarWidth() > 820
	ui.Column(c.Key("track-skeleton")).Margin(0, -12).Children(func() {
		for i := range max(8, int(h/66)) {
			ui.Row(c.Key(i)).Height(64).Shrink(0).PaddingX(12).Gap(14).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(26).Center().Children(func() { s.text(c, 16, 1.3).Width(12) })
				if covers {
					s.bone(c, 6).Size(44, 44)
				}
				ui.Column(c).Grow(3).Basis(0).MinWidth(0).Gap(3).Children(func() {
					s.text(c, 17, 1.3).WidthPercent(boneWidth(i) * 0.8)
					s.text(c, 14, 1.3).WidthPercent(boneWidth(i+5) * 0.55)
				})
				if wide {
					ui.Box(c).Grow(2).Basis(0).MinWidth(0).Children(func() {
						s.text(c, 14, 1.3).WidthPercent(boneWidth(i+3) * 0.8)
					})
				}
				ui.Box(c).Size(32, 32)
				ui.Row(c).Width(44).Justify(ui.End).Children(func() { s.text(c, 14, 1.3).Width(30) })
			})
		}
	})
}

// nowPlayingBars dance in the row of the track playing.
func (a *app) nowPlayingBars(c *ui.Context) {
	color := a.pal.accent
	ui.Box(c).Size(16, 14).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		a.rowBars.step(p.Now(), lv, live)
		drawBars(p, r, &a.rowBars, 4, color, 2.5)
		if live || a.rowBars.group(0, player.Bands) > 0.01 {
			p.AnimationFrame()
		}
	})
}
