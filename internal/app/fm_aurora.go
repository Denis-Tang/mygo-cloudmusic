package app

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// Gemini Neural Expressive iridescent aurora shader for the full Private FM
// right-pane backdrop.
//
// The shader is single-pass, loop-free, and branch-free so it compiles cleanly
// across Direct3D 11 (ps_4_0), Metal, OpenGL, WebGL 2, and the CPU fallback.
// It renders the low-frequency atmospheric aurora field into a compact GPU
// ui.Canvas (hardware-upscaled with bilinear smoothing and reused verbatim
// while idle), paired with a full-resolution Oklab conic-gradient iridescent
// perimeter accent along the pane's edges.
const fmAuroraShaderSource = `package main

var Time float
var Energy float
var LightMode float

var Base vec3
var OrbA vec3
var OrbB vec3
var OrbC vec3
var RimA vec3
var RimB vec3

func hash21(p vec2) float {
	q := fract(p * vec2(123.34, 456.21))
	q += dot(q, q + vec2(45.32))
	return fract(q.x * q.y)
}

func Fragment(dst vec4, pos vec2) vec4 {
	s := max(rectSize(), vec2(1.0))
	uv := pos / s
	aspect := s.x / s.y
	p := vec2((uv.x-0.5)*aspect, uv.y-0.5)

	t := Time
	e := clamp(Energy, 0.0, 1.0)

	// Organic domain warp creates flowing silk aurora curvature across the full pane.
	w1x := sin(p.y*2.1 + t*0.36 + 0.5)
	w1y := cos(p.x*1.65 - t*0.29 + 0.3)
	q := p + vec2(w1x*0.20, w1y*0.16)

	// Two sweeping counter-drifting iridescent aurora ribbons across the canvas.
	ribbon1Y := q.y + 0.22*sin(q.x*1.7+t*0.42) - 0.07*cos(q.x*2.8-t*0.26) + 0.14
	ribbon1 := exp(-ribbon1Y * ribbon1Y * 4.4)

	ribbon2Y := q.y - 0.24*cos(q.x*1.5-t*0.35+1.2) + 0.08*sin(q.x*2.4+t*0.24) - 0.16
	ribbon2 := exp(-ribbon2Y * ribbon2Y * 5.0)

	// Three large soft elliptical orbs positioned to frame the hero FM card,
	// top-right header, and glow softly through the translucent Heart Mode card below.
	cA := vec2(-0.28*aspect+0.11*sin(t*0.31), -0.22+0.10*cos(t*0.27))
	dA := (p - cA) * vec2(0.86, 1.05)
	orb1 := exp(-dot(dA, dA) * 2.15)

	cB := vec2(0.28*aspect+0.12*cos(t*0.26+1.3), -0.14+0.11*sin(t*0.30))
	dB := (p - cB) * vec2(0.82, 1.02)
	orb2 := exp(-dot(dB, dB) * 2.35)

	cC := vec2(0.06*aspect+0.16*sin(t*0.29+2.4), 0.30+0.10*cos(t*0.24+0.8))
	dC := (p - cC) * vec2(0.74, 1.16)
	orb3 := exp(-dot(dC, dC) * 2.35)

	// Prismatic interference shimmer where aurora ribbons cross.
	crest := smoothstep(0.16, 0.90, ribbon1*ribbon2*1.5)

	// Soft inward luminous perimeter edge glow around the pane border.
	edgeDist := min(min(uv.x, 1.0-uv.x)*aspect, min(uv.y, 1.0-uv.y))
	rimHalo := exp(-edgeDist * 10.5)

	rel := uv - vec2(0.5)
	dir := rel / max(length(rel), 0.001)
	ang := t * 0.38
	ca := cos(ang)
	sa := sin(ang)
	rx := dir.x*ca - dir.y*sa
	ry := dir.x*sa + dir.y*ca
	rimColor := mix(mix(RimA, RimB, 0.5+0.5*rx), OrbC, 0.24*(0.5+0.5*ry))
	rimWave := 0.68 + 0.32*(0.5 + 0.5*(dir.x*ca + dir.y*sa))

	boost := 1.0 + 0.22*e
	var col vec3

	if LightMode < 0.5 {
		// Dark mode: deep velvety obsidian-indigo night sky with luminous
		// flowing Gemini iridescent aurora ribbons and glowing perimeter edge.
		topLift := 0.88 + 0.14*(1.0-uv.y)
		col = Base * topLift
		col += OrbA * (0.15*orb1 + 0.14*ribbon1) * boost
		col += OrbB * (0.14*orb2 + 0.13*ribbon2) * boost
		col += OrbC * (0.13*orb3 + 0.14*crest) * boost
		col += mix(RimA, RimB, 0.5+0.5*sin(q.x*1.6-t*0.35)) * (0.10 * crest * boost)

		// Deeper vignette frames the content and seamlessly meets the dark sidebar/chrome.
		vg := clamp(dot(uv-vec2(0.5), uv-vec2(0.5))*1.25, 0.0, 1.0)
		col *= 1.0 - 0.30*vg

		// Soft filmic shoulder keeps the dark canvas velvety while letting ribbons gleam.
		col = col / (vec3(1.0) + col*0.48)

		// Refined luminous iridescent perimeter edge glow along the pane edges.
		col += rimColor * (0.15 * rimHalo * (1.0 + 0.35*e) * rimWave)
	} else {
		// Light mode: pearlescent alabaster canvas with delicate airy iridescent
		// washes and high-contrast readability for dark typography.
		col = Base
		col = mix(col, mix(Base, OrbA, 0.24), clamp(0.66*orb1+0.34*ribbon1, 0.0, 1.0))
		col = mix(col, mix(Base, OrbB, 0.22), clamp(0.64*orb2+0.32*ribbon2, 0.0, 1.0))
		col = mix(col, mix(Base, OrbC, 0.20), clamp(0.60*orb3+0.28*crest, 0.0, 1.0))

		// Airy top-edge luminescence.
		col = mix(col, vec3(1.0), smoothstep(0.65, 0.0, uv.y)*0.18)

		// Delicate pastel iridescent perimeter halo along the pane edges.
		col = mix(col, rimColor, clamp(0.16*rimHalo*rimWave*(1.0+0.20*e), 0.0, 0.28))
	}

	// Micro-dither eliminates 8-bit gradient banding across large panes.
	dither := (hash21(pos*pixelScale()) - 0.5) / 255.0
	col = clamp(col+vec3(dither), vec3(0.0), vec3(1.0))
	return vec4(col, 1.0)
}
`

