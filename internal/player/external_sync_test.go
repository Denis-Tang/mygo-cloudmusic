package player

import (
	"errors"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"

	"netease-music-mygo/internal/netease"
)

type syncStream struct {
	stream
	pos, furthest int64
	closed        bool
}

func (*syncStream) SampleRate() int { return playbackRate }
func (*syncStream) Channels() int   { return 2 }
func (*syncStream) Len() int64      { return 60 * playbackRate }
func (s *syncStream) Close() error  { s.closed = true; return nil }
func (s *syncStream) SetPosition(pos int64) error {
	s.pos = pos
	return nil
}
func (s *syncStream) Read(dst []float32) (int, error) {
	s.pos += int64(len(dst) / s.Channels())
	s.furthest = max(s.furthest, s.pos)
	return len(dst), nil
}

type syncOutput struct {
	d       audio.Decoder
	pos     time.Duration
	playing bool
	end     func()
}

func (o *syncOutput) Play()                   { o.playing = true }
func (o *syncOutput) Pause()                  { o.playing = false }
func (o *syncOutput) Playing() bool           { return o.playing }
func (o *syncOutput) Position() time.Duration { return o.pos }
func (o *syncOutput) Duration() time.Duration {
	return time.Duration(o.d.Len()) * time.Second / playbackRate
}
func (*syncOutput) SetVolume(float64) *audio.Player { return nil }
func (*syncOutput) Close()                          {}
func (o *syncOutput) Seek(pos time.Duration) {
	o.pos = pos
	_ = o.d.SetPosition(int64(pos) * playbackRate / int64(time.Second))
}
func (o *syncOutput) OnEnd(fn func()) func() {
	o.end = fn
	return func() { o.end = nil }
}
func (o *syncOutput) finish() {
	o.playing = false
	o.end()
}

type syncGate struct {
	p            *Player
	work, posted []func()
	commands     func(mygo.MediaCommand, time.Duration)
	system       mygo.NowPlayingInfo
	updates      []mygo.NowPlayingInfo
	changed      int
}

func newSyncGate(t *testing.T) *syncGate {
	t.Helper()
	g := &syncGate{}
	t.Cleanup(FixturePlayback(
		func(info mygo.NowPlayingInfo) {
			g.system = info
			g.updates = append(g.updates, g.system)
		},
		func(state mygo.PlaybackState, pos time.Duration) {
			g.system.State, g.system.Position = state, pos
			g.updates = append(g.updates, g.system)
		},
		func(fn func(mygo.MediaCommand, time.Duration)) func() {
			g.commands = fn
			return func() {}
		},
		func(fn func()) { g.work = append(g.work, fn) },
		func(d audio.Decoder) FixtureOutput { return &syncOutput{d: d} },
	))
	open, fetch := openTrack, fetchCover
	t.Cleanup(func() { openTrack, fetchCover = open, fetch })
	g.p = New(func(fn func()) { g.posted = append(g.posted, fn) })
	g.p.LocalOf = func(int64) (Local, bool) { return Local{}, true }
	g.p.Changed = func() { g.changed++ }
	t.Cleanup(g.p.stop)
	return g
}

func (g *syncGate) takeWork() []func() {
	work := g.work
	g.work = nil
	return work
}

func (g *syncGate) drain() {
	for len(g.posted) > 0 {
		fn := g.posted[0]
		g.posted = g.posted[1:]
		fn()
	}
}

func (g *syncGate) run(fn func()) {
	fn()
	g.drain()
}

func (g *syncGate) want(t *testing.T, title string, state mygo.PlaybackState, duration, pos time.Duration) {
	t.Helper()
	got := g.system
	if got.Title != title || got.Artist != "歌手" || got.State != state || got.Duration != duration || got.Position != pos {
		t.Fatalf("SMTC submission = %+v, want %q / 歌手 / %v / %s at %s", got, title, state, duration, pos)
	}
}

