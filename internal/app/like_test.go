package app

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

func TestLikeFromPlayerBar(t *testing.T) {
	calls := make(chan bool, 4)
	likeSong = func(id int64, like bool) error { calls <- like; return nil }
	defer func() { likeSong = netease.Like }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "小明"}
	tr := netease.Track{ID: 7, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}
	a.pl.Cue([]netease.Track{tr})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()

	if err := tt.Click("喜欢"); err != nil {
		t.Fatal(err)
	}
	if !a.liked[7] {
		t.Fatal("the heart did not fill at once")
	}
	if like := <-calls; !like {
		t.Error("asked NetEase to unlike")
	}
	tt.Frame()
	if err := tt.Click("取消喜欢"); err != nil {
		t.Fatal(err)
	}
	if a.liked[7] {
		t.Error("still liked after unliking")
	}
	if like := <-calls; like {
		t.Error("asked NetEase to like again")
	}
}

// The heart of an episode playing likes the episode, not its audio, once
// NetEase was asked, once, whether the listener likes it already.
func TestLikeEpisode(t *testing.T) {
	asked := make(chan []int64, 4)
	programsLiked = func(ids []int64) (map[int64]bool, error) { asked <- ids; return nil, nil }
	type call struct {
		id   int64
		like bool
	}
	calls := make(chan call, 4)
	likeProgram = func(id int64, like bool) error { calls <- call{id, like}; return nil }
	likeSong = func(int64, bool) error { t.Error("liked the episode's audio as a song"); return nil }
	defer func() {
		programsLiked, likeProgram, likeSong = netease.ProgramsLiked, netease.LikeProgram, netease.Like
	}()

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1}
	a.pl.Cue([]netease.Track{{ID: 13, Name: "第一期", ProgramID: 3, PodcastID: 5, Duration: 600000}})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	if ids := wait(t, asked, "whether the episode is liked"); !slices.Equal(ids, []int64{3}) {
		t.Fatalf("asked of %v", ids)
	}
	if err := tt.Click("喜欢"); err != nil {
		t.Fatal(err)
	}
	if !a.likedPrograms[3] {
		t.Fatal("the heart did not fill at once")
	}
	if c := wait(t, calls, "the like"); c != (call{3, true}) {
		t.Errorf("asked NetEase for %+v", c)
	}
	tt.Frame()
	if err := tt.Click("取消喜欢"); err != nil {
		t.Fatal(err)
	}
	if c := wait(t, calls, "the unlike"); c != (call{3, false}) || a.likedPrograms[3] {
		t.Errorf("asked NetEase for %+v, liked %v", c, a.likedPrograms[3])
	}
	if len(asked) > 0 {
		t.Error("asked again whether the episode is liked")
	}
}

// A heart clicked while NetEase still answers whether the listener likes
// the episode keeps what the click made it; an answer for a listener
// signed out since is dropped.
func TestEpisodeLikeClickBeatsAnswer(t *testing.T) {
	programsLiked = func([]int64) (map[int64]bool, error) { return nil, nil }
	likeProgram = func(int64, bool) error { return nil }
	defer func() { programsLiked, likeProgram = netease.ProgramsLiked, netease.LikeProgram }()
	a := newTestApp()
	a.profile = &netease.Profile{UserID: 1}
	a.askProgramLikes([]int64{3, 4})
	a.toggleLike(&netease.Track{ID: 13, ProgramID: 3})
	a.programLikesAnswered(1, []int64{3, 4}, map[int64]bool{4: true})
	if !a.likedPrograms[3] || !a.likedPrograms[4] {
		t.Fatalf("liked %v", a.likedPrograms)
	}
	a.signedIn(nil)
	a.profile = &netease.Profile{UserID: 2}
	a.askProgramLikes([]int64{5})
	a.programLikesAnswered(1, []int64{5}, map[int64]bool{5: true})
	if a.likedPrograms[5] {
		t.Error("took the last listener's answer")
	}
}

// On a podcast's page, a liked episode's heart shows, and another's as the
// pointer is on it, which likes that one.
func TestLikeEpisodeRow(t *testing.T) {
	programsLiked = func([]int64) (map[int64]bool, error) { return nil, nil }
	liked := make(chan int64, 4)
	// Another test's like may reach this one after its own test ended:
	// only the episode this one presses is taken as its own.
	likeProgram = func(id int64, like bool) error {
		if id == 42 {
			liked <- id
		}
		return nil
	}
	defer func() { programsLiked, likeProgram = netease.ProgramsLiked, netease.LikeProgram }()
	a := catalogApp()
	a.profile = &netease.Profile{UserID: 1}
	a.setProgramLiked(40, true)
	a.open(route{page: pagePodcast, id: 5})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.Find("取消喜欢"); !ok {
		t.Fatal("the liked episode shows no heart")
	}
	if _, ok := tt.Find("喜欢"); ok {
		t.Fatal("a heart shows with the pointer on no episode")
	}
	r, _ := tt.Find(a.podcasts[5].programs[2].Name)
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if err := tt.Click("喜欢"); err != nil {
		t.Fatal(err)
	}
	if id := wait(t, liked, "the like"); id != 42 || !a.likedPrograms[42] {
		t.Errorf("liked %d", id)
	}
	if a.pl.Current() != nil {
		t.Error("the heart played the episode")
	}
}

