package app

import (
	"fmt"
	"math"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// npStyleMeta describes one selectable Now Playing stage design.
type npStyleMeta struct {
	id       string
	name     string
	en       string
	subtitle string
}

// npStyleOptions lists the built-in Now Playing designs in presentation order.
// The original full-bleed poster stays first as the default.
var npStyleOptions = []npStyleMeta{
	{id: npStylePoster, name: "沉浸海报", en: "POSTER", subtitle: "全屏封面与右侧柔焦渐隐"},
	{id: npStyleGlass, name: "流光玻璃", en: "LIQUID GLASS", subtitle: "四极流体光场与通透玻璃卡片"},
	{id: npStyleCinema, name: "声景剧场", en: "LYRIC CINEMA", subtitle: "巨幕居中歌词与声场光晕剧场"},
}

// npStyleIsLightCanvas reports whether the active Now Playing design paints a
// bright daylight canvas (so top-right window controls should use dark ink).
func (a *app) npStyleIsLightCanvas() bool {
	return a.settings.nowPlayingStyle() == npStyleGlass && !a.pal.dark
}

// npTopRightToneForStyle computes the background tone behind top-right window
// controls for whichever Now Playing style is active.
func (a *app) npTopRightToneForStyle(w, h float32) regionTone {
	switch a.settings.nowPlayingStyle() {
	case npStylePoster:
		var tone npCoverTone
		if a.npArt != nil && !a.npArt.failed {
			tone = a.npArt.tone
		}
		return npRegions(tone, w, h).topRight
	case npStyleGlass:
		if !a.pal.dark {
			return regionTone{luma: 0.90}
		}
		return regionTone{luma: 0.10}
	default:
		return regionTone{luma: 0.08}
	}
}

// deckMonoFont returns a crisp monospaced typeface for stream telemetry and timers.
func deckMonoFont() string {
	switch runtime.GOOS {
	case "windows":
		return "Consolas"
	case "darwin":
		return "Menlo"
	default:
		return "Noto Sans Mono CJK SC"
	}
}

// npStreamSpec names the level and format of the stream playing (e.g.
// "HI-RES · FLAC", "320K · MP3"), leaving out what is not known.
func npStreamSpec(st *netease.Stream) string {
	if st == nil {
		return ""
	}
	level := map[string]string{
		"standard": "128K", "higher": "192K", "exhigh": "320K",
		"lossless": "LOSSLESS", "hires": "HI-RES", "jymaster": "MASTER",
	}[st.Level]
	format := map[string]string{
		"flac": "FLAC", "mp3": "MP3", "m4a": "AAC", "mp4": "AAC", "aac": "AAC",
	}[st.Type]
	if netease.Lossless(st.Level) && (format == "MP3" || format == "AAC") {
		level = "" // a file on disk is given this level whatever it is
	}
	if level != "" && format != "" {
		return level + " · " + format
	}
	return level + format
}

// npTrackIndexLabel returns a 1-based queue catalog string like "03 / 12".
func (a *app) npTrackIndexLabel() string {
	order, at := a.pl.PlayOrder()
	if len(order) == 0 || at < 0 {
		return "01 / 01"
	}
	return fmt.Sprintf("%02d / %02d", at+1, len(order))
}

// --- 4-pole OKLCH fluid mesh & acoustic cinema shaders ---

const (
	npAmbientFluid = iota + 1
	npAmbientCinema
)

const (
	npAmbientCanvasW = 224
	npAmbientCanvasH = 140
)

// npFluidShaderSource renders a smooth 4-pole organic mesh gradient derived
// from the album cover's colors, with subtle filmic micro-dither to eliminate
// 8-bit banding. Loop-free and branch-minimal for all GPU and CPU backends.
const npFluidShaderSource = `package main

var Time float
var Energy float
var LightMode float
var Base vec3
var PoleA vec3
var PoleB vec3
var PoleC vec3
var PoleD vec3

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

	t := Time * 0.48
	e := clamp(Energy, 0.0, 1.0)

	// Gentle liquid domain warp.
	wx := sin(p.y*1.9 + t*0.52 + 0.4) * 0.18
	wy := cos(p.x*1.5 - t*0.41 + 1.1) * 0.16
	q := p + vec2(wx, wy)

	cA := vec2(-0.34*aspect + 0.16*sin(t*0.37), -0.24 + 0.12*cos(t*0.31))
	cB := vec2(0.32*aspect + 0.14*cos(t*0.29+1.5), -0.20 + 0.14*sin(t*0.33))
	cC := vec2(-0.22*aspect + 0.15*cos(t*0.33+2.6), 0.28 + 0.11*sin(t*0.27))
	cD := vec2(0.28*aspect + 0.13*sin(t*0.26+3.9), 0.26 + 0.13*cos(t*0.35))

	dA := (q - cA) * vec2(0.76, 0.96)
	dB := (q - cB) * vec2(0.74, 0.94)
	dC := (q - cC) * vec2(0.78, 0.98)
	dD := (q - cD) * vec2(0.72, 0.92)

	wA := exp(-dot(dA, dA) * 1.55)
	wB := exp(-dot(dB, dB) * 1.55)
	wC := exp(-dot(dC, dC) * 1.65)
	wD := exp(-dot(dD, dD) * 1.65)

	// Silky diagonal luminous veil.
	veil := exp(-pow(q.y + 0.22*sin(q.x*1.4+t*0.44), 2.0) * 3.8)
	wSum := max(wA+wB+wC+wD, 0.001)
	blended := (PoleA*wA + PoleB*wB + PoleC*wC + PoleD*wD) / wSum

	var col vec3
	if LightMode > 0.5 {
		// Pearlescent multi-hue silk canvas for light-mode Liquid Glass.
		col = mix(Base, blended, clamp((wA+wB+wC+wD)*0.62, 0.0, 0.94))
		col = mix(col, vec3(0.99, 0.99, 1.0), veil*0.24 + smoothstep(0.55, 0.0, uv.y)*0.10)
		col = mix(col, blended, 0.10*e)
	} else {
		// Deep luminous multi-pole velvet fluid field for dark-mode Liquid Glass.
		boost := 1.0 + 0.22*e
		col = Base * (0.86 + 0.18*(1.0-uv.y))
		col += PoleA * (0.42 * wA * boost)
		col += PoleB * (0.38 * wB * boost)
		col += PoleC * (0.34 * wC * boost)
		col += PoleD * (0.38 * wD * boost)
		col += blended * (0.18 * veil * boost)
		// Soft vignette keeps corners composed and legibility high.
		vg := clamp(dot(uv-vec2(0.5), uv-vec2(0.5))*1.18, 0.0, 1.0)
		col *= 1.0 - 0.34*vg
		col = col / (vec3(1.0) + col*0.42)
	}

	dither := (hash21(pos*pixelScale()) - 0.5) / 255.0
	col = clamp(col+vec3(dither), vec3(0.0), vec3(1.0))
	return vec4(col, 1.0)
}
`

// npCinemaShaderSource renders a deep nocturnal concert-stage acoustic halo
// centered behind kinetic lyrics with a subtle breathing horizon light sweep.
const npCinemaShaderSource = `package main

var Time float
var Energy float
var Base vec3
var HaloA vec3
var HaloB vec3
var Horizon vec3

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

	t := Time * 0.42
	e := clamp(Energy, 0.0, 1.0)

	// Monumental elliptical acoustic halo centered behind the active lyric line.
	center := vec2(0.08*sin(t*0.35), -0.05 + 0.04*cos(t*0.29))
	dMain := (p - center) * vec2(0.66, 1.20)
	rMain := length(dMain)
	coreGlow := exp(-rMain * rMain * (2.35 - 0.55*e))

	// Secondary drifting prismatic rim arc around the acoustic field.
	ringR := 0.39 + 0.05*e + 0.02*sin(t*0.6)
	ring := exp(-pow((rMain - ringR)*4.2, 2.0)) * (0.48 + 0.52*(0.5 + 0.5*sin(p.x*2.4 - t*0.55)))

	// Offset secondary color bloom for rich depth.
	dSub := (p - vec2(-0.28*aspect*cos(t*0.24), 0.14)) * vec2(0.74, 1.12)
	subGlow := exp(-dot(dSub, dSub) * 2.05)

	// Delicate horizon beam across the lower third.
	horizDist := abs(uv.y - 0.85 + 0.012*sin(uv.x*5.0 + t*0.8))
	horizBeam := exp(-horizDist * 22.0) * exp(-pow((uv.x-0.5)*1.45, 2.0))

	col := Base * (0.86 + 0.18*(1.0-uv.y))
	col += HaloA * (0.34 * coreGlow * (1.0 + 0.42*e))
	col += HaloB * (0.24 * subGlow * (1.0 + 0.28*e) + 0.20*ring*(0.72+0.62*e))
	col += Horizon * (0.28 * horizBeam * (0.78 + 0.68*e))

	// Deep theatrical edge vignette so white typography commands absolute focus.
	vg := clamp(dot(uv-vec2(0.5), uv-vec2(0.5))*1.42, 0.0, 1.0)
	col *= 1.0 - 0.40*vg
	col = col / (vec3(1.0) + col*0.40)

	dither := (hash21(pos*pixelScale()) - 0.5) / 255.0
	col = clamp(col+vec3(dither), vec3(0.0), vec3(1.0))
	return vec4(col, 1.0)
}
`

type npFluidBundle struct {
	sh        *shader.Shader
	time      shader.Uniform
	energy    shader.Uniform
	lightMode shader.Uniform
	base      shader.Uniform
	poleA     shader.Uniform
	poleB     shader.Uniform
	poleC     shader.Uniform
	poleD     shader.Uniform
}

type npCinemaBundle struct {
	sh      *shader.Shader
	time    shader.Uniform
	energy  shader.Uniform
	base    shader.Uniform
	haloA   shader.Uniform
	haloB   shader.Uniform
	horizon shader.Uniform
}

var npFluidShader = sync.OnceValue(func() npFluidBundle {
	sh := shader.MustCompile(npFluidShaderSource)
	return npFluidBundle{
		sh:        sh,
		time:      sh.Uniform("Time"),
		energy:    sh.Uniform("Energy"),
		lightMode: sh.Uniform("LightMode"),
		base:      sh.Uniform("Base"),
		poleA:     sh.Uniform("PoleA"),
		poleB:     sh.Uniform("PoleB"),
		poleC:     sh.Uniform("PoleC"),
		poleD:     sh.Uniform("PoleD"),
	}
})

var npCinemaShader = sync.OnceValue(func() npCinemaBundle {
	sh := shader.MustCompile(npCinemaShaderSource)
	return npCinemaBundle{
		sh:      sh,
		time:    sh.Uniform("Time"),
		energy:  sh.Uniform("Energy"),
		base:    sh.Uniform("Base"),
		haloA:   sh.Uniform("HaloA"),
		haloB:   sh.Uniform("HaloB"),
		horizon: sh.Uniform("Horizon"),
	}
})

type npQuadPalette struct {
	base  rgb3
	poleA rgb3
	poleB rgb3
	poleC rgb3
	poleD rgb3
}

func oklchToRGB3(c oklchColor) rgb3 {
	r, g, b := oklchToSRGB(c)
	return rgb3{float32(r), float32(g), float32(b)}
}

// npFluidPalette derives a balanced 4-pole cover-harmonized palette for Liquid Glass
// with guaranteed analogous hue spread so single-hue covers still feel multi-dimensional.
func npFluidPalette(art *artwork, tint ui.Color, dark bool) npQuadPalette {
	r, g, b := float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255
	ok := srgbToOKLCH(r, g, b)
	chroma := ok.C
	if chroma < 0.03 {
		chroma = 0.055
		ok.H = 4.2 // calm cool slate-blue fallback for monochrome covers
	}
	sample := func(u, v float32, hShift float64, lTarget, cScale float64) rgb3 {
		h := ok.H + hShift
		c := min(max(chroma*cScale, 0.07), 0.19)
		if art != nil && art.wash != nil {
			w := art.wash.sample(u, v)
			wo := srgbToOKLCH(float64(w[0]), float64(w[1]), float64(w[2]))
			if wo.C > 0.03 {
				// Blend sampled quadrant hue with deliberate artistic spread so
				// warm or monochrome covers never flatten into one uniform shade.
				h = wo.H + hShift*0.65
				c = min(max(wo.C*cScale, 0.075), 0.20)
			}
		}
		return oklchToRGB3(oklchColor{L: lTarget, C: c, H: h})
	}
	if dark {
		return npQuadPalette{
			base:  oklchToRGB3(oklchColor{L: 0.13, C: min(chroma*0.42, 0.055), H: ok.H - 0.35}),
			poleA: sample(0.22, 0.25, -0.48, 0.46, 1.25),
			poleB: sample(0.78, 0.25, 0.62, 0.40, 1.20),
			poleC: sample(0.24, 0.78, 1.15, 0.32, 1.15),
			poleD: sample(0.76, 0.76, -0.92, 0.44, 1.12),
		}
	}
	return npQuadPalette{
		base:  oklchToRGB3(oklchColor{L: 0.96, C: min(chroma*0.22, 0.028), H: ok.H}),
		poleA: sample(0.22, 0.25, -0.50, 0.80, 0.82),
		poleB: sample(0.78, 0.25, 0.68, 0.83, 0.78),
		poleC: sample(0.24, 0.78, 1.15, 0.85, 0.72),
		poleD: sample(0.76, 0.76, -0.90, 0.81, 0.76),
	}
}

// npCinemaPalette derives a deep nocturnal concert-hall palette from the cover.
func npCinemaPalette(art *artwork, tint ui.Color) npQuadPalette {
	r, g, b := float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255
	ok := srgbToOKLCH(r, g, b)
	chroma := ok.C
	if chroma < 0.03 {
		chroma = 0.055
		ok.H = 4.45
	}
	hA, hB := ok.H, ok.H+0.78
	if art != nil && art.wash != nil {
		w1 := art.wash.sample(0.30, 0.35)
		w2 := art.wash.sample(0.72, 0.65)
		o1 := srgbToOKLCH(float64(w1[0]), float64(w1[1]), float64(w1[2]))
		o2 := srgbToOKLCH(float64(w2[0]), float64(w2[1]), float64(w2[2]))
		if o1.C > 0.03 {
			hA = o1.H
		}
		if o2.C > 0.03 {
			hB = o2.H
		}
	}
	return npQuadPalette{
		base:  oklchToRGB3(oklchColor{L: 0.11, C: min(chroma*0.42, 0.042), H: ok.H}),
		poleA: oklchToRGB3(oklchColor{L: 0.44, C: min(max(chroma*1.15, 0.07), 0.17), H: hA}),
		poleB: oklchToRGB3(oklchColor{L: 0.40, C: min(max(chroma*1.05, 0.06), 0.16), H: hB}),
		poleC: oklchToRGB3(oklchColor{L: 0.56, C: min(max(chroma*0.95, 0.06), 0.15), H: ok.H + 0.35}),
	}
}

// npAmbientState manages the cached offscreen shader canvas for Fluid Glass
// and Lyric Cinema so paused / ReduceMotion states cost zero GPU frames.
type npAmbientState struct {
	canvas    *ui.Canvas
	mode      int
	dark      bool
	pal       npQuadPalette
	simTime   float32
	vel       float32
	energy    float32
	lastTick  time.Time
	dirty     bool
	drawnOnce bool
}

func (s *npAmbientState) draw(p *ui.Painter, r ui.Rect, mode int, dark bool, pal npQuadPalette, playing, reduceMotion bool, targetEnergy float32) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	if s.canvas == nil {
		s.canvas = ui.NewCanvas(npAmbientCanvasW, npAmbientCanvasH)
		s.dirty = true
	}
	if s.mode != mode || s.dark != dark || s.pal != pal {
		s.mode, s.dark, s.pal = mode, dark, pal
		s.dirty = true
	}
	now := p.Now()
	if reduceMotion {
		if s.vel != 0 || s.energy != 0 {
			s.vel, s.energy = 0, 0
			s.dirty = true
		}
		s.lastTick = now
	} else {
		dt := float32(0)
		if !s.lastTick.IsZero() && now.After(s.lastTick) {
			dt = min(float32(now.Sub(s.lastTick).Seconds()), 0.05)
		}
		s.lastTick = now
		targetVel := float32(0)
		if playing {
			targetVel = 1
		} else {
			targetEnergy = 0
		}
		if dt > 0 {
			s.vel += (targetVel - s.vel) * min(float32(1), 3.0*dt)
			if math.Abs(float64(targetVel-s.vel)) < 0.002 {
				s.vel = targetVel
			}
			prevE := s.energy
			s.energy += (clamp01f(targetEnergy) - s.energy) * min(float32(1), 5.5*dt)
			if math.Abs(float64(s.energy-prevE)) > 0.002 {
				s.dirty = true
			}
			if s.vel > 0 {
				s.simTime += dt * s.vel
				s.dirty = true
			}
		} else if playing && !s.drawnOnce {
			s.dirty = true
		}
	}

	if s.dirty || !s.drawnOnce {
		s.dirty = false
		s.drawnOnce = true
		s.canvas.Draw(p, func(cp *ui.Painter) {
			box := ui.Rect{W: npAmbientCanvasW, H: npAmbientCanvasH}
			if mode == npAmbientFluid {
				b := npFluidShader()
				lm := float32(0)
				if !dark {
					lm = 1
				}
				vals := b.sh.NewValues().
					Float(b.time, s.simTime).
					Float(b.energy, s.energy).
					Float(b.lightMode, lm).
					Vec3(b.base, pal.base[0], pal.base[1], pal.base[2]).
					Vec3(b.poleA, pal.poleA[0], pal.poleA[1], pal.poleA[2]).
					Vec3(b.poleB, pal.poleB[0], pal.poleB[1], pal.poleB[2]).
					Vec3(b.poleC, pal.poleC[0], pal.poleC[1], pal.poleC[2]).
					Vec3(b.poleD, pal.poleD[0], pal.poleD[1], pal.poleD[2])
				b.sh.Draw(cp, box, shader.Options{Values: vals})
			} else {
				b := npCinemaShader()
				vals := b.sh.NewValues().
					Float(b.time, s.simTime).
					Float(b.energy, s.energy).
					Vec3(b.base, pal.base[0], pal.base[1], pal.base[2]).
					Vec3(b.haloA, pal.poleA[0], pal.poleA[1], pal.poleA[2]).
					Vec3(b.haloB, pal.poleB[0], pal.poleB[1], pal.poleB[2]).
					Vec3(b.horizon, pal.poleC[0], pal.poleC[1], pal.poleC[2])
				b.sh.Draw(cp, box, shader.Options{Values: vals})
			}
		})
	}

	p.Image(s.canvas.Bitmap(), r, ui.FillBox)
	if !reduceMotion && (playing || s.vel > 0 || s.energy > 0.003) {
		p.AnimationFrameRate(30)
	}
}

