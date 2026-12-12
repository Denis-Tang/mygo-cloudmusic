package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The 5x7 glyph atlas keeps inter-cell spacing blank, increases stroke coverage
// across its 4 weights, and Personal FM locks its lowest strength/scale and
// unified wind speed baseline.
func TestLivingASCIIAtlasInvariants(t *testing.T) {
	atlas := livingASCIIAtlas()
	wantCount := len(livingASCIIRamp) + livingASCIIWeights*livingASCIIBins
	if atlas.count != wantCount {
		t.Fatalf("atlas count = %d, want %d", atlas.count, wantCount)
	}
	if b := atlas.img.Bounds(); b.Dx() != wantCount*livingASCIICellW || b.Dy() != livingASCIICellH {
		t.Fatalf("atlas size = %dx%d, want %dx%d", b.Dx(), b.Dy(), wantCount*livingASCIICellW, livingASCIICellH)
	}
	// Every glyph keeps its bottom row (y=6) blank, and every directional stroke
	// keeps its rightmost column (x=4) blank so neighbouring strokes never merge.
	for gi := range atlas.count {
		for x := range livingASCIICellW {
			off := atlas.img.PixOffset(gi*livingASCIICellW+x, livingASCIICellH-1)
			if atlas.img.Pix[off] != 0 {
				t.Fatalf("glyph %d col %d leaked into spacing bottom row", gi, x)
			}
		}
		if gi >= atlas.strokesStart {
			for y := range livingASCIICellH {
				off := atlas.img.PixOffset(gi*livingASCIICellW+livingASCIICellW-1, y)
				if atlas.img.Pix[off] != 0 {
					t.Fatalf("stroke glyph %d row %d leaked into spacing column", gi, y)
				}
			}
		}
	}
	// Mean lit coverage increases monotonically from weight 0 to weight 3.
	var prev float32
	for w := range livingASCIIWeights {
		var sum float32
		for b := range livingASCIIBins {
			sum += atlas.covers[atlas.strokesStart+w*livingASCIIBins+b]
		}
		mean := sum / float32(livingASCIIBins)
		if w > 0 && mean <= prev {
			t.Fatalf("stroke weight %d mean coverage %.3f did not exceed weight %d (%.3f)", w, mean, w-1, prev)
		}
		prev = mean
	}
	cfg := fmASCIIConfig()
	if cfg.strength != 0.25 || cfg.cellScale != 1.0 || cfg.windSpeed != 1.0 {
		t.Fatalf("FM config = %+v, want strength=0.25 cellScale=1.0 windSpeed=1.0", cfg)
	}
}