func syncTrack(id int64, title, cover string) netease.Track {
	return netease.Track{ID: id, Name: title, Duration: 60000,
		Artists: []netease.Artist{{Name: "歌手"}}, Album: netease.Album{PicURL: cover}}
}

// Selection, loading controls, skips, failures, and radio transitions publish fresh SMTC anchors immediately.
func TestSMTCPlaybackTransitions(t *testing.T) {
	g := newSyncGate(t)
	p := g.p
	p.LocalOf = func(id int64) (Local, bool) {
		if id == 1 {
			return Local{Start: 10 * time.Second, End: 30 * time.Second}, true
		}
		return Local{}, id != -3
	}
	p.Blocked = func(tr netease.Track) bool { return tr.ID == 2 }
	openTrack = func(_ *Player, _ int, tr netease.Track, _ string, _ Local, _ bool, _ Remote, _ bool) (*netease.Stream, stream, error) {
		switch tr.ID {
		case 4:
			return nil, nil, netease.ErrUnavailable
		case 5:
			return nil, nil, errors.New("invalid audio")
		case 6:
			return nil, nil, &net.DNSError{IsTimeout: true}
		}
		return nil, &syncStream{}, nil
	}
	tracks := []netease.Track{
		syncTrack(1, "切片", ""), syncTrack(2, "过滤", ""), syncTrack(-3, "过期", ""),
		syncTrack(4, "不可用", ""), syncTrack(5, "解码失败", ""), syncTrack(6, "超时", ""),
	}
	p.PlayQueue(tracks, 0)
	first := g.takeWork()
	const playing, paused = mygo.PlaybackPlaying, mygo.PlaybackPaused
	g.want(t, "切片", playing, 20*time.Second, 0)
	if g.changed != 1 || !p.Loading() {
		t.Fatalf("before open: Changed=%d, loading=%v", g.changed, p.Loading())
	}
	g.commands(mygo.MediaPause, 0)
	g.want(t, "切片", paused, 20*time.Second, 0)
	g.commands(mygo.MediaSeek, 4*time.Second)
	g.want(t, "切片", paused, 20*time.Second, 4*time.Second)
	g.commands(mygo.MediaPlay, 0)
	g.want(t, "切片", playing, 20*time.Second, 4*time.Second)
	g.run(first[1])
	g.want(t, "切片", playing, 20*time.Second, 4*time.Second)
	if p.Loading() || !p.out.Playing() || p.out.Position() != 14*time.Second || g.changed != 5 {
		t.Fatalf("after open: loading=%v, playing=%v, position=%s, Changed=%d", p.Loading(), p.out.Playing(), p.out.Position(), g.changed)
	}

	before := len(g.updates)
	g.commands(mygo.MediaNext, 0)
	g.want(t, "不可用", playing, time.Minute, 0)
	if got := g.updates[before:]; len(got) != 2 || got[0].Title != "过期" {
		t.Fatalf("advance across filtered and expired tracks = %+v", got)
	}
	g.run(g.takeWork()[1])
	g.want(t, "解码失败", playing, time.Minute, 0)
	g.run(g.takeWork()[1])
	g.want(t, "解码失败", paused, time.Minute, 0)
	if p.Err() != "invalid audio" || p.Loading() {
		t.Fatalf("decoder failure: error=%q loading=%v", p.Err(), p.Loading())
	}
	p.Next()
	g.run(g.takeWork()[1])
	g.want(t, "超时", paused, time.Minute, 0)
	if p.Err() == "" || p.Loading() {
		t.Fatalf("network failure: error=%q loading=%v", p.Err(), p.Loading())
	}
	p.Jump(1)
	g.want(t, "过滤", paused, time.Minute, 0)

	var feed func([]netease.Track)
	p.PlayRadio("radio", []netease.Track{syncTrack(7, "电台", "")}, func(got func([]netease.Track)) { feed = got })
	g.run(g.takeWork()[1])
	p.out.(*syncOutput).finish()
	g.drain()
	g.want(t, "电台", paused, time.Minute, time.Minute)
	if !p.Loading() {
		t.Fatal("radio did not enter its waiting state")
	}
	feed([]netease.Track{syncTrack(8, "补歌", "")})
	g.want(t, "补歌", playing, time.Minute, 0)
	g.run(g.takeWork()[1])
	p.EndRadio()
	p.out.(*syncOutput).finish()
	g.drain()
	g.want(t, "补歌", paused, time.Minute, time.Minute)
}

