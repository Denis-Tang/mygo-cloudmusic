// Package history records and stores playback that happens inside this
// desktop client in lightweight, year-sharded JSONL files under the user's
// local data directory. Nothing is ever uploaded.
package history

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SchemaVersion is written on every event so future clients can read older
// local logs without migration loss.
const SchemaVersion = 1

// Track source identifiers stored with each listening event.
const (
	SourceNetEase = "netease"
	SourceLocal   = "local"
	SourceBili    = "bili"
)

// Event is one qualified play recorded locally inside MyGo 云音乐.
type Event struct {
	V          int      `json:"v"`
	StartedAt  int64    `json:"ts"`                   // Unix milliseconds when this play started
	ListenedMs int64    `json:"durMs"`                // Actual active playing duration in milliseconds
	TrackDurMs int64    `json:"trackDurMs,omitempty"` // Track length in milliseconds, if known
	Completed  bool     `json:"completed,omitempty"`  // Reached near end of track
	Source     string   `json:"source"`               // netease, local, or bili
	TrackKey   string   `json:"trackKey"`             // Stable local dedup key without leaking disk paths
	TrackID    int64    `json:"trackId,omitempty"`    // NetEase song ID when Source == SourceNetEase
	ProgramID  int64    `json:"programId,omitempty"`  // NetEase podcast episode ID when applicable
	Name       string   `json:"name"`
	Artists    []string `json:"artists,omitempty"`
	ArtistIDs  []int64  `json:"artistIds,omitempty"`
	Album      string   `json:"album,omitempty"`
	AlbumID    int64    `json:"albumId,omitempty"`
	Cover      string   `json:"cover,omitempty"` // Remote HTTP(S) cover URL only; local paths are omitted
	Mode       string   `json:"mode,omitempty"`  // Playback context: fm, heart, local, bili, normal
}

// StartTime returns StartedAt as a local time.Time.
func (e Event) StartTime(loc *time.Location) time.Time {
	if loc == nil {
		loc = time.Local
	}
	return time.UnixMilli(e.StartedAt).In(loc)
}

// ArtistText returns artists joined as displayed in the UI.
func (e Event) ArtistText() string {
	return strings.Join(e.Artists, ", ")
}

// Stats summarizes local history storage on disk.
type Stats struct {
	Files     int
	Events    int
	Bytes     int64
	OldestAt  time.Time
	NewestAt  time.Time
	Available bool
}

// Store persists listening events as append-only year-sharded JSONL files
// (plays-YYYY.jsonl) in dir. An empty dir creates a no-op store for tests.
type Store struct {
	dir string
	mu  sync.RWMutex
}

// NewStore opens a local history store in dir.
func NewStore(dir string) *Store {
	return &Store{dir: dir}
}

// Dir returns the directory holding local history files.
func (s *Store) Dir() string {
	if s == nil {
		return ""
	}
	return s.dir
}

func (s *Store) yearPath(year int) string {
	return filepath.Join(s.dir, fmt.Sprintf("plays-%04d.jsonl", year))
}

