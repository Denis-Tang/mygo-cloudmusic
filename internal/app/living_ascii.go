package app

import (
	"image"
	"image/color"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// Living ASCII shared motion baseline and Personal FM card configuration.
// livingASCIIWindSpeed is the unified wind speed and sway amplitude baseline
// shared across any future views that adopt the effect.
const (
	livingASCIIWindSpeed = 1.0
	livingASCIIFrameRate = 30
	livingASCIICellW     = 5
	livingASCIICellH     = 7
	livingASCIIBins      = 8
	livingASCIIWeights   = 4
	livingASCIIFade      = 700 * time.Millisecond

	// Personal FM locks stroke texture strength and glyph scale to the finest,
	// most restrained end of the visual spectrum.
	fmASCIIStrength  = 0.25
	fmASCIICellScale = 1.0

	// Maximum cell luminance kept below white-text readability ceiling even
	// on bright or white album covers.
	livingASCIIMaxLuma = 0.56
)

// livingASCIIRamp holds 5x7 density glyphs for low-coherence gaps, darkest to
// brightest. Rightmost column (x=4) and bottom row (y=6) remain blank so
// neighbouring cells never merge into solid lines.
const livingASCIIRamp = " .:-+=o*#@"

var livingASCIIFont = map[byte][livingASCIICellH]string{
	' ': {".....", ".....", ".....", ".....", ".....", ".....", "....."},
	'.': {".....", ".....", ".....", ".....", ".....", "..#..", "....."},
	':': {".....", ".....", "..#..", ".....", ".....", "..#..", "....."},
	'-': {".....", ".....", ".....", ".###.", ".....", ".....", "....."},
	'+': {".....", ".....", "..#..", ".###.", "..#..", ".....", "....."},
	'=': {".....", ".....", ".###.", ".....", ".###.", ".....", "....."},
	'o': {".....", ".....", "..##.", ".#..#", ".#..#", "..##.", "....."},
	'*': {".....", "..#..", "#.#.#", ".###.", "#.#.#", "..#..", "....."},
	'#': {".....", ".#.#.", "#####", ".#.#.", "#####", ".#.#.", "....."},
	'@': {"..##.", ".#..#", ".#.##", ".#.##", ".#...", "..###", "....."},
}

var livingASCIIWeightSpecs = [livingASCIIWeights][2]float64{
	{1.6, 3},
	{3.6, 6},
	{3.6, 10},
	{3.6, 14},
}

// livingASCIIAtlasData holds the pre-rasterized 5x7 glyph strip (10 density
// glyphs + 32 directional strokes = 42 glyphs) and each glyph's lit pixel ratio.
type livingASCIIAtlasData struct {
	img          *image.RGBA
	bmp          *ui.Bitmap
	count        int
	strokesStart int
	covers       []float32
}

var livingASCIIAtlas = sync.OnceValue(buildLivingASCIIAtlas)

func strokeGlyph5x7(theta, halfLen, halfThick float64) [livingASCIICellH][livingASCIICellW]bool {
	var g [livingASCIICellH][livingASCIICellW]bool
	dx, dy := math.Cos(theta), -math.Sin(theta)
	// Centered inside the 4x6 active box (leaving col 4 and row 6 blank).
	const cx, cy = 1.5, 2.5
	for y := range livingASCIICellH - 1 {
		for x := range livingASCIICellW - 1 {
			hit := 0
			for sy := range 4 {
				for sx := range 4 {
					px := float64(x) + (float64(sx)+0.5)/4.0 - cx
					py := float64(y) + (float64(sy)+0.5)/4.0 - cy
					along := px*dx + py*dy
					across := math.Abs(-px*dy + py*dx)
					if across <= halfThick && math.Abs(along) <= halfLen {
						hit++
					}
				}
			}
			if hit >= 5 {
				g[y][x] = true
			}
		}
	}
	return g
}

func glyphLitCount(g [livingASCIICellH][livingASCIICellW]bool) int {
	n := 0
	for y := range livingASCIICellH {
		for x := range livingASCIICellW {
			if g[y][x] {
				n++
			}
		}
	}
	return n
}

func fitStrokeGlyph5x7(theta, halfLen, target float64) [livingASCIICellH][livingASCIICellW]bool {
	var best [livingASCIICellH][livingASCIICellW]bool
	bestCost := math.MaxFloat64
	for hl := 0.8; hl <= 4.6; hl += 0.15 {
		for ht := 0.2; ht <= hl*0.5; ht += 0.06 {
			g := strokeGlyph5x7(theta, hl, ht)
			cost := math.Abs(float64(glyphLitCount(g))-target)*10.0 + math.Abs(hl-halfLen) + ht*0.1
			if cost < bestCost {
				best, bestCost = g, cost
			}
		}
	}
	return best
}

func buildLivingASCIIAtlas() *livingASCIIAtlasData {
	glyphs := make([][livingASCIICellH][livingASCIICellW]bool, 0, len(livingASCIIRamp)+livingASCIIWeights*livingASCIIBins)
	for i := range len(livingASCIIRamp) {
		rows := livingASCIIFont[livingASCIIRamp[i]]
		var g [livingASCIICellH][livingASCIICellW]bool
		for y := range livingASCIICellH {
			for x := range livingASCIICellW {
				if rows[y][x] == '#' {
					g[y][x] = true
				}
			}
		}
		glyphs = append(glyphs, g)
	}
	for w := range livingASCIIWeights {
		spec := livingASCIIWeightSpecs[w]
		for b := range livingASCIIBins {
			theta := float64(b) / float64(livingASCIIBins) * math.Pi
			glyphs = append(glyphs, fitStrokeGlyph5x7(theta, spec[0], spec[1]))
		}
	}
	count := len(glyphs)
	covers := make([]float32, count)
	img := image.NewRGBA(image.Rect(0, 0, count*livingASCIICellW, livingASCIICellH))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i+3] = 255
	}
	for gi, g := range glyphs {
		lit := glyphLitCount(g)
		c := float32(lit) / float32(livingASCIICellW*livingASCIICellH)
		if c < 0.02 {
			c = 0.02
		}
		covers[gi] = c
		for y := range livingASCIICellH {
			for x := range livingASCIICellW {
				if !g[y][x] {
					continue
				}
				off := img.PixOffset(gi*livingASCIICellW+x, y)
				img.Pix[off] = 255
				img.Pix[off+1] = 255
				img.Pix[off+2] = 255
				img.Pix[off+3] = 255
			}
		}
	}
	return &livingASCIIAtlasData{
		img:          img,
		bmp:          ui.NewBitmap(img),
		count:        count,
		strokesStart: len(livingASCIIRamp),
		covers:       covers,
	}
}

