package trackfilter

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Save preserves existing cache entries when the first operation writes, and replaces both files on a second save.
func TestStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "album_times.json"), []byte(`{"1":1700000000000}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ai_artists.json"), []byte(`{"1":{"ai":true,"reason":"mill","checkedAt":1700000000}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewStore(dir)
	now := time.Unix(1700000000, 0)
	for _, id := range []int64{2, 3} {
		s.SetAlbumTime(id, now.UnixMilli()+id)
		s.SetVerdict(id, Verdict{Reason: "signed", CheckedAt: now.Unix()})
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
	}
	s = NewStore(dir)
	for _, id := range []int64{1, 2, 3} {
		want := now.UnixMilli()
		if id > 1 {
			want += id
		}
		if got, ok := s.AlbumTime(id); !ok || got != want {
			t.Errorf("album %d: got %d, %v, want %d", id, got, ok, want)
		}
		reason := "signed"
		if id == 1 {
			reason = "mill"
		}
		wantVerdict := Verdict{AI: id == 1, Reason: reason, CheckedAt: now.Unix()}
		if got, ok := s.Verdict(id, now.Add(verdictTTL-time.Second)); !ok || got != wantVerdict {
			t.Errorf("artist %d: got %+v, %v, want %+v", id, got, ok, wantVerdict)
		}
		if _, ok := s.Verdict(id, now.Add(verdictTTL)); ok {
			t.Errorf("artist %d: kept a verdict at the TTL", id)
		}
	}
}

// A cache containing null can still learn and save a date on its first write.
func TestStoreCanReplaceNull(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "album_times.json"), []byte("null"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewStore(dir)
	s.SetAlbumTime(1, 42)
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if got, ok := NewStore(dir).AlbumTime(1); !ok || got != 42 {
		t.Errorf("album time = %d, %v, want 42", got, ok)
	}
}

// Pre-1970 album release dates have negative Unix millisecond timestamps and
// must round-trip through the cache instead of being discarded as unknown.
func TestStoreKeepsPre1970AlbumTime(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)
	classic := time.Date(1961, 6, 25, 0, 0, 0, 0, time.UTC).UnixMilli()
	if classic >= 0 {
		t.Fatalf("expected negative timestamp, got %d", classic)
	}
	s.SetAlbumTime(77, classic)
	if got, ok := s.AlbumTime(77); !ok || got != classic {
		t.Fatalf("in-memory AlbumTime = (%d, %v), want (%d, true)", got, ok, classic)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if got, ok := NewStore(dir).AlbumTime(77); !ok || got != classic {
		t.Fatalf("reloaded AlbumTime = (%d, %v), want (%d, true)", got, ok, classic)
	}
}
