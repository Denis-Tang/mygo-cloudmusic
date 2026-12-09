package trackfilter

import (
	"time"

	"netease-music-mygo/internal/netease"
)

type Filter struct {
	Store          *Store
	FetchAlbumTime func(int64) (int64, error)
	Cutoff         time.Time
	RetryDelays    []time.Duration
}

type Options struct {
	ByDate bool
}

// Apply filters a list off the main thread, keeping songs whose date is still unknown.
func (f *Filter) Apply(songs []netease.Track, options Options) []netease.Track {
	if !options.ByDate {
		return songs
	}
	f.resolveAlbumTimes(songs)
	kept := make([]netease.Track, 0, len(songs))
	for _, song := range songs {
		if filterable(song) {
			if t, known := f.Store.AlbumTime(song.Album.ID); known && t >= f.Cutoff.UnixMilli() {
				continue
			}
		}
		kept = append(kept, song)
	}
	return kept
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