const (
	fmAuroraFade  = 750 * time.Millisecond
	fmAuroraSpeed = 0.72

	fmPaneCanvasW = 192
	fmPaneCanvasH = 160
)

type fmAuroraShaderBundle struct {
	sh        *shader.Shader
	time      shader.Uniform
	energy    shader.Uniform
	lightMode shader.Uniform
	base      shader.Uniform
	orbA      shader.Uniform
	orbB      shader.Uniform
	orbC      shader.Uniform
	rimA      shader.Uniform
	rimB      shader.Uniform
}

var fmAuroraShader = sync.OnceValue(func() fmAuroraShaderBundle {
	sh := shader.MustCompile(fmAuroraShaderSource)
	return fmAuroraShaderBundle{
		sh:        sh,
		time:      sh.Uniform("Time"),
		energy:    sh.Uniform("Energy"),
		lightMode: sh.Uniform("LightMode"),
		base:      sh.Uniform("Base"),
		orbA:      sh.Uniform("OrbA"),
		orbB:      sh.Uniform("OrbB"),
		orbC:      sh.Uniform("OrbC"),
		rimA:      sh.Uniform("RimA"),
		rimB:      sh.Uniform("RimB"),
	}
})

// fmAuroraPalette defines the 6-stop color harmony of the full-pane
// Gemini-inspired iridescent aurora backdrop.
type fmAuroraPalette struct {
	base rgb3
	orbA rgb3
	orbB rgb3
	orbC rgb3
	rimA rgb3
	rimB rgb3
}

func rgb3Color(c rgb3, alpha float32) ui.Color {
	return ui.RGB(quantizeByte(c[0]), quantizeByte(c[1]), quantizeByte(c[2])).Alpha(alpha)
}

func mixAuroraPalette(a, b fmAuroraPalette, t float32) fmAuroraPalette {
	return fmAuroraPalette{
		base: mixRGB3(a.base, b.base, t),
		orbA: mixRGB3(a.orbA, b.orbA, t),
		orbB: mixRGB3(a.orbB, b.orbB, t),
		orbC: mixRGB3(a.orbC, b.orbC, t),
		rimA: mixRGB3(a.rimA, b.rimA, t),
		rimB: mixRGB3(a.rimB, b.rimB, t),
	}
}

