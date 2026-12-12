//go:build windows

package app

import (
	"image"
	"image/color"
	"math"
	"os"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/image/draw"

	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/netease"
)

var (
	taskbarCoverAsync   = func(fn func()) { go fn() }
	taskbarInvalidate   = func(hwnd uintptr) { procDwmInvalidateIconicBitmaps.Call(hwnd) }
	taskbarSubmitBitmap = func(hwnd uintptr, bitmap *image.RGBA) bool {
		hbmp := taskbarHBitmap(bitmap)
		if hbmp == 0 {
			return false
		}
		hr, _, _ := procDwmSetIconicThumbnail.Call(hwnd, hbmp, 0)
		procDeleteObject.Call(hbmp)
		return !taskbarFailed(hr)
	}
)

// The taskbar's square cover card lives on a hidden top-level proxy window
// registered with ITaskbarList3::RegisterTab under the main window. Because
// DWMWA_FORCE_ICONIC_REPRESENTATION is set only on this proxy window and never
// on the main window, Windows keeps the main window's native live preview in
// Snap Assist, Task View and Alt+Tab while hovering the taskbar button shows
// the album cover card with playback controls underneath.

var (
	taskbarDwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	taskbarKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procDwmSetWindowAttribute      = taskbarDwmapi.NewProc("DwmSetWindowAttribute")
	procDwmSetIconicThumbnail      = taskbarDwmapi.NewProc("DwmSetIconicThumbnail")
	procDwmInvalidateIconicBitmaps = taskbarDwmapi.NewProc("DwmInvalidateIconicBitmaps")
	procGetModuleHandleW           = taskbarKernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW           = taskbarUser32.NewProc("RegisterClassExW")
	procCreateWindowExW            = taskbarUser32.NewProc("CreateWindowExW")
	procDestroyWindow              = taskbarUser32.NewProc("DestroyWindow")
	procDefWindowProcW             = taskbarUser32.NewProc("DefWindowProcW")
	procSetWindowTextW             = taskbarUser32.NewProc("SetWindowTextW")
	procSendMessageW               = taskbarUser32.NewProc("SendMessageW")
	procPostMessageW               = taskbarUser32.NewProc("PostMessageW")
	procGetClassLongPtrW           = taskbarUser32.NewProc("GetClassLongPtrW")
	procIsWindowVisible            = taskbarUser32.NewProc("IsWindowVisible")
	procIsIconic                   = taskbarUser32.NewProc("IsIconic")
	procShowWindow                 = taskbarUser32.NewProc("ShowWindow")
	procSetForegroundWindow        = taskbarUser32.NewProc("SetForegroundWindow")
	procGetDC                      = taskbarUser32.NewProc("GetDC")
	procReleaseDC                  = taskbarUser32.NewProc("ReleaseDC")
	procCreateCompatibleDC         = taskbarGdi32.NewProc("CreateCompatibleDC")
	procDeleteDC                   = taskbarGdi32.NewProc("DeleteDC")
	procCreateDIBSection           = taskbarGdi32.NewProc("CreateDIBSection")
)

// taskbarCardBackground is the card's own colour, measured off the official
// card's picture area: a neutral dark that Explorer's frame blends with.
var taskbarCardBackground = color.RGBA{0x2d, 0x2d, 0x2f, 0xff}

const (
	// DWMWA_FORCE_ICONIC_REPRESENTATION & DWMWA_HAS_ICONIC_BITMAP: applied
	// strictly to the hidden taskbar tab proxy window, never the main window.
	thumbnailForceIconic = 7
	thumbnailHasIconic   = 10

	wmActivate              = 0x0006
	wmClose                 = 0x0010
	wmShowWindow            = 0x0018
	wmGetIcon               = 0x007F
	wmSetIcon               = 0x0080
	wmSysCommand            = 0x0112
	wmSendIconicThumbnail   = 0x0323
	wmSendIconicLivePreview = 0x0326

	scRestore  = 0xF120
	scMaximize = 0xF030
	scClose    = 0xF060

	iconSmall  = 0
	iconBig    = 1
	iconSmall2 = 2

	swShow    = 5
	swRestore = 9

	wsPopup   = 0x80000000
	wsBorder  = 0x00800000
	wsSysMenu = 0x00080000
	wsCaption = 0x00C00000

	wsExToolWindow = 0x00000080
	wsExNoActivate = 0x08000000
)

type taskbarWndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

const taskbarTabClassName = "MyGoCloudMusicTaskbarTab"

var (
	taskbarTabClassOnce sync.Once
	taskbarTabClassErr  bool
	taskbarTabCallback  = syscall.NewCallback(taskbarTabWndProc)
)

func ensureTaskbarTabClass() bool {
	taskbarTabClassOnce.Do(func() {
		name, err := syscall.UTF16PtrFromString(taskbarTabClassName)
		if err != nil {
			taskbarTabClassErr = true
			return
		}
		hInst, _, _ := procGetModuleHandleW.Call(0)
		wc := taskbarWndClassEx{
			Size:      uint32(unsafe.Sizeof(taskbarWndClassEx{})),
			WndProc:   taskbarTabCallback,
			Instance:  hInst,
			ClassName: name,
		}
		atom, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 {
			taskbarTabClassErr = true
		}
	})
	return !taskbarTabClassErr
}

// taskbarThumbnail owns the hidden proxy tab window and the decoded album
// cover rendered into DWM's iconic thumbnail.
type taskbarThumbnail struct {
	hwnd   uintptr // hidden proxy tab HWND
	main   uintptr // real application main HWND
	gen    int
	decode bool
	cover  image.Image
	maxW   int
	maxH   int
	failed bool
}

// init creates the hidden proxy window for mainHWND, copies the app icons, and
// enables DWM iconic thumbnail callbacks exclusively on the proxy window.
func (t *taskbarThumbnail) init(mainHWND uintptr, title string) {
	t.main = mainHWND
	if mainHWND == 0 || t.hwnd != 0 {
		return
	}
	if !ensureTaskbarTabClass() {
		t.failed = true
		return
	}
	className, err := syscall.UTF16PtrFromString(taskbarTabClassName)
	if err != nil {
		t.failed = true
		return
	}
	titlePtr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		t.failed = true
		return
	}
	hInst, _, _ := procGetModuleHandleW.Call(0)
	hwnd, _, _ := procCreateWindowExW.Call(
		wsExToolWindow|wsExNoActivate,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(titlePtr)),
		wsPopup|wsBorder|wsSysMenu|wsCaption,
		0, 0, 1, 1,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		t.failed = true
		return
	}
	t.hwnd = hwnd
	t.copyIcons()
	one := int32(1)
	hr, _, _ := procDwmSetWindowAttribute.Call(hwnd, thumbnailForceIconic, uintptr(unsafe.Pointer(&one)), unsafe.Sizeof(one))
	if taskbarFailed(hr) {
		t.close()
		t.failed = true
		return
	}
	hr, _, _ = procDwmSetWindowAttribute.Call(hwnd, thumbnailHasIconic, uintptr(unsafe.Pointer(&one)), unsafe.Sizeof(one))
	if taskbarFailed(hr) {
		t.close()
		t.failed = true
		return
	}
}

func (t *taskbarThumbnail) copyIcons() {
	if t.hwnd == 0 || t.main == 0 {
		return
	}
	small, _, _ := procSendMessageW.Call(t.main, wmGetIcon, iconSmall, 0)
	if small == 0 {
		small, _, _ = procSendMessageW.Call(t.main, wmGetIcon, iconSmall2, 0)
	}
	if small == 0 {
		idx := -34 // GCLP_HICONSM
		small, _, _ = procGetClassLongPtrW.Call(t.main, uintptr(idx))
	}
	big, _, _ := procSendMessageW.Call(t.main, wmGetIcon, iconBig, 0)
	if big == 0 {
		idx := -14 // GCLP_HICON
		big, _, _ = procGetClassLongPtrW.Call(t.main, uintptr(idx))
	}
	if small != 0 {
		procSendMessageW.Call(t.hwnd, wmSetIcon, iconSmall, small)
	}
	if big != 0 {
		procSendMessageW.Call(t.hwnd, wmSetIcon, iconBig, big)
	}
}

