package player

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"

	"netease-music-mygo/internal/diag"
	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

type RepeatMode int

var (
	nowPlayingSet         = mygo.NowPlaying.Set
	nowPlayingSetPlayback = mygo.NowPlaying.SetPlayback
	nowPlayingClear       = mygo.NowPlaying.Clear
	nowPlayingOnCommand   = mygo.NowPlaying.OnCommand
	openTrack             = (*Player).open
	songURL               = netease.SongURL
	fetchCover            = netease.Fetch
	loadAsync             = func(fn func()) { go fn() }
	newOutput             = func(d audio.Decoder) playbackOutput { return audio.NewPlayer(d) }
)

type playbackOutput interface {
	Play()
	Pause()
	Playing() bool
	Seek(time.Duration)
	Position() time.Duration
	Duration() time.Duration
	OnEnd(func()) func()
	SetVolume(float64) *audio.Player
	Close()
}

const (
	RepeatOff RepeatMode = iota
	RepeatAll
	RepeatOne
)

// Player plays a queue of tracks. Its methods run on the main thread;
// loading happens on goroutines, whose results post brings back there.
type Player struct {
	post func(func())
	// Quality returns the stream level to load, as the settings say.
	Quality func() string
	// Normalize reports whether to even out the loudness of tracks, as
	// the settings say.
	Normalize func() bool
	// Cache keeps the songs played, if set.
	Cache *Cache
	// Changed, if set, hears that what plays, where it is or whether it
	// plays changed.
	Changed func()
	// Blocked, if set, reports whether a track is kept from playing:
	// those skip over as ones that cannot play do.
	Blocked func(netease.Track) bool
	// LocalOf, if set, answers the file of a track kept on this machine,
	// which the tracks with a negative ID are.
	LocalOf func(id int64) (Local, bool)
	// RemoteOf, if set, answers the URL of a track of another source, which
	// the tracks with an ID below localIDs are.
	RemoteOf func(id int64) (Remote, bool)

	queue   []netease.Track
	order   []int // the queue's indices in play order: shuffled or not
	at      int   // where in order the current track is, -1 for none
	shuffle bool
	repeat  RepeatMode
	volume  float64

	// A radio goes on with the tracks its feed gives, as the queue nears
	// its end, for as long as nothing else is played.
	radio    string
	feed     func(got func([]netease.Track))
	radioGen int  // counts radios, to drop what an old one gives
	feeding  bool // the feed is asked
	awaiting bool // at the queue's end, for what the feed gives

	track   *netease.Track
	out     playbackOutput
	stream  stream
	info    *netease.Stream // what the current track streams
	fade    fader
	gain    float64 // the current track's normalizing gain
	loading bool
	playing bool // what the listener wants: false while paused
	err     string
	gen     int // counts loads, to drop the results of stale ones
	cover   []byte
	cued    bool // Cue supplies metadata without starting any load.
	offEnd  func()
	endGen  int // counts playback passes, including seeks on the same output
	atEnd   bool

	lyrics       []lyrics.Line
	lyricsLoaded bool

	// pending holds a seek asked for while the track loads.
	pending time.Duration
	// A slice of a longer stream or file plays from start to end, and what
	// follows begins there. Both are zero for a whole track.
	start time.Duration
	end   time.Duration
	// A seek playing fades out, then lands, then fades in: meanwhile the
	// position is where it goes.
	seeking bool
	seekTo  time.Duration
	seekGen int
}

func New(post func(func())) *Player {
	p := &Player{post: post, at: -1, volume: 0.8, gain: 1}
	// Music, mixed far enough ahead to play on while macOS keeps the app
	// waiting, as it does while its appearance changes.
	audio.SetLatency(audio.LatencyPlayback)
	// The media keys, and the controls of Control Center.
	nowPlayingOnCommand(func(cmd mygo.MediaCommand, pos time.Duration) {
		p.traceState(mediaAction(cmd))
		switch cmd {
		case mygo.MediaPlay, mygo.MediaPause:
			if (cmd == mygo.MediaPlay) != p.playing {
				p.TogglePlay()
			}
		case mygo.MediaNext:
			p.Next()
		case mygo.MediaPrevious:
			p.Prev()
		case mygo.MediaSeek:
			p.Seek(pos)
		}
	})
	return p
}

