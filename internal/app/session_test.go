package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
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

// Restoring the saved session waits until both the local library and startup
// account check have finished so fast local scans cannot restore before login.
func TestRestoreSessionWaitsForAccountAndLibrary(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.json")
	oldPath := sessionPath
	sessionPath = func() (string, error) { return path, nil }
	defer func() { sessionPath = oldPath }()

	saved := player.Session{
		Queue: []netease.Track{{ID: 99, Name: "恢复歌曲", Duration: 180000}},
		Order: []int{0},
		At:    0,
		Radio: fmRadio(netease.FMDefault),
	}
	b, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "session.json" {
		t.Fatalf("writeFileAtomic left unexpected files in %s: %v (err=%v)", dir, entries, err)
	}

	a := newTestApp()
	// Local library finishing before startup account check must not restore yet.
	a.libReady = true
	a.restoreSession()
	if a.restored || a.pl.Current() != nil {
		t.Fatalf("restored prematurely before accountReady: restored=%v cur=%v", a.restored, a.pl.Current())
	}

	// Once startup account check settles, restoreSession restores queue and radio.
	a.accountReady = true
	a.restoreSession()
	if !a.restored || a.pl.Current() == nil || a.pl.Current().ID != 99 {
		t.Fatalf("did not restore after both ready: restored=%v cur=%v", a.restored, a.pl.Current())
	}
	if a.pl.Radio() != fmRadio(netease.FMDefault) {
		t.Fatalf("restored radio = %q, want %q", a.pl.Radio(), fmRadio(netease.FMDefault))
	}

	// Quitting prevents keepSession from scheduling further background timers.
	var due []func()
	oldAfter := sessionAfter
	sessionAfter = func(_ time.Duration, fn func()) { due = append(due, fn) }
	defer func() { sessionAfter = oldAfter }()
	a.quitting = true
	a.keepSession()
	if len(due) != 0 {
		t.Fatalf("keepSession scheduled %d timers after quitting", len(due))
	}
}
