package app

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"unsafe"

	"golang.org/x/image/draw"
)

const wmDPIChanged = 0x02E0

var procAppIconMetricsForDPI = taskbarUser32.NewProc("GetSystemMetricsForDpi")

// appWindowIcons owns the HICONs shared by the main window and its taskbar
// preview proxy, and retains the source PNG for a move to another DPI.
type appWindowIcons struct {
	png     []byte
	sizes   [2]int
	handles [2]uintptr
}

func (a *app) setWindowAppIcon(png []byte) error {
	t := &a.taskbar
	dpi, _, _ := procGetDpiForWindow.Call(t.hwnd)
	return t.setAppIcon(png, dpi)
}

func appWindowIconSizes(dpi uintptr) [2]int {
	if dpi == 0 {
		dpi = 96
	}
	return [2]int{appIconMetric(49, dpi, 16), appIconMetric(11, dpi, 32)} // SM_CXSMICON, SM_CXICON
}

func appIconMetric(metric, dpi uintptr, at96 int) int {
	if procAppIconMetricsForDPI.Find() == nil {
		if px, _, _ := procAppIconMetricsForDPI.Call(metric, dpi); px != 0 {
			return int(px)
		}
	}
	return (at96*int(dpi) + 48) / 96
}

func (t *taskbarControls) setAppIcon(data []byte, dpi uintptr) error {
	if t.hwnd == 0 {
		return nil
	}
	i := &t.appIcon
	sizes := appWindowIconSizes(dpi)
	if i.sizes == sizes && bytes.Equal(i.png, data) {
		return nil
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return err
	}
	var next [2]uintptr
	for j, size := range sizes {
		next[j], err = makeAppWindowIcon(src, size)
		if err != nil {
			freeAppWindowIcons(next)
			return err
		}
	}
	for j, h := range next {
		procSendMessageW.Call(t.hwnd, wmSetIcon, uintptr(j), h)
	}
	t.thumb.copyIcons()
	// The proxy borrows the same handles. Retire the old pair only after
	// both windows have switched over.
	old := i.handles
	*i = appWindowIcons{png: data, sizes: sizes, handles: next}
	freeAppWindowIcons(old)
	return nil
}

func makeAppWindowIcon(src image.Image, size int) (uintptr, error) {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	// CatmullRom widens its filter when shrinking and interpolates in
	// premultiplied alpha, preserving smooth edges on any background.
	draw.CatmullRom.Scale(img, img.Bounds(), src, src.Bounds(), draw.Src, nil)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return 0, err
	}
	data := b.Bytes()
	// Pass equal source and target dimensions so Win32 does not resample.
	h, _, err := procCreateIconFromResource.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 1, 0x00030000, uintptr(size), uintptr(size), 0)
	if h == 0 {
		return 0, fmt.Errorf("CreateIconFromResourceEx (%dpx): %w", size, err)
	}
	return h, nil
}

func (i *appWindowIcons) close(hwnd uintptr) {
	for j, h := range i.handles {
		if h == 0 {
			continue
		}
		if current, _, _ := procSendMessageW.Call(hwnd, wmGetIcon, uintptr(j), 0); current == h {
			procSendMessageW.Call(hwnd, wmSetIcon, uintptr(j), 0)
		}
	}
	freeAppWindowIcons(i.handles)
	*i = appWindowIcons{}
}

func freeAppWindowIcons(handles [2]uintptr) {
	for _, h := range handles {
		if h != 0 {
			procDestroyIcon.Call(h)
		}
	}
}