// A Remote is a track of another source, played from its URL: its cover,
// and its lyrics as LRC.
type Remote struct {
	URL     string
	Headers map[string]string
	Cover   string
	Lyrics  string
	// Start and End cut a slice out of the stream: it plays from Start, and
	// what follows begins at End.
	Start time.Duration
	End   time.Duration
	// Resolve, if set, finds the URL and lyrics when the track is loaded.
	// It runs on the goroutine loading, not on the main thread, as it asks
	// the source's server.
	Resolve func() (Remote, error)
}

// resolved returns r with what its Resolve finds, if it has one.
func resolved(r Remote) (Remote, error) {
	if r.Resolve == nil {
		return r, nil
	}
	got, err := r.Resolve()
	if err != nil {
		return r, err
	}
	if got.Cover == "" {
		got.Cover = r.Cover
	}
	return got, nil
}

// A Local is a track kept on this machine: its file, and the cover and
// lyrics beside it, if any.
type Local struct {
	File  string
	Cover string
	LRC   string
	// Start and End cut a slice out of the file, as a video's track is: it
	// plays from Start, and what follows begins at End.
	Start time.Duration
	End   time.Duration
}

// sync shows the system, and Changed, where playback is.
func (p *Player) sync() {
	if p.Changed != nil {
		defer p.Changed()
	}
	if p.track == nil {
		nowPlayingClear()
		return
	}
	nowPlayingSetPlayback(p.playbackState(), p.Position())
}

func (p *Player) playbackState() mygo.PlaybackState {
	if p.playing {
		return mygo.PlaybackPlaying
	}
	return mygo.PlaybackPaused
}

// announce shows the system the track, and its cover once loaded.
func (p *Player) announce(t *netease.Track, artwork []byte) {
	nowPlayingSet(mygo.NowPlayingInfo{
		Title:    t.Name,
		Artist:   t.ArtistNames(),
		Album:    t.Album.Name,
		Artwork:  artwork,
		Duration: p.Duration(),
		Position: p.Position(),
		State:    p.playbackState(),
		Commands: mygo.MediaPlay | mygo.MediaPause | mygo.MediaNext | mygo.MediaPrevious | mygo.MediaSeek,
	})
}

func (p *Player) ended() {
	p.traceState("end")
	p.atEnd = true
	if !p.playing {
		p.sync()
		return
	}
	if p.repeat == RepeatOne {
		p.seekOutput(p.start)
		p.out.Play()
		p.sync()
		return
	}
	if p.at+1 >= len(p.order) && p.feed != nil {
		p.awaitFeed()
		return
	}
	if p.at+1 >= len(p.order) && p.repeat == RepeatOff {
		p.playing = false
		p.sync()
		return
	}
	p.Next()
}

// PlayQueue replaces the queue with tracks and plays the one at start.
func (p *Player) PlayQueue(tracks []netease.Track, start int) {
	if len(tracks) == 0 {
		return
	}
	p.endRadio()
	p.playQueue(tracks, start, false)
}

func (p *Player) playQueue(tracks []netease.Track, start int, skip bool) {
	start = min(max(start, 0), len(tracks)-1)
	p.queue = append([]netease.Track(nil), tracks...)
	p.order = make([]int, len(p.queue))
	for i := range p.order {
		p.order[i] = i
	}
	if p.shuffle {
		p.shuffleOrder(start)
		start = 0
	}
	p.loadSkipping(start, 0, true, 0, skip)
}

// PlayRadio plays tracks in their order, then goes on with those feed
// gives as the queue nears its end, until something else is played. The
// radio's name says which it is. feed calls got on the main thread.
func (p *Player) PlayRadio(name string, tracks []netease.Track, feed func(got func([]netease.Track))) {
	if len(tracks) == 0 {
		return
	}
	shuffle := p.shuffle
	p.shuffle = false
	p.endRadio()
	p.radio, p.feed = name, feed
	p.playQueue(tracks, 0, true)
	p.shuffle = shuffle
}

