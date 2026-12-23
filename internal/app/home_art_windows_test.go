package app

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// A real Windows window must finish loading a large home page without a self-sustaining redraw loop.
func TestWindowsHomeArtSettles(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), "NM_TEST_HOME_COVERS="+homeCoverDir(t, 260))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("native home: %v (%v)\n%s", err, ctx.Err(), out)
	}
}

// TestMain runs this on the process main thread. No user account, updater or saved settings.
func runNativeHome(dir string) error {
	const count = 260
	mygo.App.SetName("MyGo Home Art Test")
	mygo.App.SetPath(mygo.PathUserData, dir)
	mygo.App.SetPath(mygo.PathCache, dir)
	a := homeWithCovers(dir, count)
	result := make(chan error, 1)
	mygo.App.WhenReady(func() {
		loads := 0
		a.art = newArtCache(func(fn func()) {
			// NewWindow can build the first view before it returns. Defer
			// access to a.win until the main thread has assigned it.
			mygo.RunOnMain(func() {
				fn()
				a.redraw()
				loads++
				if loads == count {
					go func() {
						result <- checkNativeHome(a, &loads, count)
						mygo.RunOnMain(mygo.App.Quit)
					}()
				}
			})
		})
		a.win = mygo.NewWindow(mygo.WindowOptions{Title: mygo.App.Name(), Width: 1200, Height: 800, Opacity: 0.01, Content: ui.View(a.view)})
		a.win.Show()
	})
	if err := mygo.App.Run(); err != nil {
		return err
	}
	select {
	case err := <-result:
		return err
	default:
		return fmt.Errorf("window closed before the home page settled")
	}
}

func checkNativeHome(a *app, loads *int, count int) error {
	for i := range 3 {
		// Retain optional review frames after the 320 ms fade. Pass/fail is
		// based on decoded cover residency, not animation phase or pixel color.
		if dir := os.Getenv("NM_FRAMES"); dir != "" {
			time.Sleep(500 * time.Millisecond)
		}
		data, err := a.win.CapturePage()
		if err != nil {
			return err
		}
		if _, err := png.Decode(bytes.NewReader(data)); err != nil {
			return err
		}
		if dir := os.Getenv("NM_FRAMES"); dir != "" {
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("native-home-%d.png", i)), data, 0600); err != nil {
				return err
			}
		}
		if err := onMain(func() error {
			if a.crashed != "" || *loads != count || len(a.art.busy) != 0 || len(a.art.art) != count {
				return fmt.Errorf("loads=%d retained=%d pending=%d crash=%q", *loads, len(a.art.art), len(a.art.busy), a.crashed)
			}
			for _, art := range a.art.art {
				if bitmap(art) == nil {
					return fmt.Errorf("cover failed to decode")
				}
			}
			a.redraw()
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}