// Append writes one event to the year shard matching its local start time.
func (s *Store) Append(ev Event) error {
	if s == nil || s.dir == "" {
		return nil
	}
	if ev.V == 0 {
		ev.V = SchemaVersion
	}
	if ev.StartedAt <= 0 || ev.ListenedMs <= 0 || ev.TrackKey == "" {
		return nil
	}
	// Never persist local filesystem paths in the cover field.
	if ev.Cover != "" && !strings.HasPrefix(ev.Cover, "http://") && !strings.HasPrefix(ev.Cover, "https://") {
		ev.Cover = ""
	}
	line, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	line = append(line, '\n')

	year := time.UnixMilli(ev.StartedAt).In(time.Local).Year()
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(s.yearPath(year), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(line)
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

// LoadRange returns all valid events whose StartedAt falls in [from, to).
// Corrupted lines are skipped so a partial crash write never blocks reading.
func (s *Store) LoadRange(from, to time.Time) ([]Event, error) {
	if s == nil || s.dir == "" {
		return nil, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	files, err := s.shardFiles()
	if err != nil {
		return nil, err
	}
	fromMs := from.UnixMilli()
	toMs := to.UnixMilli()
	// Include adjacent year shards to guard against timezone offset shifts
	// around Jan 1 midnight.
	minYear := from.In(time.Local).Year() - 1
	maxYear := to.In(time.Local).Year() + 1

	var out []Event
	for _, sf := range files {
		if !from.IsZero() && sf.year < minYear {
			continue
		}
		if !to.IsZero() && sf.year > maxYear {
			continue
		}
		evs, err := readShard(sf.path)
		if err != nil {
			return nil, err
		}
		for _, ev := range evs {
			if !from.IsZero() && ev.StartedAt < fromMs {
				continue
			}
			if !to.IsZero() && ev.StartedAt >= toMs {
				continue
			}
			out = append(out, ev)
		}
	}
	slices.SortFunc(out, func(a, b Event) int {
		switch {
		case a.StartedAt < b.StartedAt:
			return -1
		case a.StartedAt > b.StartedAt:
			return 1
		default:
			return 0
		}
	})
	return out, nil
}

// LoadAll returns every valid event stored locally, sorted chronologically.
func (s *Store) LoadAll() ([]Event, error) {
	return s.LoadRange(time.Time{}, time.Time{})
}

// Stats measures stored shard count, disk bytes, and event count.
func (s *Store) Stats() (Stats, error) {
	if s == nil || s.dir == "" {
		return Stats{}, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	files, err := s.shardFiles()
	if err != nil {
		return Stats{}, err
	}
	st := Stats{Available: true}
	for _, sf := range files {
		info, err := os.Stat(sf.path)
		if err != nil {
			continue
		}
		st.Files++
		st.Bytes += info.Size()
		evs, err := readShard(sf.path)
		if err != nil {
			continue
		}
		for _, ev := range evs {
			st.Events++
			t := time.UnixMilli(ev.StartedAt)
			if st.OldestAt.IsZero() || t.Before(st.OldestAt) {
				st.OldestAt = t
			}
			if st.NewestAt.IsZero() || t.After(st.NewestAt) {
				st.NewestAt = t
			}
		}
	}
	return st, nil
}

// Export writes all locally stored events into a single JSONL backup file at
// dstPath using an atomic temp-file rename.
func (s *Store) Export(dstPath string) (int, error) {
	if dstPath == "" {
		return 0, errors.New("empty export path")
	}
	evs, err := s.LoadAll()
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o700); err != nil {
		return 0, err
	}
	tmp := dstPath + ".part"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	w := bufio.NewWriter(f)
	for _, ev := range evs {
		b, err := json.Marshal(ev)
		if err != nil {
			f.Close()
			os.Remove(tmp)
			return 0, err
		}
		if _, err := w.Write(b); err != nil {
			f.Close()
			os.Remove(tmp)
			return 0, err
		}
		if err := w.WriteByte('\n'); err != nil {
			f.Close()
			os.Remove(tmp)
			return 0, err
		}
	}
	if err := w.Flush(); err != nil {
		f.Close()
		os.Remove(tmp)
		return 0, err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return 0, err
	}
	if err := os.Rename(tmp, dstPath); err != nil {
		os.Remove(tmp)
		return 0, err
	}
	return len(evs), nil
}

// Clear removes every local listening shard file from the store directory.
func (s *Store) Clear() error {
	if s == nil || s.dir == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	files, err := s.shardFiles()
	if err != nil {
		return err
	}
	var firstErr error
	for _, sf := range files {
		if err := os.Remove(sf.path); err != nil && !errors.Is(err, os.ErrNotExist) && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

type shardFile struct {
	year int
	path string
}

func (s *Store) shardFiles() ([]shardFile, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []shardFile
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, "plays-") || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		ys := strings.TrimSuffix(strings.TrimPrefix(name, "plays-"), ".jsonl")
		year, err := strconv.Atoi(ys)
		if err != nil {
			continue
		}
		out = append(out, shardFile{year: year, path: filepath.Join(s.dir, name)})
	}
	slices.SortFunc(out, func(a, b shardFile) int { return a.year - b.year })
	return out, nil
}

func readShard(path string) ([]Event, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	var out []Event
	r := bufio.NewReader(f)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			trimmed := strings.TrimSpace(string(line))
			if trimmed != "" {
				var ev Event
				if json.Unmarshal([]byte(trimmed), &ev) == nil && ev.StartedAt > 0 && ev.ListenedMs > 0 && ev.TrackKey != "" {
					out = append(out, ev)
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return out, err
		}
	}
	return out, nil
}

// LocalTrackKey builds a stable deduplication key for a local audio file
// using its normalized metadata rather than its filesystem path.
func LocalTrackKey(name, artist string, durMs int64) string {
	norm := func(s string) string {
		return strings.ToLower(strings.TrimSpace(s))
	}
	sec := durMs / 1000
	return fmt.Sprintf("local:%s|%s|%d", norm(name), norm(artist), sec)
}
