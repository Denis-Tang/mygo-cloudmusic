package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo/ui"
	"rsc.io/qr"

	"netease-music-mygo/internal/netease"
)

// loginState is a QR code login under way.
type loginState struct {
	open     bool
	gen      int // counts logins, to stop the polls of closed ones
	key      string
	code     *qr.Code
	status   int // a QR state, or 0 while the code loads
	scanner  string
	avatar   string
	err      string
	finished bool
}

// A QR code is good for about five minutes: pollLogin asks every
// qrPollEvery, qrPolls times.
const (
	qrPollEvery = 3 * time.Second
	qrPolls     = 100
)

// boot signs in with the session in the keychain, if any, then loads the
// home page for whoever is listening.
func (a *app) boot() {
	a.homeLoading = true
	// The folders of the listener's music load beside the account, and so
	// do the uploaders followed.
	a.loadLibrary()
	a.follows = loadBiliFollows()
	a.loadBiliPlaylists()
	a.loadBiliAccount()
	a.loadLocalAdds()
	a.scheduleBiliPoll()
	if len(a.follows) > 0 {
		a.refreshBiliFeed()
	}
	go func() {
		var prof *netease.Profile
		if netease.RestoreSession() {
			p, err := netease.Account()
			switch {
			case err == nil && p == nil:
				netease.ClearSession() // expired
			case err == nil:
				prof = p
			}
		}
		a.post(func() {
			a.signedIn(prof)
		})
	}()
	a.checkUpdates()
}

// signedIn shows what is personal to prof, or to nobody.
func (a *app) signedIn(prof *netease.Profile) {
	a.accountReady = true
	a.profile = prof
	a.mine, a.saved, a.recPlaylists, a.liked = nil, nil, nil, nil
	a.likedPrograms, a.askedPrograms = nil, nil
	a.syncTaskbar()
	// Playback picks up where it was left, once the session that lets
	// the listener play their songs is back.
	a.restoreSession()
	a.collected, a.collectedLoaded, a.collectedLoading, a.collectedErr = nil, false, false, ""
	// What the listener may play, and follows, changed: load the pages
	// again.
	a.playlists = map[int64]*netease.Playlist{}
	a.plErr = map[int64]string{}
	a.artists, a.albums, a.users, a.podcasts = map[int64]*artistData{}, map[int64]*albumData{}, map[int64]*userData{}, map[int64]*podcastData{}
	a.podcastTab = &podcastTab{}
	a.searches = map[route]*searchData{}
	a.load(a.route)
	a.loadHome()
	if prof == nil {
		return
	}
	a.loadLiked(prof.UserID)
	a.loadMine(prof.UserID)
	a.sync.at = time.Now()
}

var qrKey = netease.QRKey

func (a *app) openLogin() {
	a.login = loginState{open: true, gen: a.login.gen + 1}
	gen := a.login.gen
	go func() {
		key, err := qrKey()
		var code *qr.Code
		if err == nil {
			code, err = qr.Encode(netease.LoginURL(key), qr.M)
		}
		a.post(func() {
			if gen != a.login.gen {
				return
			}
			if err != nil {
				a.login.err = "无法获取二维码，请检查网络"
				return
			}
			a.login.key, a.login.code, a.login.status = key, code, netease.QRWaiting
			a.pollLogin(gen, key)
		})
	}()
}

// pollLogin asks every qrPollEvery whether the code was scanned, until the
// login ends, the dialog closes, or the code is too old to scan: NetEase
// takes a scan for a while, and asking after that is asking for nothing.
func (a *app) pollLogin(gen int, key string) {
	go func() {
		for i := 0; i < qrPolls; i++ {
			time.Sleep(qrPollEvery)
			code, msg, name, avatar, err := netease.QRCheck(key)
			var prof *netease.Profile
			if code == netease.QRConfirmed {
				netease.SaveSession()
				prof, _ = netease.Account()
			}
			done := make(chan bool, 1)
			a.post(func() {
				l := &a.login
				if gen != l.gen || !l.open {
					done <- true
					return
				}
				switch {
				case err != nil:
					// Try again: the network may come back.
				case code == netease.QRConfirmed:
					l.status, l.finished = code, true
					a.signedIn(prof)
					if prof != nil {
						a.pickUp(prof.UserID)
					}
					a.closeLoginSoon(gen)
				case code == netease.QRExpired || code == netease.QRWaiting || code == netease.QRScanned:
					l.status = code
					if name != "" {
						l.scanner, l.avatar = name, avatar
					}
				default:
					l.err = msg
					if l.err == "" {
						l.err = "登录失败，请稍后再试"
					}
				}
				if i == qrPolls-1 && !l.finished && l.err == "" {
					l.status = netease.QRExpired
				}
				done <- l.status == netease.QRExpired || l.finished || l.err != ""
			})
			if <-done {
				return
			}
		}
	}()
}

