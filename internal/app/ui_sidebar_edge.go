package app

import (
	"image"
	"math"

	"github.com/egoist/mygo/ui"
)

// sidebarEdgeCache holds the cached light/dark sidebar surface textures that
// give the sidebar a clean tonal separation with a soft-edged right boundary
// instead of a harsh 1px vertical divider.
type sidebarEdgeCache struct {
	light *ui.Bitmap
	dark  *ui.Bitmap
}

func (a *app) sidebarSurfaceBitmap(dark bool) *ui.Bitmap {
	if dark && a.sidebarEdge.dark != nil {
		return a.sidebarEdge.dark
	}
	if !dark && a.sidebarEdge.light != nil {
		return a.sidebarEdge.light
	}
	const w, h = 128, 8
	img := image.NewRGBA(image.Rect(0, 0, w, h))

	// Light mode: subtle cool-slate tonal veil (~3.8% over white/backdrop) so
	// the sidebar reads clearly as a distinct pane without a hard seam.
	// Dark mode: subtle elevated translucent glass veil (~4.2% white).
	var sr, sg, sb, baseA float64
	if dark {
		sr, sg, sb = 1.0, 1.0, 1.0
		baseA = 0.042
	} else {
		sr, sg, sb = 0.06, 0.11, 0.22
		baseA = 0.038
	}

	for iy := range h {
		for ix := range w {
			x := (float64(ix) + 0.5) / float64(w)
			// Uniform across ~96.2% of the sidebar width, dissolving gently
			// across the final ~3.8% (~9-10 DIPs) for a soft, crisp boundary.
			edge := 1.0 - edgeSmoothstep(0.962, 1.0, x)
			alpha := baseA * edge
			off := img.PixOffset(ix, iy)
			img.Pix[off+0] = uint8(math.Round(sr * alpha * 255))
			img.Pix[off+1] = uint8(math.Round(sg * alpha * 255))
			img.Pix[off+2] = uint8(math.Round(sb * alpha * 255))
			img.Pix[off+3] = uint8(math.Round(alpha * 255))
		}
	}
	bmp := ui.NewBitmap(img)
	if dark {
		a.sidebarEdge.dark = bmp
	} else {
		a.sidebarEdge.light = bmp
	}
	return bmp
}

// attachSidebarSurface paints the sidebar's translucent tonal surface with a
// gently feathered right edge so the transition into the main pane stays soft
// yet unmistakably structured. When overBackdrop is true, it always paints over
// the global cover backdrop even on windows with native Vibrancy enabled.
func (a *app) attachSidebarSurface(slot ui.Element, c *ui.Context, overBackdrop bool) {
	if c.Vibrancy() && !overBackdrop {
		return
	}
	bmp := a.sidebarSurfaceBitmap(a.pal.dark)
	slot.Draw(func(pt *ui.Painter, r ui.Rect) {
		pt.ImageRegion(bmp, ui.Rect{}, r, ui.ImageOptions{})
	})
}

func edgeSmoothstep(edge0, edge1, x float64) float64 {
	if x <= edge0 {
		return 0
	}
	if x >= edge1 {
		return 1
	}
	t := (x - edge0) / (edge1 - edge0)
	return t * t * (3 - 2*t)
}