// fmAuroraDefaultPalette is the signature Gemini Neural Expressive ambient
// aurora palette for idle Private FM in dark or light mode.
func fmAuroraDefaultPalette(dark bool, accent ui.Color) fmAuroraPalette {
	tint := toRGB3(accent)
	if dark {
		return fmAuroraPalette{
			base: rgb3{0.074, 0.078, 0.112},
			orbA: rgb3{0.25, 0.48, 0.98},
			orbB: rgb3{0.58, 0.34, 0.94},
			orbC: tint,
			rimA: rgb3{0.44, 0.84, 0.98},
			rimB: rgb3{0.84, 0.54, 0.96},
		}
	}
	return fmAuroraPalette{
		base: rgb3{0.976, 0.980, 0.994},
		orbA: rgb3{0.46, 0.66, 0.98},
		orbB: rgb3{0.68, 0.52, 0.96},
		orbC: tint,
		rimA: rgb3{0.46, 0.78, 0.96},
		rimB: rgb3{0.78, 0.56, 0.96},
	}
}

// fmAuroraPaletteFor derives a refined iridescent full-pane aurora palette
// from an album cover's dominant color and optional blurred wash, harmonizing
// cover character with tasteful Gemini-inspired prismatic highlights.
func fmAuroraPaletteFor(art *artwork, dark bool, accent ui.Color) fmAuroraPalette {
	if art == nil || art.failed {
		return fmAuroraDefaultPalette(dark, accent)
	}
	pal := fmAuroraPaletteFromTint(art.tint, dark)
	if art.wash != nil {
		w1 := art.wash.sample(0.28, 0.32)
		w2 := art.wash.sample(0.72, 0.68)
		if w1.luma() > 0.08 && w1.luma() < 0.88 {
			pal.orbA = mixRGB3(pal.orbA, w1, 0.22)
		}
		if w2.luma() > 0.08 && w2.luma() < 0.88 {
			pal.orbB = mixRGB3(pal.orbB, w2, 0.22)
		}
	}
	return pal
}

func fmAuroraPaletteFromTint(tint ui.Color, dark bool) fmAuroraPalette {
	h, s, _ := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
	if s <= 0.12 {
		if dark {
			return fmAuroraPalette{
				base: rgb3{0.076, 0.080, 0.096},
				orbA: rgb3{0.34, 0.44, 0.68},
				orbB: rgb3{0.50, 0.42, 0.70},
				orbC: rgb3{0.64, 0.68, 0.80},
				rimA: rgb3{0.56, 0.80, 0.96},
				rimB: rgb3{0.78, 0.70, 0.95},
			}
		}
		return fmAuroraPalette{
			base: rgb3{0.976, 0.980, 0.990},
			orbA: rgb3{0.56, 0.68, 0.88},
			orbB: rgb3{0.70, 0.62, 0.90},
			orbC: rgb3{0.84, 0.72, 0.82},
			rimA: rgb3{0.54, 0.76, 0.94},
			rimB: rgb3{0.76, 0.66, 0.92},
		}
	}
	sat := min(max(s*0.90, 0.46), 0.76)
	gemOrchid := rgb3{0.56, 0.38, 0.94}
	gemLift := rgb3{0.88, 0.46, 0.66} // rose-coral
	if h < 85 || h > 300 {
		gemLift = rgb3{0.38, 0.78, 0.94} // ethereal cyan-ice
	}
	if dark {
		// Deep velvety base harmonized with app dark background (#141416) + album hue.
		base := mixRGB3(rgb3{0.078, 0.078, 0.088}, toRGB3(hsvColor(h, min(sat*0.8, 0.58), 0.12)), 0.65)
		orbA := toRGB3(hsvColor(h, sat, 0.78))
		orbB := mixRGB3(toRGB3(hsvColor(math.Mod(h+36, 360), sat*0.86, 0.74)), gemOrchid, 0.28)
		orbC := mixRGB3(toRGB3(hsvColor(math.Mod(h+325, 360), sat*0.76, 0.78)), gemLift, 0.36)
		rimA := mixRGB3(toRGB3(hsvColor(math.Mod(h+18, 360), sat*0.54, 0.94)), rgb3{0.50, 0.84, 0.98}, 0.28)
		rimB := mixRGB3(toRGB3(hsvColor(math.Mod(h+315, 360), sat*0.52, 0.94)), rgb3{0.86, 0.56, 0.96}, 0.28)
		return fmAuroraPalette{base: base, orbA: orbA, orbB: orbB, orbC: orbC, rimA: rimA, rimB: rimB}
	}
	// Light mode: airy pearlescent canvas tinted delicately by the album cover.
	base := mixRGB3(rgb3{0.984, 0.986, 0.994}, toRGB3(hsvColor(h, 0.14, 0.98)), 0.40)
	orbA := toRGB3(hsvColor(h, min(sat*0.78, 0.68), 0.88))
	orbB := mixRGB3(toRGB3(hsvColor(math.Mod(h+36, 360), min(sat*0.72, 0.64), 0.88)), rgb3{0.68, 0.52, 0.96}, 0.30)
	orbC := mixRGB3(toRGB3(hsvColor(math.Mod(h+325, 360), min(sat*0.66, 0.60), 0.90)), gemLift, 0.38)
	rimA := mixRGB3(toRGB3(hsvColor(math.Mod(h+18, 360), 0.52, 0.88)), rgb3{0.46, 0.78, 0.96}, 0.30)
	rimB := mixRGB3(toRGB3(hsvColor(math.Mod(h+315, 360), 0.50, 0.88)), rgb3{0.82, 0.56, 0.94}, 0.30)
	return fmAuroraPalette{base: base, orbA: orbA, orbB: orbB, orbC: orbC, rimA: rimA, rimB: rimB}
}

