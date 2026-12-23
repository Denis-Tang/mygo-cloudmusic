package app

import (
	"image"
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

const (
	// 0.75x gentle entrance rhythm: page content lands first, pauses briefly so
	// attention anchors on the cover and title, then blooms nonlinearly.
	arcEntranceDelay    = 145 * time.Millisecond
	arcEntranceDuration = 1120 * time.Millisecond
)

type arcCacheKey struct {
	src  *image.RGBA
	dark bool
}

type arcBackdropEntry struct {
	bmp  *ui.Bitmap
	tint ui.Color
}

type arcBackdropCache struct {
	items   map[arcCacheKey]arcBackdropEntry
	order   []arcCacheKey
	animKey string
	startAt time.Time
}

func (a *app) arcBackdropCoverURL() (string, bool) {
	if !a.settings.PlaylistBackdrop {
		return "", false
	}
	switch a.route.page {
	case pagePlaylist:
		if pl := a.playlists[a.route.id]; pl != nil {
			return pl.Cover(), true
		}
		return "", true
	case pageDaily:
		if len(a.daily) > 0 {
			return a.daily[0].Album.PicURL, true
		}
		return "", true
	case pageAlbum:
		if d := a.albums[a.route.id]; d != nil && d.album != nil {
			return d.album.PicURL, true
		}
		return "", true
	case pageBiliPlaylist:
		if pl := a.biliPlaylist(a.route.id); pl != nil {
			if pl.Cover != "" {
				return pl.Cover, true
			}
			if len(pl.Items) > 0 {
				return pl.Items[0].Track.Album.PicURL, true
			}
		}
		return "", true
	default:
		return "", false
	}
}

func (a *app) arcBackdropActive() bool {
	url, ok := a.arcBackdropCoverURL()
	return ok && url != ""
}

// arcMistEase is the nonlinear bloom curve (Scheme 1 · Morning Mist): quiet
// start, graceful mid-swell, and a long velvety settle.
func arcMistEase(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return 1 - math.Pow(1-math.Pow(t, 1.35), 3.2)
}

// attachArcBackdrop draws the OKLCH dual-layer cover backdrop directly on the
// full-window page container so it always paints strictly beneath the sidebar,
// cover art, typography, buttons, and track list. After the page lands, the
// backdrop pauses briefly and blooms nonlinearly into place.
func (a *app) attachArcBackdrop(host ui.Element, c *ui.Context) {
	url, ok := a.arcBackdropCoverURL()
	if !ok || url == "" {
		if a.arcCache != nil {
			a.arcCache.animKey = ""
		}
		return
	}
	art := a.art.get(netease.Sized(url, 600), true)
	entry := a.arcEntryFor(art, a.pal.dark)
	bmp := entry.bmp
	if bmp == nil {
		if a.arcCache != nil {
			a.arcCache.animKey = ""
		}
		return
	}

	// Trigger a fresh delayed entrance whenever the user enters a different page
	// or a newly decoded cover arrives, without re-triggering on theme flips.
	animKey := pageName(a.route.page) + "|" + url
	if a.arcCache.animKey != animKey {
		a.arcCache.animKey = animKey
		a.arcCache.startAt = c.Now()
	}
	startAt := a.arcCache.startAt
	reduceMotion := c.Preferences().ReduceMotion
	// Gracefully ease the pinned backdrop down as the hero scrolls out of view
	// so deep track lists breathe without harsh contrast against the top edge.
	retreatFloor := 0.36
	if a.settings.topEdgeStyle() == topEdgeIslands {
		retreatFloor = 0.42
	}

	_, winH := c.Size()
	h := max(460, min(winH*0.62, 540))
	host.Draw(func(p *ui.Painter, r ui.Rect) {
		var prog float64
		if reduceMotion {
			prog = 1
		} else {
			elapsed := p.Now().Sub(startAt)
			total := arcEntranceDelay + arcEntranceDuration
			switch {
			case elapsed < arcEntranceDelay:
				p.AnimationFrame()
				return
			case elapsed < total:
				raw := float64(elapsed-arcEntranceDelay) / float64(arcEntranceDuration)
				prog = arcMistEase(raw)
				p.AnimationFrame()
			default:
				prog = 1
			}
		}
		scrollFade := 1.0 - (1.0-retreatFloor)*arcSmoothstep(60, 260, float64(a.scrollY))
		alpha := prog * scrollFade
		if alpha <= 0.002 {
			return
		}
		dst := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: min(r.H, h)}
		opts := ui.ImageOptions{}
		if alpha < 0.999 {
			opts.Tint = ui.RGBA(255, 255, 255, float32(alpha))
		}
		if prog < 0.999 {
			sc := float32(1.04 - 0.04*prog)
			cx := dst.X + dst.W*0.5
			cy := dst.Y + dst.H*0.35
			p.Transform(ui.Scaling(sc, sc), cx, cy, func() {
				p.ImageRegion(bmp, ui.Rect{}, dst, opts)
			})
			return
		}
		p.ImageRegion(bmp, ui.Rect{}, dst, opts)
	})
}