// Cover-derived palettes preserve vivid hues, fall back cleanly on monochrome
// and missing art, and keep white foreground text readable even on bright white
// covers at peak energy.
func TestLivingASCIIPaletteAndContrast(t *testing.T) {
	if got, want := livingASCIIPaletteFor(nil), fmDefaultPalette(); got != want {
		t.Fatalf("nil art palette = %+v, want default %+v", got, want)
	}
	if got, want := livingASCIIPaletteFor(&artwork{failed: true}), fmDefaultPalette(); got != want {
		t.Fatalf("failed art palette = %+v, want default %+v", got, want)
	}
	// Monochrome covers stay neutral silver-charcoal without chroma cast.
	for _, gray := range []ui.Color{ui.RGB(0, 0, 0), ui.RGB(128, 128, 128), ui.RGB(250, 250, 250)} {
		pal := livingASCIIPaletteFromTint(gray)
		for _, c := range []rgb3{pal.deep, pal.mid, pal.bright} {
			spread := max(c[0], max(c[1], c[2])) - min(c[0], min(c[1], c[2]))
			if spread > 0.08 {
				t.Fatalf("gray %v drifted to saturated color %v (spread %.3f)", gray, c, spread)
			}
		}
	}
	// Vivid blue and red covers preserve their dominant channel.
	bluePal := livingASCIIPaletteFromTint(ui.RGB(30, 120, 235))
	if bluePal.mid[2] <= bluePal.mid[0] {
		t.Fatalf("blue palette mid = %v, want B > R", bluePal.mid)
	}
	redPal := livingASCIIPaletteFromTint(ui.RGB(235, 55, 45))
	if redPal.mid[0] <= redPal.mid[2] {
		t.Fatalf("red palette mid = %v, want R > B", redPal.mid)
	}
	// Worst-case white cover at peak audio energy still keeps >= 4.5:1 white
	// text contrast over the card's left text scrim (alpha 0.35).
	whiteWash := makeCoverWash(solidRGBA(48, 48, color.RGBA{255, 255, 255, 255}))
	brightPal := livingASCIIPaletteFromTint(ui.RGB(255, 250, 140))
	state := fmASCIIState{simTime: 1.25, energy: 1, curPal: brightPal, fromWash: whiteWash, targetWash: whiteWash, washMix: 1}
	g := state.computeGrid(48, 20, fmASCIIConfig())
	for y := range g.rows {
		for x := range g.cols {
			off := g.ink.PixOffset(x, y)
			c := rgb3{
				float32(g.ink.Pix[off]) / 255,
				float32(g.ink.Pix[off+1]) / 255,
				float32(g.ink.Pix[off+2]) / 255,
			}
			if ratio := whiteContrastOver(c, 0.35); ratio < 4.5 {
				t.Fatalf("cell (%d,%d) ink %v yields white contrast %.2f < 4.5", x, y, c, ratio)
			}
		}
	}
}

// The FM ASCII timeline advances smoothly at unified wind speed 1.0, clamps
// long background gaps, decelerates to zero on pause, freezes immediately under
// ReduceMotion or Now Playing occlusion, and retargets A -> B -> C without snap.
func TestFMASCIIStateTimelineAndRetarget(t *testing.T) {
	var st fmASCIIState
	t0 := time.Date(2026, 12, 11, 16, 0, 0, 0, time.UTC)
	palA := livingASCIIPaletteFromTint(ui.RGB(220, 50, 50))
	palB := livingASCIIPaletteFromTint(ui.RGB(40, 100, 230))
	palC := livingASCIIPaletteFromTint(ui.RGB(50, 190, 90))
	washA := makeCoverWash(solidRGBA(16, 16, color.RGBA{220, 50, 50, 255}))
	washB := makeCoverWash(solidRGBA(16, 16, color.RGBA{40, 100, 230, 255}))
	washC := makeCoverWash(solidRGBA(16, 16, color.RGBA{50, 190, 90, 255}))

	st.setTarget(t0, "a", palA, washA, false)
	if st.fading {
		t.Fatal("initial target should settle immediately without fading")
	}

	// Active playback ramps wind and advances simTime; a 10s gap is clamped.
	st.step(t0, true, false, false, 0.4)
	sim0 := st.simTime
	st.step(t0.Add(10*time.Second), true, false, false, 0.4)
	if delta := st.simTime - sim0; delta <= 0 || delta > 0.055*livingASCIIWindSpeed {
		t.Fatalf("10s background gap advanced simTime by %.4f, want clamped (0, 0.055]", delta)
	}

	// Frozen (Now Playing opening) immediately stops requesting frames and holds simTime.
	simFrozen := st.simTime
	if need := st.step(t0.Add(10*time.Second+33*time.Millisecond), true, true, false, 0.5); need {
		t.Fatal("frozen state should not request animation frames")
	}
	if st.simTime != simFrozen {
		t.Fatalf("frozen state moved simTime from %.4f to %.4f", simFrozen, st.simTime)
	}

	// Pause decelerates wind to exact zero and stops requesting frames.
	now := t0.Add(11 * time.Second)
	var need bool
	for range 120 {
		now = now.Add(33 * time.Millisecond)
		need = st.step(now, false, false, false, 0)
		if !need {
			break
		}
	}
	if need || st.windVel != 0 {
		t.Fatalf("paused state did not settle: need=%v windVel=%.4f", need, st.windVel)
	}

	// Mid-transition retarget A -> B -> C starts from the blended midpoint, not A.
	st.setTarget(now, "b", palB, washB, false)
	midTime := now.Add(livingASCIIFade / 2)
	if !st.step(midTime, false, false, false, 0) {
		t.Fatal("mid-fade should keep requesting frames")
	}
	midPal := st.curPal
	st.setTarget(midTime, "c", palC, washC, false)
	if st.fromPal != midPal {
		t.Fatalf("retarget A->B->C snapped fromPal to %+v, want blended midpoint %+v", st.fromPal, midPal)
	}
	doneTime := midTime.Add(livingASCIIFade + 10*time.Millisecond)
	if st.step(doneTime, false, false, false, 0) {
		t.Fatal("completed fade while paused should stop requesting frames")
	}
	if st.curPal != palC || st.fromWash != nil {
		t.Fatalf("after fade: curPal=%+v fromWash=%v, want palC and nil fromWash", st.curPal, st.fromWash)
	}

	// ReduceMotion settles color immediately and never requests frames.
	st.setTarget(doneTime, "a", palA, washA, true)
	if st.fading || st.curPal != palA {
		t.Fatal("ReduceMotion should snap to target palette without fading")
	}
	if st.step(doneTime.Add(33*time.Millisecond), true, false, true, 0.8) {
		t.Fatal("ReduceMotion should never request animation frames")
	}
}

