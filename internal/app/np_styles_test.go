package app

import (
	"encoding/json"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

func newStyledNowPlayingApp(style string) *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.NowPlayingStyle = style
	tr1 := netease.Track{
		ID:       101,
		Name:     "パレード",
		Artists:  []netease.Artist{{ID: 1, Name: "ヨルシカ"}},
		Album:    netease.Album{ID: 10, Name: "だから僕は音楽を辞めた", PicURL: "audit-warm"},
		Duration: 238000,
	}
	tr2 := netease.Track{
		ID:       102,
		Name:     "夜行",
		Artists:  []netease.Artist{{ID: 1, Name: "ヨルシカ"}},
		Album:    netease.Album{ID: 11, Name: "盗作", PicURL: "audit-warm"},
		Duration: 204000,
	}
	tr3 := netease.Track{
		ID:       103,
		Name:     "花に亡霊",
		Artists:  []netease.Artist{{ID: 1, Name: "ヨルシカ"}},
		Album:    netease.Album{ID: 11, Name: "盗作", PicURL: "audit-warm"},
		Duration: 241000,
	}
	a.pl.Cue([]netease.Track{tr1, tr2, tr3})
	a.pl.SetStream(&netease.Stream{Level: "hires", Type: "flac"})
	lrc := "[00:05.00]心があるとするなら君はそこなんだろうから\n" +
		"[00:12.00]ずっと前からわかっていたけど\n" +
		"[00:19.00]歳取れば君の顔も忘れてしまうからさ\n" +
		"[00:27.00]身体の奥 喉の中で 言葉が出来る瞬間を僕は知りたいから\n" +
		"[00:36.00]このまま夜が明けたら\n" +
		"[00:44.00]僕らはどこへ行こうか\n"
	trans := "[00:05.00]如果那里存在心脏的话 你一定在其中吧\n" +
		"[00:12.00]虽然从很久以前就明白了\n" +
		"[00:19.00]随着岁月流逝 连你的容颜也会被我忘记\n" +
		"[00:27.00]但我还是想弄明白 在身体深处、喉咙之中 孕育出言语的那个瞬间啊\n" +
		"[00:36.00]如果就这样迎来黎明\n" +
		"[00:44.00]我们究竟该去往何方\n"
	lines := lyrics.Build(lrc, trans, "")
	for i := range lines {
		l := &lines[i]
		l.End = l.At + 6*time.Second
		l.Words = lyrics.SpreadWords(l.Text, l.At, l.End)
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(14500 * time.Millisecond)
	hotComment := netease.Comment{
		ID:         5001,
		Content:    "在黄昏的石板路上戴着耳机循环这首，整条街的光影都慢了下来。",
		LikedCount: 18420,
	}
	hotComment.User.Nickname = "晚风与黑胶"
	a.comments = commentState{
		track:  tr1.ID,
		thread: tr1.Thread(),
		hot:    []netease.Comment{hotComment},
		total:  3240,
		loaded: true,
	}
	a.nowPlaying = true
	return a
}

// Switching styles from Now Playing's live popover updates the view immediately
// and persists the choice across a settings reload.
func TestNowPlayingStyleSwitcherPersistsAndSwitchesLive(t *testing.T) {
	a := newStyledNowPlayingApp(npStylePoster)
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tt := nowPlayingFrameAt(t, a, 1280, 720)
	tt.Move(640, 360)
	tt.Advance(250 * time.Millisecond)
	tt.Frame()

	for _, opt := range []struct {
		id    string
		label string
	}{
		{npStyleGlass, "样式：流光玻璃"},
		{npStyleCinema, "样式：声景剧场"},
		{npStylePoster, "样式：沉浸海报"},
	} {
		if err := tt.Click("切换播放样式"); err != nil {
			t.Fatalf("open switcher before %s: %v", opt.id, err)
		}
		tt.Advance(220 * time.Millisecond)
		tt.Frame()
		if !a.npStyleOpen {
			t.Fatalf("style popover did not open before %s", opt.id)
		}
		if err := tt.Click(opt.label); err != nil {
			t.Fatalf("select %s: %v", opt.label, err)
		}
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		if a.crashed != "" {
			t.Fatalf("switching to %s crashed: %s", opt.id, a.crashed)
		}
		if a.settings.nowPlayingStyle() != opt.id {
			t.Fatalf("style = %q, want %q", a.settings.nowPlayingStyle(), opt.id)
		}
		if a.npStyleOpen {
			t.Fatalf("style popover stayed open after selecting %s", opt.id)
		}
		raw, err := os.ReadFile(a.settings.path)
		if err != nil {
			t.Fatalf("read saved settings: %v", err)
		}
		var persisted settings
		if err := json.Unmarshal(raw, &persisted); err != nil {
			t.Fatalf("unmarshal settings: %v", err)
		}
		if persisted.nowPlayingStyle() != opt.id {
			t.Fatalf("persisted style = %q, want %q", persisted.nowPlayingStyle(), opt.id)
		}
	}

	// Unknown or legacy saved style values fall back cleanly to default poster.
	if got := (settings{NowPlayingStyle: "unknown"}).nowPlayingStyle(); got != npStylePoster {
		t.Fatalf("unknown style resolved to %q, want %q", got, npStylePoster)
	}
}

// Switching styles with the song paused brings the line sung to where the new
// style shows it. The styles shared one scroll offset, so the line stayed
// where the old layout had it until the next one was sung.
func TestNowPlayingStyleSwitchPlacesLyric(t *testing.T) {
	const line = "歳取れば君の顔も忘れてしまうからさ"
	styles := []string{npStylePoster, npStyleGlass, npStyleCinema}
	open := func(style string) (*app, *ui.Tester) {
		a := newStyledNowPlayingApp(style)
		if style == npStylePoster {
			a.npPane = paneLyrics
		}
		a.pl.Hold(20 * time.Second)
		tt := ui.NewTester(a.view, 1280, 720)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		return a, tt
	}
	at := func(tt *ui.Tester) float32 {
		t.Helper()
		b, ok := tt.Find(line)
		if !ok {
			t.Fatal("the line sung is not shown")
		}
		return b.Y
	}
	for _, to := range styles {
		_, direct := open(to)
		want := at(direct)
		for _, from := range styles {
			if from == to {
				continue
			}
			a, tt := open(from)
			a.settings.NowPlayingStyle = to
			if to == npStylePoster {
				a.npPane = paneLyrics
			}
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			if got := at(tt); math.Abs(float64(got-want)) > 2 {
				t.Errorf("%s to %s: the line sung at %.0f, want %.0f", from, to, got, want)
			}
		}
	}
}

// The poster's lyrics left open do not follow into a style that has them on
// the page: the pane kept Cinema's bar from hiding and took the first escape.
func TestNowPlayingStyleSwitchLeavesLyricsPane(t *testing.T) {
	for _, style := range []string{npStyleGlass, npStyleCinema} {
		a := newStyledNowPlayingApp(npStylePoster)
		a.npPane = paneLyrics
		tt := ui.NewTester(a.view, 1280, 720)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		a.settings.NowPlayingStyle = style
		tt.Frame()
		tt.Advance(npIdle + time.Second)
		tt.Frame()
		if a.npBarPinned() {
			t.Errorf("%s: the bar is pinned with nothing open", style)
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if a.nowPlaying {
			t.Errorf("%s: the first escape did not leave the page", style)
		}
	}
}

// The stream's label claims nothing that is not known: an MP3 on disk comes
// with the lossless level, and a stream may not be there yet.
func TestNowPlayingStreamSpec(t *testing.T) {
	for _, tc := range []struct {
		st   *netease.Stream
		want string
	}{
		{nil, ""},
		{&netease.Stream{}, ""},
		{&netease.Stream{Level: "hires", Type: "flac"}, "HI-RES · FLAC"},
		{&netease.Stream{Level: "exhigh"}, "320K"},
		{&netease.Stream{Level: "lossless", Type: "mp3"}, "MP3"},
	} {
		if got := npStreamSpec(tc.st); got != tc.want {
			t.Errorf("npStreamSpec(%+v) = %q, want %q", tc.st, got, tc.want)
		}
	}
}

// Each custom Now Playing design supports lyric click-to-seek, queue/comments
// drawer open & Escape dismiss, and collapsing back to the app.
func TestNowPlayingStylesCoreInteractions(t *testing.T) {
	styles := []string{npStyleGlass, npStyleCinema}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			a := newStyledNowPlayingApp(style)
			out := audio.NewPlayer(&silence{})
			out.SetVolume(0)
			out.Play()
			a.pl.Attach(out)
			defer out.Close()
			tt := ui.NewTester(a.view, 1280, 720)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.SetDark(true)
			tt.Frame()
			tt.Advance(npSettle + 50*time.Millisecond)
			tt.Move(640, 360)
			tt.Frame()
			if a.crashed != "" {
				t.Fatalf("initial build crashed: %s", a.crashed)
			}

			// 1. Clicking a lyric line seeks playback to that line's timestamp.
			if err := tt.Click("歳取れば君の顔も忘れてしまうからさ"); err != nil {
				t.Fatalf("click lyric line in %s: %v", style, err)
			}
			tt.Frame()
			if got := a.pl.Position(); got < 18*time.Second || got > 21*time.Second {
				t.Fatalf("lyric click sought to %v, want ~19s", got)
			}

			// 2. Opening and dismissing the Queue & Comments drawer via 更多 and Escape.
			if err := tt.Click("更多"); err != nil {
				t.Fatalf("click 更多 in %s: %v", style, err)
			}
			tt.Advance(250 * time.Millisecond)
			tt.Frame()
			if !a.npDrawer.open || a.npPane != paneQueue {
				t.Fatalf("更多 did not open drawer in %s (open=%v pane=%d)", style, a.npDrawer.open, a.npPane)
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if a.npDrawer.open {
				t.Fatalf("Escape did not dismiss drawer in %s", style)
			}

			// 3. Collapsing Now Playing closes the overlay cleanly.
			if err := tt.Click("收起正在播放"); err != nil {
				t.Fatalf("click 收起正在播放 in %s: %v", style, err)
			}
			tt.Frame()
			if a.nowPlaying {
				t.Fatalf("收起正在播放 did not close Now Playing in %s", style)
			}
		})
	}
}

