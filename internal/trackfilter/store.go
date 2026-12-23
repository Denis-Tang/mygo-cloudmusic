package trackfilter

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const verdictTTL = 14 * 24 * time.Hour

type Verdict struct {
	AI        bool   `json:"ai"`
	Reason    string `json:"reason,omitempty"`
	CheckedAt int64  `json:"checkedAt"` // Unix seconds
}

type Store struct {
	dir    string
	load   sync.Once
	mu     sync.Mutex
	write  sync.Mutex
	albums diskMap[int64]
	ai     diskMap[Verdict]
}

type diskMap[V comparable] struct {
	values  map[int64]V
	version uint64
	saved   uint64
}

func NewStore(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) loadFiles() {
	s.load.Do(func() {
		s.albums.values = readMap[int64](s.dir, "album_times.json")
		s.ai.values = readMap[Verdict](s.dir, "ai_artists.json")
	})
}

func readMap[V comparable](dir, name string) map[int64]V {
	if dir != "" {
		var values map[int64]V
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err == nil && json.Unmarshal(b, &values) == nil && values != nil {
			return values
		}
	}
	return make(map[int64]V)
}

func (s *Store) AlbumTime(id int64) (int64, bool) {
	s.loadFiles()
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.albums.values[id]
	return t, ok && t != 0
}

func (s *Store) SetAlbumTime(id, t int64) {
	if t == 0 {
		return
	}
	s.loadFiles()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.albums.set(id, t)
}

func (s *Store) Verdict(id int64, now time.Time) (Verdict, bool) {
	s.loadFiles()
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.ai.values[id]
	if !ok || !v.fresh(now) {
		return Verdict{}, false
	}
	return v, true
}

func (s *Store) SetVerdict(id int64, v Verdict) {
	s.loadFiles()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ai.set(id, v)
}

func (v Verdict) fresh(now time.Time) bool {
	return now.Unix()-v.CheckedAt < int64(verdictTTL/time.Second)
}

// Another feed may have saved a verdict while this one was looking it up.
func (s *Store) setNewVerdict(id int64, v Verdict, now time.Time) bool {
	s.loadFiles()
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.ai.values[id]; ok && old.fresh(now) {
		return false
	}
	s.ai.set(id, v)
	return true
}

func (m *diskMap[V]) set(id int64, value V) {
	if old, ok := m.values[id]; ok && old == value {
		return
	}
	m.values[id] = value
	m.version++
}

func (s *Store) Save() error {
	if s.dir == "" {
		return nil
	}
	s.loadFiles()
	s.write.Lock()
	defer s.write.Unlock()
	return errors.Join(
		saveMap(s, "album_times.json", &s.albums),
		saveMap(s, "ai_artists.json", &s.ai),
	)
}

func saveMap[V comparable](s *Store, name string, m *diskMap[V]) error {
	s.mu.Lock()
	version := m.version
	if version == m.saved {
		s.mu.Unlock()
		return nil
	}
	values := maps.Clone(m.values)
	s.mu.Unlock()

	path := filepath.Join(s.dir, name)
	b, err := json.Marshal(values)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	part := path + ".part"
	if err := os.WriteFile(part, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(part, path); err != nil {
		_ = os.Remove(part)
		return err
	}

	s.mu.Lock()
	// Writes made since the snapshot still need saving.
	m.saved = version
	s.mu.Unlock()
	return nil
}
