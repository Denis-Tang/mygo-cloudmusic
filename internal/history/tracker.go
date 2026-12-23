package history

import (
	"time"
)

const (
	// MinListenDuration is the standard effective playback threshold for a song.
	MinListenDuration = 30 * time.Second
	// MinShortListenDuration is the floor for short tracks (< 60s), which count
	// once at least half of their length has played.
	MinShortListenDuration = 10 * time.Second
	// MaxTickGap bounds a single elapsed step so OS sleep/hibernate pauses
	// never inflate listening duration.
	MaxTickGap = 5 * time.Second
)

// Snapshot describes the player's instantaneous state observed by the tracker.
type Snapshot struct {
	HasTrack   bool
	Playing    bool
	Position   time.Duration
	Duration   time.Duration
	Source     string
	TrackKey   string
	TrackID    int64
	ProgramID  int64
	Name       string
	Artists    []string
	ArtistIDs  []int64
	Album      string
	AlbumID    int64
	Cover      string
	Mode       string
}

type activePass struct {
	snap       Snapshot
	startedAt  time.Time
	hasPlayed  bool
	listened   time.Duration
	maxPos     time.Duration
	lastPos    time.Duration
	lastTickAt time.Time
	wasPlaying bool
}

// Tracker turns player state transitions and periodic heartbeats into
// qualified listening events, filtering out pauses, seeks, quick skips, and
// OS sleep jumps.
type Tracker struct {
	store   *Store
	enabled bool
	now     func() time.Time
	onWrite func(Event)
	cur     *activePass
}

// NewTracker creates a playback tracker writing qualified events to store.
func NewTracker(store *Store, enabled bool) *Tracker {
	return &Tracker{
		store:   store,
		enabled: enabled,
		now:     time.Now,
	}
}

// SetNow overrides the clock used by the tracker (for deterministic tests).
func (t *Tracker) SetNow(fn func() time.Time) {
	if fn == nil {
		t.now = time.Now
		return
	}
	t.now = fn
}

// SetOnWrite registers an optional callback invoked after an event is persisted.
func (t *Tracker) SetOnWrite(fn func(Event)) {
	t.onWrite = fn
}

// SetEnabled toggles local history recording. Disabling drops any in-progress
// pass without writing to disk.
func (t *Tracker) SetEnabled(enabled bool) {
	t.enabled = enabled
	if !enabled {
		t.cur = nil
	}
}

// Reset drops any in-progress listening pass without writing it to disk.
func (t *Tracker) Reset() {
	t.cur = nil
}

// Enabled reports whether local history recording is currently enabled.
func (t *Tracker) Enabled() bool { return t.enabled }

// Update advances the tracker with the player's current snapshot.
func (t *Tracker) Update(snap Snapshot) {
	if !t.enabled {
		return
	}
	now := t.now()
	if !snap.HasTrack || snap.TrackKey == "" {
		if t.cur != nil {
			t.accumulate(now, t.cur.lastPos, false)
		}
		t.flushCurrent()
		return
	}

	if t.cur == nil {
		t.startPass(snap, now)
		return
	}

	// Track switched: finalize the previous pass and begin a new one.
	if t.cur.snap.TrackKey != snap.TrackKey {
		t.accumulate(now, t.cur.lastPos, false)
		t.flushCurrent()
		t.startPass(snap, now)
		return
	}

	// Keep metadata fresh (e.g. duration or cover resolved after initial cue).
	if snap.Duration > 0 {
		t.cur.snap.Duration = snap.Duration
	}
	if snap.Cover != "" && t.cur.snap.Cover == "" {
		t.cur.snap.Cover = snap.Cover
	}
	if snap.Mode != "" {
		t.cur.snap.Mode = snap.Mode
	}

	// Detect single-track repeat or explicit replay from the start after a
	// qualified listen (including short tracks and post-pause/post-end replays).
	thr := thresholdFor(t.cur.snap.Duration)
	rewindFrom := min(20*time.Second, thr)
	startWin := 5 * time.Second
	if d := t.cur.snap.Duration; d > 0 && d/4 < startWin {
		startWin = max(time.Second, d/4)
	}
	if snap.Playing &&
		t.cur.lastPos >= rewindFrom &&
		snap.Position <= startWin &&
		t.cur.listened+t.pendingDelta(now) >= thr {
		t.accumulate(now, t.cur.lastPos, false)
		t.flushCurrent()
		t.startPass(snap, now)
		return
	}

	t.accumulate(now, snap.Position, snap.Playing)

	// Flush right away when a track naturally reaches its end and stops so a
	// later replay of the same track starts a fresh listen.
	if !snap.Playing && t.cur != nil && t.cur.snap.Duration > 0 &&
		snap.Position >= t.cur.snap.Duration && t.qualified(t.cur) {
		t.flushCurrent()
	}
}