// closeLoginSoon closes the dialog a moment after it showed the welcome.
func (a *app) closeLoginSoon(gen int) {
	go func() {
		time.Sleep(1200 * time.Millisecond)
		a.post(func() {
			if gen == a.login.gen {
				a.login.open = false
			}
		})
	}()
}

func (a *app) signOut() {
	a.login.gen++
	a.signedIn(nil)
	go netease.Logout()
}

// loginDialog shows the QR code to scan with the NetEase app on a phone.
func (a *app) loginDialog(c *ui.Context) {
	p := a.pal
	l := &a.login
	appDialog(c, "login", &l.open, ui.RGBA(0, 0, 0, 0.35), func(panel ui.Element) {
		panel.Width(360).Padding(24).Radius(radiusPanel).Gap(6).AlignItems(ui.Center).
			Background(p.bg).Border(1, p.hairline).Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4))
		title, sub := "扫码登录", "打开网易云音乐 App，扫一扫登录"
		switch {
		case l.finished:
			title, sub = "登录成功", "欢迎回来，"+a.profileName()
		case l.err != "":
			sub = l.err
		case l.status == netease.QRScanned:
			title, sub = "扫描成功", "请在手机上确认登录"
		case l.status == netease.QRExpired:
			sub = "二维码已失效"
		}
		ui.Text(c, title).FontSize(20).FontWeight(700)
		ui.Text(c, sub).FontSize(14).TextColor(p.muted).TextAlign(ui.Center).Margin(0, 0, 14, 0)

		ui.Box(c).Size(212, 212).Radius(radiusCard).Background(ui.RGB(255, 255, 255)).Border(1, p.hairline).Clip().Children(func() {
			if l.code != nil {
				code := l.code
				opacity := float32(1)
				if l.status == netease.QRScanned || l.status == netease.QRExpired || l.finished || l.err != "" {
					opacity = 0.12
				}
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Opacity(opacity).
					Draw(func(pt *ui.Painter, r ui.Rect) { drawQR(pt, r, code, 14) })
			} else if l.err == "" {
				// On white whatever the appearance, as the code is.
				s := shimmer{base: ui.RGBA(0, 0, 0, 0.08), sheen: ui.RGBA(0, 0, 0, 0.03)}.in(c)
				qrSkeleton(c, s, 14).Absolute().Top(0).Left(0).Right(0).Bottom(0)
			}
			ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(10).Children(func() {
				switch {
				case l.finished || l.status == netease.QRScanned:
					if bmp := bitmap(a.art.get(netease.Sized(l.avatar, 160), false)); bmp != nil {
						pic := ui.Box(c).Size(72, 72).Radius(radiusPill).Shadow(0, 6, 16, -4, ui.RGBA(0, 0, 0, 0.3))
						in := artIn(pic, bmp)
						pic.Children(func() { artImage(c, bmp, radiusPill, in) })
					}
					if l.scanner != "" {
						ui.Text(c, l.scanner).FontSize(14).FontWeight(600).TextColor(p.ink)
					}
				case l.status == netease.QRExpired || l.err != "":
					if pillButton(c.Key("refresh"), iconRepeat, "刷新二维码", p.accent, p.onAccent).Clicked() {
						a.openLogin()
					}
				}
			})
		})
	})
}

// drawQR draws a QR code in r, as crisp squares on white, inside a quiet
// zone of pad.
func drawQR(p *ui.Painter, r ui.Rect, code *qr.Code, pad float32) {
	n := code.Size
	cell := (min(r.W, r.H) - 2*pad) / float32(n)
	x0 := r.X + (r.W-cell*float32(n))/2
	y0 := r.Y + (r.H-cell*float32(n))/2
	ink := ui.Hex("#141416")
	for y := range n {
		for x := range n {
			if code.Black(x, y) {
				// A hair larger, so neighbors join without seams.
				p.Fill(ui.Rect{X: x0 + float32(x)*cell, Y: y0 + float32(y)*cell, W: cell + 0.3, H: cell + 0.3}, ink, 0)
			}
		}
	}
}

