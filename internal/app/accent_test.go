package app

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Theme accents keep regular-size labels readable on selected rows and filled controls.
func TestAccentContrast(t *testing.T) {
	luminance := func(c ui.Color) float64 {
		linear := func(v uint8) float64 {
			s := float64(v) / 255
			if s <= 0.04045 {
				return s / 12.92
			}
			return math.Pow((s+0.055)/1.055, 2.4)
		}
		return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
	}
	seen := map[string]bool{}
	for _, option := range accentOptions {
		if option.id == "" || seen[option.id] {
			t.Fatalf("invalid or duplicate accent ID %q", option.id)
		}
		seen[option.id] = true
		for _, dark := range []bool{false, true} {
			accent, ink := accentColors(option.id, dark)
			p := paletteFor(&ui.Theme{Dark: dark, Accent: accent, AccentText: ink})
			switchTint := float32(0.18)
			if dark {
				switchTint = 0.28
			}
			check := func(name string, fg, bg ui.Color) {
				t.Helper()
				a, b := luminance(fg), luminance(bg)
				if ratio := (max(a, b) + 0.05) / (min(a, b) + 0.05); ratio < 4.5 {
					t.Errorf("%s (dark=%v), %s contrast = %.2f, want >= 4.5", option.id, dark, name, ratio)
				}
			}
			check("selected sidebar", p.accentLabel(), p.press.Over(p.sidebar))
			check("active tinted control", p.accentLabel(), accent.Alpha(switchTint).Over(p.bg))
			check("button", ink, accent)
			check("hovered button", ink, accent.Mix(white, 0.12))
			check("pressed button", ink, p.accentPressed())
		}
	}
	for _, id := range []string{"", "retired-accent"} {
		if got := accentOptionFor(id); got.id != defaultAccentID {
			t.Errorf("accent %q resolved to %q, want %q", id, got.id, defaultAccentID)
		}
	}
}

// An idle FM page retints both cached light effects in place when the accent changes.
func TestAccentRetintsIdleFMLights(t *testing.T) {
	stubHeavyFMShaders(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageFM}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	before := a.fmAurora.rimPal.orbC
	asciiBefore := a.fmASCII.curPal.accent
	a.settings.AccentColor = "sage"
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	sage, _ := accentColors("sage", true)
	if want := toRGB3(sage); a.fmAurora.rimPal.orbC == before || a.fmAurora.rimPal.orbC != want || a.fmASCII.curPal.accent == asciiBefore || a.fmASCII.curPal.accent != want {
		t.Fatalf("idle FM did not repaint both light effects: aurora %v -> %v, ASCII %v -> %v, want %v", before, a.fmAurora.rimPal.orbC, asciiBefore, a.fmASCII.curPal.accent, want)
	}
}