// Flush finalizes the active listening pass if it met the effective threshold.
func (t *Tracker) Flush() {
	if !t.enabled || t.cur == nil {
		return
	}
	now := t.now()
	t.accumulate(now, t.cur.lastPos, false)
	t.flushCurrent()
}

func (t *Tracker) startPass(snap Snapshot, now time.Time) {
	artists := append([]string(nil), snap.Artists...)
	artistIDs := append([]int64(nil), snap.ArtistIDs...)
	snap.Artists = artists
	snap.ArtistIDs = artistIDs
	t.cur = &activePass{
		snap:       snap,
		startedAt:  now,
		hasPlayed:  snap.Playing,
		maxPos:     snap.Position,
		lastPos:    snap.Position,
		lastTickAt: now,
		wasPlaying: snap.Playing,
	}
}

func (t *Tracker) pendingDelta(now time.Time) time.Duration {
	p := t.cur
	if p == nil || !p.wasPlaying {
		return 0
	}
	d := now.Sub(p.lastTickAt)
	if d <= 0 || d > MaxTickGap {
		return 0
	}
	return d
}

func (t *Tracker) accumulate(now time.Time, pos time.Duration, playing bool) {
	p := t.cur
	if p == nil {
		return
	}
	if d := t.pendingDelta(now); d > 0 {
		p.listened += d
	}
	if !p.hasPlayed && playing {
		// A track cued in paused state (e.g. restored at startup) gets its
		// start timestamp when playback actually begins.
		p.startedAt = now
		p.hasPlayed = true
	}
	if pos > p.maxPos {
		p.maxPos = pos
	}
	p.lastPos = pos
	p.lastTickAt = now
	p.wasPlaying = playing
}

func thresholdFor(dur time.Duration) time.Duration {
	threshold := MinListenDuration
	if dur > 0 && dur < 2*MinListenDuration {
		half := dur / 2
		if half < MinShortListenDuration {
			half = MinShortListenDuration
		}
		if half < threshold {
			threshold = half
		}
	}
	return threshold
}

func (t *Tracker) qualified(p *activePass) bool {
	if p == nil || p.listened <= 0 {
		return false
	}
	return p.listened >= thresholdFor(p.snap.Duration)
}

func (t *Tracker) flushCurrent() {
	p := t.cur
	t.cur = nil
	if p == nil || !t.qualified(p) {
		return
	}
	completed := false
	if p.snap.Duration > 0 {
		// Completed when the listener actively listened to most of the track
		// and playback reached near its end.
		nearEnd := p.maxPos >= time.Duration(float64(p.snap.Duration)*0.85)
		enoughListened := p.listened >= time.Duration(float64(p.snap.Duration)*0.65)
		completed = nearEnd && enoughListened
	}
	ev := Event{
		V:          SchemaVersion,
		StartedAt:  p.startedAt.UnixMilli(),
		ListenedMs: p.listened.Milliseconds(),
		TrackDurMs: p.snap.Duration.Milliseconds(),
		Completed:  completed,
		Source:     p.snap.Source,
		TrackKey:   p.snap.TrackKey,
		TrackID:    p.snap.TrackID,
		ProgramID:  p.snap.ProgramID,
		Name:       p.snap.Name,
		Artists:    p.snap.Artists,
		ArtistIDs:  p.snap.ArtistIDs,
		Album:      p.snap.Album,
		AlbumID:    p.snap.AlbumID,
		Cover:      p.snap.Cover,
		Mode:       p.snap.Mode,
	}
	if t.store != nil {
		if err := t.store.Append(ev); err != nil {
			return
		}
	}
	if t.onWrite != nil {
		t.onWrite(ev)
	}
}
