package trackfilter

import (
	"errors"
	"slices"
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

// Cached AI verdicts filter new or undated songs without lookups and keep older songs by the same artist.
func TestApplyCachedAIAndBlocklist(t *testing.T) {
	era := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	f := Filter{
		Store: NewStore(""),
		AIEra: era,
		Now:   func() time.Time { return era.AddDate(2, 0, 0) },
		FetchAlbumTime: func(id int64) (int64, error) {
			t.Errorf("unexpected album lookup %d", id)
			return 0, nil
		},
		FetchArtist: func(id int64) (*netease.ArtistSnapshot, error) {
			t.Errorf("unexpected artist lookup %d", id)
			return nil, nil
		},
	}
	f.Store.SetAlbumTime(1, era.UnixMilli())
	f.Store.SetAlbumTime(2, era.Add(-time.Millisecond).UnixMilli())
	f.Store.SetVerdict(10, Verdict{AI: true, CheckedAt: f.Now().Unix()})
	f.Store.SetVerdict(30, Verdict{AI: true, CheckedAt: f.Now().Add(-verdictTTL).Unix()})
	songs := []netease.Track{
		{ID: 1, Album: netease.Album{ID: 1}, Artists: []netease.Artist{{ID: 10}}},
		{ID: 2, Album: netease.Album{ID: 2}, Artists: []netease.Artist{{ID: 10}}},
		{ID: 3, Album: netease.Album{ID: 3}, Artists: []netease.Artist{{ID: 10}}},
		{ID: 4, Artists: []netease.Artist{{ID: 20}}},
		{ID: 5, Artists: []netease.Artist{{ID: 30}}},
		{ID: 6, ProgramID: 1, Artists: []netease.Artist{{ID: 20}, {ID: 10}}},
		{ID: -7, Artists: []netease.Artist{{ID: 20}, {ID: 10}}},
	}
	kept := f.Apply(songs, Options{ByAI: true, Blocked: func(id int64) bool { return id == 20 }})
	want := []netease.Track{songs[1], songs[4], songs[5], songs[6]}
	if !slices.EqualFunc(kept, want, sameTrack) {
		t.Fatalf("kept %v, want %v", kept, want)
	}
	if f.IsAI(songs[1]) || !f.IsAI(songs[2]) || f.IsAI(songs[4]) {
		t.Fatal("playback and list filtering should agree on older, undated, and expired verdicts")
	}
}

// Resolving AI looks up unknown dates first, retries artist failures, and flags the mill while keeping the signed artist.
func TestResolveAI(t *testing.T) {
	dir := t.TempDir()
	era := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	now := era.AddDate(2, 0, 0)
	millCalls := 0
	f := Filter{
		Store:       NewStore(dir),
		AIEra:       era,
		Now:         func() time.Time { return now },
		RetryDelays: []time.Duration{0},
		FetchAlbumTime: func(id int64) (int64, error) {
			switch id {
			case 1:
				return era.Add(-time.Millisecond).UnixMilli(), nil
			case 2:
				return era.UnixMilli(), nil
			case 3:
				return 0, nil
			}
			t.Errorf("unexpected album lookup %d", id)
			return 0, nil
		},
		FetchArtist: func(id int64) (*netease.ArtistSnapshot, error) {
			if id == 2 {
				millCalls++
				if millCalls == 1 {
					return nil, errors.New("try again")
				}
			} else if id != 3 {
				t.Errorf("unexpected artist lookup %d", id)
			}
			albums := make([]netease.AlbumRelease, 12)
			for i := range albums {
				albums[i] = netease.AlbumRelease{Size: 1, PublishTime: now.AddDate(0, 0, -i).UnixMilli()}
				if id == 3 {
					albums[i].Company = "Signed Label"
				}
			}
			return &netease.ArtistSnapshot{Albums: albums}, nil
		},
	}
	songs := []netease.Track{
		{ID: 1, Album: netease.Album{ID: 1}, Artists: []netease.Artist{{ID: 1}}},
		{ID: 2, Album: netease.Album{ID: 2}, Artists: []netease.Artist{{ID: 2}}},
		{ID: 3, Album: netease.Album{ID: 3}, Artists: []netease.Artist{{ID: 3}}},
	}
	if newly := f.ResolveAI(songs); !slices.Equal(newly, []int64{2}) || millCalls != 2 {
		t.Fatalf("new AI artists %v, mill calls %d", newly, millCalls)
	}
	f.Store = NewStore(dir)
	if human, ok := f.Store.Verdict(3, now); !ok || human.AI || f.IsAI(songs[0]) || !f.IsAI(songs[1]) {
		t.Fatalf("signed verdict %+v, cached %v, older song AI %v, mill AI %v", human, ok, f.IsAI(songs[0]), f.IsAI(songs[1]))
	}
}