// arcBackdropTint returns the OKLCH cover-harmonized top mist color matching
// the active page's cover backdrop, or the page's plain background when no
// cover backdrop is showing.
func (a *app) arcBackdropTint() ui.Color {
	url, ok := a.arcBackdropCoverURL()
	if !ok || url == "" {
		return a.pal.bg
	}
	art := a.art.get(netease.Sized(url, 600), true)
	entry := a.arcEntryFor(art, a.pal.dark)
	if entry.bmp == nil || entry.tint.A == 0 {
		return a.pal.bg
	}
	return entry.tint
}

func (a *app) arcEntryFor(art *artwork, dark bool) arcBackdropEntry {
	if art == nil || art.arcImg == nil {
		return arcBackdropEntry{}
	}
	if a.arcCache == nil {
		a.arcCache = &arcBackdropCache{items: map[arcCacheKey]arcBackdropEntry{}}
	}
	key := arcCacheKey{src: art.arcImg, dark: dark}
	if entry, ok := a.arcCache.items[key]; ok {
		return entry
	}
	rgba, tint := renderCleanBackdropWithTint(art.arcImg, dark)
	entry := arcBackdropEntry{bmp: ui.NewBitmap(rgba), tint: tint}
	const maxCached = 12
	if len(a.arcCache.order) >= maxCached {
		evict := a.arcCache.order[0]
		a.arcCache.order = a.arcCache.order[1:]
		delete(a.arcCache.items, evict)
	}
	a.arcCache.items[key] = entry
	a.arcCache.order = append(a.arcCache.order, key)
	return entry
}

// --- Perceptual OKLCH color math (Björn Ottosson's OKLab) ---

type oklchColor struct{ L, C, H float64 } // L in [0..1], C >= 0, H in radians

func srgbToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func linearToSRGB(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func srgbToOKLCH(r, g, b float64) oklchColor {
	lr, lg, lb := srgbToLinear(r), srgbToLinear(g), srgbToLinear(b)
	l := 0.4122214708*lr + 0.5363325363*lg + 0.0514459929*lb
	m := 0.2119034982*lr + 0.6806995451*lg + 0.1073969566*lb
	s := 0.0883024619*lr + 0.2817188376*lg + 0.6299787005*lb

	l_ := math.Cbrt(max(0, l))
	m_ := math.Cbrt(max(0, m))
	s_ := math.Cbrt(max(0, s))

	L := 0.2104542553*l_ + 0.7936177850*m_ - 0.0040720468*s_
	A := 1.9779984951*l_ - 2.4285922050*m_ + 0.4505937099*s_
	B := 0.0259040371*l_ + 0.7827717662*m_ - 0.8086757660*s_

	C := math.Hypot(A, B)
	H := math.Atan2(B, A)
	return oklchColor{L: L, C: C, H: H}
}

func oklchToSRGB(c oklchColor) (float64, float64, float64) {
	A := c.C * math.Cos(c.H)
	B := c.C * math.Sin(c.H)

	l_ := c.L + 0.3963377774*A + 0.2158037573*B
	m_ := c.L - 0.1055613458*A - 0.0638541728*B
	s_ := c.L - 0.0894841775*A - 1.2914855480*B

	l := l_ * l_ * l_
	m := m_ * m_ * m_
	s := s_ * s_ * s_

	lr := +4.0767416621*l - 3.3077115913*m + 0.2309699292*s
	lg := -1.2684380046*l + 2.6097574011*m - 0.3413193965*s
	lb := -0.0041960863*l - 0.7034186147*m + 1.7076147010*s

	return arcClamp01(linearToSRGB(lr)), arcClamp01(linearToSRGB(lg)), arcClamp01(linearToSRGB(lb))
}

type coverPalette struct {
	h1      float64
	h2      float64
	chroma  float64
	p10Luma float64
	p90Luma float64
}

func extractCleanPalette(img *image.RGBA) coverPalette {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	const bins = 36
	var binWeight, binSin, binCos, binChroma [bins]float64
	var lumHist [64]int
	totalSamples := 0
	chromaSum := 0.0

	stepX := max(1, w/64)
	stepY := max(1, h/64)
	for y := 0; y < h; y += stepY {
		for x := 0; x < w; x += stepX {
			off := img.PixOffset(b.Min.X+x, b.Min.Y+y)
			r := float64(img.Pix[off]) / 255
			g := float64(img.Pix[off+1]) / 255
			bl := float64(img.Pix[off+2]) / 255
			ok := srgbToOKLCH(r, g, bl)
			totalSamples++
			li := min(63, max(0, int(ok.L*63.99)))
			lumHist[li]++
			chromaSum += ok.C

			if ok.C < 0.032 || ok.L < 0.16 || ok.L > 0.94 {
				continue
			}
			deg := math.Mod(ok.H*180/math.Pi+360, 360)
			bi := int(deg/10) % bins
			lumaPref := max(0.2, 1.0-math.Abs(ok.L-0.62)*0.9)
			wt := ok.C * ok.C * lumaPref
			binWeight[bi] += wt
			binSin[bi] += math.Sin(ok.H) * wt
			binCos[bi] += math.Cos(ok.H) * wt
			binChroma[bi] += ok.C * wt
		}
	}

	p10, p90 := 0.20, 0.80
	if totalSamples > 0 {
		cum := 0
		got10 := false
		for i, cnt := range lumHist {
			cum += cnt
			if !got10 && cum >= totalSamples/10 {
				p10 = float64(i) / 63.0
				got10 = true
			}
			if cum >= (totalSamples*9)/10 {
				p90 = float64(i) / 63.0
				break
			}
		}
	}
	if p90-p10 < 0.18 {
		mid := 0.5 * (p10 + p90)
		p10, p90 = max(0, mid-0.09), min(1, mid+0.09)
	}

	bestBin := -1
	bestScore := 0.0
	for i := range bins {
		score := binWeight[i] + 0.5*binWeight[(i+bins-1)%bins] + 0.5*binWeight[(i+1)%bins]
		if score > bestScore {
			bestScore = score
			bestBin = i
		}
	}

	pal := coverPalette{
		h1:      235 * math.Pi / 180,
		h2:      255 * math.Pi / 180,
		chroma:  0,
		p10Luma: p10,
		p90Luma: p90,
	}
	if bestBin >= 0 && bestScore > 0.002 {
		var sSum, cSum, wSum, chSum float64
		for _, off := range []int{-1, 0, 1} {
			idx := (bestBin + off + bins) % bins
			w := binWeight[idx]
			sSum += binSin[idx]
			cSum += binCos[idx]
			wSum += w
			chSum += binChroma[idx]
		}
		if wSum > 0 {
			pal.h1 = math.Atan2(sSum, cSum)
			pal.chroma = arcClamp01((chSum/wSum - 0.025) / 0.14)
		}
		bestH2 := pal.h1 + 26*math.Pi/180
		bestH2Score := 0.0
		for i := range bins {
			if binWeight[i] <= 0 {
				continue
			}
			hi := math.Atan2(binSin[i], binCos[i])
			diff := math.Abs(angleDiff(hi, pal.h1)) * 180 / math.Pi
			if diff >= 18 && diff <= 52 && binWeight[i] > bestH2Score {
				bestH2Score = binWeight[i]
				bestH2 = hi
			}
		}
		pal.h2 = bestH2
	}
	if totalSamples > 0 && chromaSum/float64(totalSamples) < 0.015 {
		pal.chroma = 0
	}
	return pal
}

func angleDiff(a, b float64) float64 {
	d := math.Mod(a-b+math.Pi, 2*math.Pi)
	if d < 0 {
		d += 2 * math.Pi
	}
	return d - math.Pi
}

func lerpAngle(a, b, t float64) float64 {
	return a + angleDiff(b, a)*t
}

func softBlurCopy(src *image.RGBA, radius, passes int) *image.RGBA {
	b := src.Bounds()
	n := b.Dx()
	if n != b.Dy() || n <= 0 || radius <= 0 || passes <= 0 {
		return src
	}
	px := make([][3]float64, n*n)
	for y := range n {
		for x := range n {
			off := src.PixOffset(b.Min.X+x, b.Min.Y+y)
			px[y*n+x] = [3]float64{
				float64(src.Pix[off]),
				float64(src.Pix[off+1]),
				float64(src.Pix[off+2]),
			}
		}
	}
	tmp := make([][3]float64, n*n)
	for range passes {
		boxBlur(px, tmp, n, radius)
	}
	out := image.NewRGBA(image.Rect(0, 0, n, n))
	for i, p := range px {
		out.Pix[4*i+0] = uint8(math.Max(0, math.Min(255, p[0])))
		out.Pix[4*i+1] = uint8(math.Max(0, math.Min(255, p[1])))
		out.Pix[4*i+2] = uint8(math.Max(0, math.Min(255, p[2])))
		out.Pix[4*i+3] = 255
	}
	return out
}

func buildLumaField(src *image.RGBA, radius, passes int) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	gray := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			off := src.PixOffset(b.Min.X+x, b.Min.Y+y)
			r := float64(src.Pix[off]) / 255
			g := float64(src.Pix[off+1]) / 255
			bl := float64(src.Pix[off+2]) / 255
			ok := srgbToOKLCH(r, g, bl)
			v := uint8(math.Round(arcClamp01(ok.L) * 255))
			o := gray.PixOffset(x, y)
			gray.Pix[o+0] = v
			gray.Pix[o+1] = v
			gray.Pix[o+2] = v
			gray.Pix[o+3] = 255
		}
	}
	return softBlurCopy(gray, radius, passes)
}

