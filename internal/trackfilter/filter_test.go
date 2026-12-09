package trackfilter

import (
	"errors"
	"slices"
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

// Apply retries failed dates, keeps missing dates, and skips looking up episodes and local songs.
func TestApplyRetriesAlbumTimes(t *testing.T) {
	dir := t.TempDir()
	cutoff := time.Date(2026, 2, 27, 0, 0, 0, 0, time.UTC)
	var retries, missing int
	f := &Filter{
		Store:       NewStore(dir),
		Cutoff:      cutoff,
		RetryDelays: []time.Duration{0, 0},
		FetchAlbumTime: func(id int64) (int64, error) {
			switch id {
			case 1:
				retries++
				if retries == 1 {
					return 0, errors.New("try again")
				}
				return cutoff.UnixMilli(), nil
			case 2:
				missing++
				return 0, nil
			default:
				t.Errorf("unexpected album lookup %d", id)
				return 0, nil
			}
		},
	}
	songs := []netease.Track{
		{ID: 1, Album: netease.Album{ID: 1}},
		{ID: 2, Album: netease.Album{ID: 2}},
		{ID: 3, ProgramID: 4, Album: netease.Album{ID: 3}},
		{ID: -4, Album: netease.Album{ID: 4}},
	}
	kept := f.Apply(songs, Options{ByDate: true})
	if !slices.EqualFunc(kept, songs[1:], sameTrack) || retries != 2 || missing != 1 {
		t.Fatalf("kept %v, transient calls %d, missing calls %d", kept, retries, missing)
	}
	reopened := NewStore(dir)
	if got, ok := reopened.AlbumTime(1); !ok || got != cutoff.UnixMilli() {
		t.Fatalf("learned date was not saved: %d, %v", got, ok)
	}
	if _, ok := reopened.AlbumTime(2); ok {
		t.Fatal("a missing album date was cached")
	}
}

// Apply leaves album lookup disabled when the date filter is off.
func TestApplyWithoutDateLookups(t *testing.T) {
	f := &Filter{
		Store: NewStore(""),
		FetchAlbumTime: func(id int64) (int64, error) {
			t.Errorf("unexpected album lookup %d", id)
			return 0, nil
		},
	}
	songs := []netease.Track{{ID: 1, Album: netease.Album{ID: 41}}}
	if kept := f.Apply(songs, Options{}); !slices.EqualFunc(kept, songs, sameTrack) {
		t.Fatalf("kept %v, want %v", kept, songs)
	}
}

func sameTrack(a, b netease.Track) bool { return a.ID == b.ID }