// fmAuroraState manages the full-pane Private FM GPU aurora canvas, smooth
// A -> B -> C palette crossfading, audio-reactive energy smoothing, and inline
// status-pill equalizer bars.
type fmAuroraState struct {
	inited bool

	// Smooth song-to-song palette transition (supports A -> B -> C retargeting).
	targetKey  string
	targetDark bool
	fromPal    fmAuroraPalette
	targetPal  fmAuroraPalette
	curPal     fmAuroraPalette
	fadeAt     time.Time
	fading     bool

	// Motion & audio reactivity timeline.
	simTime  float32
	vel      float32
	energy   float32
	lastTick time.Time

	// Cached GPU render-to-texture canvas for the full right pane.
	paneCanvas *ui.Canvas
	paneDark   bool
	paneDirty  bool
	// The rim shares the last rendered canvas's phase and colors.
	rimPhase  float32
	rimEnergy float32
	rimPal    fmAuroraPalette

	// Inline equalizer bars for the FM live status pill.
	bars barState

	// Telemetry for deterministic frame-budget tests.
	frameAsks   int
	shaderDraws int
}

// setTarget updates the desired full-pane aurora palette, smoothly retargeting
// from the currently displayed blended palette on song changes without snapping.
// Appearance switches (dark <-> light) snap immediately to avoid flashing an
// inverted canvas.
func (s *fmAuroraState) setTarget(now time.Time, key string, dark bool, pal fmAuroraPalette, reduceMotion bool) {
	if !s.inited || s.targetDark != dark {
		s.inited = true
		s.targetKey = key
		s.targetDark = dark
		s.fromPal = pal
		s.targetPal = pal
		s.curPal = pal
		s.fading = false
		s.paneDirty = true
		return
	}
	if key == s.targetKey && pal == s.targetPal {
		return
	}
	s.advanceFade(now, reduceMotion)
	s.targetKey = key
	if reduceMotion {
		s.fromPal = pal
		s.targetPal = pal
		s.curPal = pal
		s.fading = false
		s.paneDirty = true
		return
	}
	s.fromPal = s.curPal
	s.targetPal = pal
	s.fadeAt = now
	s.fading = true
	s.paneDirty = true
}

func (s *fmAuroraState) advanceFade(now time.Time, reduceMotion bool) bool {
	if !s.fading {
		s.curPal = s.targetPal
		return false
	}
	if reduceMotion || now.Sub(s.fadeAt) >= fmAuroraFade {
		s.fading = false
		s.fromPal = s.targetPal
		s.curPal = s.targetPal
		s.paneDirty = true
		return false
	}
	raw := float32(now.Sub(s.fadeAt)) / float32(fmAuroraFade)
	if raw < 0 {
		raw = 0
	}
	k := 1 - (1-raw)*(1-raw)*(1-raw)
	s.curPal = mixAuroraPalette(s.fromPal, s.targetPal, k)
	s.paneDirty = true
	return true
}