// renderCleanBackdrop renders Scheme A (Dual-Layer OKLCH): a clean luminous
// ambient color wash underneath infused with a delicate same-hue watercolor
// silhouette extracted from the cover's tonal structure, avoiding muddy
// complementary-color mixing while keeping subtle cover shapes recognizable.
func renderCleanBackdrop(src *image.RGBA, dark bool) *image.RGBA {
	img, _ := renderCleanBackdropWithTint(src, dark)
	return img
}

func renderCleanBackdropWithTint(src *image.RGBA, dark bool) (*image.RGBA, ui.Color) {
	const (
		texW = 720
		texH = 340

		x0, y0 = 0.0, 0.80
		x1, y1 = 0.34, 0.62
		x2, y2 = 1.0, 0.58

		featherOut = 0.24
		featherIn  = 0.16
	)

	pal := extractCleanPalette(src)
	var tr, tg, tb float64
	if dark {
		tr, tg, tb = oklchToSRGB(oklchColor{L: 0.185, C: pal.chroma * 0.042, H: pal.h1})
	} else {
		L := 0.928
		C := pal.chroma * 0.034
		if pal.chroma < 0.05 {
			L = 0.935
			C = 0.005
		}
		tr, tg, tb = oklchToSRGB(oklchColor{L: L, C: C, H: pal.h1})
	}
	harmTint := ui.RGB(uint8(math.Round(tr*255)), uint8(math.Round(tg*255)), uint8(math.Round(tb*255)))
	lumaBlurred := buildLumaField(src, 3, 3)
	out := image.NewRGBA(image.Rect(0, 0, texW, texH))

	aspect := float64(texW) / float64(texH)
	vSpan := 1.0 / aspect
	vStart := 0.06
	lumaSpan := max(0.20, pal.p90Luma-pal.p10Luma)

	arcY := make([]float64, texW)
	normScale := make([]float64, texW)
	for ix := range texW {
		x := (float64(ix) + 0.5) / float64(texW)
		t := solveQuadBezierT(x0, x1, x2, x)
		u := 1 - t
		y := u*u*y0 + 2*u*t*y1 + t*t*y2
		dx := 2*u*(x1-x0) + 2*t*(x2-x1)
		dy := 2*u*(y1-y0) + 2*t*(y2-y1)
		slope := 0.0
		if math.Abs(dx) > 1e-5 {
			slope = dy / dx
		}
		arcY[ix] = y
		normScale[ix] = 1.0 / math.Sqrt(1.0+slope*slope)
	}

	for iy := range texH {
		y := (float64(iy) + 0.5) / float64(texH)
		bottomFade := 1.0 - arcSmoothstep(0.84, 1.0, y)
		v := arcClamp01(vStart + y*vSpan)
		for ix := range texW {
			x := (float64(ix) + 0.5) / float64(texW)

			signedDist := (arcY[ix] - y) * normScale[ix]
			mask := arcSmoothstep(-featherOut, featherIn, signedDist)
			mask = mask * (0.42 + 0.58*mask)
			mask *= bottomFade
			if mask <= 0.001 {
				continue
			}

			u := arcClamp01(x*0.94 + 0.03)
			orb1 := math.Exp(-math.Pow((x-0.22)/0.44, 2) - math.Pow((y-0.30)/0.52, 2))
			orb2 := math.Exp(-math.Pow((x-0.80)/0.48, 2) - math.Pow((y-0.24)/0.48, 2))
			hue := lerpAngle(pal.h1, pal.h2, arcClamp01(x*0.75+0.12*y))

			lv, _, _ := sampleBilinear(lumaBlurred, u, v)
			tone := arcClamp01((lv - pal.p10Luma) / lumaSpan)
			ink := 1.0 - tone

			var r, g, b, alpha float64
			if dark {
				L := 0.22 + 0.10*orb1 + 0.07*orb2 - 0.085*ink
				C := pal.chroma * (0.052 + 0.038*orb1 + 0.024*orb2 + 0.014*(1-ink))
				r, g, b = oklchToSRGB(oklchColor{L: arcClamp01(L), C: max(0, C), H: hue})
				alpha = mask * 0.86
			} else {
				L := 0.946 - 0.028*orb1 - 0.018*orb2 - 0.068*math.Pow(ink, 1.15)
				C := pal.chroma * (0.026 + 0.028*orb1 + 0.016*orb2 + 0.016*ink)
				if pal.chroma < 0.05 {
					L = 0.942 - 0.016*orb1 - 0.058*math.Pow(ink, 1.15)
					C = 0.005
				}
				r, g, b = oklchToSRGB(oklchColor{L: arcClamp01(L), C: max(0, C), H: hue})
				alpha = mask * 0.90
			}

			off := out.PixOffset(ix, iy)
			out.Pix[off+0] = uint8(math.Round(r * alpha * 255))
			out.Pix[off+1] = uint8(math.Round(g * alpha * 255))
			out.Pix[off+2] = uint8(math.Round(b * alpha * 255))
			out.Pix[off+3] = uint8(math.Round(alpha * 255))
		}
	}
	return out, harmTint
}

