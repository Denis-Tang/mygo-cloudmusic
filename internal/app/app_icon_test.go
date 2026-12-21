package app

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"testing"
)

// Recoloring both icon designs preserves transparent holes and antialiased edges.
func TestIconTintKeepsAlpha(t *testing.T) {
	natural, err := os.ReadFile("../../resources/icon.png")
	if err != nil {
		t.Fatal(err)
	}
	tint := settings{IconColor: "blue"}.iconTint(false)
	for name, data := range map[string][]byte{
		"natural": natural, "classic": classicAppIcon,
		"natural tray": trayColor, "classic tray": classicTrayColor,
	} {
		before, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		after, err := png.Decode(bytes.NewReader(tintedIconPNG(data, tint)))
		if err != nil {
			t.Fatal(err)
		}
		if before.Bounds() != after.Bounds() {
			t.Fatalf("%s changed dimensions", name)
		}
		src, dst := before.(*image.NRGBA).Pix, after.(*image.NRGBA).Pix
		for i := 0; i < len(src); i += 4 {
			if dst[i+3] != src[i+3] || (src[i+3] > 0 && (dst[i] != tint.R || dst[i+1] != tint.G || dst[i+2] != tint.B)) {
				t.Fatalf("%s pixel %d: wrong alpha or tint", name, i/4)
			}
		}
	}
}