// With NM_FRAMES set to a directory, saves the like burst at moments after
// the click there, side by side, to look at.
func TestLikeBurstFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	likeSong = func(int64, bool) error { return nil }
	defer func() { likeSong = netease.Like }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1}
	tr := netease.Track{ID: 7, Name: "宝船", Duration: 200000}
	a.pl.Cue([]netease.Track{tr})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(true)
	tt.Advance(time.Second)
	tt.Frame()
	r, ok := tt.Find("喜欢")
	if !ok {
		t.Fatal("no heart")
	}
	tt.Click("喜欢")
	moments := []time.Duration{0, 60, 120, 200, 300, 420, 600}
	img := tt.Image()
	scale := float32(img.Bounds().Dx()) / 1200
	cell := int(90 * scale)
	strip := image.NewRGBA(image.Rect(0, 0, cell*len(moments), cell))
	at := time.Duration(0)
	for i, m := range moments {
		tt.Advance(m*time.Millisecond - at)
		at = m * time.Millisecond
		tt.Frame()
		img := tt.Image()
		cx, cy := int((r.X+r.W/2)*scale), int((r.Y+r.H/2)*scale)
		draw.Draw(strip, image.Rect(i*cell, 0, (i+1)*cell, cell), img, image.Pt(cx-cell/2, cy-cell/2), draw.Src)
	}
	f, _ := os.Create(filepath.Join(dir, "burst.png"))
	defer f.Close()
	png.Encode(f, strip)
}

// With NM_FRAMES set, saves Now Playing with a real cover, to look at its
// backdrop.
func TestBackdropFrame(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	hits, err := netease.Search("春日影 MyGO", 1)
	if err != nil || len(hits) == 0 {
		t.Fatal(err)
	}
	tr := hits[0]
	a := newTestApp()
	a.settings = defaultSettings()
	for _, size := range []int{600, 120, 96} {
		img, err := fetchImage(netease.Sized(tr.Album.PicURL, size))
		if err != nil {
			t.Fatal(err)
		}
		art := &artwork{bmp: ui.NewBitmap(img), tint: dominantColor(img)}
		top, foot := backdropColors(art.tint)
		t.Logf("tint %v, backdrop %v to %v", art.tint, top, foot)
		a.art.art[netease.Sized(tr.Album.PicURL, size)] = art
		if size == 600 {
			bd := *art
			bd.backdrop = ui.NewBitmap(blurImage(img))
			a.art.art[netease.Sized(tr.Album.PicURL, size)+"#backdrop"] = &bd
		}
	}
	a.pl.Cue([]netease.Track{tr})
	a.pl.SetLyrics(lyrics.Build("[00:00.00]作词: 織田あすか\n[00:01.00]作曲: 藤田淳平(Elements Garden)\n[00:02.00]编曲: 藤田淳平(Elements Garden)\n[00:15.00]悴んだ心 ふるえる眼差し\n[00:20.00]世界で 僕は ひとりぼっちだった\n[00:25.00]散ることしか知らない春は\n[00:30.00]毎年 冷たくあしらう",
		"[00:15.00]内心满是憔悴 眼神颤抖不止\n[00:20.00]我在这世界孤独一人\n[00:25.00]在不断凋零的春季中\n[00:30.00]每年都只感受到冰冷", ""))
	a.pl.Seek(2500 * time.Millisecond)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1000, 680)
	tt.SetDark(true)
	tt.Advance(2 * time.Second)
	tt.Frame()
	f, _ := os.Create(filepath.Join(dir, "backdrop.png"))
	defer f.Close()
	png.Encode(f, tt.Image())
}

// With NM_FRAMES set, saves the player bar at window widths from the
// narrowest up.
func TestPlayerBarWidths(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 7, Name: "那些你很冒险的梦 (Live)", Artists: []netease.Artist{{Name: "林俊杰"}, {Name: "JJ Lin"}}, Duration: 199000}
	a.pl.Cue([]netease.Track{tr})
	a.pl.Seek(25 * time.Second)
	widths := []int{880, 1000, 1180}
	var strip *image.RGBA
	y := 0
	for i, w := range widths {
		tt := ui.NewTester(a.view, w, 600)
		tt.Frame()
		img := tt.Image()
		s := float32(img.Bounds().Dx()) / float32(w)
		bar := image.Rect(0, int(float32(600-playerBarHeight)*s), img.Bounds().Dx(), img.Bounds().Dy())
		if i == 0 {
			strip = image.NewRGBA(image.Rect(0, 0, int(float32(1180)*s), bar.Dy()*len(widths)))
			draw.Draw(strip, strip.Bounds(), image.NewUniform(color.RGBA{60, 60, 60, 255}), image.Point{}, draw.Src)
		}
		draw.Draw(strip, image.Rect(0, y, bar.Dx(), y+bar.Dy()), img, bar.Min, draw.Src)
		y += bar.Dy()
	}
	f, _ := os.Create(filepath.Join(dir, "bar-widths.png"))
	defer f.Close()
	png.Encode(f, strip)
}

