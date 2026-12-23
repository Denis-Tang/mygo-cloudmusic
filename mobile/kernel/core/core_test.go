package core

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

// The login is sealed on disk, comes back with its key, and neither another
// key nor a file cut short brings it back or crashes.
func TestLoginIsSealed(t *testing.T) {
	dir := t.TempDir()
	key := bytes.Repeat([]byte{7}, 32)
	if err := mygo.Setup(dir, key); err != nil {
		t.Fatal(err)
	}
	if err := mygo.Secrets.Set("s", []byte("MUSIC_U=abc")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "secret-s")
	raw, err := os.ReadFile(path)
	if err != nil || bytes.Contains(raw, []byte("MUSIC_U")) {
		t.Fatalf("plain text on disk (%v)", err)
	}
	if b, err := mygo.Secrets.Get("s"); err != nil || string(b) != "MUSIC_U=abc" {
		t.Fatalf("got %q, %v", b, err)
	}
	if err := mygo.Setup(dir, bytes.Repeat([]byte{8}, 32)); err != nil {
		t.Fatal(err)
	}
	if _, err := mygo.Secrets.Get("s"); err == nil {
		t.Fatal("opened with another key")
	}
	if err := mygo.Setup(dir, key); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{0, 5, len(raw) - 1} {
		if err := os.WriteFile(path, raw[:n], 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := mygo.Secrets.Get("s"); err == nil {
			t.Fatalf("opened a file cut to %d bytes", n)
		}
	}
	// Signing out leaves nothing kept.
	if err := mygo.Secrets.Clear(); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "secret-*")); len(left) != 0 {
		t.Fatalf("still kept: %v", left)
	}
	// A damaged login starts the app signed out.
	if err := os.WriteFile(filepath.Join(dir, "secret-netease-session"), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if in, err := Setup(dir, dir, key); in || err != nil {
		t.Fatalf("signed in %v, %v", in, err)
	}
}

// Bad calls and panics come back as errors, as a panic would end the app.
func TestCallSurvives(t *testing.T) {
	methods["boom"] = func(request) (any, error) { panic("boom") }
	defer delete(methods, "boom")
	for _, c := range [][2]string{{"nope", "{}"}, {"stream", "{"}, {"boom", "{}"}} {
		var r reply
		if err := json.Unmarshal(Call(c[0], []byte(c[1])), &r); err != nil || r.Error == "" {
			t.Errorf("%s: %+v, %v", c[0], r, err)
		}
	}
}
