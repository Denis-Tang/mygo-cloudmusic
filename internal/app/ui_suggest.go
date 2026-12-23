package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// suggestDelay is how long typing pauses before suggestions are asked for.
const suggestDelay = 220 * time.Millisecond

// sidebarLogoLeft centers the 30-point toggle on the nav icons' axis (x=36.5),
// and sidebarLogoGap places the search field on the nav labels' edge (x=58).
const (
	sidebarLogoLeft  = sidebarPad + 7.5
	sidebarLogoWidth = 30
	sidebarLogoGap   = 6.5

	logoBreathPeriod   = 7 * time.Second
	logoBreathStep     = 100 * time.Millisecond
	searchBreathPeriod = 2400 * time.Millisecond
)

var (
	searchScaleSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 380 * time.Millisecond, Bounce: 0.16}}
	logoGold          = ui.Hex("#F3D99B")
	logoWarm          = ui.Hex("#E39B64")
)

// The original gold breathes toward amber; custom colors stay in their own hue.
func sidebarLogoColor(now time.Time, still bool, tint ui.Color) ui.Color {
	end, rest := tint.Mix(white, 0.26), tint
	if tint == logoGold {
		end, rest = logoWarm, logoWarm
	}
	if still {
		return rest
	}
	rem := now.UnixNano() % int64(logoBreathPeriod)
	if rem < 0 {
		rem += int64(logoBreathPeriod)
	}
	phase := float64(rem) / float64(logoBreathPeriod)
	t := float32(0.5 - 0.5*math.Cos(phase*2*math.Pi))
	return tint.Mix(end, t)
}

// suggestState is what a search may be after, as its query is typed.
type suggestState struct {
	query   string // what they are for
	items   []suggestion
	loading bool
	failed  bool
	timer   *time.Timer // waiting for typing to pause
}

// suggestion is a page a query may be after: a song's search, or an
// artist's, album's or playlist's page.
type suggestion struct {
	key          string // its option in the popup
	name, detail string
	kind         string
	route        route
}

// suggest asks for suggestions for q, once typing pauses.
func (a *app) suggest(q string) {
	s := &a.suggestions
	if q == s.query {
		return
	}
	a.dismissSuggestions()
	s.query, s.loading = q, true
	s.timer = time.AfterFunc(suggestDelay, func() {
		res, err := searchSuggest(q)
		a.post(func() {
			// Typed on, or searched since.
			if q != s.query {
				return
			}
			s.timer, s.loading, s.failed = nil, false, err != nil
			s.items = suggestionList(res)
		})
	})
}

func (a *app) dismissSuggestions() {
	s := &a.suggestions
	if s.timer != nil {
		s.timer.Stop()
	}
	*s = suggestState{}
}

// suggestionList is the first ten suggestions, the kinds in the order
// NetEase ranks them.
func suggestionList(res netease.Suggestions) []suggestion {
	byKind := map[string][]suggestion{}
	for _, t := range res.Songs {
		byKind["songs"] = append(byKind["songs"], suggestion{fmt.Sprint("song:", t.ID), t.Name, t.ArtistNames(), "单曲",
			route{page: pageSearch, query: t.Name, kind: netease.SearchSongs}})
	}
	for _, ar := range res.Artists {
		byKind["artists"] = append(byKind["artists"], suggestion{fmt.Sprint("artist:", ar.ID), ar.Name, "", "歌手",
			route{page: pageArtist, id: ar.ID}})
	}
	for _, al := range res.Albums {
		byKind["albums"] = append(byKind["albums"], suggestion{fmt.Sprint("album:", al.ID), al.Name, al.ArtistNames(), "专辑",
			route{page: pageAlbum, id: al.ID}})
	}
	for _, pl := range res.Playlists {
		byKind["playlists"] = append(byKind["playlists"], suggestion{fmt.Sprint("playlist:", pl.ID), pl.Name, pl.Creator.Nickname, "歌单",
			route{page: pagePlaylist, id: pl.ID}})
	}
	var out []suggestion
	for _, kind := range append(res.Order, "songs", "artists", "albums", "playlists") {
		out = append(out, byKind[kind]...)
		delete(byKind, kind) // listed once, if also in the order
	}
	return out[:min(len(out), 10)]
}