// show clears the previous selection's cover before accepting the current
// player's artwork. Only a cued track needs its own file or network read.
func (t *taskbarThumbnail) show(a *app, tr *netease.Track) {
	if t.hwnd == 0 || t.failed {
		return
	}
	gen, cover, cued := a.pl.Cover()
	if t.gen != gen {
		t.gen, t.decode = gen, false
		t.cover = nil
		t.refresh()
	}
	if t.decode || tr == nil || len(cover) == 0 && (!cued || tr.Album.PicURL == "") {
		return
	}
	t.decode = true
	pic, post := tr.Album.PicURL, a.post
	taskbarCoverAsync(func() {
		var img image.Image
		switch {
		case len(cover) > 0:
			img, _ = decodeImage(cover)
		default:
			if path, ok := local.CoverPath(pic); ok {
				if data, err := os.ReadFile(path); err == nil {
					img, _ = decodeImage(data)
				}
			} else {
				img, _ = fetchImage(netease.Sized(pic, 600))
			}
		}
		post(func() {
			if t.hwnd != 0 && gen == t.gen && img != nil {
				t.cover = img
				t.refresh()
			}
		})
	})
}

// refresh invalidates DWM's cached thumbnail and pushes an updated bitmap if
// DWM has already asked for a size.
func (t *taskbarThumbnail) refresh() {
	if t.hwnd == 0 || t.failed {
		return
	}
	taskbarInvalidate(t.hwnd)
	if t.maxW > 0 && t.maxH > 0 {
		if w, h := taskbarCardSize(t.maxW, t.maxH); w > 0 {
			t.set(w, h)
		}
	}
}

func (t *taskbarThumbnail) set(w, h int) bool {
	if t.hwnd == 0 || t.failed || w <= 0 || h <= 0 {
		return false
	}
	return taskbarSubmitBitmap(t.hwnd, taskbarCard(w, h, t.cover, taskbarCardBackground))
}

func (t *taskbarThumbnail) reply(lParam uintptr) {
	if t.hwnd == 0 || t.failed {
		return
	}
	w, h := taskbarAskedSize(lParam)
	if w <= 0 || h <= 0 {
		return
	}
	t.maxW, t.maxH = min(w, 1024), min(h, 1024)
	if cw, ch := taskbarCardSize(t.maxW, t.maxH); cw > 0 && ch > 0 {
		t.set(cw, ch)
	}
}

func (t *taskbarThumbnail) close() {
	if t.hwnd != 0 {
		procDestroyWindow.Call(t.hwnd)
		t.hwnd = 0
	}
	t.main = 0
	t.maxW, t.maxH = 0, 0
	t.gen, t.decode = 0, false
	t.cover = nil
}

func activateTaskbarMainWindow(mainHWND uintptr) {
	if mainHWND == 0 {
		return
	}
	if iconic, _, _ := procIsIconic.Call(mainHWND); iconic != 0 {
		procShowWindow.Call(mainHWND, swRestore)
	} else if vis, _, _ := procIsWindowVisible.Call(mainHWND); vis == 0 {
		procShowWindow.Call(mainHWND, swShow)
	}
	procSetForegroundWindow.Call(mainHWND)
}

func taskbarTabWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	a := taskbarApp
	switch msg {
	case wmSendIconicThumbnail:
		if a != nil {
			a.taskbar.thumb.reply(lParam)
		}
		return 0
	case wmSendIconicLivePreview:
		// STPF_USEAPPPEEKALWAYS lets Explorer peek the live main window
		// directly; return 0 cleanly if an older shell asks anyway.
		return 0
	case uintptr(wmCommand):
		if a != nil && uint32(wParam)>>16 == thbnClicked {
			a.taskbar.handleThumbCommand(uint32(wParam) & 0xFFFF)
			return 0
		}
	case wmActivate:
		if a != nil && wParam&0xFFFF != 0 {
			activateTaskbarMainWindow(a.taskbar.hwnd)
			return 0
		}
	case wmSysCommand:
		if a != nil {
			switch wParam & 0xFFF0 {
			case scRestore, scMaximize:
				activateTaskbarMainWindow(a.taskbar.hwnd)
				return 0
			case scClose:
				procPostMessageW.Call(a.taskbar.hwnd, wmClose, 0, 0)
				return 0
			}
		}
	case wmClose:
		if a != nil && a.taskbar.hwnd != 0 {
			procPostMessageW.Call(a.taskbar.hwnd, wmClose, 0, 0)
		}
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

// taskbarAskedSize reads the size WM_DWMSENDICONICTHUMBNAIL asks for: the high
// word of lParam is the widest the card may be, the low word the tallest.
func taskbarAskedSize(lParam uintptr) (int, int) {
	return int((lParam >> 16) & 0xffff), int(lParam & 0xffff)
}

// taskbarCardSize is the bitmap to hand DWM for the size it asked for: a
// square, so the card's picture fits the cover inside the bounds DWM accepts.
func taskbarCardSize(maxW, maxH int) (int, int) {
	if maxW <= 0 || maxH <= 0 {
		return 0, 0
	}
	side := min(maxW, maxH)
	return side, side
}

// taskbarCard draws the square cover card, or the app's gold note over a dark
// backdrop while no cover is available.
func taskbarCard(w, h int, cover image.Image, bg color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = bg.R, bg.G, bg.B, 0xff
	}
	if cover == nil {
		note := min(w, h) * 2 / 5
		taskbarNote(img, (w-note)/2, (h-note)/2, note)
		return img
	}
	b := cover.Bounds()
	if b.Dx()*h > b.Dy()*w {
		crop := b.Dy() * w / h
		b.Min.X += (b.Dx() - crop) / 2
		b.Max.X = b.Min.X + crop
	} else if b.Dy()*w > b.Dx()*h {
		crop := b.Dx() * h / w
		b.Min.Y += (b.Dy() - crop) / 2
		b.Max.Y = b.Min.Y + crop
	}
	draw.CatmullRom.Scale(img, image.Rect(0, 0, w, h), cover, b, draw.Src, nil)
	return img
}