// livingASCIIShaderSource composites the per-cell ink, per-cell glow and 5x7
// glyph index grids against the static 5x7 glyph atlas on the GPU. Keeping the
// fragment shader loop-free and branch-free guarantees fast, reliable D3D11
// ps_4_0, Metal, OpenGL and CPU execution with exact pixel alignment.
const livingASCIIShaderSource = `package main

var CellScale float

func Fragment(dst vec4, pos vec2) vec4 {
	s := max(CellScale, 1.0)
	px := floor(pos*pixelScale() + 0.001)
	cw := 5.0 * s
	ch := 7.0 * s
	grid := image0Size()
	cell := clamp(floor(vec2(px.x/cw, px.y/ch)), vec2(0.0), grid-vec2(1.0))
	local := clamp(floor(vec2(mod(px.x, cw)/s, mod(px.y, ch)/s)), vec2(0.0), vec2(4.0, 6.0))
	tc := cell + vec2(0.5)
	ink := image0At(tc).rgb
	bg := image1At(tc).rgb
	idx := floor(image2At(tc).r*255.0 + 0.5)
	mask := image3At(vec2(idx*5.0+local.x+0.5, local.y+0.5)).r
	col := mix(bg, ink, mask)
	return vec4(col, 1.0)
}
`

type livingASCIIShaderBundle struct {
	sh        *shader.Shader
	cellScale shader.Uniform
}

var livingASCIIShader = sync.OnceValue(func() livingASCIIShaderBundle {
	sh := shader.MustCompile(livingASCIIShaderSource)
	return livingASCIIShaderBundle{
		sh:        sh,
		cellScale: sh.Uniform("CellScale"),
	}
})

// rgb3 is a normalized sRGB color triple in [0, 1].
type rgb3 [3]float32

func (c rgb3) luma() float32 {
	return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
}