// step advances the aurora simulation timeline and color fade. It returns true
// ONLY while another animation frame is genuinely needed (active playback,
// decelerating inertia, or an in-flight song color fade).
func (s *fmAuroraState) step(now time.Time, active, frozen, reduceMotion bool, targetEnergy float32) bool {
	if !s.inited {
		accent, _ := accentColors(defaultAccentID, true)
		s.setTarget(now, "", true, fmAuroraDefaultPalette(true, accent), reduceMotion)
	}
	if frozen {
		s.lastTick = now
		return false
	}
	fading := s.advanceFade(now, reduceMotion)

	if reduceMotion {
		if s.vel != 0 || s.energy != 0 {
			s.vel, s.energy = 0, 0
			s.paneDirty = true
		}
		s.lastTick = now
		return false
	}

	dt := float32(0)
	if !s.lastTick.IsZero() && now.After(s.lastTick) {
		dt = float32(now.Sub(s.lastTick).Seconds())
		if dt > 0.05 {
			dt = 0.05
		}
	}
	s.lastTick = now

	targetVel := float32(0)
	if active {
		targetVel = 1.0
	} else {
		targetEnergy = 0
	}
	if dt > 0 {
		rate := min(float32(1), 3.4*dt)
		s.vel += (targetVel - s.vel) * rate
		if math.Abs(float64(targetVel-s.vel)) < 0.002 {
			s.vel = targetVel
		}
		prevE := s.energy
		s.energy += (clamp01f(targetEnergy) - s.energy) * min(float32(1), 6.0*dt)
		if math.Abs(float64(s.energy-prevE)) > 0.001 {
			s.paneDirty = true
		}
		if s.vel > 0 {
			s.simTime += dt * fmAuroraSpeed * s.vel
			s.paneDirty = true
		}
	} else if active && s.vel == 0 {
		s.vel = 0.05
		s.paneDirty = true
	}

	return active || s.vel > 0 || fading
}

// rectOutlinePath builds a closed rectangular vector path for the full-pane
// iridescent perimeter glow stroke.
func rectOutlinePath(r ui.Rect) *ui.Path {
	x0, y0 := r.X, r.Y
	x1, y1 := r.X+r.W, r.Y+r.H
	var p ui.Path
	p.MoveTo(x0, y0)
	p.LineTo(x1, y0)
	p.LineTo(x1, y1)
	p.LineTo(x0, y1)
	p.Close()
	return &p
}

// drawPaneIridescentRim strokes a delicate Oklab conic-gradient iridescent
// perimeter gleam along the inner edge of the right FM content pane.
func drawPaneIridescentRim(p *ui.Painter, r ui.Rect, simTime, energy float32, dark, settled bool, pal fmAuroraPalette) {
	const strokeWidth = float32(1.5)
	const inset = strokeWidth / 2
	ir := ui.Rect{X: r.X + inset, Y: r.Y + inset, W: max(r.W-2*inset, 1), H: max(r.H-2*inset, 1)}
	path := rectOutlinePath(ir)
	hi := float32(0.42) + 0.22*clamp01f(energy)
	lo := float32(0.10) + 0.08*clamp01f(energy)
	if !dark {
		hi = 0.36 + 0.14*clamp01f(energy)
		lo = 0.10
	}
	angle := float32(math.Mod(float64(simTime*20+28), 360))
	gradient := ui.ConicGradient{
		Angle: angle,
		Oklab: true,
		Stops: []ui.GradientStop{
			{Color: rgb3Color(pal.rimA, hi), At: 0.0},
			{Color: rgb3Color(pal.rimB, hi*0.86), At: 0.28},
			{Color: rgb3Color(pal.orbC, lo), At: 0.52},
			{Color: rgb3Color(pal.rimB, hi*0.76), At: 0.76},
			{Color: rgb3Color(pal.rimA, hi), At: 1.0},
		},
	}
	stroke := func() { p.StrokePathConicGradient(path, strokeWidth, gradient) }
	// Keep a single clip during the entry transform. Splitting the path
	// then can change rounding at an antialiased corner on HiDPI screens.
	if !settled {
		stroke()
		return
	}
	// The path mask spans the pane. Shade only the four narrow strips
	// that can contain ink, keeping one gradient origin and the original
	// joins. Round the width up to whole 2×2 pixel quads, plus a quad
	// for antialiasing. A five-pixel strip changed a corner at 2× scale.
	quad := 2 / p.Scale()
	edge := float32(math.Ceil(float64(strokeWidth/quad)))*quad + quad
	fmPaintAround(p, fmInset(r, -quad), fmInset(r, edge), stroke)
}

func fmInset(r ui.Rect, d float32) ui.Rect {
	return ui.Rect{X: r.X + d, Y: r.Y + d, W: r.W - 2*d, H: r.H - 2*d}
}