// searchField is the search field atop the sidebar, which suggests what
// its query may be after as it is typed, and, empty, lists the searches
// before. At its left, the button that folds the sidebar away.
func (a *app) searchField(c *ui.Context) {
	p := a.pal
	// The field of search, and, at its left, the button that folds the
	// sidebar away, as the official client's is: over the box, not in it.
	row := ui.Row(c).Height(topBarHeight).AlignItems(ui.Center).Margin(0, 10, 16, 0)
	row.Children(func() {
		ui.Box(c).Width(sidebarLogoLeft - sidebarPad + sidebarLogoWidth + sidebarLogoGap) // the logo is anchored to the window, over this space
		field := ui.Row(c.Key("search-field")).Height(topBarHeight).PaddingX(12).Gap(8).Radius(radiusField).AlignItems(ui.Center).Grow(1)
		still := c.Preferences().ReduceMotion
		focused := c.Focused(a.searchBox)
		hovered := field.Hovered()

		scale := float32(1)
		if !still {
			switch {
			case focused:
				scale = 1.015
			case hovered:
				scale = 1.02
			}
		}
		field.TransformOrigin(0.5, 0.5).AnimatePose(ui.Pose{Scale: scale}, searchScaleSpring)

		breathStart := ui.Local(field, "breath-start", func() time.Time { return time.Time{} })
		lastBreath := ui.Local(field, "breath-val", func() float32 { return 0.5 })
		breathing := hovered && !focused && !still
		breath := float32(0.5)
		if breathing {
			if breathStart.IsZero() {
				*breathStart = c.Now()
			}
			phase := float64(c.Now().Sub(*breathStart)%searchBreathPeriod) / float64(searchBreathPeriod)
			breath = float32(0.35 + 0.65*(0.5-0.5*math.Cos(phase*2*math.Pi)))
			*lastBreath = breath
			c.AnimationFrame()
		} else {
			*breathStart = time.Time{}
			if !still {
				breath = *lastBreath
			}
		}
		hoverGlow := field.AnimateTo("hover-glow", b2f(hovered && !focused), ui.Animation{Duration: 240 * time.Millisecond})
		focusVis := field.AnimateTo("focus-vis", b2f(focused), ui.Animation{Duration: 180 * time.Millisecond})

		glowTint := p.accent.Mix(white, 0.2)
		hoverBg := ui.RGBA(255, 255, 255, 0.09)
		hoverBorder := glowTint.Alpha(0.18 + 0.22*breath)
		if !p.dark {
			glowTint = p.accent
			hoverBg = ui.RGBA(255, 255, 255, 0.78)
			hoverBorder = glowTint.Alpha(0.18 + 0.20*breath)
		}

		fbg, fring := p.hover, p.accent.Alpha(0)
		switch {
		case focused:
			fbg, fring = p.bg, p.accent.Alpha(0.25)
		case hovered:
			fbg = hoverBg
		}
		focusAnim := ui.Animation{Duration: 180 * time.Millisecond}
		field.Background(field.AnimateColor("bg", fbg, focusAnim))
		rim := p.hairline.Mix(hoverBorder, hoverGlow).Mix(p.accent.Alpha(0.6), focusVis)
		field.Border(1, rim)
		if sh := field.AnimateColor("ring", fring, focusAnim); sh.A > 0 {
			field.Shadow(0, 0, 0, 3, sh)
		} else if hoverGlow > 0.01 {
			haloAlpha := (0.10 + 0.14*breath) * hoverGlow
			if !p.dark {
				haloAlpha = (0.08 + 0.10*breath) * hoverGlow
			}
			field.Shadow(0, 2, 10+3*breath, 0.5+0.9*breath, glowTint.Alpha(haloAlpha))
		}
		field.Children(func() {
			iconInk := p.muted
			iconScale := float32(1)
			if hovered || focused {
				iconInk = p.text
				if !still {
					iconScale = 1.08
				}
			}
			ic := ui.Icon(c.Key("search-icon"), iconSearch).Size(17, 17).TransformOrigin(0.5, 0.5)
			ic.TextColor(ic.AnimateColor("ink", iconInk, hoverFade))
			ic.AnimatePose(ui.Pose{Scale: iconScale}, searchScaleSpring)
			cb := ui.ComboboxBase(c.Key("search"), &a.query)
			in := cb.Input.Bind(&a.searchBox).Grow(1).MinWidth(0).
				Placeholder("搜索音乐").FontSize(sideFont(13)).Label("搜索")
			q := strings.TrimSpace(a.query)
			s := &a.suggestions
			switch {
			case in.Focused() && cb.Open() && q != "":
				a.suggest(q)
			case s.query != "":
				a.dismissSuggestions()
			}
			// Empty, it lists the searches before, if any.
			if q == "" && len(a.settings.SearchHistory) == 0 {
				cb.SetOpen(false)
			}
			cb.Popup(func(panel ui.Element) {
				popAnim := ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.04}}
				panel.AttachTo(field, ui.AnchorBottomStart, ui.AnchorTopStart).
					Width(430).Padding(7).Margin(9, 0, 0, 0).Radius(radiusCard).
					Background(p.bg).Border(1, p.hairline).
					Shadow(0, 8, 24, -4, ui.RGBA(0, 0, 0, 0.2)).
					TransformOrigin(0, 0).
					Transition(ui.ElementTransition{
						Animation: &popAnim,
						Colors:    true,
						Enter:     &ui.Motion{Scale: 0.97},
						Exit:      &ui.Motion{Y: -4, Scale: 0.98},
					})
				slideEnter(panel, -8, popAnim)
				option := func(key, label string) ui.Element {
					row := cb.Item(key).MinHeight(44).Padding(7, 11).Gap(11).Radius(radiusRow - 2).AlignItems(ui.Center).Label(label)
					rg := ui.Transparent
					if row.Highlighted() {
						rg = p.hover
					}
					row.Background(row.AnimateColor("bg", rg, hoverFade))
					return row
				}
				_, winH := c.Size()
				maxH := max(float32(180), min(float32(440), winH-topBar(c)-72))
				if q == "" {
					panel.Label("搜索历史")
					ui.Row(c).Padding(2, 4, 2, 10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "搜索历史").FontSize(sideFont(12)).TextColor(p.muted).Grow(1)
						iconButton(c.Key("clear"), iconTrash, 14, p.muted, "清空搜索历史").KeepFocus().OnClick(a.clearSearchHistory)
					})
					ui.Scroll(c.Key("suggest-scroll")).MaxHeight(maxH).Children(func() {
						for _, h := range a.settings.SearchHistory {
							option("history:"+h, h).Children(func() {
								ui.Icon(c, iconSearch).Size(15, 15).TextColor(p.muted)
								ui.Text(c, h).FontSize(sideFont(13)).SingleLine().Shrink(1).MinWidth(0)
							})
						}
					})
					return
				}
				panel.Label("搜索建议")
				ui.Scroll(c.Key("suggest-scroll")).MaxHeight(maxH).Children(func() {
					// The query first, which Enter searches as typed.
					option("query", "搜索 "+q).Children(func() {
						ui.Icon(c, iconSearch).Size(15, 15).TextColor(p.muted)
						ui.Text(c, "搜索 "+q).FontSize(sideFont(13)).SingleLine().Shrink(1).MinWidth(0)
					})
					if s.query == q {
						for _, sg := range s.items {
							option(sg.key, sg.kind+"："+sg.name).Children(func() {
								ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
									ui.Text(c, sg.name).FontSize(sideFont(13)).SingleLine()
									if sg.detail != "" {
										ui.Text(c, sg.detail).FontSize(sideFont(11.5)).TextColor(p.muted).SingleLine()
									}
								})
								ui.Text(c, sg.kind).FontSize(sideFont(11.5)).TextColor(p.faint)
							})
						}
					}
				})
			})
			if key, ok := cb.Chosen(); ok {
				cb.SetOpen(false)
				a.choose(key, q)
			} else if in.Submitted() && q != "" {
				cb.SetOpen(false)
				a.search(q)
			}
		})
	})
}