// taskbarNote draws the app's note in its gold on a square side across.
func taskbarNote(img *image.RGBA, x0, y0, side int) {
	gold := color.RGBA{0xf3, 0xd9, 0x9b, 0xff}
	scale := float64(side) / 24
	inside := func(x, y float64) bool {
		if math.Hypot(x-6, y-18) < 3 || math.Hypot(x-18, y-16) < 3 {
			return true
		}
		return taskbarSegment(x, y, 9, 18, 9, 5) < 1 ||
			taskbarSegment(x, y, 9, 5, 21, 3) < 1 ||
			taskbarSegment(x, y, 21, 3, 21, 16) < 1
	}
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			hits := 0
			for sy := range 4 {
				for sx := range 4 {
					px := (float64(x) + (float64(sx)+0.5)/4) / scale
					py := (float64(y) + (float64(sy)+0.5)/4) / scale
					if inside(px, py) {
						hits++
					}
				}
			}
			if hits == 0 {
				continue
			}
			bg := img.RGBAAt(x0+x, y0+y)
			blend := func(fg, dst uint8) uint8 {
				return uint8((int(fg)*hits + int(dst)*(16-hits) + 8) / 16)
			}
			img.SetRGBA(x0+x, y0+y, color.RGBA{
				R: blend(gold.R, bg.R),
				G: blend(gold.G, bg.G),
				B: blend(gold.B, bg.B),
				A: 0xff,
			})
		}
	}
}

type taskbarBitmapInfoHeader struct {
	Size, Width, Height    int32
	Planes, BitCount       int16
	Compression, SizeImage int32
	XPels, YPels           int32
	ClrUsed, ClrImportant  int32
}

type taskbarBitmapInfo struct {
	Header taskbarBitmapInfoHeader
	Colors [3]uint32
}

func taskbarDIB(w, h int) (uintptr, uintptr) {
	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		return 0, 0
	}
	dc, _, _ := procCreateCompatibleDC.Call(screen)
	procReleaseDC.Call(0, screen)
	if dc == 0 {
		return 0, 0
	}
	defer procDeleteDC.Call(dc)
	var bi taskbarBitmapInfo
	bi.Header.Size = int32(unsafe.Sizeof(bi.Header))
	bi.Header.Width = int32(w)
	bi.Header.Height = int32(-h)
	bi.Header.Planes = 1
	bi.Header.BitCount = 32
	var bits uintptr
	hbmp, _, _ := procCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbmp == 0 || bits == 0 {
		return 0, 0
	}
	return hbmp, bits
}

func taskbarHBitmap(img image.Image) uintptr {
	if img == nil || img.Bounds().Empty() {
		return 0
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	hbmp, bits := taskbarDIB(w, h)
	if hbmp == 0 {
		return 0
	}
	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	out := unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(&bits))), w*h*4)
	for i := 0; i < len(out); i += 4 {
		out[i+0], out[i+1], out[i+2], out[i+3] = rgba.Pix[i+2], rgba.Pix[i+1], rgba.Pix[i], rgba.Pix[i+3]
	}
	return hbmp
}