func (a *app) profileName() string {
	if a.profile == nil {
		return ""
	}
	return a.profile.Nickname
}

// accountRow shows only the avatar in the top bar, opening the account menu.
func (a *app) accountRow(c *ui.Context) {
	p := a.pal
	b := ui.ButtonBase(c.Key("account")).Size(40, 40).Radius(radiusPill).Center().FocusRing(false)
	bg := ui.Transparent
	if b.Hovered() || a.accountOpen && a.profile != nil {
		bg = p.hover
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	if a.profile == nil {
		a.accountOpen = false
		b.Label("登录").Children(func() {
			ui.Box(c).Size(32, 32).Radius(radiusPill).Background(p.press).Center().Children(func() {
				ui.Icon(c, iconUser).Size(14, 14).TextColor(p.muted)
			})
		})
		if b.Clicked() {
			a.openLogin()
		}
		return
	}
	prof := a.profile
	b.Label(prof.Nickname).Expanded(a.accountOpen).Children(func() {
		if v := a.updateHint(); v != "" {
			a.updateGlow(c)
		}
		a.avatar(c, prof.AvatarURL, 32, p.press)
	})
	if b.Clicked() {
		a.accountOpen = !a.accountOpen
	}
	a.accountMenu(c, b)
}

// updateGlow tells that a newer version is out: rings of the app's gold,
// leaving the avatar of the account row.
func (a *app) updateGlow(c *ui.Context) {
	gold := ui.Hex("#C08A1E")
	if a.pal.dark {
		gold = ui.Hex("#F3D99B")
	}
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().
		Draw(func(p *ui.Painter, r ui.Rect) {
			drawUpdateGlow(p, r, gold, c.Preferences().ReduceMotion)
		})
}

// The glow breathes: a ring leaves the avatar and fades over glowWave, then
// it rests until glowPeriod, so that a window left alone asks for no frames
// between the waves.
const (
	glowPeriod = 3600 * time.Millisecond
	glowWave   = 1100 * time.Millisecond
)

func drawUpdateGlow(p *ui.Painter, r ui.Rect, gold ui.Color, still bool) {
	base := min(r.W, r.H) / 2
	if base <= 0 {
		return
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	ring := func(radius, alpha float32) {
		p.Stroke(ui.Rect{X: cx - radius, Y: cy - radius, W: 2 * radius, H: 2 * radius}, gold.Alpha(alpha), radius, 1.5)
	}
	// A ring on the avatar's edge stays when the wave rests.
	ring(base-2.5, 0.5)
	if still {
		return
	}
	at := time.Duration(p.Now().UnixNano() % int64(glowPeriod))
	if at >= glowWave {
		p.After(glowPeriod - at)
		return
	}
	t := ui.EaseOut(float32(at) / float32(glowWave))
	ring(base-2.5+4*t, 0.6*(1-t))
	p.AnimationFrameRate(30)
}

// accountMenu opens below the avatar, towards the center of the window.
func (a *app) accountMenu(c *ui.Context, row ui.Element) {
	pop := popoverColors(a.pal.dark)
	ui.PopoverBase(c.Key("account-menu"), row, &a.accountOpen, func(panel ui.Element) {
		panel.AttachTo(row, ui.AnchorBottomEnd, ui.AnchorTopEnd).Margin(6, 0, 0, 0).Width(240).
			Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label("账户").TransformOrigin(1, 0).
			Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.96}, Exit: &ui.Motion{Scale: 0.98}})
		inner := ui.Column(c.Key("account-menu-body")).Padding(5).Gap(1).
			Radius(radiusCard).Background(pop.fill).Border(0.5, pop.edge).Shadow(0, 8, 24, -4, ui.RGBA(0, 0, 0, 0.2))
		started := ui.Local(inner, "slide-in", func() bool { return false })
		if !*started {
			*started = true
			inner.Jump("y", -4)
		}
		inner.Translate(0, inner.AnimateTo("y", 0, ui.Snappy))
		inner.Children(func() {
			shortcut := "Ctrl+,"
			if runtime.GOOS == "darwin" {
				shortcut = "⌘,"
			}
			if a.menuItem(c, iconUser, "我的主页", "").AutoFocus().Clicked() {
				a.accountOpen = false
				a.open(route{page: pageUser, id: a.profile.UserID})
			}
			if a.update != nil {
				label := "版本 " + a.update.Version + " 可用"
				if a.menuItem(c, iconDownload, label, "").Clicked() {
					a.accountOpen = false
					a.settings.UpdateSeen = a.update.Version
					a.settings.save()
					checkForUpdates()
				}
			}
			if a.menuItem(c, iconAppearance, "界面…", "").Clicked() {
				a.accountOpen = false
				a.openAppearance()
			}
			if a.menuItem(c, iconSettings, "设置…", shortcut).Clicked() {
				a.accountOpen = false
				a.openSettings()
			}
			ui.Box(c).Height(0.5).Margin(4, 8).Background(pop.edge)
			if a.menuItem(c, iconSignOut, "退出登录", "").Clicked() {
				a.accountOpen = false
				a.signOut()
			}
		})
	})
}