// npStepAudioEnergy steps a.npBars from real-time player levels and returns
// normalized overall energy [0..1] and whether audio motion is still active.
func (a *app) npStepAudioEnergy(now time.Time, reduceMotion bool) (energy float32, active bool) {
	if reduceMotion {
		return 0, false
	}
	lv, live := a.pl.Levels()
	a.npBars.step(now, lv, live)
	e := a.npBars.group(0, player.Bands)
	return clamp01f(e * 1.45), live || e > 0.01
}

// --- Shared configurable synced lyrics pane for custom Now Playing designs ---

type styledLyricsConfig struct {
	place            string // the layout, for lyricsIn
	font             string
	size             float32
	weight           int
	lineHeight       float32
	letterSpacing    float32
	transFont        string
	transSize        float32
	align            ui.Align
	ink              ui.Color
	activeInk        ui.Color
	transInk         ui.Color
	accent           ui.Color
	dimAlpha         float32
	hoverBg          ui.Color
	progressiveDepth bool // distance-based opacity/scale falloff (Cinema)
	lineGap          float32
	padTop           float32
	padBottom        float32
	padX             float32
	scrollAnchor     float32 // fraction of viewport height where active line glides (0.30..0.42)
}

func (a *app) styledLyricsPane(c *ui.Context, tr *netease.Track, cfg styledLyricsConfig, h float32) {
	pl := a.pl
	lines, loaded := pl.Lyrics()
	if cfg.ink == (ui.Color{}) {
		cfg.ink = white
	}
	if cfg.activeInk == (ui.Color{}) {
		cfg.activeInk = cfg.ink
	}
	if cfg.transInk == (ui.Color{}) {
		cfg.transInk = cfg.ink.Alpha(0.68)
	}
	if cfg.dimAlpha <= 0 {
		cfg.dimAlpha = 0.28
	}
	if cfg.scrollAnchor <= 0 {
		cfg.scrollAnchor = 0.30
	}
	if cfg.lineHeight <= 0 {
		cfg.lineHeight = 1.32
	}
	if cfg.transSize <= 0 {
		cfg.transSize = max(13, cfg.size*0.58)
	}

	if len(lines) == 0 {
		col := ui.Column(c).Grow(1).MinHeight(0)
		if loaded {
			col.Center()
		}
		dim, _ := a.quietShown(c, col, tr, lines, loaded)
		quietUnder(col, dim)
		col.Children(func() {
			if !loaded {
				lyricsSkeleton(c, npShimmer(c))
				return
			}
			txt := ui.Text(c, "纯音乐，请欣赏").FontSize(min(cfg.size, 22)).FontWeight(600).TextColor(cfg.ink.Alpha(0.58))
			if cfg.font != "" {
				txt.Font(cfg.font)
			}
		})
		a.quietCard(c, dim, h*0.18, cfg.ink)
		return
	}

	pos := pl.Position()
	cur := lyrics.Index(lines, pos)
	if pl.Playing() && cur+1 < len(lines) {
		c.After(max(time.Millisecond, lines[cur+1].At-pos))
	}
	if a.lyricTrack != tr.ID {
		a.lyricTrack, a.lyricAt = tr.ID, -2
		a.lyricScroll, a.lyricGlide = ui.ScrollState{}, lyricGlide{}
	}
	a.lyricsIn(cfg.place)
	lag := a.lyricGlide.step(c, &a.lyricScroll)

	scroll := ui.Scroll(c.Key("styled-lyrics")).Grow(1).MinHeight(0).TrackScroll(&a.lyricScroll).
		Padding(cfg.padTop, cfg.padX, cfg.padBottom, cfg.padX)
	dim, quiet := a.quietShown(c, scroll, tr, lines, loaded)
	if dim > 0.98 {
		scroll.Invisible()
	}
	defer a.quietCard(c, dim, h*0.18, cfg.ink)

	var active ui.Element
	syncWords := pl.Ready()
	originX := float32(0)
	if cfg.align == ui.Center {
		originX = 0.5
	}
	viewBox := scroll.Bounds()

	scroll.Children(func() {
		ui.Column(c).Gap(cfg.lineGap).AlignItems(ui.Stretch).Translate(0, -lag).Children(func() {
			for i, l := range lines {
				on := i == cur
				alpha := cfg.dimAlpha
				if on {
					alpha = 1
				} else if cfg.progressiveDepth && cur >= 0 {
					dist := i - cur
					if dist < 0 {
						dist = -dist
					}
					switch {
					case dist == 1:
						alpha = max(cfg.dimAlpha, 0.36)
					case dist == 2:
						alpha = max(cfg.dimAlpha*0.72, 0.19)
					default:
						alpha = max(cfg.dimAlpha*0.35, 0.08)
					}
				}
				line := ui.ButtonBase(c.Key(i)).Row().AlignItems(ui.Center).
					Padding(10, 12).Radius(radiusRow).Gap(12).FocusRing(false).Label(l.Text)
				if cfg.align == ui.Center {
					line.Justify(ui.Center)
				}
				if cfg.progressiveDepth && !on && viewBox.H > 0 {
					if lb := line.LayoutBounds(); lb.H > 0 {
						cy := lb.Y + lb.H*0.5
						edge := min(viewBox.H*0.22, 110)
						margin := min(cy-viewBox.Y, (viewBox.Y+viewBox.H)-cy)
						// Fade out completely before the line can clip against the viewport boundary.
						t := clamp01f((margin - lb.H*0.35) / max(1, edge))
						alpha *= t * t * (3 - 2*t)
					}
				}
				if line.Hovered() && !on {
					alpha = max(alpha, 0.62)
				}
				if quiet {
					alpha *= quietFaded
				}
				bg := cfg.ink.Alpha(0)
				if line.Hovered() {
					if cfg.hoverBg.A > 0 {
						bg = cfg.hoverBg
					} else {
						bg = cfg.ink.Alpha(0.06)
					}
				}
				line.Background(line.AnimateColor("bg", bg, hoverFade))
				scale := float32(0.95)
				if on {
					scale = 1
				} else if cfg.progressiveDepth && cur >= 0 {
					dist := i - cur
					if dist < 0 {
						dist = -dist
					}
					if dist >= 2 {
						scale = 0.90
					}
				}
				line.TransformOrigin(originX, 0.5).AnimatePose(ui.Pose{Scale: scale}, ui.Animation{Spring: ui.SpringOptions{Duration: 560 * time.Millisecond, Bounce: 0.08}})

				line.Children(func() {
					textCol := ui.Column(c).AlignItems(cfg.align).Gap(5)
					if cfg.align != ui.Center {
						textCol.Grow(1).Shrink(1).MinWidth(0)
					}
					textCol.AnimatePose(ui.Pose{Fade: 1 - alpha}, ui.Animation{Duration: 360 * time.Millisecond})
					textCol.Children(func() {
						lineColor := cfg.ink
						if on {
							lineColor = cfg.activeInk
						}
						if on && len(l.Words) > 0 {
							var next time.Duration
							rt := ui.RichText(c.Key("words")).FontSize(cfg.size).FontWeight(cfg.weight).
								LineHeight(cfg.lineHeight).LetterSpacing(cfg.letterSpacing).TextAlign(cfg.align)
							if cfg.font != "" {
								rt.Font(cfg.font)
							}
							rt.Children(func() {
								for wi, wd := range l.Words {
									color, d := lyricWordColor(lineColor, wd, pos, syncWords)
									ui.Text(c.Key(wi), wd.Text).TextColor(color)
									if d > 0 && (next == 0 || d < next) {
										next = d
									}
								}
							})
							if next > 0 && pl.Playing() {
								c.After(next)
							}
						} else {
							tx := ui.Text(c, l.Text).FontSize(cfg.size).FontWeight(cfg.weight).
								LineHeight(cfg.lineHeight).LetterSpacing(cfg.letterSpacing).
								TextColor(lineColor).TextAlign(cfg.align)
							if cfg.font != "" {
								tx.Font(cfg.font)
							}
						}
						if l.Translation != "" {
							trText := ui.Text(c, l.Translation).FontSize(cfg.transSize).
								TextColor(cfg.transInk).TextAlign(cfg.align).LineHeight(1.38)
							if cfg.transFont != "" {
								trText.Font(cfg.transFont)
							}
						}
					})
				})
				if line.Clicked() {
					pl.Seek(l.At)
				}
				if on {
					active = line
				}
			}
		})
	})

	if cur != a.lyricAt {
		box := scroll.Bounds()
		target := float32(0)
		if active.Valid() {
			if lb := active.LayoutBounds(); lb.H > 0 && box.H > 0 {
				target = lb.Y - box.Y + a.lyricScroll.Y - box.H*cfg.scrollAnchor
			} else {
				return
			}
		}
		a.lyricAt = cur
		a.lyricGlide.to(c, &a.lyricScroll, min(max(0, target), a.lyricScroll.MaxY))
	}
}

