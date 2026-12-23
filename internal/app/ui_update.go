package app

import (
	"fmt"

	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/plugins/updater/cloudmusic"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/announcement"
)

var updateCopy = updater.Strings{
	Title: "MyGo 云音乐 · 软件更新", Checking: "正在检查更新…", OK: "知道了",
	Available: "%[1]s 有新版本了", AvailableMessage: "%[3]s   →   %[2]s",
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
	if v.Checkbox {
		h += 44
	}
	if v.Detail != "" {
		h += 78
	}
	return h
}

// Older feeds may have no greeting or no notes at all. Keep their changes
// intact and show the local opening once, above the scrolling text.
func updateGreeting(notes []updatefront.Block) (string, []updatefront.Block) {
	if len(notes) > 0 && len(notes[0].Inlines) == 1 {
		if line := notes[0].Inlines[0].Text; announcement.IsOpening(line) {
			return line, notes[1:]
		}
	}
	return announcement.DefaultOpening, notes
}

func (w *updateWindow) view(c *ui.Context) {
	v, _ := w.s.Current()
	if w.prompt != v.Prompt {
		w.prompt, w.checked = v.Prompt, v.Checked
	}
	t := *c.Theme()
	p := w.app.accentPalette(t.Dark)
	p.text, p.muted = ui.Hex("#242426"), ui.Hex("#606064")
	if t.Dark {
		p.bg, p.text, p.muted = ui.Hex("#1D1D1F"), ui.Hex("#F3F3F4"), ui.Hex("#B5B5BA")
	}
	t.Text, t.TextMuted, t.Background = p.text, p.muted, p.bg
	t.Accent, t.AccentText, t.Focus = p.accent, p.onAccent, p.accent.Alpha(0.6)
	t.FontSize, t.Radius = 14, radiusField
	c.SetTheme(&t)

	ui.Column(c).Fill().Background(p.bg).Children(func() {
		greeting, notes := updateGreeting(v.Notes)
		updateHeader(c, v, p, greeting)
		if v.Release {
			ui.Scroll(c.Key("release")).Grow(1).MinHeight(0).Padding(16, 32, 12, 32).Gap(18).Children(func() {
				updateBlocks(c, p, notes, true)
			})
		} else {
			if v.Detail != "" {
				ui.Scroll(c.Key("detail")).Grow(1).MinHeight(0).Padding(8, 32, 4, 32).Children(func() {
					ui.Text(c, v.Detail).FontSize(13).TextColor(p.muted).Selectable()
				})
			}
		}
		if v.Checkbox {
			ui.Row(c).Height(44).AlignItems(ui.Center).Shrink(0).PaddingX(32).Children(func() {
				ui.Checkbox(c.Key("automatic"), &w.checked, w.s.Texts().AutomaticDownloads).TextColor(p.muted).FontSize(13)
			})
		}
		ui.Row(c).Height(68).Shrink(0).AlignItems(ui.Center).PaddingX(32).Gap(8).Children(func() {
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
	e := ui.ButtonBase(c.Key(string(b.Action))).Label(b.Label).Height(36).Radius(10).PaddingX(16).Center().Disabled(off)
	bg, ink := ui.Transparent, p.text
	if b.Default {
		bg, ink = p.text, p.bg
		e.PaddingX(22)
	} else if b.Aside {
		ink = p.muted
		e.PaddingX(0)
	} else if len(v.Buttons) == 1 {
		bg = p.hover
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
		ui.Text(c, b.Label).FontSize(14).FontWeight(500).TextColor(ink).SingleLine()
	})
	if !off && (e.Clicked() || b.Cancel && c.Shortcut(0, ui.KeyEscape) || b.Default && c.Shortcut(0, ui.KeyEnter)) {
		w.answered = v.Prompt
		w.s.Respond(v.Prompt, b.Action, w.checked)
	}
}

func updateHeader(c *ui.Context, v updatefront.View, p palette, greeting string) {
	offer := v.Release || v.Checkbox
	ui.Row(c).Height(108).Shrink(0).MarginX(32).AlignItems(ui.Center).Gap(16).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(10).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(16).Children(func() {
				ui.Text(c, v.Title).FontSize(22).FontWeight(650).TextColor(p.text)
				if offer {
					ui.Text(c, v.Message).FontSize(13).FontFeatures("tnum").TextColor(p.muted)
				}
			})
			message := v.Message
			if offer {
				message = greeting
			} else if v.Bar && v.Progress >= 0 {
				message = fmt.Sprintf("%.0f%%    %s", 100*v.Progress, message)
			}
			if message != "" {
				ui.Text(c, message).FontSize(14).LineHeight(1.4).TextColor(p.muted)
			}
		})
		// An offer without notes uses the narrower status window. Leave
		// the full line for its version numbers and greeting.
		if !offer || v.Release {
			updateSignature(c, v, p)
		}
	})
}

// The same small waveform signs the announcement and fills as bytes arrive.
// Keep the native progress range for assistive technology, including unknown totals.
func updateSignature(c *ui.Context, v updatefront.View, p palette) {
	var mark ui.Element
	if v.Bar {
		mark = ui.Progress(c.Key("progress"), v.Progress).Label(v.Title).Background(ui.Transparent)
	} else {
		mark = ui.Box(c.Key("signature"))
	}
	gold := logoGold
	if !p.dark {
		gold = ui.Hex("#A67C37")
	}
	mark.Size(116, 52).Shrink(0).Draw(func(pt *ui.Painter, r ui.Rect) {
		x, y := r.X+r.W/2, r.Y+r.H/2
		paint := func(ink ui.Color) {
			pt.Icon(iconLogo, ui.Rect{X: x - 24, Y: y - 24, W: 48, H: 48}, ink)
			for i, h := range [...]float32{9, 18, 27, 16, 6, 12, 7, 4, 2} {
				d := 17 + float32(i)*5
				pt.Fill(ui.Rect{X: x - d - 1, Y: y - h/2, W: 2, H: h}, ink, 1)
				pt.Fill(ui.Rect{X: x + d - 1, Y: y - h/2, W: 2, H: h}, ink, 1)
			}
		}
		if !v.Bar || v.Progress < 0 {
			paint(gold)
			return
		}
		paint(p.text.Alpha(0.18))
		r.W *= clamp01(float32(v.Progress))
		if r.W > 0 {
			pt.Clip(r, 0, func() { paint(gold) })
		}
	})
}