// With NM_FRAMES set, saves the volume popover open, light and dark.
func TestVolumePopoverFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		tr := netease.Track{ID: 7, Name: "春日影", Artists: []netease.Artist{{Name: "MyGO!!!!!"}}, Duration: 199000}
		a.pl.Cue([]netease.Track{tr})
		a.volume = 0.63
		tt := ui.NewTester(a.view, 1000, 600)
		tt.SetDark(dark)
		tt.Frame()
		r, ok := tt.Find("音量")
		if !ok {
			t.Fatal("no volume button")
		}
		tt.Click("音量")
		tt.Advance(time.Second)
		tt.Frame()
		if !a.volumeOpen || !tt.HasText("63%") {
			t.Fatalf("popover not open: %v %q", a.volumeOpen, tt.Texts())
		}
		img := tt.Image()
		s := float32(img.Bounds().Dx()) / 1000
		cx := int((r.X + r.W/2) * s)
		crop := image.Rect(cx-int(70*s), int((r.Y-240)*s), cx+int(70*s), int((r.Y+r.H+6)*s))
		out := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
		draw.Draw(out, out.Bounds(), img, crop.Min, draw.Src)
		name := "volume-light.png"
		if dark {
			name = "volume-dark.png"
		}
		f, _ := os.Create(filepath.Join(dir, name))
		png.Encode(f, out)
		f.Close()
	}
}

// With NM_FRAMES set, saves settings and their quality menu at desktop and narrow sizes.
func TestSettingsFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	checks, downloads, checked := true, false, 0
	defer fakeUpdater(&checks, &downloads, &checked)()
	save := func(tt *ui.Tester, name string) {
		f, err := os.Create(filepath.Join(dir, "settings-"+name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	for _, scene := range []struct {
		name  string
		w, h  int
		scale float32
		dark  bool
	}{
		{"light", 1200, 800, 1.25, false},
		{"dark", 1200, 800, 1.5, true},
		{"narrow-light", 880, 580, 1.25, false},
		{"narrow-dark", 880, 580, 1.5, true},
	} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.Appearance = "light"
		a.updates = true
		a.settingsOpen = true
		tt := ui.NewTester(a.view, scene.w, scene.h)
		tt.SetScale(scene.scale)
		tt.SetDark(scene.dark)
		tt.Advance(time.Second)
		tt.Frame()
		save(tt, scene.name)
		if err := tt.Click("极高（320k）"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		save(tt, scene.name+"-quality")
		tt.Key(0, ui.KeyEscape)
		tt.Advance(400 * time.Millisecond)
		tt.Scroll(float32(scene.w/2), float32(scene.h/2), 0, 10000)
		tt.Frame()
		save(tt, scene.name+"-bottom")
	}
}

// ⌘D likes the song playing, and again unlikes it, saying so in a toast.
func TestLikeCurrent(t *testing.T) {
	likeSong = func(int64, bool) error { return nil }
	defer func() { likeSong = netease.Like }()
	a := newTestApp()
	a.pl.Cue([]netease.Track{{ID: 7, Name: "宝船"}})
	a.profile = &netease.Profile{UserID: 1}
	a.likeCurrent()
	if !a.liked[7] || a.toast != "已添加到我喜欢的音乐" {
		t.Fatalf("liked %v, toast %q", a.liked[7], a.toast)
	}
	a.likeCurrent()
	if a.liked[7] || a.toast != "已取消喜欢" {
		t.Fatalf("unliked: liked %v, toast %q", a.liked[7], a.toast)
	}
	// An episode playing: the episode, not its audio.
	likeProgram = func(int64, bool) error { return nil }
	defer func() { likeProgram = netease.LikeProgram }()
	a.pl.Cue([]netease.Track{{ID: 13, Name: "第一期", ProgramID: 3}})
	a.likeCurrent()
	if !a.likedPrograms[3] || a.liked[13] {
		t.Fatalf("episode liked %v, its audio %v", a.likedPrograms[3], a.liked[13])
	}
}

// Local and Bilibili tracks (negative IDs) ignore like actions without calling
// NetEase, hide the like heart in Now Playing, and route collect to the local picker.
func TestLocalTrackIgnoresLikeAndRoutesCollect(t *testing.T) {
	called := false
	likeSong = func(int64, bool) error {
		called = true
		return nil
	}
	defer func() { likeSong = netease.Like }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1}
	a.pl.Cue([]netease.Track{{ID: -99, Name: "本地曲目", Duration: 180000}})
	a.likeCurrent()
	if called || a.toast != "" {
		t.Fatalf("local track triggered likeSong=%v toast=%q", called, a.toast)
	}

	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("喜欢"); ok {
		t.Fatal("Now Playing showed NetEase like heart for a local track")
	}
	if err := tt.Click("添加到歌单"); err != nil {
		t.Fatalf("click local collect button in Now Playing: %v", err)
	}
	if !a.plAdding.open || a.plAdding.track.ID != -99 {
		t.Fatalf("plAdding = %+v, want open for track -99", a.plAdding)
	}
}