// --- Live Now Playing style switcher button & popover ---

// npStyleButton places a subtle style-switcher icon button in any Now Playing
// bar. Clicking opens a floating popover with live mini previews of the designs.
func (a *app) npStyleButton(c *ui.Context, ink, soft ui.Color) {
	b := barButton(c, "np-style-switch", a.npStyleOpen, "切换播放样式", ink, soft)
	b.Expanded(a.npStyleOpen)
	b.Children(func() {
		ui.Icon(c, iconStyleSwitch).Size(17, 17)
	})
	if b.Clicked() {
		a.npStyleOpen = !a.npStyleOpen
	}
	pop := popoverColors(true)
	if a.npStyleIsLightCanvas() {
		pop = popoverColors(false)
	}
	textCol := white
	mutedCol := white.Alpha(0.60)
	hoverBg := white.Alpha(0.08)
	activeBg := white.Alpha(0.14)
	if a.npStyleIsLightCanvas() {
		textCol = npDarkInk
		mutedCol = npDarkInk.Alpha(0.56)
		hoverBg = npDarkInk.Alpha(0.06)
		activeBg = npDarkInk.Alpha(0.11)
	}
	cur := a.settings.nowPlayingStyle()
	accent := a.pal.accent
	ui.PopoverBase(c.Key("np-style-popover"), b, &a.npStyleOpen, func(panel ui.Element) {
		panel.AttachTo(b, ui.AnchorTop, ui.AnchorBottom).Margin(0, 0, 12, 0).Width(284).Padding(10, 10).
			Radius(radiusPanel).Background(pop.fill).Border(1, pop.edge).
			Shadow(0, 18, 44, -10, ui.RGBA(0, 0, 0, 0.36)).Gap(3).
			AlignItems(ui.Stretch).Label("播放界面样式").TransformOrigin(0.5, 1).
			Transition(ui.ElementTransition{
				Animation: &ui.Snappy,
				Colors:    true,
				Enter:     &ui.Motion{Scale: 0.94},
				Exit:      &ui.Motion{Scale: 0.96, Y: 5},
			})
		slideEnter(panel, 5, ui.Snappy)
		ui.Row(c).Padding(4, 8, 6, 8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "播放界面设计").FontSize(12).FontWeight(700).LetterSpacing(0.5).TextColor(mutedCol).Grow(1)
			ui.Text(c, fmt.Sprintf("%d 套方案", len(npStyleOptions))).FontSize(11).TextColor(mutedCol)
		})
		for _, opt := range npStyleOptions {
			selected := cur == opt.id
			row := ui.ButtonBase(c.Key("style-"+opt.id)).Row().AlignItems(ui.Center).Gap(10).
				Padding(7, 8).Radius(radiusRow).FocusRing(false).Label("样式：" + opt.name).Checked(selected)
			bg := ui.Transparent
			if selected {
				bg = activeBg
			} else if row.Hovered() {
				bg = hoverBg
			}
			row.Background(row.AnimateColor("bg", bg, hoverFade))
			row.Children(func() {
				npStyleThumb(c, opt.id, 48, 30, accent, selected)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).AlignItems(ui.Start).Children(func() {
					ui.Text(c, opt.name).FontSize(13.5).FontWeight(600).TextColor(textCol).SingleLine()
					ui.Text(c, opt.subtitle).FontSize(11).TextColor(mutedCol).SingleLine()
				})
				if selected {
					ui.Icon(c, iconCheck).Size(15, 15).TextColor(accent)
				}
			})
			if row.Clicked() {
				a.settings.NowPlayingStyle = opt.id
				a.npStyleOpen = false
				a.changed()
			}
		}
	})
}