func syntheticCoverArt(c color.RGBA) *artwork {
	img := solidRGBA(64, 64, c)
	blurred := blurImage(img)
	return &artwork{
		bmp:      ui.NewBitmap(img),
		backdrop: ui.NewBitmap(blurred),
		wash:     makeCoverWash(blurred),
		tint:     ui.RGB(c.R, c.G, c.B),
	}
}

func newFMTestApp(tracks []netease.Track, arts map[string]*artwork, playing bool) *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageFM}
	for pic, art := range arts {
		a.art.art[netease.Sized(pic, 600)+"#backdrop"] = art
		a.art.art[netease.Sized(pic, 600)] = art
		a.art.art[netease.Sized(pic, 400)] = art
		a.art.art[netease.Sized(pic, 120)] = art
	}
	// Block network fetches for any unseeded art sizes.
	for range cap(a.art.sem) {
		a.art.sem <- struct{}{}
	}
	if len(tracks) > 0 {
		a.pl.Cue(tracks)
		a.pl.AttachRadio(fmRadio(netease.FMDefault), func(got func([]netease.Track)) {})
		if playing {
			a.pl.Hold(time.Second)
		}
	}
	return a
}

// sampleRectMean averages RGB over an explicit physical-pixel rectangle.
func sampleRectMean(img *image.RGBA, x0, y0, x1, y1 int) (r, g, b float64) {
	var n int
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			off := img.PixOffset(x, y)
			r += float64(img.Pix[off])
			g += float64(img.Pix[off+1])
			b += float64(img.Pix[off+2])
			n++
		}
	}
	if n == 0 {
		return 0, 0, 0
	}
	return r / float64(n), g / float64(n), b / float64(n)
}

func cropBytes(img *image.RGBA, x0, y0, x1, y1 int) []byte {
	out := make([]byte, 0, (x1-x0)*(y1-y0)*4)
	for y := y0; y < y1; y++ {
		off0 := img.PixOffset(x0, y)
		off1 := img.PixOffset(x1, y)
		out = append(out, img.Pix[off0:off1]...)
	}
	return out
}

