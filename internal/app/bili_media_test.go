package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"netease-music-mygo/internal/bilibili"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// A stretch is cut out of the video's sound by FFmpeg, with the seconds
// the tracklist gives and the song's name in its tags.
func TestCutBiliSliceAsksFFmpegForTheStretch(t *testing.T) {
	dir := t.TempDir()
	oldDir, oldRun := biliSlicesDir, runFFmpeg
	biliSlicesDir = func() (string, error) { return dir, nil }
	var args []string
	runFFmpeg = func(ctx context.Context, ffmpeg string, got []string) error {
		args = got
		return os.WriteFile(got[len(got)-1], []byte("slice"), 0o600)
	}
	t.Cleanup(func() { biliSlicesDir, runFFmpeg = oldDir, oldRun })

	it := biliItem{
		Track: netease.Track{
			Name: "歌二", Duration: 120000,
			Artists: []netease.Artist{{Name: "UP主"}},
			Album:   netease.Album{Name: "合集"},
		},
		Start: 60000,
		End:   180000,
	}
	path, err := cutBiliSlice(context.Background(), "ffmpeg", "src.m4a", it)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "歌二.m4a")
	if path != want {
		t.Fatalf("path %q, want %q", path, want)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{"-ss 60.000", "-to 180.000", "-c copy", "title=歌二"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("ffmpeg args %q, want %q", joined, want)
		}
	}
	gotPath, err := cutBiliSlice(context.Background(), "ffmpeg", "src.m4a", it)
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != filepath.Join(dir, "歌二 (2).m4a") {
		t.Fatalf("second cut names %q, want another file", gotPath)
	}
}

// The sound of a video comes down once, and the file is kept for every
// stretch of it.
func TestBiliAudioFileKeepsTheSoundOnce(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Write([]byte("sound"))
	}))
	defer srv.Close()
	old := biliPlayURL
	biliPlayURL = func(context.Context, bilibili.Video) (bilibili.Audio, error) {
		return bilibili.Audio{URL: srv.URL, Headers: map[string]string{"Referer": "https://www.bilibili.com/"}}, nil
	}
	t.Cleanup(func() { biliPlayURL = old })

	dir := t.TempDir()
	v := bilibili.Video{Bvid: "BV1xx411c7mD", Aid: 42}
	path, err := biliAudioFile(context.Background(), dir, v)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "sound" {
		t.Fatalf("file %q: %v", b, err)
	}
	again, err := biliAudioFile(context.Background(), dir, v)
	if err != nil || again != path || requests != 1 {
		t.Fatalf("again %q (%v), requests %d, want the kept file", again, err, requests)
	}
	// Invalid Bvid with path traversal is rejected.
	if _, err := biliAudioFile(context.Background(), dir, bilibili.Video{Bvid: "../evil"}); err == nil {
		t.Fatal("path traversal Bvid was not rejected")
	}
}

// A cut file takes the row's place, clears Video so restart does not overwrite
// it with the remote video, and plays as music of this machine.
func TestKeepBiliSliceFileReplacesTheStretch(t *testing.T) {
	playlistFile(t)
	a := newTestApp()
	a.settings = defaultSettings()
	dir := t.TempDir()
	oldDir := biliSlicesDir
	biliSlicesDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { biliSlicesDir = oldDir })

	v := bilibili.Video{Bvid: "BV1xx411c7mD", Aid: 42, Title: "合集", Duration: 10 * time.Minute}
	pl := a.makeBiliPlaylist(v, []biliCand{
		{Raw: "歌一", StartMs: 0},
		{Raw: "歌二", StartMs: 60000},
	}, false)
	pl.Collected = true
	a.biliPlaylists = []biliPlaylist{pl}

	path := filepath.Join(dir, "歌一.m4a")
	if err := os.WriteFile(path, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.keepBiliSliceFile(pl.ID, "歌一", path)
	got := a.biliPlaylists[0].Items[0]
	if got.Start != 0 || got.End != 0 || got.Video != nil || got.Track.Name != "歌一" {
		t.Fatalf("row %+v, want it replaced by local file with Video cleared", got)
	}
	if _, ok := a.biliLocals[got.Track.ID]; !ok {
		t.Fatal("the cut file is not ready to play")
	}
	// Reloading playlists from disk keeps the cut file instead of reverting to the full video.
	b := newTestApp()
	b.loadBiliPlaylists()
	if len(b.biliPlaylists) != 1 || b.biliPlaylists[0].Items[0].Track.ID != got.Track.ID {
		t.Fatalf("reloaded item = %+v, want cut local track ID %d preserved", b.biliPlaylists[0].Items[0], got.Track.ID)
	}
	// The row of the other stretch is left as it was.
	if a.biliPlaylists[0].Items[1].End == 0 {
		t.Fatal("another stretch was replaced")
	}
}

// Adding a Bilibili track to a local playlist keeps its Video metadata so it
// stays playable after restart, and clearCache evicts cached whole-video paths.
func TestAddToBiliPlaylistPersistsVideoAndClearCacheEvicts(t *testing.T) {
	playlistFile(t)
	audioDir := t.TempDir()
	oldAudioDir := biliAudioDir
	biliAudioDir = func() (string, error) { return audioDir, nil }
	t.Cleanup(func() { biliAudioDir = oldAudioDir })

	a := newTestApp()
	a.settings = defaultSettings()
	v := bilibili.Video{Bvid: "BV1add123456", Aid: 99, Title: "电台", Up: "UP", Duration: 3 * time.Minute}
	tr := a.biliTrack(v)
	a.biliPlaylists = []biliPlaylist{{ID: 1, Name: "本机歌单", Collected: true}}
	a.addToBiliPlaylist(1, tr)
	if len(a.biliPlaylists[0].Items) != 1 || a.biliPlaylists[0].Items[0].Video == nil {
		t.Fatalf("added item lost Video metadata: %+v", a.biliPlaylists[0].Items)
	}

	// Reload on a fresh app: the added Bilibili track is re-registered as playable.
	b := newTestApp()
	b.loadBiliPlaylists()
	if _, ok := b.biliRemotes[tr.ID]; !ok {
		t.Fatal("added Bilibili track lost its remote resolver after reload")
	}

	// clearCache evicts biliLocals inside biliAudioDir while preserving cut slices elsewhere.
	keepPath := filepath.Join(t.TempDir(), "cut.m4a")
	a.biliLocals = map[int64]player.Local{
		-1: {File: filepath.Join(audioDir, "BV1add123456.m4a")},
		-2: {File: keepPath},
	}
	a.clearCache()
	if _, exists := a.biliLocals[-1]; exists {
		t.Fatal("clearCache did not evict cached video audio from biliLocals")
	}
	if _, exists := a.biliLocals[-2]; !exists {
		t.Fatal("clearCache evicted a cut slice outside biliAudioDir")
	}
}

