//go:build windows

package app

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

const winPreviewHelperEnv = "NM_TEST_WIN_PREVIEW_HELPER"

func TestMain(m *testing.M) {
	if os.Getenv(winPreviewHelperEnv) == "1" {
		os.Exit(runWindowsNativePreviewHelper())
	}
	os.Exit(m.Run())
}

// The window title pairs the playing track with the app name so Alt+Tab and
// Task View identify both the song and the player, falling back to the app
// name while idle.
func TestTaskbarTitleFormat(t *testing.T) {
	appName := mygo.App.Name()
	wantTrack := "100种表情"
	if appName != "" {
		wantTrack += " - " + appName
	}
	for _, name := range []string{"100种表情", "  100种表情  "} {
		if got := taskbarTitle(&netease.Track{Name: name}); got != wantTrack {
			t.Errorf("taskbarTitle(%q) = %q, want %q", name, got, wantTrack)
		}
	}
	for _, tr := range []*netease.Track{nil, {}, {Name: "   "}} {
		if got := taskbarTitle(tr); got != appName {
			t.Errorf("taskbarTitle(%+v) = %q, want %q", tr, got, appName)
		}
	}
}

// The real Windows main window must keep DWM's live window preview (for
// Alt+Tab, Task View and Snap Assist), expose HTMAXBUTTON on its custom
// maximize/restore buttons (for Windows 11 Snap Layouts), set the OS window
// title to "track - app", and still dispatch taskbar thumbnail toolbar clicks.
func TestWindowsNativePreviewAndSnap(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), winPreviewHelperEnv+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("native window verification failed: %v\n%s", err, out)
	}
}

func runWindowsNativePreviewHelper() int {
	origLike := likeSong
	likeCalled := make(chan int64, 4)
	likeSong = func(id int64, like bool) error {
		likeCalled <- id
		return nil
	}
	defer func() { likeSong = origLike }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "tester"}
	tracks := []netease.Track{
		{ID: 101, Name: "100种表情", Artists: []netease.Artist{{Name: "方大同"}}, Duration: 240000},
		{ID: 102, Name: "春日影", Artists: []netease.Artist{{Name: "MyGO!!!!!"}}, Duration: 199000},
	}
	a.pl.Cue(tracks)
	a.post = a.postToWindow

	errs := make(chan []string, 1)
	done := make(chan struct{})

	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:             mygo.App.Name(),
			Width:             1180,
			Height:            780,
			MinWidth:          minWindowW,
			MinHeight:         minWindowH,
			TitleBarStyle:     mygo.TitleBarHidden,
			HideWindowButtons: true,
			TitleBarHeight:    buttonsHeight,
			Vibrancy:          mygo.VibrancySidebar,
			BackgroundColor:   "light-dark(#ffffff, #141416)",
			Content:           ui.View(a.view),
		})
		a.taskbar.init(a.win.NativeHandle(), a)
		a.win.Show()

		go func() {
			defer close(done)
			var failures []string
			fail := func(format string, args ...any) {
				failures = append(failures, fmt.Sprintf(format, args...))
			}

			var hwnd uintptr
			runOnMainSync(func() {
				hwnd = a.win.NativeHandle()
				if hwnd != 0 {
					root, _, _ := procGetAncestor.Call(hwnd, 2) // GA_ROOT
					if root != 0 {
						hwnd = root
					}
				}
			})
			if hwnd == 0 {
				fail("native main window handle is 0")
				errs <- failures
				mygo.RunOnMain(func() { a.taskbar.close(); mygo.App.Quit() })
				return
			}

			// 1. DWM live preview check: DwmSetIconicThumbnail must fail
			// (E_INVALIDARG) when DWMWA_FORCE_ICONIC_REPRESENTATION /
			// DWMWA_HAS_ICONIC_BITMAP are NOT enabled on the main window.
			var iconicHR uintptr
			runOnMainSync(func() {
				iconicHR = probeDwmSetIconicThumbnail(hwnd)
			})
			if !taskbarFailed(iconicHR) {
				fail("DwmSetIconicThumbnail succeeded (hr=0x%x): window still forces iconic thumbnail instead of live preview", uint32(iconicHR))
			}

			// 2. OS window title check when a track is cued.
			var gotTitle string
			wantTitle := "100种表情"
			if appName := mygo.App.Name(); appName != "" {
				wantTitle += " - " + appName
			}
			runOnMainSync(func() {
				a.taskbar.refresh()
				gotTitle = readWindowText(hwnd)
			})
			if gotTitle != wantTitle {
				fail("window title = %q, want %q", gotTitle, wantTitle)
			}

			// 3. Taskbar thumbnail toolbar command dispatch check (Next, Prev, Like).
			var afterNext, afterPrev int64
			runOnMainSync(func() {
				sendThumbBarClick(hwnd, 3) // Next
				if cur := a.pl.Current(); cur != nil {
					afterNext = cur.ID
				}
				sendThumbBarClick(hwnd, 1) // Prev
				if cur := a.pl.Current(); cur != nil {
					afterPrev = cur.ID
				}
				sendThumbBarClick(hwnd, 4) // Like
			})
			if afterNext != 102 {
				fail("taskbar Next button track ID = %d, want 102", afterNext)
			}
			if afterPrev != 101 {
				fail("taskbar Prev button track ID = %d, want 101", afterPrev)
			}
			select {
			case likedID := <-likeCalled:
				if likedID != 101 {
					fail("taskbar Like button track ID = %d, want 101", likedID)
				}
			case <-time.After(2 * time.Second):
				fail("taskbar Like button did not trigger likeSong")
			}

			// 4. Windows 11 Snap Layouts check: custom maximize button must expose HTMAXBUTTON.
			waitForHit := func(label string, want bool) bool {
				deadline := time.Now().Add(2 * time.Second)
				for time.Now().Before(deadline) {
					var found bool
					runOnMainSync(func() {
						a.win.Invalidate()
						_, found = findMaxButtonChild(hwnd)
					})
					if found == want {
						return true
					}
					time.Sleep(40 * time.Millisecond)
				}
				fail("%s: HTMAXBUTTON child found = %v, want %v", label, !want, want)
				return false
			}

			// Main page (normal window state -> "最大化" button).
			waitForHit("main page normal", true)

			// Main page (maximized window state -> "还原" button).
			runOnMainSync(func() {
				a.win.Maximize()
				a.win.Invalidate()
			})
			waitForHit("main page maximized", true)
			runOnMainSync(func() {
				a.win.Restore()
				a.win.Invalidate()
			})

			// Now Playing page (awake -> custom maximize button).
			runOnMainSync(func() {
				a.nowPlaying = true
				a.npOpen = true
				a.npSettled = true
				a.npActiveAt = time.Now()
				a.win.Invalidate()
			})
			waitForHit("now playing awake", true)

			errs <- failures
			mygo.RunOnMain(func() {
				a.taskbar.close()
				a.win.Close()
				mygo.App.Quit()
			})
		}()
	})

	go func() {
		select {
		case <-done:
		case <-time.After(15 * time.Second):
			mygo.RunOnMain(func() { mygo.App.Quit() })
		}
	}()

	if err := mygo.App.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "mygo.App.Run: %v\n", err)
		return 1
	}

	select {
	case failures := <-errs:
		if len(failures) > 0 {
			fmt.Fprintf(os.Stderr, "native window checks failed:\n- %s\n", strings.Join(failures, "\n- "))
			return 1
		}
		return 0
	default:
		fmt.Fprintln(os.Stderr, "native window verification timed out before completing")
		return 1
	}
}