// Personal FM renders the Living ASCII backdrop inside its rounded card across
// DPI scales, adapts its pixels to the playing track's cover color, animates
// while playing, and stays bit-identical when paused or under ReduceMotion.
func TestFMASCIIShaderRenderAndColorFollowsTrack(t *testing.T) {
	blueArt := syntheticCoverArt(color.RGBA{30, 110, 230, 255})
	redArt := syntheticCoverArt(color.RGBA{225, 65, 45, 255})
	tracks := []netease.Track{
		{ID: 1, Name: "Blue Wave", Artists: []netease.Artist{{Name: "A"}}, Album: netease.Album{PicURL: "blue"}, Duration: 180000},
		{ID: 2, Name: "Red Sunset", Artists: []netease.Artist{{Name: "B"}}, Album: netease.Album{PicURL: "red"}, Duration: 180000},
	}

	// Render a compact 80x42 card (16x6 ASCII cells) directly through
	// fmASCIIState.draw at 100%, 125% and 150% DPI to verify exact rounded
	// clipping, pixel alignment, motion, and color transitions quickly on CPU.
	for _, scale := range []float32{1.0, 1.25, 1.5} {
		var st fmASCIIState
		var layer fmASCIILayer
		playing := true
		reduce := false
		t0 := time.Date(2026, 12, 11, 16, 0, 0, 0, time.UTC)
		st.setTarget(t0, "blue", livingASCIIPaletteFor(blueArt), blueArt.wash, false)

		view := func(c *ui.Context) {
			ui.Box(c).Fill().Background(ui.RGB(20, 20, 24)).Children(func() {
				ui.Box(c.Key("card")).Absolute().Left(8).Top(8).Width(80).Height(42).Draw(func(p *ui.Painter, r ui.Rect) {
					st.draw(p, r, &layer, 12, playing, false, reduce, 0.35)
				})
			})
		}
		tt := ui.NewTester(view, 96, 58)
		tt.SetScale(scale)
		tt.Frame()

		sx := func(v float32) int { return int(math.Round(float64(v * scale))) }
		// Outside the rounded top-left corner stays page background (20,20,24).
		img0 := tt.Image()
		corner := img0.RGBAAt(sx(9), sx(9))
		bgPix := img0.RGBAAt(sx(2), sx(2))
		if corner != bgPix {
			t.Fatalf("scale %.2f rounded corner leaked: got %v, want page bg %v", scale, corner, bgPix)
		}

		// Interior of the card reflects the blue cover palette.
		x0, y0, x1, y1 := sx(18), sx(14), sx(78), sx(44)
		rB, _, bB := sampleRectMean(img0, x0, y0, x1, y1)
		if bB <= rB+15 {
			t.Fatalf("scale %.2f blue track: mean R=%.1f B=%.1f, want B clearly > R", scale, rB, bB)
		}

		// Advancing 66ms while playing moves the ASCII flow field.
		snapBlue0 := cropBytes(img0, x0, y0, x1, y1)
		tt.Advance(66 * time.Millisecond)
		tt.Frame()
		snapBlue1 := cropBytes(tt.Image(), x0, y0, x1, y1)
		if bytes.Equal(snapBlue0, snapBlue1) {
			t.Fatalf("scale %.2f: FM backdrop pixels did not animate over playback", scale)
		}

		// Switching to the red track updates the rendered pixels to red.
		playing = false
		st.setTarget(tt.Now(), "red", livingASCIIPaletteFor(redArt), redArt.wash, true)
		tt.Frame()
		rR, _, bR := sampleRectMean(tt.Image(), x0, y0, x1, y1)
		if rR <= bR+15 {
			t.Fatalf("scale %.2f red track: mean R=%.1f B=%.1f, want R clearly > B", scale, rR, bR)
		}

		// Under ReduceMotion, advancing 500ms produces bit-identical pixels and
		// performs zero extra grid recomputations.
		reduce = true
		playing = true
		tt.Frame()
		computesBefore := st.gridComputes
		still0 := cropBytes(tt.Image(), x0, y0, x1, y1)
		tt.Advance(500 * time.Millisecond)
		tt.Frame()
		still1 := cropBytes(tt.Image(), x0, y0, x1, y1)
		if !bytes.Equal(still0, still1) {
			t.Fatalf("scale %.2f: ReduceMotion pixels changed over 500ms", scale)
		}
		if st.gridComputes != computesBefore {
			t.Fatalf("scale %.2f: ReduceMotion recomputed grid (%d -> %d)", scale, computesBefore, st.gridComputes)
		}
	}

	// Full app view integration check: switching FM track updates a.fmASCII target
	// palette and paints the live fmCard without errors.
	oldDraw := drawLivingASCIILayer
	drawLivingASCIILayer = func(*ui.Painter, ui.Rect, float32, float32, *ui.Bitmap, *ui.Bitmap, *ui.Bitmap) {}
	defer func() { drawLivingASCIILayer = oldDraw }()
	a := newFMTestApp(tracks, map[string]*artwork{"blue": blueArt, "red": redArt}, false)
	appTT := ui.NewTester(a.view, 1000, 660)
	appTT.SetDark(true)
	appTT.Frame()
	if a.fmASCII.targetKey != "blue" {
		t.Fatalf("initial FM targetKey = %q, want blue", a.fmASCII.targetKey)
	}
	a.pl.Next()
	appTT.Frame()
	if a.fmASCII.targetKey != "red" || !a.fmASCII.fading {
		t.Fatalf("after Next: targetKey=%q fading=%v, want red + fading", a.fmASCII.targetKey, a.fmASCII.fading)
	}
	// Settle the fade via ReduceMotion to verify target handoff without running
	// 21 full-window CPU raster passes in unit tests.
	appTT.SetPreferences(ui.Preferences{ReduceMotion: true})
	appTT.Frame()
	if a.fmASCII.fading || a.fmASCII.curPal.mid[0] <= a.fmASCII.curPal.mid[2] {
		t.Fatalf("after fade: fading=%v curPal.mid=%v, want settled red", a.fmASCII.fading, a.fmASCII.curPal.mid)
	}
}