// Compact square windows expose a lyrics sheet toggle for Liquid Glass and
// render light, dark, and instrumental tracks across Glass and Cinema cleanly.
func TestNowPlayingStylesCompactAndModes(t *testing.T) {
	for _, style := range []string{npStyleGlass, npStyleCinema} {
		for _, dark := range []bool{false, true} {
			a := newStyledNowPlayingApp(style)
			tt := ui.NewTester(a.view, 860, 860)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.SetDark(dark)
			tt.Frame()
			tt.Advance(npSettle + 50*time.Millisecond)
			tt.Move(430, 430)
			tt.Frame()
			if a.crashed != "" {
				t.Fatalf("%s dark=%v compact crashed: %s", style, dark, a.crashed)
			}
			if style == npStyleGlass {
				if err := tt.Click("显示歌词"); err != nil {
					t.Fatalf("%s dark=%v missing compact lyrics toggle: %v", style, dark, err)
				}
				tt.Frame()
				if a.npPane != paneLyrics {
					t.Fatalf("%s dark=%v did not open lyrics sheet", style, dark)
				}
				if err := tt.Click("收起歌词"); err != nil {
					t.Fatalf("%s dark=%v could not close lyrics sheet: %v", style, dark, err)
				}
				tt.Frame()
			}
			// Instrumental track renders cleanly in every style.
			a.pl.SetLyrics(nil)
			tt.Frame()
			if a.crashed != "" {
				t.Fatalf("%s dark=%v instrumental crashed: %s", style, dark, a.crashed)
			}
		}
	}
}