// RadioFrom makes the track playing the first of a radio's queue, which
// goes on with tracks, then with those feed gives: without starting it
// over.
func (p *Player) RadioFrom(name string, tracks []netease.Track, feed func(got func([]netease.Track))) {
	if p.track == nil {
		return
	}
	p.queue, p.order, p.at = []netease.Track{*p.track}, []int{0}, 0
	p.appendTracks(tracks)
	p.AttachRadio(name, feed)
}

// AttachRadio makes the queue the radio name's, which feed goes on with,
// as after restoring a session that played it.
func (p *Player) AttachRadio(name string, feed func(got func([]netease.Track))) {
	p.endRadio()
	p.radio, p.feed = name, feed
	p.refill()
}

// EndRadio stops the radio playing: the song playing plays on, but the
// songs the radio queued after it go, and it adds no more.
func (p *Player) EndRadio() {
	if p.radio == "" && p.feed == nil {
		return
	}
	awaiting := p.awaiting
	p.endRadio()
	if p.at >= 0 && p.at+1 < len(p.order) {
		kept := make([]netease.Track, p.at+1)
		for i, k := range p.order[:p.at+1] {
			kept[i] = p.queue[k]
		}
		p.queue, p.order = kept, make([]int, len(kept))
		for i := range p.order {
			p.order[i] = i
		}
	}
	if awaiting {
		// At its end, waiting for more: nothing plays on.
		p.playing = false
		p.sync()
	}
}

func (p *Player) endRadio() {
	p.radioGen++
	p.radio, p.feed, p.feeding, p.awaiting = "", nil, false, false
}

// Radio returns the name of the radio playing, or "".
func (p *Player) Radio() string { return p.radio }

// refill asks the radio for more once the queue is near its end.
func (p *Player) refill() {
	if p.feed == nil || p.feeding || p.at < len(p.order)-2 {
		return
	}
	p.feeding = true
	gen := p.radioGen
	p.feed(func(more []netease.Track) {
		if gen != p.radioGen {
			return
		}
		p.feeding = false
		p.appendTracks(more)
		switch {
		case !p.awaiting:
		case p.at+1 < len(p.order):
			p.awaiting = false
			p.loadSkipping(p.at+1, 0, true, 0, true)
		default:
			// The radio has nothing more: it stops at its end.
			p.awaiting, p.playing = false, false
			p.err = "电台暂时没有更多歌曲"
			p.sync()
		}
	})
}

// awaitFeed waits at the end of a radio's queue for what its feed gives.
func (p *Player) awaitFeed() {
	p.awaiting, p.playing = true, false
	p.sync()
	p.refill()
}

// appendTracks adds tracks to the end of the queue, but those in it.
func (p *Player) appendTracks(tracks []netease.Track) {
	in := make(map[int64]bool, len(p.queue))
	for _, t := range p.queue {
		in[t.ID] = true
	}
	for _, t := range tracks {
		if !in[t.ID] {
			in[t.ID] = true
			p.order = append(p.order, len(p.queue))
			p.queue = append(p.queue, t)
		}
	}
}

// shuffleOrder shuffles the order, with first first.
func (p *Player) shuffleOrder(first int) {
	rand.Shuffle(len(p.order), func(i, j int) { p.order[i], p.order[j] = p.order[j], p.order[i] })
	for i, v := range p.order {
		if v == first {
			p.order[0], p.order[i] = p.order[i], p.order[0]
		}
	}
}

func (p *Player) ToggleShuffle() {
	p.shuffle = !p.shuffle
	if len(p.order) == 0 {
		return
	}
	cur := p.order[max(p.at, 0)]
	if p.shuffle {
		p.shuffleOrder(cur)
		p.at = 0
	} else {
		for i := range p.order {
			p.order[i] = i
		}
		p.at = cur
	}
}

func (p *Player) CycleRepeat() { p.repeat = (p.repeat + 1) % 3 }

// Current returns the track playing or loading, or nil.
func (p *Player) Current() *netease.Track { return p.track }

// Cover returns the selection generation and its artwork, which callers
// must treat as immutable. Cued tracks supply only their album's cover URL.
func (p *Player) Cover() (gen int, data []byte, cued bool) { return p.gen, p.cover, p.cued }