// npStyleThumb paints a miniature stylized architectural thumbnail of each
// Now Playing design for both the Appearance dialog (w <= 0 fills card width)
// and the live style popover (fixed w x h).
func npStyleThumb(c *ui.Context, id string, w, h float32, accent ui.Color, selected bool) {
	borderCol := white.Alpha(0.14)
	if selected {
		borderCol = accent
	}
	rad := float32(6)
	if w <= 0 {
		rad = 8
	}
	box := ui.Box(c.Key("thumb-" + id)).Shrink(0).Radius(rad).Clip()
	if w > 0 {
		box.Size(w, h)
	} else {
		box.Height(h)
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		lineH := max(float32(2.0), r.H*0.065)
		subH := max(float32(1.6), r.H*0.048)
		switch id {
		case npStylePoster:
			p.FillGradient(r, ui.LinearGradient{Angle: 95, Stops: []ui.GradientStop{
				{At: 0, Color: accent.Mix(ui.Hex("#281a18"), 0.42)},
				{At: 0.48, Color: accent.Mix(ui.Hex("#241a1a"), 0.68)},
				{At: 1, Color: ui.Hex("#151317")},
			}}, rad)
			// Subtle cover aura glow on left half + soft-fade lyric lines on right half.
			p.Fill(ui.Rect{X: r.X + r.W*0.08, Y: r.Y + r.H*0.16, W: r.H * 0.56, H: r.H * 0.56}, accent.Mix(white, 0.25).Alpha(0.32), max(3, r.H*0.08))
			p.Fill(ui.Rect{X: r.X + r.W*0.52, Y: r.Y + r.H*0.26, W: r.W * 0.34, H: lineH}, white.Alpha(0.88), lineH/2)
			p.Fill(ui.Rect{X: r.X + r.W*0.52, Y: r.Y + r.H*0.44, W: r.W * 0.26, H: subH}, white.Alpha(0.42), subH/2)
			p.Fill(ui.Rect{X: r.X + r.W*0.52, Y: r.Y + r.H*0.58, W: r.W * 0.30, H: subH}, white.Alpha(0.30), subH/2)
			barH := max(float32(5), r.H*0.15)
			p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - barH, W: r.W, H: barH}, ui.RGBA(0, 0, 0, 0.44), 0)

		case npStyleGlass:
			p.FillGradient(r, ui.LinearGradient{Angle: 130, Stops: []ui.GradientStop{
				{At: 0, Color: ui.Hex("#3d56a8")},
				{At: 0.5, Color: ui.Hex("#6d4a9c")},
				{At: 1, Color: ui.Hex("#2d6c8e")},
			}}, rad)
			// Twin frosted Liquid Glass cards.
			cardRad := max(float32(4), r.H*0.10)
			leftBox := ui.Rect{X: r.X + r.W*0.07, Y: r.Y + r.H*0.14, W: r.W * 0.34, H: r.H * 0.72}
			rightBox := ui.Rect{X: r.X + r.W*0.46, Y: r.Y + r.H*0.14, W: r.W * 0.47, H: r.H * 0.72}
			p.Fill(leftBox, white.Alpha(0.18), cardRad)
			p.Stroke(leftBox, white.Alpha(0.46), cardRad, 0.8)
			covS := min(leftBox.W*0.64, leftBox.H*0.54)
			p.Fill(ui.Rect{X: leftBox.X + (leftBox.W-covS)/2, Y: leftBox.Y + leftBox.H*0.15, W: covS, H: covS}, white.Alpha(0.34), max(2.5, covS*0.14))
			p.Fill(ui.Rect{X: leftBox.X + leftBox.W*0.20, Y: leftBox.Y + leftBox.H*0.79, W: leftBox.W * 0.60, H: subH * 0.85}, white.Alpha(0.65), subH/2)
			p.Fill(rightBox, white.Alpha(0.15), cardRad)
			p.Stroke(rightBox, white.Alpha(0.42), cardRad, 0.8)
			p.Fill(ui.Rect{X: rightBox.X + rightBox.W*0.14, Y: rightBox.Y + rightBox.H*0.34, W: rightBox.W * 0.64, H: lineH}, white.Alpha(0.92), lineH/2)
			p.Fill(ui.Rect{X: rightBox.X + rightBox.W*0.14, Y: rightBox.Y + rightBox.H*0.54, W: rightBox.W * 0.48, H: subH}, white.Alpha(0.42), subH/2)

		case npStyleCinema:
			p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{At: 0, Color: ui.Hex("#141226")},
				{At: 0.55, Color: accent.Mix(ui.Hex("#10101e"), 0.76)},
				{At: 1, Color: ui.Hex("#090a12")},
			}}, rad)
			// Centered acoustic halo + monumental centered lyric lines + floating bottom dock.
			p.Shadow(ui.Rect{X: r.X + r.W*0.32, Y: r.Y + r.H*0.26, W: r.W * 0.36, H: r.H * 0.28}, 10, 0, 0, max(12, r.H*0.32), 4, accent.Alpha(0.55))
			p.Fill(ui.Rect{X: r.X + r.W*0.26, Y: r.Y + r.H*0.24, W: r.W * 0.48, H: subH}, white.Alpha(0.32), subH/2)
			p.Fill(ui.Rect{X: r.X + r.W*0.16, Y: r.Y + r.H*0.39, W: r.W * 0.68, H: lineH * 1.15}, white.Alpha(0.96), lineH/2)
			p.Fill(ui.Rect{X: r.X + r.W*0.28, Y: r.Y + r.H*0.56, W: r.W * 0.44, H: subH}, white.Alpha(0.38), subH/2)
			dockH := max(float32(5), r.H*0.16)
			dockR := ui.Rect{X: r.X + r.W*0.09, Y: r.Y + r.H - dockH - max(3, r.H*0.08), W: r.W * 0.82, H: dockH}
			p.Fill(dockR, white.Alpha(0.12), dockH/2)
			jewel := max(float32(3.5), dockH*0.64)
			p.Fill(ui.Rect{X: dockR.X + 3, Y: dockR.Y + (dockH-jewel)/2, W: jewel, H: jewel}, accent, 1.5)
		}
		p.Stroke(r, borderCol, rad, 1.2)
	})
}

