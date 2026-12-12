//go:build windows

package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"unsafe"
)

// taskbarBitmap is GDI's BITMAP, which GetObject fills for an icon's color
// bitmap.
type taskbarBitmap struct {
	Type       int32
	Width      int32
	Height     int32
	WidthBytes int32
	Planes     uint16
	BitsPixel  uint16
	Bits       uintptr
}

// The taskbar draws a thumbnail toolbar's icons at 16 by 16; a larger
// color bitmap was added without error but drew as an empty button.
func TestTaskbarIconsAreTheTaskbarsSize(t *testing.T) {
	getObject := taskbarGdi32.NewProc("GetObjectW")
	getIconInfo := taskbarUser32.NewProc("GetIconInfo")
	for _, shape := range []int{taskbarShapePrev, taskbarShapePlay, taskbarShapePause, taskbarShapeNext, taskbarShapeHeart, taskbarShapeHeartOn} {
		icon := taskbarIcon(shape, 32)
		if icon == 0 {
			t.Fatalf("shape %d made no icon", shape)
		}
		var info taskbarIconInfo
		ok, _, _ := getIconInfo.Call(icon, uintptr(unsafe.Pointer(&info)))
		if ok == 0 {
			procDestroyIcon.Call(icon)
			t.Fatalf("shape %d is not an icon", shape)
		}
		var bm taskbarBitmap
		n, _, _ := getObject.Call(info.HbmColor, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm)))
		procDeleteObject.Call(info.HbmColor)
		procDeleteObject.Call(info.HbmMask)
		procDestroyIcon.Call(icon)
		if n == 0 {
			t.Fatalf("shape %d has no color bitmap", shape)
		}
		if bm.Width != 32 || bm.Height != 32 {
			t.Errorf("shape %d is %dx%d, want 32x32", shape, bm.Width, bm.Height)
		}
	}
}

// The icon's soft edges came out black: the bitmap held plain white at a lower
// alpha, which the PNG encoder read as premultiplied and wrote out dark, so
// Windows drew every anti-aliased pixel with a black fringe.
func TestTaskbarIconEdgesStayWhite(t *testing.T) {
	for _, shape := range []int{taskbarShapePrev, taskbarShapePlay, taskbarShapePause, taskbarShapeNext, taskbarShapeHeart, taskbarShapeHeartOn} {
		data, err := taskbarIconPNG(shape, 16)
		if err != nil {
			t.Fatalf("shape %d: %v", shape, err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("shape %d: %v", shape, err)
		}
		soft := 0
		for y := range 16 {
			for x := range 16 {
				c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
				if c.A == 0 || c.A == 0xff {
					continue
				}
				soft++
				if c.R != 0xff || c.G != 0xff || c.B != 0xff {
					t.Fatalf("shape %d edge pixel %d,%d is rgb(%d,%d,%d) at alpha %d, want white", shape, x, y, c.R, c.G, c.B, c.A)
				}
			}
		}
		if soft == 0 {
			t.Errorf("shape %d has no soft edge pixels", shape)
		}
	}
}

// The taskbar proxy cover card must fit as a square inside DWM's requested
// bounds, center-crop rectangular covers cleanly, draw the gold note fallback
// when idle, and build a 32-bit DIB section of the exact requested size.
func TestTaskbarCoverCardAndSizing(t *testing.T) {
	if w, h := taskbarAskedSize((200 << 16) | 120); w != 200 || h != 120 {
		t.Fatalf("taskbarAskedSize = %dx%d, want 200x120", w, h)
	}
	for _, tc := range [][4]int{{200, 120, 120, 120}, {120, 200, 120, 120}, {0, 120, 0, 0}, {120, 0, 0, 0}} {
		if w, h := taskbarCardSize(tc[0], tc[1]); w != tc[2] || h != tc[3] {
			t.Errorf("taskbarCardSize(%d,%d) = %dx%d, want %dx%d", tc[0], tc[1], w, h, tc[2], tc[3])
		}
	}

	// Wide cover: red outer bands, blue center square -> cropped square must stay blue.
	wide := image.NewRGBA(image.Rect(0, 0, 80, 40))
	for y := range 40 {
		for x := range 80 {
			c := color.RGBA{220, 20, 20, 255}
			if x >= 20 && x < 60 {
				c = color.RGBA{20, 90, 230, 255}
			}
			wide.SetRGBA(x, y, c)
		}
	}
	card := taskbarCard(64, 64, wide, taskbarCardBackground)
	center := card.RGBAAt(32, 32)
	edge := card.RGBAAt(2, 32)
	if center.B < 200 || edge.B < 200 || center.A != 255 || edge.A != 255 {
		t.Fatalf("cropped square card lost center cover: center=%v edge=%v", center, edge)
	}

	// Idle fallback: dark backdrop with the gold note drawn in the center.
	idle := taskbarCard(64, 64, nil, taskbarCardBackground)
	if got := idle.RGBAAt(0, 0); got != taskbarCardBackground {
		t.Fatalf("idle corner = %v, want %v", got, taskbarCardBackground)
	}
	goldPixels := 0
	for y := range 64 {
		for x := range 64 {
			c := idle.RGBAAt(x, y)
			if c.A != 255 {
				t.Fatalf("idle pixel (%d,%d) alpha = %d, want 255", x, y, c.A)
			}
			if c.R > 200 && c.G > 180 && c.B < 180 {
				goldPixels++
			}
		}
	}
	if goldPixels < 20 {
		t.Fatalf("idle fallback card drew too few gold note pixels: %d", goldPixels)
	}

	// 32-bit DIB section created for DwmSetIconicThumbnail matches requested size.
	hbmp := taskbarHBitmap(card)
	if hbmp == 0 {
		t.Fatal("taskbarHBitmap returned 0")
	}
	defer procDeleteObject.Call(hbmp)
	getObject := taskbarGdi32.NewProc("GetObjectW")
	var bm taskbarBitmap
	if n, _, _ := getObject.Call(hbmp, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); n == 0 {
		t.Fatal("GetObjectW failed on taskbarHBitmap")
	}
	if bm.Width != 64 || bm.Height != 64 || bm.BitsPixel != 32 {
		t.Fatalf("taskbarHBitmap = %dx%d %dbpp, want 64x64 32bpp", bm.Width, bm.Height, bm.BitsPixel)
	}
}