// sidebarToggle stays at the same window coordinates in both sidebar states.
func (a *app) sidebarToggle(c *ui.Context) {
	label := "展开侧栏"
	if a.settings.Sidebar {
		label = "收起侧栏"
	}
	still := c.Preferences().ReduceMotion
	tint := a.settings.iconTint(c.Theme().Dark)
	logo := iconLogo
	if a.settings.ClassicIcon {
		logo = iconClassicLogo
	}
	ui.Box(c.Key("sidebar-toggle")).Absolute().Left(sidebarLogoLeft).Top(sidebarPad).Size(sidebarLogoWidth, topBarHeight).Center().Children(func() {
		b := roundButton(c, 14, a.pal.text, label)
		b.Children(func() {
			ui.Box(c).Size(22, 22).Draw(func(p *ui.Painter, r ui.Rect) {
				p.Icon(logo, r, sidebarLogoColor(p.Now(), still, tint))
				if !still {
					p.After(logoBreathStep)
				}
			})
		})
		if b.Clicked() {
			a.settings.Sidebar = !a.settings.Sidebar
			a.settings.save()
			a.redraw()
		}
	})
}

// choose goes where the option chosen in the search field's popup goes.
func (a *app) choose(key, q string) {
	if h, ok := strings.CutPrefix(key, "history:"); ok {
		a.query = h
		a.search(h)
		return
	}
	if key == "query" {
		a.search(q)
		return
	}
	for _, sg := range a.suggestions.items {
		if sg.key != key {
			continue
		}
		if sg.route.page == pageSearch {
			a.query = sg.route.query
			a.searchFor(sg.route)
			return
		}
		a.rememberSearch(q)
		a.dismissSuggestions()
		a.open(sg.route)
		return
	}
}