// npTopDrag places the frameless window drag strip across the top bar height.
// Call it before interactive top controls so buttons on the top strip always
// receive clicks while empty top bar space drags the window.
func (a *app) npTopDrag(c *ui.Context, awake bool) {
	top := ui.Row(c.Key("np-top-drag")).Absolute().Top(0).Left(0).Right(0).Height(topBar(c)).AlignItems(ui.Center).DragWindow()
	if !awake {
		top.Cursor(ui.CursorNone)
	}
}

// npCommonOverlays renders the shared dismiss-drawer scrim, the Queue/Comments
// draggable drawer panel, and podcast drawers above the stage.
func (a *app) npCommonOverlays(c *ui.Context, tr *netease.Track, w, h float32, awake bool) {
	if a.npDrawer.open {
		if ui.ButtonBase(c.Key("dismiss-drawer")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Label("关闭更多面板").FocusRing(false).Clicked() {
			a.choosePane(paneCover)
		}
	}
	if a.npPane == paneProgram || a.npPane == paneCaptions {
		a.drawer(c, tr, w, h)
	}
	if a.npPane == paneQueue || a.npPane == paneComments {
		a.npDrawerPanel(c, tr)
	}
}

// npTrackActionRow renders Like, Collect, and Quality badge in a unified compact cluster.
func (a *app) npTrackActionButtons(c *ui.Context, tr *netease.Track, fg, fgSoft, likeTint, badgeColor ui.Color) {
	if tr.ID > 0 || tr.ProgramID != 0 {
		a.likeButton(c.Key("like"), tr, 19, fgSoft, likeTint)
	}
	if tr.ProgramID != 0 {
		a.paneButton(c, paneProgram, iconInfo, "简介", true, fg, fgSoft)
		if a.captionsShown() {
			a.paneButton(c, paneCaptions, iconCaptions, "字幕", true, fg, fgSoft)
		}
	} else if tr.ID > 0 {
		a.collectButton(c, tr, fgSoft)
	} else if tr.ID < 0 {
		if iconButton(c.Key("collect"), iconCollect, 19, fgSoft, "添加到歌单").Clicked() {
			a.plAdding = playlistAdding{open: true, track: *tr}
		}
	}
	qualityBadge(c, a.pl.Stream(), badgeColor)
}

// npScrubberWithTimes renders a sleek horizontal progress bar flanked by
// tabular elapsed and remaining/total timestamps, sharing a.coverScrub.
func (a *app) npScrubberWithTimes(c *ui.Context, trackCol, fillCol, timeCol ui.Color, font string) {
	pl := a.pl
	a.tickTimes(c)
	pos := pl.Position()
	if a.coverScrub.active || a.coverScrub.held {
		pos = secs(a.coverScrub.v)
	}
	dur := pl.Duration()
	rem := max(0, dur-pos)
	ui.Column(c).AlignItems(ui.Stretch).Gap(4).Children(func() {
		a.scrubber(c.Key("fc-scrub"), &a.coverScrub, trackCol, fillCol, 16)
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			t0 := ui.Text(c, clock(pos)).FontSize(12).FontWeight(500).FontFeatures("tnum").TextColor(timeCol)
			if font != "" {
				t0.Font(font)
			}
			ui.Box(c).Grow(1)
			t1 := ui.Text(c, "-"+clock(rem)).FontSize(12).FontWeight(500).FontFeatures("tnum").TextColor(timeCol)
			if font != "" {
				t1.Font(font)
			}
		})
	})
}

