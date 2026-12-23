package app

import "github.com/egoist/mygo/ui"

const defaultAccentID = "clay"

type accentOption struct {
	id, label   string
	light, dark ui.Color
}

// Use the original red as the lightness reference. Keep the alternatives
// a little softer in chroma, without mixing grey into the highlights.
var accentOptions = []accentOption{
	{defaultAccentID, "柔陶土", ui.Oklch(0.64, 0.16, 42), ui.Oklch(0.72, 0.15, 42)},
	{"sage", "鼠尾草绿", ui.Oklch(0.63, 0.14, 147), ui.Oklch(0.73, 0.14, 147)},
	{"blue", "雾霾蓝", ui.Oklch(0.64, 0.16, 250), ui.Oklch(0.72, 0.14, 250)},
	{"plum", "灰丁香紫", ui.Oklch(0.65, 0.17, 302), ui.Oklch(0.73, 0.15, 302)},
	{"rose", "干枯玫瑰", ui.Oklch(0.65, 0.18, 355), ui.Oklch(0.72, 0.17, 355)},
	{"olive", "橄榄灰", ui.Oklch(0.64, 0.13, 100), ui.Oklch(0.74, 0.14, 100)},
	{"teal", "灰蓝绿", ui.Oklch(0.63, 0.12, 183), ui.Oklch(0.73, 0.13, 183)},
	{"red", "经典红", ui.Oklch(0.60, 0.21, 24), ui.Oklch(0.66, 0.20, 22)},
}

var iconColorOptions = append([]accentOption{{"", "暖金", logoGold, logoGold}}, accentOptions...)

func paletteOption(options []accentOption, id string) accentOption {
	for _, option := range options {
		if option.id == id {
			return option
		}
	}
	return options[0]
}

func accentOptionFor(id string) accentOption { return paletteOption(accentOptions, id) }

func (s settings) iconTint(dark bool) ui.Color {
	tint, _ := paletteOption(iconColorOptions, s.IconColor).colors(dark)
	return tint
}

func accentColors(id string, dark bool) (accent, onAccent ui.Color) {
	return accentOptionFor(id).colors(dark)
}

// colors gives the swatch and the contrasting ink to draw on it.
func (option accentOption) colors(dark bool) (accent, onAccent ui.Color) {
	if dark {
		return option.dark, ui.RGB(25, 23, 24)
	}
	return option.light, ui.RGB(0, 0, 0)
}

// Only adjust small labels against tinted rows. Icons, fills and lighting
// keep the full accent instead of darkening the entire palette for text.
func (p palette) accentLabel() ui.Color {
	if p.dark {
		return p.accent.Mix(white, 0.20)
	}
	return p.accent.Mix(ui.RGB(0, 0, 0), 0.30)
}

func (p palette) accentPressed() ui.Color {
	return p.accent.Mix(ui.RGB(0, 0, 0), 0.03)
}

func (a *app) accentPalette(dark bool) palette {
	accent, onAccent := accentColors(a.settings.AccentColor, dark)
	return paletteFor(&ui.Theme{Dark: dark, Accent: accent, AccentText: onAccent})
}
