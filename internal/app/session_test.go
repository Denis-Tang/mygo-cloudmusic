package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"

	"netease-music-mygo/internal/netease"
)

// A fast library scan used to restore before the account was ready, and a late restore could replace a new selection.
func TestRestoreWaitsForStartup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	if err := os.WriteFile(path, []byte(`{"queue":[{"id":7}],"order":[0],"at":0}`), 0600); err != nil {
		t.Fatal(err)
	}
	old := sessionPath
	defer func() { sessionPath = old }()
	sessionPath = func() (string, error) { return path, nil }
	for _, first := range []string{"library", "account", "selection"} {
		a := newTestApp()
		loads := 0
		a.pl.Blocked = func(netease.Track) bool { loads++; return true } // Stop before network I/O.
		a.libReady, a.accountReady = first != "account", first == "account"
		a.restoreSession()
		if a.pl.Current() != nil || loads != 0 {
			t.Fatalf("%s first: restored too soon", first)
		}
		if first == "selection" {
			a.pl.Cue([]netease.Track{{ID: 9}})
		}
		a.libReady, a.accountReady = true, true
		a.restoreSession()
		a.restoreSession()
		want, count := int64(7), 1
		if first == "selection" {
			want, count = 9, 0
		}
		if tr := a.pl.Current(); tr == nil || tr.ID != want || loads != count {
			t.Fatalf("%s first: track=%v, loads=%d", first, tr, loads)
		}
	}
}

// The session is kept a while after playback changes and every while as
// it plays, and paused nothing more is due. It was kept by a ticker that
// woke the app, and redrew its window, every half minute even at rest.
func TestSessionRestsWhilePaused(t *testing.T) {
	var due []func()
	defer func(after func(time.Duration, func())) { sessionAfter = after }(sessionAfter)
	sessionAfter = func(_ time.Duration, fn func()) { due = append(due, fn) }

	a := newTestApp()
	a.pl.Changed = a.keepSession
	a.pl.Cue([]netease.Track{{ID: 7, Name: "宝船", Duration: 200000}})
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	defer out.Close()

	a.pl.TogglePlay()
	a.pl.TogglePlay()
	if len(due) != 1 {
		t.Fatalf("%d saves due after pausing and playing", len(due))
	}
	due[0]()
	if len(due) != 2 {
		t.Fatalf("playing, %d saves due after one, want another", len(due)-1)
	}

	a.pl.TogglePlay()
	due[1]()
	if len(due) != 2 {
		t.Errorf("paused, %d more saves due", len(due)-2)
	}
}