// A late open or cover only belongs to its original selection, even when the same track is selected again.
func TestPlaybackDropsReorderedLoads(t *testing.T) {
	for _, tc := range []struct {
		name string
		last int
	}{{"A-B-C", 2}, {"A-B-A", 0}} {
		t.Run(tc.name, func(t *testing.T) {
			last := tc.last
			g := newSyncGate(t)
			var opened []*syncStream
			openTrack = func(_ *Player, _ int, _ netease.Track, _ string, _ Local, _ bool, _ Remote, _ bool) (*netease.Stream, stream, error) {
				s := &syncStream{}
				opened = append(opened, s)
				return nil, s, nil
			}
			covers := 0
			fetchCover = func(string) ([]byte, error) {
				covers++
				return []byte{byte(covers)}, nil
			}
			tracks := []netease.Track{syncTrack(1, "A", "a"), syncTrack(2, "B", "b"), syncTrack(3, "C", "c")}
			g.p.PlayQueue(tracks, 2)
			g.run(g.takeWork()[2])
			oldEnd := g.p.out.(*syncOutput).end
			g.p.Jump(0)
			a := g.takeWork()
			g.p.Jump(1)
			b := g.takeWork()
			g.p.Jump(last)
			c := g.takeWork()
			gen, cover, _ := g.p.Cover()
			if len(cover) != 0 || len(g.system.Artwork) != 0 {
				t.Fatalf("new selection retained artwork: %v / %v", cover, g.system.Artwork)
			}
			g.run(c[2])
			g.run(c[0])
			current, submissions, changes := g.p.out, len(g.updates), g.changed
			g.run(b[2])
			g.run(a[2])
			g.run(b[0])
			g.run(a[0])
			g.run(oldEnd)
			gotGen, cover, _ := g.p.Cover()
			if !opened[2].closed || !opened[3].closed || opened[1].closed || g.p.out != current ||
				g.p.Current().Name != tracks[last].Name || len(g.updates) != submissions ||
				g.changed != changes || gotGen != gen || string(cover) != "\x01" || string(g.system.Artwork) != "\x01" {
				t.Fatalf("stale results changed playback: track=%v cover=%v SMTC=%+v", g.p.Current(), cover, g.system)
			}
		})
	}
}