// npCompactLyricsSheet renders a centered dark/translucent lyrics sheet on
// square or narrow windows for styles whose primary desktop layout is split.
func (a *app) npCompactLyricsSheet(c *ui.Context, tr *netease.Track, cfg styledLyricsConfig, w, h float32, bg, border ui.Color) {
	edge := npEdgePad(w)
	panelW := min(w-2*edge, 640)
	side := max(edge, (w-panelW)/2)
	panel := ui.Column(c.Key("compact-lyrics-sheet")).Absolute().
		Top(topBar(c) + 12).Bottom(playerBarHeight + 22).Left(side).Right(side).
		Radius(radiusPanel).Background(bg).Border(1, border).
		Shadow(0, 24, 60, -18, ui.RGBA(0, 0, 0, 0.45)).Padding(18, 22).
		AlignItems(ui.Stretch).TransformOrigin(0.5, 0.5).
		Transition(ui.ElementTransition{
			Animation: &ui.Snappy,
			Colors:    true,
			Enter:     &ui.Motion{Y: 14, Scale: 0.96},
			Exit:      &ui.Motion{Y: 10, Scale: 0.98},
		})
	panel.Children(func() {
		ui.Row(c).Padding(0, 12, 10, 12).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).AlignItems(ui.Start).Children(func() {
				title := ui.Text(c, tr.Name).FontSize(22).FontWeight(700).SingleLine().TextColor(cfg.activeInk)
				if cfg.font != "" {
					title.Font(cfg.font)
				}
				a.artistLinks(c, tr, cfg.ink.Alpha(0.68), cfg.activeInk).FontSize(14).SingleLine()
			})
			if iconButton(c.Key("close-lyrics"), iconX, 16, cfg.ink.Alpha(0.75), "收起歌词").Clicked() {
				a.choosePane(paneCover)
			}
		})
		a.styledLyricsPane(c, tr, cfg, h)
	})
}

// npCoverSharp gets the highest-resolution cover bitmap available, falling back
// cleanly to the 600px cached artwork while the sharper size loads.
func (a *app) npCoverSharp(tr *netease.Track, art *artwork, w, h float32) *ui.Bitmap {
	sharp := bitmap(a.art.get(netease.Sized(tr.Album.PicURL, npSharpSize(w, h)), false))
	if sharp == nil {
		sharp = bitmap(art)
	}
	return sharp
}