// Queue returns the tracks queued, in the order they were given.
func (p *Player) Queue() []netease.Track { return p.queue }

// Playing reports what the listener wants: false while paused.
func (p *Player) Playing() bool { return p.playing }

// Loading reports whether the current track is still loading.
func (p *Player) Loading() bool { return p.loading || p.awaiting }

// Ready reports whether the current track has loaded, to play.
func (p *Player) Ready() bool { return p.out != nil }

// Err returns why the current track did not play, or "".
func (p *Player) Err() string { return p.err }

// Stream returns what the current track streams, once loaded, or nil.
func (p *Player) Stream() *netease.Stream { return p.info }

func (p *Player) Shuffle() bool      { return p.shuffle }
func (p *Player) Repeat() RepeatMode { return p.repeat }

// Lyrics returns the current track's lyrics, and whether they have loaded.
func (p *Player) Lyrics() ([]lyrics.Line, bool) { return p.lyrics, p.lyricsLoaded }

// Downloaded returns the share of the current track downloaded so far, or
// false before it has started to.
func (p *Player) Downloaded() (float64, bool) {
	if p.stream == nil {
		return 0, false
	}
	dl, _ := p.stream.source()
	return dl.Progress(), true
}

// Audio is the current track's sound decoded apart from what plays, as
// OpenAudio opens it: interleaved stereo at its rate, read as it
// downloads.
type Audio interface {
	SampleRate() int
	Channels() int
	Read(dst []float32) (int, error)
	// SetPosition goes to a frame, of SampleRate a second.
	SetPosition(frame int64) error
	Close() error
}

// OpenAudio opens the current track's sound again, for decoding apart
// from what plays, as for transcribing an episode. It reads the same
// download, waiting for what has not come in, and fails once the track
// changes. It works on any goroutine once opened; close it when done.
func (p *Player) OpenAudio() (Audio, error) {
	if p.stream == nil || p.track == nil {
		return nil, errors.New("player: nothing loaded")
	}
	dl, _ := p.stream.source()
	return openShared(dl, p.track.Duration)
}

// PlayOrder returns the queue's indices in play order, and where the
// current track is among them, -1 for none.
func (p *Player) PlayOrder() ([]int, int) { return p.order, p.at }

func (p *Player) Next() {
	if len(p.order) == 0 {
		return
	}
	at := p.at + 1
	if at >= len(p.order) {
		if p.feed != nil {
			p.pending = p.Position() + p.start
			p.stop()
			p.awaitFeed()
			return
		}
		at = 0
	}
	p.loadSkipping(at, 0, true, 0, true)
}

// Prev plays the track before this one, however far this one has played:
// once a few seconds in, going back to its start only kept the listener
// pressing twice.
func (p *Player) Prev() {
	if len(p.order) == 0 {
		return
	}
	at := p.at - 1
	if at < 0 {
		at = len(p.order) - 1
	}
	p.load(at)
}

// Jump plays the queue's track i.
func (p *Player) Jump(i int) {
	for k, v := range p.order {
		if v == i {
			p.load(k)
			return
		}
	}
}

// TogglePlay pauses, fading out, or plays, fading in.
func (p *Player) TogglePlay() {
	defer p.traceState("toggle-result")
	if p.out == nil {
		switch {
		case p.loading:
			// It plays once loaded, or not.
			p.playing = !p.playing
			p.sync()
		case len(p.order) > 0:
			p.loadSkipping(max(p.at, 0), 0, true, p.Position(), false)
		}
		return
	}
	out := p.out
	if p.playing {
		p.playing = false
		p.fade.fade(0, fadeOut, func() {
			p.post(func() {
				if p.out == out && !p.playing {
					out.Pause()
					p.sync()
				}
			})
		})
		p.sync()
		return
	}
	p.playing = true
	if !p.seeking && !out.Playing() {
		if p.atEnd || out.Duration() > 0 && out.Position() >= out.Duration()-time.Second {
			p.seekOutput(p.start)
		}
		out.Play()
	}
	p.fade.fade(1, fadeIn, nil)
	p.sync()
}