// A reused local slice falls back to its album artwork, and missing artwork never reuses the previous cover.
func TestPlayerCoverSources(t *testing.T) {
	g := newSyncGate(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "cover %.png")
	if err := os.WriteFile(file, []byte("on disk"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.ToSlash(file)
	if filepath.VolumeName(file) != "" {
		path = "/" + path
	}
	standardFileURL := (&url.URL{Scheme: "file", Path: path}).String()
	openTrack = func(_ *Player, _ int, _ netease.Track, _ string, _ Local, _ bool, _ Remote, _ bool) (*netease.Stream, stream, error) {
		return nil, &syncStream{}, nil
	}
	var urls []string
	fetchCover = func(url string) ([]byte, error) {
		urls = append(urls, url)
		if url == "missing" {
			return []byte("partial response"), errors.New("no cover")
		}
		return []byte(url), nil
	}
	g.p.LocalOf = func(id int64) (Local, bool) {
		switch id {
		case 1:
			return Local{Cover: file}, true
		case 2:
			return Local{}, true
		case 3:
			return Local{Start: time.Second, End: 5 * time.Second}, true
		}
		return Local{}, false
	}
	g.p.RemoteOf = func(int64) (Remote, bool) { return Remote{Cover: "remote"}, true }
	tracks := []netease.Track{
		syncTrack(1, "本地封面优先", "ignored"),
		syncTrack(2, "本地 URL", standardFileURL),
		syncTrack(3, "复用整段", "album"),
		syncTrack(4, "远程封面优先", "ignored"),
	}
	for i, want := range []string{"on disk", "on disk", "album", "remote"} {
		g.p.PlayQueue(tracks, i)
		g.run(g.takeWork()[0])
		_, cover, _ := g.p.Cover()
		if string(cover) != want || string(g.system.Artwork) != want {
			t.Fatalf("track %d artwork: player=%q SMTC=%q, want %q", i, cover, g.system.Artwork, want)
		}
	}
	g.p.LocalOf = func(int64) (Local, bool) { return Local{}, true }
	g.p.PlayQueue([]netease.Track{syncTrack(5, "失败", "missing"), syncTrack(6, "无封面", "")}, 0)
	g.run(g.takeWork()[0])
	if _, cover, _ := g.p.Cover(); cover != nil || g.system.Artwork != nil {
		t.Fatal("failed cover left artwork on the selection")
	}
	g.p.Next()
	if work := g.takeWork(); len(work) != 2 || g.system.Artwork != nil {
		t.Fatalf("selection without a cover scheduled %d jobs or retained artwork", len(work))
	}
	if len(urls) != 3 || urls[0] != "album" || urls[1] != "remote" || urls[2] != "missing" {
		t.Fatalf("remote requests = %v", urls)
	}
}

// Decoding to a segment's EOF advances once, and RepeatOne seeks to its absolute start and publishes zero.
func TestSegmentEOFWithoutFrames(t *testing.T) {
	for _, repeat := range []bool{false, true} {
		name := "advance"
		if repeat {
			name = "repeat"
		}
		t.Run(name, func(t *testing.T) {
			g := newSyncGate(t)
			const start = 2 * time.Second
			const end = start + 5*time.Millisecond
			s := &syncStream{}
			openTrack = func(_ *Player, _ int, _ netease.Track, _ string, _ Local, _ bool, _ Remote, _ bool) (*netease.Stream, stream, error) {
				return nil, s, nil
			}
			g.p.LocalOf = func(id int64) (Local, bool) {
				if id == 1 {
					return Local{Start: start, End: end}, true
				}
				return Local{}, true
			}
			g.p.PlayQueue([]netease.Track{syncTrack(1, "切片", ""), syncTrack(2, "下一首", "")}, 0)
			if repeat {
				g.p.repeat = RepeatOne
			}
			g.run(g.takeWork()[1])
			out := g.p.out.(*syncOutput)
			readEnd := func() {
				t.Helper()
				lastFrame := int64(end) * playbackRate / int64(time.Second)
				samples, err := out.d.Read(make([]float32, 4096))
				if samples != 480 || err != io.EOF || s.furthest != lastFrame || out.d.Len() != lastFrame {
					t.Fatalf("slice read: %d samples, %v, source frame %d, Len %d", samples, err, s.furthest, out.d.Len())
				}
				if n, err := out.d.Read(make([]float32, 32)); n != 0 || err != io.EOF {
					t.Fatalf("past slice end: %d, %v", n, err)
				}
				endCallback := out.end
				out.finish()
				endCallback()
				g.drain()
			}
			before := g.changed
			readEnd()
			if g.changed != before+1 {
				t.Fatalf("EOF was consumed %d times", g.changed-before)
			}
			if !repeat {
				g.want(t, "下一首", mygo.PlaybackPlaying, time.Minute, 0)
				return
			}
			g.want(t, "切片", mygo.PlaybackPlaying, end-start, 0)
			if !out.Playing() || out.Position() != start || s.pos != 2*playbackRate {
				t.Fatalf("loop reset: playing=%v position=%s source=%d", out.Playing(), out.Position(), s.pos)
			}
			readEnd()
			g.want(t, "切片", mygo.PlaybackPlaying, end-start, 0)
		})
	}
}
