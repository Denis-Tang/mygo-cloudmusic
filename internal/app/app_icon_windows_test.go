package app

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
	"unsafe"
)

// Downsampling the PNG in Win32 gave opaque stair steps instead of antialiased icon edges.
func TestWindowsAppIconPreservesEdgeAlpha(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 127, 127))
	draw.Draw(src, image.Rect(0, 0, 63, 127), image.NewUniform(color.White), image.Point{}, draw.Src)
	for _, size := range []int{16, 24, 32, 48} {
		icon, err := makeAppWindowIcon(src, size)
		if err != nil {
			t.Fatal(err)
		}
		defer procDestroyIcon.Call(icon)
		var info struct {
			Icon, XHotspot, YHotspot uint32
			HbmMask, HbmColor        uintptr
		}
		if ok, _, err := taskbarUser32.NewProc("GetIconInfo").Call(icon, uintptr(unsafe.Pointer(&info))); ok == 0 {
			t.Fatal(err)
		}
		defer procDeleteObject.Call(info.HbmMask)
		defer procDeleteObject.Call(info.HbmColor)
		var bm taskbarBitmap
		if ok, _, _ := taskbarGdi32.NewProc("GetObjectW").Call(info.HbmColor, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); ok == 0 || bm.Width != int32(size) || bm.Height != int32(size) || bm.BitsPixel != 32 {
			t.Fatalf("size %d: unexpected native bitmap %+v", size, bm)
		}
		pixels := make([]byte, int(bm.WidthBytes*bm.Height))
		if read, _, err := taskbarGdi32.NewProc("GetBitmapBits").Call(info.HbmColor, uintptr(len(pixels)), uintptr(unsafe.Pointer(&pixels[0]))); read != uintptr(len(pixels)) {
			t.Fatal(err)
		}
		row := pixels[size/2*int(bm.WidthBytes):]
		if row[3] != 255 || row[4*(size-1)+3] != 0 {
			t.Fatalf("size %d: opaque and clear interiors lost", size)
		}
		partial := func(a byte) bool { return 0 < a && a < 255 }
		if left, right := row[4*(size/2-1)+3], row[4*(size/2)+3]; !partial(left) && !partial(right) {
			t.Errorf("size %d: edge has only alpha %d and %d", size, left, right)
		}
	}
}