// seekGap is how long a seek waits for what plays to fade out, which the
// audio player does over 5 ms, as it pauses: within the next buffer or
// two it sends the system.
const seekGap = 30 * time.Millisecond

// Seek moves to t. Playing, it pauses and plays again around the jump,
// which the audio player fades over a few milliseconds, rather than
// cutting from one sound to the other with a click.
func (p *Player) Seek(t time.Duration) {
	abs := max(t, 0) + p.start
	if p.end > p.start {
		abs = min(abs, p.end)
	}
	if p.out == nil {
		p.pending = abs
		p.sync()
		return
	}
	out := p.out
	// Paused, it jumps at once; but a seek on its way paused it only for
	// the jump, and this one takes its place, playing on from there.
	if !out.Playing() && !p.seeking {
		p.seekOutput(abs)
		p.sync()
		return
	}
	p.seekGen++
	gen := p.seekGen
	p.seeking, p.seekTo = true, abs
	p.unwatchEnd()
	out.Pause()
	time.AfterFunc(seekGap, func() {
		p.post(func() {
			if gen != p.seekGen || p.out != out {
				return
			}
			p.seeking = false
			p.seekOutput(abs)
			if p.playing || !p.fade.silent() {
				out.Play()
			}
			p.sync()
		})
	})
	p.sync()
}

// CheckSliceEnd is retained for callers that used to poll from their view.
// The decoder now ends at the slice boundary and OnEnd advances playback.
func (p *Player) CheckSliceEnd() {}

func (p *Player) unwatchEnd() {
	p.endGen++
	if p.offEnd != nil {
		p.offEnd()
		p.offEnd = nil
	}
}

func (p *Player) watchEnd() {
	p.unwatchEnd()
	out, gen, pass := p.out, p.gen, p.endGen
	p.offEnd = out.OnEnd(func() {
		p.post(func() {
			if gen == p.gen && p.out == out && pass == p.endGen {
				p.unwatchEnd()
				p.ended()
			}
		})
	})
}

func (p *Player) seekOutput(abs time.Duration) {
	p.atEnd = false
	p.out.Seek(abs)
	p.watchEnd()
}

func (p *Player) SetVolume(v float64) {
	p.volume = v
	p.applyGain()
}

// applyGain sets the volume of what plays: the listener's, which the ear
// hears in powers, and the track's gain, if normalizing.
func (p *Player) applyGain() {
	g := p.volume * p.volume
	if p.Normalize != nil && p.Normalize() {
		g *= p.gain
	}
	p.fade.setGain(g)
}

// normPreamp lifts normalized tracks, which NetEase brings to the quiet
// loudness of ReplayGain, nearer to how loud music plays elsewhere.
const normPreamp = 4

// normGain is the gain that brings a track as loud as others, as NetEase
// measured it, but never so loud that its peaks would clip.
func normGain(st *netease.Stream) float64 {
	if st == nil || st.Gain == 0 && st.Peak == 0 {
		return 1
	}
	g := math.Pow(10, (st.Gain+normPreamp)/20)
	if st.Peak > 0 {
		g = min(g, 1/st.Peak)
	}
	return g
}

func (p *Player) Position() time.Duration {
	var pos time.Duration
	switch {
	case p.out == nil:
		pos = p.pending
	case p.seeking:
		pos = p.seekTo
	case p.atEnd && p.Duration() > 0:
		return p.Duration()
	default:
		pos = p.out.Position()
	}
	return max(pos-p.start, 0)
}

func (p *Player) Duration() time.Duration {
	if p.end > p.start {
		return p.end - p.start
	}
	if p.track == nil {
		return 0
	}
	return p.track.Length()
}

// Levels returns the spectrum of what plays now.
func (p *Player) Levels() ([Bands]float32, bool) {
	if p.stream == nil || p.out == nil || !p.playing {
		return [Bands]float32{}, false
	}
	_, spec := p.stream.source()
	if spec == nil {
		return [Bands]float32{}, false
	}
	frame := int64((p.Position() + p.start).Seconds() * float64(p.stream.SampleRate()))
	return spec.at(frame)
}