// Selecting a Now Playing style card in the Appearance dialog updates settings
// live and persists it.
func TestAppearanceDialogSelectsNowPlayingStyle(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.appearanceOpen = true
	tt := ui.NewTester(a.view, 1100, 960)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Scroll(550, 480, 0, 500)
	tt.Frame()

	if err := tt.Click("播放页样式：流光玻璃"); err != nil {
		t.Fatalf("click glass card in Appearance: %v", err)
	}
	tt.Frame()
	if a.settings.nowPlayingStyle() != npStyleGlass {
		t.Fatalf("NowPlayingStyle = %q, want %q", a.settings.NowPlayingStyle, npStyleGlass)
	}
	raw, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var saved settings
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.nowPlayingStyle() != npStyleGlass {
		t.Fatalf("saved NowPlayingStyle = %q, want %q", saved.nowPlayingStyle(), npStyleGlass)
	}
}

// loadAuditCover loads a cover image from NM_AUDIT_COVERS if provided, or
// synthesizes a rich multi-stop artistic gradient cover offline.
func loadAuditCover(t *testing.T, name string) *image.RGBA {
	t.Helper()
	if dir := os.Getenv("NM_AUDIT_COVERS"); dir != "" {
		matches, _ := filepath.Glob(filepath.Join(dir, "audit_cover_"+name+"*"))
		if len(matches) > 0 {
			f, err := os.Open(matches[0])
			if err == nil {
				defer f.Close()
				if img, _, err := image.Decode(f); err == nil {
					b := img.Bounds()
					out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
					for y := range b.Dy() {
						for x := range b.Dx() {
							out.Set(x, y, img.At(b.Min.X+x, b.Min.Y+y))
						}
					}
					return out
				}
			}
		}
	}
	// Rich procedural artistic fallback so visual audit works fully offline.
	const n = 512
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		v := float64(y) / n
		for x := range n {
			u := float64(x) / n
			var r, g, b float64
			switch name {
			case "light":
				r = 0.90 + 0.06*math.Sin(u*3.1+v*2.0)
				g = 0.91 + 0.05*math.Cos(v*2.8)
				b = 0.87 + 0.06*(1-v)
			case "neon":
				r = 0.14 + 0.52*math.Pow(v, 1.3)*math.Sin(u*2.4+0.6)
				g = 0.16 + 0.34*math.Exp(-math.Pow((v-0.55)*4.5, 2))
				b = 0.36 + 0.48*(1-v*0.5)
			default: // warm golden alley
				r = 0.68 - 0.38*u + 0.24*math.Sin(v*2.6)
				g = 0.38 - 0.18*u + 0.18*(1-v)
				b = 0.24 - 0.10*u + 0.14*math.Cos(u*3.0)
			}
			img.SetRGBA(x, y, color.RGBA{
				R: quantizeByte(float32(r)),
				G: quantizeByte(float32(g)),
				B: quantizeByte(float32(b)),
				A: 255,
			})
		}
	}
	return img
}

