package player

import (
	"bytes"
	"errors"
	"log"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/netease"
)

// Repeated system pause/play commands after a long pause reuse the output; only Next reloads a one-song queue.
func TestPausedMediaCommands(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newSyncGate(t)
		p := g.p
		p.PlayQueue([]netease.Track{syncTrack(7, "test", "")}, 0)
		openTrack = func(_ *Player, _ int, _ netease.Track, _ string, _ Local, _ bool, _ Remote, _ bool) (*netease.Stream, stream, error) {
			return nil, &syncStream{}, nil
		}
		g.run(g.takeWork()[1])
		out := p.out.(*syncOutput)
		out.pos = 12 * time.Second
		g.commands(mygo.MediaPause, 0)
		time.Sleep(30 * time.Hour) // Virtual time, including the pause fade.
		synctest.Wait()
		g.drain()
		if p.Playing() || out.Playing() || p.Position() != out.pos {
			t.Fatal("pause did not hold")
		}
		for range 5 {
			g.commands(mygo.MediaPause, 0)
			g.commands(mygo.MediaPlay, 0)
			g.commands(mygo.MediaPlay, 0)
			g.commands(mygo.MediaPause, 0)
			time.Sleep(time.Second)
			synctest.Wait()
			g.drain()
		}
		if p.out != out || p.Playing() || p.Position() != 12*time.Second || len(g.work) != 0 {
			t.Fatal("media toggles changed the loaded song or position")
		}
		g.commands(mygo.MediaNext, 0)
		if !p.Loading() || p.Current().ID != 7 || len(g.work) == 0 {
			t.Fatal("next did not reload the only song")
		}
	})
}

// A failed playback request must remain diagnosable without logging its signed URL or server text.
func TestPlaybackTraceRedactsRequest(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	g := newSyncGate(t)
	g.p.LocalOf = nil
	previous := songURL
	defer func() { songURL = previous }()
	songURL = func(int64, string) (*netease.Stream, error) {
		return nil, &url.Error{Op: "Get", URL: "https://example.com/private?signature=hidden", Err: errors.New("private response")}
	}
	g.p.Restore(Session{Queue: []netease.Track{{ID: 42, Name: "private title"}}, Order: []int{0}})
	g.run(g.takeWork()[1])
	got := buf.String()
	if strings.Contains(got, "private") || strings.Contains(got, "hidden") || strings.Contains(got, "example.com") {
		t.Fatal("playback trace exposed private data")
	}
	for _, field := range []string{"from=Restore", "cache_hit=false", "id=42 event=failed cause=connection"} {
		if !strings.Contains(got, field) {
			t.Errorf("missing %s in %s", field, got)
		}
	}
}