func (p *Player) stop() {
	p.unwatchEnd()
	if out := p.out; out != nil {
		// Paused first, it fades out over a few milliseconds, rather than
		// stopping with a click.
		out.Pause()
		time.AfterFunc(100*time.Millisecond, out.Close)
	}
	p.out, p.stream, p.info = nil, nil, nil
	p.seeking = false
	p.atEnd = false
	p.fade.attach(nil, 1)
}

// load selects the track at order[at], keeping it selected if loading fails.
func (p *Player) load(at int) {
	p.loadSkipping(at, 0, true, 0, false)
}

// loadSkipping loads the track at order[at], to play or not, from from,
// optionally skipping unavailable streams: skipped of them so far.
func (p *Player) loadSkipping(at, skipped int, play bool, from time.Duration, skip bool) {
	t := p.queue[p.order[at]]
	blocked := p.Blocked != nil && p.Blocked(t)
	if blocked && skip && skipped+1 < len(p.order) {
		p.loadSkipping((at+1)%len(p.order), skipped+1, play, 0, skip)
		return
	}
	traceLoad(p.gen+1, "event=load from=%s same_track=%t play=%t start_ms=%d previous_playing=%t previous_ready=%t skipped=%d",
		loadOrigin(), p.track != nil && p.track.ID == t.ID, play, from.Milliseconds(), p.playing, p.out != nil, skipped)
	p.stop()
	p.gen++
	gen := p.gen
	loc, onDisk := Local{}, false
	if p.LocalOf != nil {
		loc, onDisk = p.LocalOf(t.ID)
	}
	rem, remote := Remote{}, false
	if !onDisk && p.RemoteOf != nil {
		rem, remote = p.RemoteOf(t.ID)
	}
	p.start, p.end = 0, 0
	if onDisk {
		p.start, p.end = loc.Start, loc.End
	}
	if remote {
		p.start, p.end = rem.Start, rem.End
		if rem.Resolve != nil {
			// Share a single resolution between player-lyrics and player-open.
			orig := rem.Resolve
			var once sync.Once
			var resolvedRem Remote
			var resolveErr error
			rem.Resolve = func() (Remote, error) {
				once.Do(func() { resolvedRem, resolveErr = orig() })
				return resolvedRem, resolveErr
			}
		}
	}
	p.pending = p.start + max(from, 0)
	if p.end > p.start {
		p.pending = min(p.pending, p.end)
	}
	p.at, p.track = at, &t
	p.loading, p.playing, p.err = true, play, ""
	p.awaiting = false
	p.lyrics, p.lyricsLoaded = nil, false
	p.cover, p.cued = nil, false
	p.announce(&t, nil)
	if p.Changed != nil {
		p.Changed()
	}
	fail := func(err error, cause string, skipTrack bool) {
		p.loading = false
		advance := skip && skipTrack && skipped+1 < len(p.order)
		diag.Errorf("playback pid=%d gen=%d id=%d event=failed cause=%s skip=%t", os.Getpid(), gen, t.ID, cause, advance)
		p.err = playbackMessage(err)
		if advance {
			p.loadSkipping((p.at+1)%len(p.order), skipped+1, p.playing, 0, skip)
			return
		}
		p.playing = false
		p.sync()
	}
	switch {
	case blocked:
		fail(errors.New("这首歌已被过滤"), "filtered", false)
		return
	case t.ID < 0 && !onDisk && !remote:
		// A track of another source whose information is gone, as one of
		// Bilibili's is after a restart: it says so rather than asking
		// NetEase for an ID it never had.
		err := errors.New("这首歌的信息已过期，请重新搜索")
		fail(err, "missing-source", true)
		return
	}
	p.refill()

	if onDisk && loc.Cover != "" || remote && rem.Cover != "" || t.Album.PicURL != "" {
		loadAsync(func() {
			defer diag.Recover("player-cover")
			var cover []byte
			var err error
			switch {
			case onDisk && loc.Cover != "":
				cover, err = os.ReadFile(loc.Cover)
			case remote && rem.Cover != "":
				cover, err = fetchCover(rem.Cover)
			default:
				if path, ok := local.CoverPath(t.Album.PicURL); ok {
					cover, err = os.ReadFile(path)
				} else {
					cover, err = fetchCover(netease.Sized(t.Album.PicURL, 600))
				}
			}
			if err == nil && len(cover) > 0 {
				p.post(func() {
					if gen != p.gen {
						return
					}
					p.cover = cover
					p.announce(&t, cover)
					if p.Changed != nil {
						p.Changed()
					}
				})
			}
		})
	}

	loadAsync(func() {
		defer diag.Recover("player-lyrics")
		var lines []lyrics.Line
		if onDisk {
			if loc.LRC != "" {
				if b, err := os.ReadFile(loc.LRC); err == nil {
					lines = lyrics.Build(strings.TrimPrefix(string(b), "\ufeff"), "", "")
				}
			}
		} else if remote {
			if got, err := resolved(rem); err == nil {
				lines = lyrics.Build(got.Lyrics, "", "")
			}
		} else if lrc, trans, yrc, err := netease.Lyrics(t.ID); err == nil {
			lines = lyrics.Build(lrc, trans, yrc)
		}
		p.post(func() {
			if gen == p.gen {
				p.lyrics = lines
				p.lyricsLoaded = true
			}
		})
	})
	level := "exhigh"
	if p.Quality != nil {
		level = p.Quality()
	}
	loadAsync(func() {
		defer diag.Recover("player-open")
		info, s, err := openTrack(p, gen, t, level, loc, onDisk, rem, remote)
		p.post(func() {
			if gen != p.gen {
				traceLoad(gen, "event=discard current_gen=%d", p.gen)
				if s != nil {
					s.Close()
				}
				return
			}
			if err != nil {
				// Automatic advance skips unavailable songs, never network or decoder errors.
				fail(err, failureKind(err), errors.Is(err, netease.ErrUnavailable))
				return
			}
			p.loading = false
			p.stream, p.info = s, info
			p.gain = normGain(info)
			p.out = newOutput(resample(limitSlice(s, p.start, p.end)))
			// From its middle, as a session picked up again, it fades in.
			level := 1.0
			if p.pending > 0 {
				level = 0
			}
			p.fade.attach(p.out, level)
			p.applyGain()
			if p.pending > 0 {
				p.out.Seek(p.pending)
				p.pending = 0
			}
			p.watchEnd()
			if p.playing {
				p.out.Play()
				p.fade.fade(1, fadeIn, nil)
			}
			p.traceState("ready")
			p.sync()
		})
	})
}