// Personal FM caps its animation rate while playing and asks for zero frames
// when paused at rest, under ReduceMotion, when Now Playing opens over it, or
// when navigated away to another page.
func TestFMASCIIFrameBudget(t *testing.T) {
	oldDraw := drawLivingASCIILayer
	drawLivingASCIILayer = func(*ui.Painter, ui.Rect, float32, float32, *ui.Bitmap, *ui.Bitmap, *ui.Bitmap) {}
	defer func() { drawLivingASCIILayer = oldDraw }()

	blueArt := syntheticCoverArt(color.RGBA{30, 110, 230, 255})
	tracks := []netease.Track{
		{ID: 1, Name: "Blue Wave", Artists: []netease.Artist{{Name: "A"}}, Album: netease.Album{PicURL: "blue"}, Duration: 180000},
	}

	// 1. Playing FM: stays within 30fps ceiling (<= 35 asks/sec over 1s).
	a := newFMTestApp(tracks, map[string]*artwork{"blue": blueArt}, true)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	a.fmASCII.frameAsks = 0
	tt.Advance(time.Second)
	if a.fmASCII.frameAsks < 25 || a.fmASCII.frameAsks > 35 {
		t.Fatalf("playing FM asked for %d frames in 1s, want [25, 35]", a.fmASCII.frameAsks)
	}

	// 2. Now Playing opening (even before settled): immediately freezes FM frames.
	// Use a track without cached sharp cover during this sub-check so Now
	// Playing's own blendShader doesn't dominate CPU test time.
	a.nowPlaying = true
	a.fmASCII.frameAsks = 0
	tt.Advance(120 * time.Millisecond)
	if a.fmASCII.frameAsks != 0 {
		t.Fatalf("FM kept animating under opening Now Playing: asks=%d", a.fmASCII.frameAsks)
	}

	// 3. Leaving FM page: zero FM frames.
	a.nowPlaying = false
	a.route = route{page: pageCharts}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Advance(npSettle + 50*time.Millisecond)
	tt.Frame()
	tt.SetPreferences(ui.Preferences{ReduceMotion: false})
	a.fmASCII.frameAsks = 0
	tt.Advance(500 * time.Millisecond)
	if a.fmASCII.frameAsks != 0 {
		t.Fatalf("FM asked for %d frames while on another page", a.fmASCII.frameAsks)
	}

	// 4. ReduceMotion while playing FM: zero frames.
	a.route = route{page: pageFM}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	a.fmASCII.frameAsks = 0
	rComputes := a.fmASCII.gridComputes
	tt.Advance(time.Second)
	if a.fmASCII.frameAsks != 0 || a.fmASCII.gridComputes != rComputes {
		t.Fatalf("ReduceMotion FM kept working: asks=%d computes=%d->%d", a.fmASCII.frameAsks, rComputes, a.fmASCII.gridComputes)
	}

	// 5. Paused on FM page: once wind settles, zero frames and zero grid computes.
	pausedApp := newFMTestApp(tracks, map[string]*artwork{"blue": blueArt}, false)
	ptt := ui.NewTester(pausedApp.view, 1200, 800)
	ptt.Frame()
	ptt.Advance(3 * time.Second)
	pausedApp.fmASCII.frameAsks = 0
	pComputes := pausedApp.fmASCII.gridComputes
	ptt.Advance(time.Second)
	if pausedApp.fmASCII.frameAsks != 0 || pausedApp.fmASCII.gridComputes != pComputes {
		t.Fatalf("paused FM at rest kept working: asks=%d computes=%d->%d", pausedApp.fmASCII.frameAsks, pComputes, pausedApp.fmASCII.gridComputes)
	}
}