func mixRGB3(a, b rgb3, t float32) rgb3 {
	return rgb3{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func clamp01f(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func toRGB3(c ui.Color) rgb3 {
	return rgb3{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255}
}

// livingASCIIPalette is a song-derived 4-stop mood palette calibrated for dark
// atmospheric cards with crisp white foreground text.
type livingASCIIPalette struct {
	deep   rgb3
	mid    rgb3
	bright rgb3
	accent rgb3
}

func mixPalette(a, b livingASCIIPalette, t float32) livingASCIIPalette {
	return livingASCIIPalette{
		deep:   mixRGB3(a.deep, b.deep, t),
		mid:    mixRGB3(a.mid, b.mid, t),
		bright: mixRGB3(a.bright, b.bright, t),
		accent: mixRGB3(a.accent, b.accent, t),
	}
}

// fmDefaultPalette matches Personal FM's idle warm burgundy-plum gradient.
func fmDefaultPalette() livingASCIIPalette {
	return livingASCIIPalette{
		deep:   rgb3{0.14, 0.08, 0.14},
		mid:    rgb3{0.31, 0.16, 0.23},
		bright: rgb3{0.52, 0.28, 0.34},
		accent: rgb3{0.82, 0.64, 0.68},
	}
}

// livingASCIIPaletteFor derives a balanced palette from a cover's dominant
// color. Low-saturation (black/white/gray) covers stay clean silver-charcoal
// instead of drifting to muddy green or brown; nil/failed art falls back to
// fmDefaultPalette.
func livingASCIIPaletteFor(art *artwork) livingASCIIPalette {
	if art == nil || art.failed {
		return fmDefaultPalette()
	}
	return livingASCIIPaletteFromTint(art.tint)
}

func livingASCIIPaletteFromTint(tint ui.Color) livingASCIIPalette {
	h, s, _ := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
	if s <= 0.12 {
		// Neutral silver-charcoal fallback for monochrome covers.
		return livingASCIIPalette{
			deep:   rgb3{0.08, 0.085, 0.095},
			mid:    rgb3{0.19, 0.20, 0.22},
			bright: rgb3{0.40, 0.42, 0.46},
			accent: rgb3{0.76, 0.78, 0.82},
		}
	}
	sat := min(max(s*0.95, 0.36), 0.68)
	return livingASCIIPalette{
		deep:   toRGB3(hsvColor(h, min(sat*1.05, 0.72), 0.16)),
		mid:    toRGB3(hsvColor(h, sat, 0.36)),
		bright: toRGB3(hsvColor(math.Mod(h+14, 360), sat*0.86, 0.60)),
		accent: toRGB3(hsvColor(math.Mod(h+24, 360), sat*0.42, 0.84)),
	}
}

// coverWash is a compact 16x16 blurred color grid sampled from an artwork's
// backdrop wash so the ASCII field subtly echoes the cover's local color zones.
const coverWashSize = 16

type coverWash struct {
	pix [coverWashSize * coverWashSize]rgb3
}

func makeCoverWash(blurred *image.RGBA) *coverWash {
	if blurred == nil {
		return nil
	}
	b := blurred.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return nil
	}
	w := &coverWash{}
	for y := range coverWashSize {
		sy := b.Min.Y + y*b.Dy()/coverWashSize
		for x := range coverWashSize {
			sx := b.Min.X + x*b.Dx()/coverWashSize
			off := blurred.PixOffset(sx, sy)
			w.pix[y*coverWashSize+x] = rgb3{
				float32(blurred.Pix[off]) / 255,
				float32(blurred.Pix[off+1]) / 255,
				float32(blurred.Pix[off+2]) / 255,
			}
		}
	}
	return w
}

func (w *coverWash) sample(u, v float32) rgb3 {
	if w == nil {
		return rgb3{}
	}
	fx := clamp01f(u) * float32(coverWashSize-1)
	fy := clamp01f(v) * float32(coverWashSize-1)
	x0 := int(fx)
	y0 := int(fy)
	x1 := min(x0+1, coverWashSize-1)
	y1 := min(y0+1, coverWashSize-1)
	tx, ty := fx-float32(x0), fy-float32(y0)
	c00 := w.pix[y0*coverWashSize+x0]
	c10 := w.pix[y0*coverWashSize+x1]
	c01 := w.pix[y1*coverWashSize+x0]
	c11 := w.pix[y1*coverWashSize+x1]
	return mixRGB3(mixRGB3(c00, c10, tx), mixRGB3(c01, c11, tx), ty)
}

// livingASCIIConfig parameterizes one Living ASCII surface.
type livingASCIIConfig struct {
	strength  float32
	cellScale float32
	windSpeed float32
}

func fmASCIIConfig() livingASCIIConfig {
	return livingASCIIConfig{
		strength:  fmASCIIStrength,
		cellScale: fmASCIICellScale,
		windSpeed: livingASCIIWindSpeed,
	}
}

// Hash and value noise matching the deterministic visual flow of the demo.
func asciiHash(x, y float32) float32 {
	px := x*123.34 - float32(math.Floor(float64(x*123.34)))
	py := y*456.21 - float32(math.Floor(float64(y*456.21)))
	d := px*(px+45.32) + py*(py+45.32)
	px += d
	py += d
	v := px * py
	return v - float32(math.Floor(float64(v)))
}

// Neighbouring glyphs usually interpolate the same four noise samples.
// Remember just the last lattice square at each of the three frequencies.
type asciiNoiseCell struct {
	ix, iy     float32
	a, b, c, d float32
	valid      bool
}

func (n *asciiNoiseCell) sample(x, y float32) float32 {
	ix := float32(math.Floor(float64(x)))
	iy := float32(math.Floor(float64(y)))
	if !n.valid || ix != n.ix || iy != n.iy {
		n.ix, n.iy, n.valid = ix, iy, true
		n.a, n.b = asciiHash(ix, iy), asciiHash(ix+1, iy)
		n.c, n.d = asciiHash(ix, iy+1), asciiHash(ix+1, iy+1)
	}
	fx, fy := x-ix, y-iy
	ux := fx * fx * (3 - 2*fx)
	uy := fy * fy * (3 - 2*fy)
	ab := n.a + (n.b-n.a)*ux
	cd := n.c + (n.d-n.c)*ux
	return ab + (cd-ab)*uy
}

type asciiFBM [3]asciiNoiseCell

func (f *asciiFBM) sample(x, y float32) float32 {
	var s float32
	a := float32(0.5)
	for i := range f {
		s += a * f[i].sample(x, y)
		x = x*2.02 + 13.1
		y = y*2.02 + 7.7
		a *= 0.5
	}
	return s / 0.875
}

func smoothstep32(e0, e1, x float32) float32 {
	t := clamp01f((x - e0) / (e1 - e0))
	return t * t * (3 - 2*t)
}

func quantizeByte(v float32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(v*255 + 0.5)
}

type asciiCell struct{ seed, vignette float32 }

// The phase offset and vignette depend only on the grid dimensions.
func asciiCells(cols, rows int) []asciiCell {
	const tau = float32(2 * math.Pi)
	cells := make([]asciiCell, cols*rows)
	for gy := range rows {
		uvY := (float32(gy) + 0.5) / float32(rows)
		vgY := (uvY - 0.5) * 0.88
		for gx := range cols {
			uvX := (float32(gx) + 0.5) / float32(cols)
			vgX := (uvX - 0.5) * 1.12
			vg := clamp01f((vgX*vgX + vgY*vgY) * 2.3)
			cells[gy*cols+gx] = asciiCell{
				seed:     asciiHash(float32(gx)*0.73, float32(gy)*0.73) * tau,
				vignette: 1 - 0.22*float32(math.Pow(float64(vg), 1.6)),
			}
		}
	}
	return cells
}

// livingASCIIGrid holds the three small per-cell images uploaded to the GPU.
// Every pixel keeps alpha=255 to stay immune to premultiplied-alpha handling.
type livingASCIIGrid struct {
	cols, rows int
	ink        *image.RGBA
	bg         *image.RGBA
	idx        *image.RGBA
}

// computeGrid writes only to the spare buffer. The current pixels
// belong to Bitmap.Update until the replacement is ready.
func (s *fmASCIIState) computeGrid(cols, rows int, cfg livingASCIIConfig) livingASCIIGrid {
	cols, rows = max(cols, 1), max(rows, 1)
	if s.grid.cols != cols || s.grid.rows != rows {
		s.cells = asciiCells(cols, rows)
	}
	g := s.spare
	pal, washA, washB, washMix := s.curPal, s.fromWash, s.targetWash, s.washMix
	if g.cols != cols || g.rows != rows {
		r := image.Rect(0, 0, cols, rows)
		g = livingASCIIGrid{cols: cols, rows: rows, ink: image.NewRGBA(r), bg: image.NewRGBA(r), idx: image.NewRGBA(r)}
	}
	atlas := livingASCIIAtlas()
	inkImg, bgImg, idxImg := g.ink, g.bg, g.idx

	aspect := float32(cols*livingASCIICellW) / float32(rows*livingASCIICellH)
	t := s.simTime
	strength := clamp01f(cfg.strength)
	wind := cfg.windSpeed
	if wind <= 0 {
		wind = livingASCIIWindSpeed
	}
	e := clamp01f(s.energy)

	const pi = float32(math.Pi)
	sinLean := float32(math.Sin(float64(t * 0.5)))
	sunAz := 0.95 + 0.65*float32(math.Sin(float64(t*0.55)))
	hx, hy, hz := float32(math.Cos(float64(sunAz))), float32(math.Sin(float64(sunAz))), float32(1.35)
	hInv := 1 / float32(math.Sqrt(float64(hx*hx+hy*hy+hz*hz)))
	hx, hy, hz = hx*hInv, hy*hInv, hz*hInv

	glyphBoost := 1.25 + (2.15-1.25)*clamp01f((strength-0.25)/1.0)
	hiBoost := 1.08 + (1.35-1.08)*clamp01f((strength-0.25)/1.0)
	asciiMix := clamp01f(strength * 0.95)
	if asciiMix < 0.22 {
		asciiMix = 0.22
	}

	var flow, light asciiFBM
	for gy := range rows {
		uvY := (float32(gy) + 0.5) / float32(rows)
		isoY := uvY
		line := s.cells[gy*cols : (gy+1)*cols]
		for gx := range cols {
			uvX := (float32(gx) + 0.5) / float32(cols)
			isoX := uvX * aspect

			// Horizontal radio-wave school motion scaled by unified windSpeed.
			sub := flow.sample(isoX*1.6-t*0.65, isoY*2.4)*2 - 1
			wave := float32(math.Sin(float64(isoX*5.2 - t*1.9 + isoY*1.8 + 1.6*sub)))
			gust := smoothstep32(0.28, 0.88, 0.5+0.5*float32(math.Sin(float64(isoX*3.8-t*2.1+sub*2.2))))
			seed := line[gx].seed
			flutter := 0.14*float32(math.Sin(float64(t*2.2+seed))) + 0.07*float32(math.Sin(float64(t*3.5+seed*1.7)))
			heading := (0.08*sinLean + (0.48*wave+0.32*sub)*(0.85+0.25*e) + flutter) * wind

			sunPool := smoothstep32(0.28, 0.75, light.sample(isoX*1.4-t*0.32, isoY*1.8))

			col := mixRGB3(pal.deep, pal.mid, 0.35+0.55*sunPool)
			// Blend blurred cover wash when available, keeping transitions smooth.
			if washA != nil || washB != nil {
				wu, wv := uvX*0.7+0.15, uvY*0.7+0.15
				var wash rgb3
				switch {
				case washA != nil && washB != nil:
					wash = mixRGB3(washA.sample(wu, wv), washB.sample(wu, wv), washMix)
				case washB != nil:
					wash = mixRGB3(pal.mid, washB.sample(wu, wv), washMix)
				default:
					wash = mixRGB3(washA.sample(wu, wv), pal.mid, washMix)
				}
				// Soften wash luminance so overly bright covers never blow out white text.
				if wl := wash.luma(); wl > livingASCIIMaxLuma {
					s := livingASCIIMaxLuma / wl
					wash = rgb3{wash[0] * s, wash[1] * s, wash[2] * s}
				}
				col = mixRGB3(col, rgb3{wash[0] * 0.78, wash[1] * 0.78, wash[2] * 0.78}, 0.34)
			}
			col = mixRGB3(col, pal.bright, gust*sunPool*(0.40+0.18*e))

			// Anisotropic glint as strokes turn across virtual sun.
			sin, cos := math.Sincos(float64(heading))
			tx, ty, tz := float32(cos), float32(sin), float32(0.52)
			tInv := 1 / float32(math.Sqrt(float64(tx*tx+ty*ty+tz*tz)))
			th := (tx*hx + ty*hy + tz*hz) * tInv
			sinSq := 1 - th*th
			if sinSq < 0 {
				sinSq = 0
			}
			// The glint raises sin to 28, or its square to 14.
			sq := float64(sinSq)
			s4 := sq * sq
			s8 := s4 * s4
			s16 := s8 * s8
			glint := float32(s4*s8*s16) * (0.35 + 0.65*sunPool)
			gAmt := glint * (0.16 + 0.30*gust + 0.14*e)
			col = rgb3{
				clamp01f(col[0] + pal.accent[0]*gAmt),
				clamp01f(col[1] + pal.accent[1]*gAmt),
				clamp01f(col[2] + pal.accent[2]*gAmt),
			}

			// Enforce readability luminance ceiling across all album covers.
			if cl := col.luma(); cl > livingASCIIMaxLuma {
				s := livingASCIIMaxLuma / cl
				col = rgb3{col[0] * s, col[1] * s, col[2] * s}
			}

			// Quantize heading into 8 angle bins and pick glyph index.
			theta := heading
			if theta >= pi || theta <= -pi {
				theta = float32(math.Mod(float64(theta), float64(pi)))
			}
			if theta < 0 {
				theta += pi
			}
			bin := int(math.Floor(float64(theta/(pi/float32(livingASCIIBins))+0.5))) % livingASCIIBins
			coh := clamp01f(0.55 + 0.35*gust)
			l := col.luma()
			v := smoothstep32(0.0, 0.82, l)
			var glyphIdx int
			if coh > 0.30 && v > 0.03 {
				weight := 0
				switch {
				case v < 0.14:
					weight = 0
				case v < 0.36:
					weight = 1
				case v < 0.64:
					weight = 2
				default:
					weight = 3
				}
				glyphIdx = atlas.strokesStart + weight*livingASCIIBins + bin
			} else {
				glyphIdx = int(math.Floor(math.Pow(float64(v), 1.25) * float64(atlas.strokesStart)))
				if glyphIdx < 0 {
					glyphIdx = 0
				} else if glyphIdx >= atlas.strokesStart {
					glyphIdx = atlas.strokesStart - 1
				}
			}
			f := atlas.covers[glyphIdx]

			// Per-cell colour solve (from living-ascii): keeps cell average true
			// to the mood color while strokes remain crisp without neon clipping.
			target := l * (0.86 + 0.14*smoothstep32(0.15, 0.72, l))
			mx := max(col[0], max(col[1], col[2]))
			invMx := float32(1) / max(mx, 0.0001)
			hue := rgb3{col[0] * invMx, col[1] * invMx, col[2] * invMx}
			boost := glyphBoost + (hiBoost-glyphBoost)*smoothstep32(0.2, 0.72, l)
			gv := min(min(float32(1.0), mx*boost), target/max(f*max(hue.luma(), 0.0001), 0.0001))
			ink := rgb3{hue[0] * gv, hue[1] * gv, hue[2] * gv}
			shoulder := smoothstep32(0.72, 1.0, gv)
			if shoulder > 0 {
				il := ink.luma()
				cream := rgb3{
					il * (0.5 + 0.5*pal.accent[0]*1.15),
					il * (0.5 + 0.5*pal.accent[1]*1.15),
					il * (0.5 + 0.5*pal.accent[2]*1.15),
				}
				ink = mixRGB3(ink, cream, 0.36*shoulder)
			}
			lg := ink.luma()
			var bScale float32
			if f < 0.999 {
				bScale = clamp01f((target-f*lg)/((1-f)*max(l, 0.0001))*mx) * invMx
			}
			glow := rgb3{col[0] * bScale, col[1] * bScale, col[2] * bScale}

			// Mix raw mood field and ASCII strokes by strength (0.25 for FM).
			baseField := rgb3{col[0] * 0.92, col[1] * 0.92, col[2] * 0.92}
			finalInk := mixRGB3(baseField, ink, asciiMix)
			finalBg := mixRGB3(baseField, glow, asciiMix)

			vig := line[gx].vignette
			finalInk = rgb3{finalInk[0] * vig, finalInk[1] * vig, finalInk[2] * vig}
			finalBg = rgb3{finalBg[0] * vig, finalBg[1] * vig, finalBg[2] * vig}

			off := inkImg.PixOffset(gx, gy)
			inkImg.Pix[off] = quantizeByte(finalInk[0])
			inkImg.Pix[off+1] = quantizeByte(finalInk[1])
			inkImg.Pix[off+2] = quantizeByte(finalInk[2])
			inkImg.Pix[off+3] = 255

			bgImg.Pix[off] = quantizeByte(finalBg[0])
			bgImg.Pix[off+1] = quantizeByte(finalBg[1])
			bgImg.Pix[off+2] = quantizeByte(finalBg[2])
			bgImg.Pix[off+3] = 255

			idxImg.Pix[off] = uint8(glyphIdx)
			idxImg.Pix[off+1] = 0
			idxImg.Pix[off+2] = 0
			idxImg.Pix[off+3] = 255
		}
	}
	s.spare, s.grid = s.grid, g
	return g
}

// fmASCIIState owns the Personal FM card's Living ASCII animation timeline,
// smooth song-to-song color transitions, and cached per-cell GPU textures.
type fmASCIIState struct {
	inited bool

	// Palette & blurred cover transition (supports A -> B -> C retargeting).
	targetKey  string
	targetPal  livingASCIIPalette
	fromPal    livingASCIIPalette
	curPal     livingASCIIPalette
	targetWash *coverWash
	fromWash   *coverWash
	fadeAt     time.Time
	fading     bool
	washMix    float32

	// Wind simulation timeline.
	simTime  float32
	windVel  float32
	energy   float32
	lastTick time.Time

	// Cached cell bitmaps reused verbatim when paused or still.
	cells       []asciiCell
	grid, spare livingASCIIGrid
	inkBmp      *ui.Bitmap
	bgBmp       *ui.Bitmap
	idxBmp      *ui.Bitmap
	dirty       bool

	// gridComputes is also the generation of the three textures.
	gridComputes int
	frameAsks    int
}

// setTarget updates the desired song mood palette and blurred cover wash,
// smoothly retargeting from the currently displayed color on any change.
func (s *fmASCIIState) setTarget(now time.Time, key string, pal livingASCIIPalette, wash *coverWash, reduceMotion bool) {
	if !s.inited {
		s.inited = true
		s.targetKey = key
		s.targetPal = pal
		s.fromPal = pal
		s.curPal = pal
		s.targetWash = wash
		s.fromWash = wash
		s.washMix = 1
		s.fading = false
		s.dirty = true
		return
	}
	if key == s.targetKey && wash == s.targetWash && pal == s.targetPal {
		return
	}
	// Sample current blended palette before retargeting so A -> B -> C never snaps.
	s.advanceFade(now, reduceMotion)
	s.targetKey = key
	if reduceMotion {
		s.fromPal = pal
		s.targetPal = pal
		s.curPal = pal
		s.fromWash = wash
		s.targetWash = wash
		s.washMix = 1
		s.fading = false
		s.dirty = true
		return
	}
	s.fromPal = s.curPal
	s.targetPal = pal
	s.fromWash = s.targetWash
	s.targetWash = wash
	s.fadeAt = now
	s.washMix = 0
	s.fading = true
	s.dirty = true
}

func (s *fmASCIIState) advanceFade(now time.Time, reduceMotion bool) bool {
	if !s.fading {
		s.curPal = s.targetPal
		s.washMix = 1
		return false
	}
	if reduceMotion || now.Sub(s.fadeAt) >= livingASCIIFade {
		s.fading = false
		s.fromPal = s.targetPal
		s.curPal = s.targetPal
		s.fromWash = nil
		s.washMix = 1
		s.dirty = true
		return false
	}
	raw := float32(now.Sub(s.fadeAt)) / float32(livingASCIIFade)
	if raw < 0 {
		raw = 0
	}
	k := 1 - (1-raw)*(1-raw)*(1-raw)
	s.curPal = mixPalette(s.fromPal, s.targetPal, k)
	s.washMix = k
	s.dirty = true
	return true
}

// step advances wind inertia, simulation phase, and color fade at timestamp
// now. When frozen (e.g. Now Playing is opening over the page), all motion
// pauses immediately without requesting frames. It returns true only while
// another animation frame is actually needed.
func (s *fmASCIIState) step(now time.Time, active, frozen, reduceMotion bool, targetEnergy float32) bool {
	if !s.inited {
		s.setTarget(now, "", fmDefaultPalette(), nil, reduceMotion)
	}
	if frozen {
		s.lastTick = now
		return false
	}
	fading := s.advanceFade(now, reduceMotion)

	if reduceMotion {
		if s.windVel != 0 || s.energy != 0 {
			s.windVel, s.energy = 0, 0
			s.dirty = true
		}
		s.lastTick = now
		return false
	}

	dt := float32(0)
	if !s.lastTick.IsZero() && now.After(s.lastTick) {
		dt = float32(now.Sub(s.lastTick).Seconds())
		if dt > 0.05 {
			// Clamp large gaps (returning from background or another page) so
			// the wind resumes smoothly without a visual jump.
			dt = 0.05
		}
	}
	s.lastTick = now

	targetVel := float32(0)
	if active {
		targetVel = 1.0
	}
	if !active {
		targetEnergy = 0
	}
	if dt > 0 {
		rate := min(float32(1), 3.2*dt)
		s.windVel += (targetVel - s.windVel) * rate
		if math.Abs(float64(targetVel-s.windVel)) < 0.002 {
			s.windVel = targetVel
		}
		s.energy += (clamp01f(targetEnergy) - s.energy) * min(float32(1), 6.0*dt)
		if s.windVel > 0 {
			s.simTime += dt * livingASCIIWindSpeed * s.windVel
			s.dirty = true
		}
	} else if active && s.windVel == 0 {
		// Kick off wind on the first active frame so an animation frame is requested.
		s.windVel = 0.05
		s.dirty = true
	}

	return active || s.windVel > 0 || fading
}

// gridSizeFor returns the physical 5x7 cell count for a DIP rect at scale.
func gridSizeFor(r ui.Rect, scale, cellScale float32) (int, int) {
	if scale <= 0 {
		scale = 1
	}
	if cellScale < 1 {
		cellScale = 1
	}
	pw := float64(r.W * scale)
	ph := float64(r.H * scale)
	cols := int(math.Ceil(pw / (float64(livingASCIICellW) * float64(cellScale))))
	rows := int(math.Ceil(ph / (float64(livingASCIICellH) * float64(cellScale))))
	return max(1, cols), max(1, rows)
}

// drawLivingASCIILayer paints the composited ASCII cell bitmaps with the GPU
// shader; frame-budget tests swap it out to avoid running the CPU shader
// interpreter on full-size cards dozens of times per second.
var drawLivingASCIILayer = func(p *ui.Painter, r ui.Rect, radius, cellScale float32, ink, bg, idx *ui.Bitmap) {
	bundle := livingASCIIShader()
	vals := bundle.sh.NewValues().Float(bundle.cellScale, cellScale)
	bundle.sh.Draw(p, r, shader.Options{
		Values: vals,
		Images: [4]*ui.Bitmap{ink, bg, idx, livingASCIIAtlas().bmp},
		Radius: radius,
	})
}

// A shader with image inputs damages the whole card on every repaint, even
// when only the meter or the sidebar changed. Keep the last composite at
// device resolution while it can be reused.
type fmASCIILayer struct {
	w, h   int
	canvas *ui.Canvas
	grid   int
}

func (l *fmASCIILayer) paint(p *ui.Painter, r ui.Rect, radius, cellScale float32, s *fmASCIIState, moving bool) {
	if l == nil {
		drawLivingASCIILayer(p, r, radius, cellScale, s.inkBmp, s.bgBmp, s.idxBmp)
		return
	}
	// Snap both edges as Painter.Image does, including fractional scroll
	// offsets at non-integer screen scales.
	scale := p.Scale()
	px := func(x float32) int { return int(math.Round(float64(x * scale))) }
	w, h := px(r.X+r.W)-px(r.X), px(r.Y+r.H)-px(r.Y)
	stable := w == l.w && h == l.h
	if !stable {
		*l = fmASCIILayer{w: w, h: h}
	}
	// Avoid a second pass when every repaint needs a new grid, and avoid
	// allocating textures during resize or beyond 16 MiB of RGBA8.
	if moving || !cacheAtSize(p, w, h, 4<<20, stable) {
		l.canvas = nil
		drawLivingASCIILayer(p, r, radius, cellScale, s.inkBmp, s.bgBmp, s.idxBmp)
		return
	}
	if l.canvas == nil || l.grid != s.gridComputes {
		if l.canvas == nil {
			l.canvas = ui.NewCanvas(w, h)
		}
		l.canvas.Draw(p, func(cp *ui.Painter) {
			drawLivingASCIILayer(cp, ui.Rect{W: float32(w), H: float32(h)}, 0, cellScale, s.inkBmp, s.bgBmp, s.idxBmp)
		})
		l.grid = s.gridComputes
	}
	// Apply corner coverage just once, when compositing onto the page.
	p.Clip(r, radius, func() { p.Image(l.canvas.Bitmap(), r, ui.FillBox) })
}

// draw renders the Living ASCII FM backdrop inside r with rounded corners.
func (s *fmASCIIState) draw(p *ui.Painter, r ui.Rect, layer *fmASCIILayer, radius float32, active, frozen, reduceMotion bool, energy float32) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	cfg := fmASCIIConfig()
	now := p.Now()
	needMore := s.step(now, active, frozen, reduceMotion, energy)
	cols, rows := gridSizeFor(r, p.Scale(), cfg.cellScale)
	if s.dirty || s.grid.cols != cols || s.grid.rows != rows {
		g := s.computeGrid(cols, rows, cfg)
		if s.inkBmp == nil {
			s.inkBmp = ui.NewBitmap(g.ink)
			s.bgBmp = ui.NewBitmap(g.bg)
			s.idxBmp = ui.NewBitmap(g.idx)
		} else {
			// Keep the GPU textures while the grid dimensions stay the same.
			s.inkBmp.Update(g.ink)
			s.bgBmp.Update(g.bg)
			s.idxBmp.Update(g.idx)
		}
		s.dirty = false
		s.gridComputes++
	}
	layer.paint(p, r, radius, cfg.cellScale, s, needMore)
	if needMore {
		s.frameAsks++
		p.After(time.Second / livingASCIIFrameRate)
	}
}

// contrastRatio returns the WCAG luminance contrast ratio between white text
// and a normalized RGB background color (after optional dark scrim alpha).
func whiteContrastOver(bg rgb3, scrimAlpha float32) float32 {
	a := clamp01f(scrimAlpha)
	c := rgb3{bg[0] * (1 - a), bg[1] * (1 - a), bg[2] * (1 - a)}
	lin := func(v float32) float32 {
		if v <= 0.04045 {
			return v / 12.92
		}
		return float32(math.Pow(float64((v+0.055)/1.055), 2.4))
	}
	l := 0.2126*lin(c[0]) + 0.7152*lin(c[1]) + 0.0722*lin(c[2])
	return (1.0 + 0.05) / (l + 0.05)
}

// fmEnergy returns a subtle normalized audio energy level in [0, 1] from the
// player's frequency bands.
func fmEnergy(bands []float32, live bool) float32 {
	if !live || len(bands) == 0 {
		return 0
	}
	var sum float32
	for _, b := range bands {
		sum += clamp01f(b)
	}
	return clamp01f(sum / float32(len(bands)) * 1.35)
}

// solidRGBA creates a small solid color image; used for fallback/tests.
func solidRGBA(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return img
}