// fmPaintAround splits the visible rectangle into four disjoint scissor
// rectangles around a fully obscured area. Snap shared edges once.
func fmPaintAround(p *ui.Painter, r, hole ui.Rect, paint func()) {
	scale := p.Scale()
	x0, y0 := r.X, r.Y
	x1, y1 := r.X+r.W, r.Y+r.H
	left, right := max(x0, hole.X), min(x1, hole.X+hole.W)
	top, bottom := max(y0, hole.Y), min(y1, hole.Y+hole.H)
	if right <= left || bottom <= top {
		p.Clip(r, 0, paint)
		return
	}
	snap := func(x float32) float32 { return float32(math.Round(float64(x*scale))) / scale }
	top, bottom = snap(top), snap(bottom)
	strip := func(x, y, w, h float32) {
		if w > 0 && h > 0 {
			p.Clip(ui.Rect{X: x, Y: y, W: w, H: h}, 0, paint)
		}
	}
	strip(x0, y0, r.W, top-y0)
	strip(x0, bottom, r.W, y1-bottom)
	strip(x0, top, left-x0, bottom-top)
	strip(right, top, x1-right, bottom-top)
}

// renderAuroraCanvas runs the GPU aurora fragment shader into cv.
var renderAuroraCanvas = func(p *ui.Painter, cv *ui.Canvas, simTime, energy, lightMode float32, pal fmAuroraPalette) {
	b := fmAuroraShader()
	w, h := cv.Size()
	vals := b.sh.NewValues().
		Float(b.time, simTime).
		Float(b.energy, energy).
		Float(b.lightMode, lightMode).
		Vec3(b.base, pal.base[0], pal.base[1], pal.base[2]).
		Vec3(b.orbA, pal.orbA[0], pal.orbA[1], pal.orbA[2]).
		Vec3(b.orbB, pal.orbB[0], pal.orbB[1], pal.orbB[2]).
		Vec3(b.orbC, pal.orbC[0], pal.orbC[1], pal.orbC[2]).
		Vec3(b.rimA, pal.rimA[0], pal.rimA[1], pal.rimA[2]).
		Vec3(b.rimB, pal.rimB[0], pal.rimB[1], pal.rimB[2])
	cv.Draw(p, func(cp *ui.Painter) {
		b.sh.Draw(cp, ui.Rect{W: float32(w), H: float32(h)}, shader.Options{
			Values: vals,
		})
	})
}

// drawPane renders the full-bleed Gemini Neural Expressive aurora backdrop
// behind the FM page and schedules the next animation frame only while active
// playback, inertia, or song palette fading needs one.
func (s *fmAuroraState) drawPane(p *ui.Painter, r, card ui.Rect, dark, active, frozen, reduceMotion bool, energy float32) bool {
	if r.W <= 0 || r.H <= 0 {
		return false
	}
	now := p.Now()
	needMore := s.step(now, active, frozen, reduceMotion, energy)
	if s.paneCanvas == nil {
		s.paneCanvas = ui.NewCanvas(fmPaneCanvasW, fmPaneCanvasH)
		s.paneDirty = true
	}
	if s.paneDark != dark {
		s.paneDark = dark
		s.paneDirty = true
	}
	if s.paneDirty {
		lightMode := float32(0)
		if !dark {
			lightMode = 1
		}
		s.rimPhase, s.rimEnergy, s.rimPal = s.simTime+1.15, s.energy, s.curPal
		renderAuroraCanvas(p, s.paneCanvas, s.rimPhase, s.rimEnergy, lightMode, s.rimPal)
		s.paneDirty = false
		s.shaderDraws++
	}
	// Leave the player's hairline visible. The card is solid except for
	// its rounded corners and during page entry, when card is empty.
	visible := r
	if r.H > playerBarHeight {
		visible.H -= playerBarHeight - 2
	}
	// The diagonal meets a round corner at r*(1-1/sqrt(2)) from
	// both edges. Keep two more device pixels for snapping and antialiasing.
	inset := float32(radiusPanel*(1-1/math.Sqrt2)) + 2/p.Scale()
	fmPaintAround(p, visible, fmInset(card, inset), func() {
		p.Image(s.paneCanvas.Bitmap(), r, ui.FillBox)
	})
	drawPaneIridescentRim(p, r, s.rimPhase, s.rimEnergy, dark, card.W > 0, s.rimPal)
	if needMore {
		s.frameAsks++
		p.After(time.Second / livingASCIIFrameRate)
	}
	return needMore
}