func playbackMessage(err error) string {
	var dns *net.DNSError
	var network net.Error
	var request *url.Error
	switch {
	case errors.As(err, &network) && network.Timeout():
		return "播放请求超时，请检查网络后重试"
	case errors.As(err, &dns):
		return "无法解析播放服务器地址，请检查网络"
	case errors.As(err, &request):
		return "无法连接播放服务器，请检查网络后重试"
	default:
		return err.Error()
	}
}

// open opens track t's audio at level: kept in the cache, or else
// streamed into it, and kept once it has all come in. A track on this
// machine is played from its file, which the cache leaves alone.
func (p *Player) open(gen int, t netease.Track, level string, loc Local, onDisk bool, rem Remote, remote bool) (*netease.Stream, stream, error) {
	if remote {
		traceLoad(gen, "event=open source=remote")
		got, err := resolved(rem)
		if err != nil {
			return nil, nil, err
		}
		dl := startDownloadWith(got.URL, 0, nil, nil, got.Headers)
		st := &netease.Stream{Level: level, Type: remoteType(got.URL)}
		s, err := openStream(dl, t.Duration)
		if err != nil {
			dl.mu.Lock()
			downloadErr := dl.err
			dl.mu.Unlock()
			dl.Close()
			if downloadErr != nil {
				return nil, nil, downloadErr
			}
			return nil, nil, fmt.Errorf("音频解码失败：%w", err)
		}
		return st, s, nil
	}
	if onDisk {
		traceLoad(gen, "event=open source=local")
		f, err := os.Open(loc.File)
		if err != nil {
			return nil, nil, err
		}
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			f.Close()
			return nil, nil, fmt.Errorf("音频文件不可读：%s", loc.File)
		}
		st := &netease.Stream{Size: info.Size(), Type: strings.TrimPrefix(strings.ToLower(filepath.Ext(loc.File)), "."), Level: "lossless"}
		s, err := openStream(opened(f, info.Size()), t.Duration)
		if err != nil {
			f.Close()
			return nil, nil, fmt.Errorf("音频解码失败：%w", err)
		}
		return st, s, nil
	}
	dl, info, ok := p.Cache.lookup(t.ID, level)
	var firstErr error
	for {
		traceLoad(gen, "event=open source=netease requested=%q cache_hit=%t fallback=%t", traceLevel(level), ok, firstErr != nil)
		if !ok {
			var err error
			info, err = songURL(t.ID, level)
			if err != nil {
				if firstErr != nil && errors.Is(err, netease.ErrUnavailable) {
					return nil, nil, firstErr // A failed fallback must not skip the song.
				}
				return nil, nil, err
			}
			dl = p.Cache.download(t.ID, info)
		}
		traceLoad(gen, "event=stream served=%q format=%q", traceLevel(info.Level), info.Type)
		s, err := openStream(dl, t.Duration)
		if err == nil {
			traceLoad(gen, "event=decoded decoder=%T", s)
			return info, s, nil
		}
		dl.mu.Lock()
		downloadErr := dl.err
		dl.mu.Unlock()
		dl.Close()
		if downloadErr != nil {
			traceLoad(gen, "event=download-failed cause=%s", failureKind(downloadErr))
			return nil, nil, downloadErr
		}
		traceLoad(gen, "event=decode-failed cause=%s", failureKind(err))
		err = fmt.Errorf("音频解码失败：%w", err)
		if firstErr != nil || (info.Type != "mp4" && info.Type != "m4a") || info.Level == "standard" {
			return nil, nil, err
		}
		// MP4 can carry codecs other than AAC. Try one lower MP3 tier,
		// without picking up the same higher-quality cache entry again.
		firstErr = err
		if netease.Lossless(info.Level) && netease.Lossless(level) {
			level = "exhigh"
		} else {
			level = "standard"
		}
		dl, info, ok = p.Cache.lookupLevels(t.ID, []string{level})
	}
}