func solveQuadBezierT(x0, x1, x2, x float64) float64 {
	a := x0 - 2*x1 + x2
	b := 2 * (x1 - x0)
	c := x0 - x
	if math.Abs(a) < 1e-6 {
		if math.Abs(b) < 1e-6 {
			return arcClamp01(x)
		}
		return arcClamp01(-c / b)
	}
	disc := b*b - 4*a*c
	if disc < 0 {
		disc = 0
	}
	sq := math.Sqrt(disc)
	t1 := (-b + sq) / (2 * a)
	t2 := (-b - sq) / (2 * a)
	if t1 >= -1e-4 && t1 <= 1+1e-4 {
		return arcClamp01(t1)
	}
	return arcClamp01(t2)
}

func sampleBilinear(img *image.RGBA, u, v float64) (float64, float64, float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	fx := u * float64(w-1)
	fy := v * float64(h-1)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	x1 := min(w-1, x0+1)
	y1 := min(h-1, y0+1)
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	at := func(x, y int) (float64, float64, float64) {
		off := img.PixOffset(b.Min.X+x, b.Min.Y+y)
		return float64(img.Pix[off]) / 255, float64(img.Pix[off+1]) / 255, float64(img.Pix[off+2]) / 255
	}
	r00, g00, b00 := at(x0, y0)
	r10, g10, b10 := at(x1, y0)
	r01, g01, b01 := at(x0, y1)
	r11, g11, b11 := at(x1, y1)

	lerp := func(a, b, t float64) float64 { return a + (b-a)*t }
	return lerp(lerp(r00, r10, tx), lerp(r01, r11, tx), ty),
		lerp(lerp(g00, g10, tx), lerp(g01, g11, tx), ty),
		lerp(lerp(b00, b10, tx), lerp(b01, b11, tx), ty)
}

func arcSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := arcClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func arcClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