// With NM_FRAMES set, saves deterministic Personal FM card snapshots across
// idle, vivid colors, monochrome fallback, motion frames, and 150% HiDPI for
// visual inspection.
func TestFMASCIIFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		track   *netease.Track
		art     *artwork
		playing bool
		scale   float32
		advance time.Duration
	}{
		{"fm-idle-default", nil, nil, false, 1.0, 0},
		{"fm-blue-t0", &netease.Track{ID: 1, Name: "Midnight Rain", Artists: []netease.Artist{{Name: "Neon Harbor"}}, Album: netease.Album{PicURL: "c"}, Duration: 228000}, syntheticCoverArt(color.RGBA{26, 98, 195, 255}), true, 1.0, 0},
		{"fm-blue-t600ms", &netease.Track{ID: 1, Name: "Midnight Rain", Artists: []netease.Artist{{Name: "Neon Harbor"}}, Album: netease.Album{PicURL: "c"}, Duration: 228000}, syntheticCoverArt(color.RGBA{26, 98, 195, 255}), true, 1.0, 600 * time.Millisecond},
		{"fm-sunset", &netease.Track{ID: 2, Name: "落日飞行", Artists: []netease.Artist{{Name: "橘海航线"}}, Album: netease.Album{PicURL: "c"}, Duration: 215000}, syntheticCoverArt(color.RGBA{215, 86, 48, 255}), true, 1.0, 300 * time.Millisecond},
		{"fm-mono-fallback", &netease.Track{ID: 3, Name: "月光奏鸣曲 · Nocturne", Artists: []netease.Artist{{Name: "白石钢琴三重奏"}}, Album: netease.Album{PicURL: "c"}, Duration: 314000}, syntheticCoverArt(color.RGBA{185, 185, 185, 255}), true, 1.0, 300 * time.Millisecond},
		{"fm-hidpi-150", &netease.Track{ID: 4, Name: "山风与夏末", Artists: []netease.Artist{{Name: "青屿乐队"}}, Album: netease.Album{PicURL: "c"}, Duration: 252000}, syntheticCoverArt(color.RGBA{82, 152, 56, 255}), true, 1.5, 300 * time.Millisecond},
	}
	for _, tc := range cases {
		var tracks []netease.Track
		arts := map[string]*artwork{}
		if tc.track != nil {
			tracks = []netease.Track{*tc.track}
			if tc.art != nil {
				arts[tc.track.Album.PicURL] = tc.art
			}
		}
		a := newFMTestApp(tracks, arts, tc.playing)
		tt := ui.NewTester(a.view, 1200, 760)
		tt.SetDark(true)
		tt.SetScale(tc.scale)
		tt.Frame()
		steps := int(tc.advance / (33 * time.Millisecond))
		for range steps {
			tt.Advance(33 * time.Millisecond)
			tt.Frame()
		}
		f, err := os.Create(filepath.Join(dir, tc.name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