// remoteType names the format a URL serves, by its end.
func remoteType(u string) string {
	switch {
	case strings.Contains(u, ".m4s"):
		return "m4a"
	case strings.HasSuffix(u, ".flac"):
		return "flac"
	case strings.HasSuffix(u, ".mp3"):
		return "mp3"
	}
	return ""
}

// Session is where playback was left, to pick up again.
type Session struct {
	Queue    []netease.Track `json:"queue"`
	Order    []int           `json:"order"`
	At       int             `json:"at"`
	Shuffle  bool            `json:"shuffle"`
	Repeat   RepeatMode      `json:"repeat"`
	Position int64           `json:"position"` // milliseconds
	Radio    string          `json:"radio,omitempty"`
}

// Session returns where playback is, or false with nothing queued.
func (p *Player) Session() (Session, bool) {
	if p.track == nil || p.at < 0 {
		return Session{}, false
	}
	return Session{
		Queue:    p.queue,
		Order:    p.order,
		At:       p.at,
		Shuffle:  p.shuffle,
		Repeat:   p.repeat,
		Position: p.Position().Milliseconds(),
		Radio:    p.radio,
	}, true
}

// Restore picks up a session where it was left, paused, and loads its
// track to play at once when asked.
func (p *Player) Restore(s Session) {
	n := len(s.Queue)
	if n == 0 || len(s.Order) != n || s.At < 0 || s.At >= n {
		return
	}
	seen := make([]bool, n)
	for _, i := range s.Order {
		if i < 0 || i >= n || seen[i] {
			return
		}
		seen[i] = true
	}
	p.queue, p.order = s.Queue, s.Order
	p.shuffle, p.repeat = s.Shuffle, s.Repeat%3
	p.loadSkipping(s.At, 0, false, time.Duration(s.Position)*time.Millisecond, false)
}
