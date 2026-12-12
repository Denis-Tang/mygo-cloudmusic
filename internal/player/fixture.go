package player

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// These set a player up as it would be after loading, without loading
// anything, for the tests of the views that show it.

// FixtureOutput is the audio boundary used by cross-package playback tests.
type FixtureOutput = playbackOutput

// FixturePlayback replaces the system and audio boundaries for cross-package
// tests. The caller drains scheduled work before restoring the originals.
func FixturePlayback(set func(mygo.NowPlayingInfo), playback func(mygo.PlaybackState, time.Duration),
	command func(func(mygo.MediaCommand, time.Duration)) func(), schedule func(func()),
	output func(audio.Decoder) FixtureOutput) func() {
	oldSet, oldPlayback, oldClear, oldCommand := nowPlayingSet, nowPlayingSetPlayback, nowPlayingClear, nowPlayingOnCommand
	oldSchedule, oldOutput := loadAsync, newOutput
	nowPlayingSet, nowPlayingSetPlayback, nowPlayingClear, nowPlayingOnCommand = set, playback, func() {}, command
	loadAsync, newOutput = schedule, output
	return func() {
		nowPlayingSet, nowPlayingSetPlayback, nowPlayingClear, nowPlayingOnCommand = oldSet, oldPlayback, oldClear, oldCommand
		loadAsync, newOutput = oldSchedule, oldOutput
	}
}

// Cue makes tracks the queue, in order, with the first current.
func (p *Player) Cue(tracks []netease.Track) {
	p.stop()
	p.gen++
	p.start, p.end, p.pending = 0, 0, 0
	p.track, p.cover, p.cued = nil, nil, true
	p.loading, p.playing, p.awaiting, p.err = false, false, false, ""
	p.queue = tracks
	p.order = make([]int, len(tracks))
	for i := range p.order {
		p.order[i] = i
	}
	p.at = -1
	if len(tracks) != 0 {
		p.at = 0
		p.track = &p.queue[0]
		p.announce(p.track, nil)
		if p.Changed != nil {
			p.Changed()
		}
	} else {
		p.sync()
	}
}

// SetLyrics gives the current track lines, as loaded.
func (p *Player) SetLyrics(lines []lyrics.Line) {
	p.lyrics, p.lyricsLoaded = lines, true
}

// Hold makes the player play at pos with nothing to play: its position
// stays there.
func (p *Player) Hold(pos time.Duration) {
	p.pending = pos
	p.playing = true
}

// Attach makes out the current track's audio, playing.
func (p *Player) Attach(out *audio.Player) {
	p.out = out
	p.playing = true
}

// SetStream makes st what the current track streams.
func (p *Player) SetStream(st *netease.Stream) { p.info = st }