func injectCoverArt(a *app, picURL string, img *image.RGBA) {
	tint := dominantColor(img)
	tone := measureCoverTone(shrink(img, 32))
	bmp := ui.NewBitmap(img)
	blurred := blurImage(img)
	art := &artwork{
		bmp:      bmp,
		backdrop: ui.NewBitmap(blurred),
		stage:    ui.NewBitmap(stageBlur(img)),
		wash:     makeCoverWash(blurred),
		tint:     tint,
		tone:     tone,
		used:     time.Now(),
	}
	a.art.art[netease.Sized(picURL, 600)+"#backdrop"] = art
	for _, sz := range []int{120, 96, 1200, 1280, 1536} {
		a.art.art[netease.Sized(picURL, sz)] = art
	}
	for range cap(a.art.sem) {
		select {
		case a.art.sem <- struct{}{}:
		default:
		}
	}
}

func seedVisualSpectrum(a *app, now time.Time) {
	a.npBars.last = now
	for i := range a.npBars.h {
		f := float64(i) / float64(len(a.npBars.h))
		a.npBars.h[i] = float32(0.26 + 0.36*math.Sin(f*math.Pi*0.88+0.45) + 0.22*math.Cos(f*7.5-0.4) + 0.14*f)
	}
}

// With NM_FRAMES set, renders a visual audit matrix across all 3 Now Playing
// styles (Poster, Liquid Glass, Lyric Cinema), themes, aspect ratios, and states.
func TestNowPlayingStylesVisualAudit(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to render visual audit screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	warmImg := loadAuditCover(t, "warm")
	lightImg := loadAuditCover(t, "light")
	neonImg := loadAuditCover(t, "neon")

	save := func(name string, tt *ui.Tester) {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}

	renderScene := func(name, style string, img *image.RGBA, dark bool, w, h int, setup func(*app, *ui.Tester)) {
		t.Helper()
		a := newStyledNowPlayingApp(style)
		injectCoverArt(a, "audit-warm", img)
		tt := ui.NewTester(a.view, w, h)
		tt.SetDark(dark)
		tt.Frame()
		tt.Advance(npSettle + 250*time.Millisecond)
		// Park pointer quietly at a corner so controls wake without hovering
		// over the middle lyric line or forcing an overlay scrollbar.
		tt.Move(8, float32(h)-8)
		tt.Frame()
		tt.Advance(250 * time.Millisecond)
		seedVisualSpectrum(a, tt.Now())
		if setup != nil {
			setup(a, tt)
		}
		tt.Frame()
		if a.crashed != "" {
			t.Fatalf("scene %s crashed: %s", name, a.crashed)
		}
		save(name, tt)
	}

	// 1. Default Poster with integrated live switcher popover.
	renderScene("01-poster-warm-16x9", npStylePoster, warmImg, true, 1280, 720, nil)
	renderScene("01-poster-popover-16x9", npStylePoster, warmImg, true, 1280, 720, func(a *app, tt *ui.Tester) {
		_ = tt.Click("切换播放样式")
		tt.Frame()
		tt.Advance(250 * time.Millisecond)
	})

	// 2. Liquid Glass across Dark, Light, Neon, Popover, Drawer, and Square compact.
	renderScene("02-glass-dark-16x9", npStyleGlass, warmImg, true, 1280, 720, nil)
	renderScene("02-glass-light-16x9", npStyleGlass, lightImg, false, 1280, 720, nil)
	renderScene("02-glass-neon-16x9", npStyleGlass, neonImg, true, 1280, 720, nil)
	renderScene("02-glass-popover-16x9", npStyleGlass, neonImg, true, 1280, 720, func(a *app, tt *ui.Tester) {
		_ = tt.Click("切换播放样式")
		tt.Frame()
		tt.Advance(250 * time.Millisecond)
		seedVisualSpectrum(a, tt.Now())
	})
	renderScene("02-glass-drawer-light-16x9", npStyleGlass, lightImg, false, 1280, 720, func(a *app, tt *ui.Tester) {
		a.choosePane(paneQueue)
		tt.Frame()
		tt.Advance(350 * time.Millisecond)
		seedVisualSpectrum(a, tt.Now())
	})
	renderScene("02-glass-square-900x900", npStyleGlass, lightImg, false, 900, 900, nil)

	// 3. Lyric Cinema across Neon, Warm, Instrumental, Idle, and Square compact.
	renderScene("03-cinema-neon-16x9", npStyleCinema, neonImg, true, 1280, 720, nil)
	renderScene("03-cinema-warm-16x9", npStyleCinema, warmImg, true, 1280, 720, nil)
	renderScene("03-cinema-instrumental-16x9", npStyleCinema, neonImg, true, 1280, 720, func(a *app, tt *ui.Tester) {
		a.pl.SetLyrics(nil)
		tt.Frame()
		seedVisualSpectrum(a, tt.Now())
	})
	renderScene("03-cinema-idle-16x9", npStyleCinema, neonImg, true, 1280, 720, func(a *app, tt *ui.Tester) {
		tt.Advance(npIdle + 400*time.Millisecond)
		tt.Frame()
		seedVisualSpectrum(a, tt.Now())
	})
	renderScene("03-cinema-square-900x900", npStyleCinema, neonImg, true, 900, 900, nil)

	// 4. Appearance dialog 3-card showcase in Light & Dark themes.
	for _, dark := range []bool{false, true} {
		suffix := "light"
		if dark {
			suffix = "dark"
		}
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.NowPlayingStyle = npStyleGlass
		a.appearanceOpen = true
		tt := ui.NewTester(a.view, 1100, 820)
		tt.SetDark(dark)
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		tt.Scroll(550, 410, 0, 520)
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
		save("00-appearance-styles-"+suffix, tt)
	}
}
