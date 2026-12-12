package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A new FM cover used to allocate three more textures for the same grid.
func TestFMASCIIReusesGridTextures(t *testing.T) {
	var s fmASCIIState
	var layer fmASCIILayer
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
			s.draw(p, r, &layer, 0, false, false, true, 0)
		})
	}, 40, 21)
	tt.Frame()
	before := [3]*ui.Bitmap{s.inkBmp, s.bgBmp, s.idxBmp}
	computes := s.gridComputes
	s.setTarget(tt.Now(), "red", livingASCIIPaletteFromTint(ui.RGB(225, 65, 45)), nil, true)
	tt.Frame()
	if s.gridComputes == computes {
		t.Fatal("changing covers left the previous grid in place")
	}
	if after := [3]*ui.Bitmap{s.inkBmp, s.bgBmp, s.idxBmp}; after != before {
		t.Fatal("updating the grid replaced its bitmaps")
	}

	tt.SetScale(2)
	tt.Frame()
	for _, b := range []*ui.Bitmap{s.inkBmp, s.bgBmp, s.idxBmp} {
		if w, h := b.Size(); w != s.grid.cols || h != s.grid.rows {
			t.Fatalf("bitmap %dx%d does not cover the new %dx%d grid", w, h, s.grid.cols, s.grid.rows)
		}
	}
}