// menuItem is an item of a dropdown: an icon, its label, and the shortcut
// that does the same, if any.
func (a *app) menuItem(c *ui.Context, icon *ui.SVG, label, shortcut string) ui.Element {
	p := a.menuPalette()
	b := ui.ButtonBase(c.Key(label)).Role(ui.RoleMenuItem).Label(label).Height(36).PaddingX(9).Gap(10).Radius(radiusRow - 2).
		AlignItems(ui.Center).Justify(ui.Start).FocusRing(false)
	bg := ui.Transparent
	if b.Hovered() || b.FocusVisible() {
		bg = p.press
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond})).Children(func() {
		ui.Icon(c, icon).Size(20, 20).TextColor(p.muted)
		ui.Text(c, label).FontSize(sideFont(13)).TextColor(p.text).Grow(1).Shrink(1).MinWidth(0).SingleLine()
		if shortcut != "" {
			ui.Text(c, shortcut).FontSize(sideFont(12)).TextColor(p.faint)
		}
	})
	return b
}

// playlistRows lists a listener's playlists, with the menu of the ones
// they made. The ones the site keeps apart, as the liked songs, stay at
// the head of the group; the rest may be dragged among them.
func (a *app) playlistRows(c *ui.Context, lists []netease.Playlist, mine bool) {
	a.dragGroupStart()
	var fixed, movable []int
	for i := range lists {
		if lists[i].SpecialType != 0 {
			fixed = append(fixed, i)
		} else {
			movable = append(movable, i)
		}
	}
	for _, i := range fixed {
		a.playlistRow(c, &lists[i], mine, -1, 0)
	}
	for k, i := range movable {
		a.playlistRow(c, &lists[i], mine, k, len(movable))
	}
	a.dragDropsRun()
}

// playlistRow is one of them, draggable within its group when index and
// count say where it is.
func (a *app) playlistRow(c *ui.Context, pl *netease.Playlist, mine bool, index, count int) {
	p := a.pal
	selected := a.route.page == pagePlaylist && a.route.id == pl.ID && !a.nowPlaying
	b := ui.ButtonBase(c.Key(pl.ID)).Width(a.sidebarRowWidth()).Height(42).PaddingX(12).Gap(11).Radius(radiusRow).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(pl.Name)
	pb := ui.Transparent
	switch {
	case selected:
		pb = p.press
	case b.Hovered():
		pb = p.hover
	}
	b.Background(b.AnimateColor("bg", pb, ui.Animation{Duration: 120 * time.Millisecond}))
	b.Children(func() {
		a.cover(c, pl.Cover(), 80, 28, radiusTile-1)
		color := p.muted
		if selected {
			color = p.accent
		}
		txt := ui.Text(c, pl.Name).FontSize(sideFont(13)).Grow(1).Shrink(1).MinWidth(0).SingleLine()
		txt.TextColor(txt.AnimateColor("ink", color, hoverFade))
	})
	if mine && pl.SpecialType != 5 {
		a.playlistMenu(c.Key(pl.ID), b, pl, false)
	}
	if index >= 0 && count > 1 {
		group := "saved"
		if mine {
			group = "mine"
		}
		st := ui.Local(b, "drag", func() dragRow { return dragRow{} })
		a.dragRowOf(b, group, index, count, st, pl.Cover(), pl.Name, func(steps int) {
			a.moveSitePlaylist(mine, pl.ID, steps)
		})
		a.dragShiftRow(b, group, index, st)
	}
	if b.Clicked() {
		a.open(route{page: pagePlaylist, id: pl.ID})
	}
}
