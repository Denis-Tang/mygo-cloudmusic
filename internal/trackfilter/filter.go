package trackfilter

import (
	"slices"
	"sync"
	"time"

	"netease-music-mygo/internal/netease"
)

type Filter struct {
	Store          *Store
	FetchAlbumTime func(int64) (int64, error)
	FetchArtist    func(int64) (*netease.ArtistSnapshot, error)
	Cutoff         time.Time
	AIEra          time.Time
	RetryDelays    []time.Duration
	Now            func() time.Time
}

type Options struct {
	ByDate  bool
	ByAI    bool
	Blocked func(artistID int64) bool
}

// Apply uses cached artist verdicts and asks only for album dates off the main thread.
func (f *Filter) Apply(songs []netease.Track, options Options) []netease.Track {
	if !options.ByDate && !options.ByAI && options.Blocked == nil {
		return songs
	}
	kept := make([]netease.Track, 0, len(songs))
	for _, song := range songs {
		if !filterable(song) || !hasBlockedArtist(song, options.Blocked) {
			kept = append(kept, song)
		}
	}
	if options.ByDate {
		f.resolveAlbumTimes(kept)
	}
	return slices.DeleteFunc(kept, func(song netease.Track) bool {
		if !filterable(song) {
			return false
		}
		if options.ByDate {
			if t, known := f.Store.AlbumTime(song.Album.ID); known && t >= f.Cutoff.UnixMilli() {
				return true
			}
		}
		return options.ByAI && f.IsAI(song)
	})
}

func hasBlockedArtist(t netease.Track, blocked func(int64) bool) bool {
	return blocked != nil && slices.ContainsFunc(t.Artists, func(ar netease.Artist) bool { return blocked(ar.ID) })
}

// IsAI checks for a fresh cached verdict on a new or undated song.
func (f *Filter) IsAI(t netease.Track) bool {
	if !f.inAIEra(t) {
		return false
	}
	now := f.now()
	for _, ar := range t.Artists {
		if v, ok := f.Store.Verdict(ar.ID, now); ok && v.AI {
			return true
		}
	}
	return false
}

func (f *Filter) inAIEra(t netease.Track) bool {
	if !filterable(t) {
		return false
	}
	date, known := f.Store.AlbumTime(t.Album.ID)
	return !known || date >= f.AIEra.UnixMilli()
}

func (f *Filter) now() time.Time {
	if f.Now != nil {
		return f.Now()
	}
	return time.Now()
}

// ResolveAI fills the artist cache for new or undated songs off the main thread.
func (f *Filter) ResolveAI(songs []netease.Track) []int64 {
	f.resolveAlbumTimes(songs)
	now := f.now()
	seen := make(map[int64]bool)
	var pending []int64
	for _, song := range songs {
		if !f.inAIEra(song) {
			continue
		}
		for _, ar := range song.Artists {
			if ar.ID <= 0 || seen[ar.ID] {
				continue
			}
			seen[ar.ID] = true
			if _, known := f.Store.Verdict(ar.ID, now); !known {
				pending = append(pending, ar.ID)
			}
		}
	}

	var mu sync.Mutex
	var newlyAI []int64
	f.fetchBatches(pending, 4, func(id int64) bool {
		if _, known := f.Store.Verdict(id, f.now()); known {
			return true
		}
		snapshot, err := f.FetchArtist(id)
		if err != nil {
			return false
		}
		ai, reason := Classify(snapshot)
		checked := f.now()
		if f.Store.setNewVerdict(id, Verdict{AI: ai, Reason: reason, CheckedAt: checked.Unix()}, checked) && ai {
			mu.Lock()
			newlyAI = append(newlyAI, id)
			mu.Unlock()
		}
		return true
	})
	_ = f.Store.Save()
	return newlyAI
}

func filterable(t netease.Track) bool {
	return t.ProgramID == 0 && t.ID >= 0
}

func (f *Filter) resolveAlbumTimes(songs []netease.Track) {
	var pending []int64
	seen := make(map[int64]bool)
	for _, song := range songs {
		id := song.Album.ID
		if !filterable(song) || id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		if _, known := f.Store.AlbumTime(id); !known {
			pending = append(pending, id)
		}
	}
	f.fetchBatches(pending, 8, func(id int64) bool {
		if _, known := f.Store.AlbumTime(id); known {
			return true
		}
		t, err := f.FetchAlbumTime(id)
		if err != nil {
			return false
		}
		f.Store.SetAlbumTime(id, t)
		return true
	})
	if len(pending) > 0 {
		_ = f.Store.Save()
	}
}

// fetchBatches retries failed requests after the other batches have had a chance.
func (f *Filter) fetchBatches(pending []int64, size int, fetch func(int64) bool) {
	for attempt := 0; len(pending) > 0; attempt++ {
		if attempt > 0 {
			if attempt > len(f.RetryDelays) {
				break
			}
			time.Sleep(f.RetryDelays[attempt-1])
		}
		var failed []int64
		for start := 0; start < len(pending); start += size {
			batch := pending[start:min(start+size, len(pending))]
			results := make(chan int64, len(batch))
			for _, id := range batch {
				go func() {
					if fetch(id) {
						results <- 0
					} else {
						results <- id
					}
				}()
			}
			for range batch {
				if id := <-results; id != 0 {
					failed = append(failed, id)
				}
			}
		}
		pending = failed
	}
}