func runOnMainSync(fn func()) {
	ch := make(chan struct{})
	mygo.RunOnMain(func() {
		defer close(ch)
		fn()
	})
	<-ch
}

func probeDwmSetIconicThumbnail(hwnd uintptr) uintptr {
	dwmapi := syscall.NewLazyDLL("dwmapi.dll")
	setIconic := dwmapi.NewProc("DwmSetIconicThumbnail")
	getDC := taskbarUser32.NewProc("GetDC")
	releaseDC := taskbarUser32.NewProc("ReleaseDC")
	createCompatDC := taskbarGdi32.NewProc("CreateCompatibleDC")
	deleteDC := taskbarGdi32.NewProc("DeleteDC")
	createDIB := taskbarGdi32.NewProc("CreateDIBSection")

	type bitmapInfoHeader struct {
		Size, Width, Height    int32
		Planes, BitCount       int16
		Compression, SizeImage int32
		XPels, YPels           int32
		ClrUsed, ClrImportant  int32
	}
	screen, _, _ := getDC.Call(0)
	if screen == 0 {
		return 0
	}
	dc, _, _ := createCompatDC.Call(screen)
	releaseDC.Call(0, screen)
	if dc == 0 {
		return 0
	}
	defer deleteDC.Call(dc)

	var bi bitmapInfoHeader
	bi.Size = int32(unsafe.Sizeof(bi))
	bi.Width = 16
	bi.Height = -16
	bi.Planes = 1
	bi.BitCount = 32
	var bits uintptr
	hbmp, _, _ := createDIB.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbmp == 0 {
		return 0
	}
	defer procDeleteObject.Call(hbmp)
	hr, _, _ := setIconic.Call(hwnd, hbmp, 0)
	return hr
}

func readWindowText(hwnd uintptr) string {
	getWindowText := taskbarUser32.NewProc("GetWindowTextW")
	buf := make([]uint16, 256)
	n, _, _ := getWindowText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

func sendThumbBarClick(hwnd uintptr, id uint32) {
	sendMessage := taskbarUser32.NewProc("SendMessageW")
	wParam := uintptr(thbnClicked)<<16 | uintptr(id)
	sendMessage.Call(hwnd, wmCommand, wParam, 0)
}

func findMaxButtonChild(parent uintptr) (uintptr, bool) {
	const (
		wmNCHitTest = 0x0084
		htMaxButton = 9
	)
	type winRect struct{ Left, Top, Right, Bottom int32 }
	enumChild := taskbarUser32.NewProc("EnumChildWindows")
	isVisible := taskbarUser32.NewProc("IsWindowVisible")
	getRect := taskbarUser32.NewProc("GetWindowRect")
	sendMessage := taskbarUser32.NewProc("SendMessageW")

	var found uintptr
	cb := syscall.NewCallback(func(child, _ uintptr) uintptr {
		vis, _, _ := isVisible.Call(child)
		if vis == 0 {
			return 1
		}
		var r winRect
		ok, _, _ := getRect.Call(child, uintptr(unsafe.Pointer(&r)))
		if ok == 0 || r.Right <= r.Left || r.Bottom <= r.Top {
			return 1
		}
		cx := (r.Left + r.Right) / 2
		cy := (r.Top + r.Bottom) / 2
		lp := uintptr(uint16(cx)) | uintptr(uint16(cy))<<16
		hit, _, _ := sendMessage.Call(child, wmNCHitTest, 0, lp)
		if hit == htMaxButton {
			found = child
			return 0
		}
		return 1
	})
	enumChild.Call(parent, cb, 0)
	return found, found != 0
}
