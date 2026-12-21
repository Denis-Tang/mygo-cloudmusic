package app

import (
	"fmt"

	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/plugins/updater/cloudmusic"
	"github.com/egoist/mygo/ui"
)

var updateCopy = updater.Strings{
	Title: "MyGo 云音乐 · 软件更新", Checking: "正在检查更新…", OK: "知道了",
	Available: "%[1]s 有新版本", AvailableMessage: "当前版本 %[3]s    →    新版本 %[2]s",
	UpToDate: "已是最新版本", UpToDateMessage: "当前版本 %[2]s",
	AutomaticDownloads: "以后自动下载并安装更新", Skip: "跳过此版本", RemindLater: "稍后提醒", Install: "立即更新",
	Error: "更新未完成", Ready: "新版本已就绪", ReadyMessage: "版本 %[2]s 已安装，重新启动后生效。", Relaunch: "立即重启",
}

// The updater owns checks, signatures, downloads, installation and window
// lifetime. A window holds only its own prompt state, never a UI element.
type updateWindow struct {
	app              *app
	s                updatefront.Session
	prompt, answered int
	checked          bool
}

func (a *app) openUpdateWindow(s updatefront.Session) {
	w := &updateWindow{app: a, s: s, prompt: -1, answered: -1}
	_, changed := s.Current()
	win := s.NewWindow(ui.View(w.view))
	// Resize outside layout. The plugin sets the full release size itself.
	height := 0
	fit := func() {
		v, _ := s.Current()
		h := updateStatusHeight(v)
		if h != 0 && h != height {
			s.Fit(480, h)
		}
		height = h
	}
	win.Update(fit)
	go func() {
		for {
			select {
			case <-s.Done():
				return
			case <-changed:
				_, changed = s.Current()
				win.Update(fit)
			}
		}
	}()
	updatefront.Show(win, s.User())
}

func updateStatusHeight(v updatefront.View) int {
	if v.Release {
		return 0
	}
	h := 108 + 68
	if v.Bar {
		h += 34
	}
	if v.Checkbox {
		h += 44
	}
	if v.Detail != "" {
		h += 78
	}
	return h
}

func (w *updateWindow) view(c *ui.Context) {
	v, _ := w.s.Current()
	if w.prompt != v.Prompt {
		w.prompt, w.checked = v.Prompt, v.Checked
	}
	t := *c.Theme()
	p := w.app.accentPalette(t.Dark)
	t.Text, t.TextMuted, t.Background = p.text, p.muted, p.bg
	t.Accent, t.AccentText, t.Focus = p.accent, p.onAccent, p.accent.Alpha(0.6)
	t.FontSize, t.Radius = 14, radiusField
	c.SetTheme(&t)

	ui.Column(c).Fill().Background(p.bg).Children(func() {
		updateHeader(c, v, p)
		if v.Release {
			ui.Scroll(c.Key("release")).Grow(1).MinHeight(0).Padding(18, 26, 16, 26).Gap(12).Children(func() {
				updateBlocks(c, p, v.Notes, true)
			})
		} else {
			if v.Bar {
				ui.Progress(c.Key("progress"), v.Progress).Margin(14, 24).Height(6)
			}
			if v.Detail != "" {
				ui.Scroll(c.Key("detail")).Grow(1).MinHeight(0).Padding(12, 24, 4, 24).Children(func() {
					ui.Text(c, v.Detail).FontSize(13).TextColor(p.muted).Selectable()
				})
			}
		}
		if v.Checkbox {
			ui.Row(c).Height(44).AlignItems(ui.Center).Shrink(0).PaddingX(24).Children(func() {
				ui.Checkbox(c.Key("automatic"), &w.checked, w.s.Texts().AutomaticDownloads)
			})
		}
		ui.Row(c).Height(68).Shrink(0).AlignItems(ui.Center).Background(p.sidebar).PaddingX(22).Gap(10).Children(func() {
			for _, b := range v.Buttons {
				if b.Aside {
					w.button(c, p, v, b)
				}
			}
			ui.Spacer(c)
			for _, b := range v.Buttons {
				if !b.Aside {
					w.button(c, p, v, b)
				}
			}
		})
	})
}

func (w *updateWindow) button(c *ui.Context, p palette, v updatefront.View, b updatefront.Button) {
	off := b.Disabled || v.Prompt == w.answered
	e := ui.ButtonBase(c.Key(string(b.Action))).Label(b.Label).Height(36).Radius(radiusPill).PaddingX(17).Center().Disabled(off)
	bg, ink := p.hover, p.text
	if b.Default {
		bg, ink = p.accent, p.onAccent
	} else if b.Aside {
		bg, ink = ui.Transparent, p.muted
		e.PaddingX(4)
	}
	if e.Hovered() && !off {
		bg = p.hover.Over(bg)
	}
	if e.Pressed() {
		bg = p.press.Over(bg)
	}
	if off {
		e.Opacity(0.5)
	}
	e.Background(bg).Children(func() {
		ui.Text(c, b.Label).FontSize(14).FontWeight(550).TextColor(ink).SingleLine()
	})
	if !off && (e.Clicked() || b.Cancel && c.Shortcut(0, ui.KeyEscape) || b.Default && c.Shortcut(0, ui.KeyEnter)) {
		w.answered = v.Prompt
		w.s.Respond(v.Prompt, b.Action, w.checked)
	}
}

func updateHeader(c *ui.Context, v updatefront.View, p palette) {
	h := float32(108)
	if v.Release {
		h = 122
	}
	ui.Box(c).Height(h).Shrink(0).Clip().Draw(func(pt *ui.Painter, r ui.Rect) {
		base := ui.Hex("#19191F")
		pt.FillGradient(r, ui.LinearGradient{Angle: 100, From: base, To: base.Mix(p.accent, 0.38)}, 0)
		pt.Clip(r, 0, func() {
			d := h * 1.67
			x, y := r.X+r.W-h, r.Y+h*0.56
			softGlowOrb(pt, x, y, d*0.73, logoGold.Alpha(0.24))
			drawRecord(pt, ui.Rect{X: x - d/2, Y: y - d/2, W: d, H: d}, nil, 0, logoGold)
			pt.Fill(ui.Rect{X: x - 4, Y: y - 4, W: 8, H: 8}, logoGold, 4)
			s := h * 0.4
			pt.Icon(iconLogo, ui.Rect{X: x - s/2, Y: y - s/2, W: s, H: s}, base)
		})
	}).Children(func() {
		ui.Column(c).Fill().Justify(ui.Center).Padding(0, h*1.8, 0, 26).Gap(5).Children(func() {
			if v.Release {
				ui.Text(c, "版本更新").TextColor(logoGold).FontSize(13).FontWeight(600)
			}
			ui.Text(c, v.Title).FontSize(23).FontWeight(700).TextColor(white)
			message := v.Message
			if v.Bar && v.Progress >= 0 {
				message = fmt.Sprintf("%.0f%%   %s", 100*v.Progress, message)
			}
			if message != "" {
				ui.Text(c, message).FontSize(14).LineHeight(1.35).TextColor(white.Alpha(0.82))
			}
		})
	})
}
