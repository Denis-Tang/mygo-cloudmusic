package app

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

//go:embed app-icon-classic.png
var classicAppIcon []byte

// appIconPNG uses the same natural sign as the packaged app. A standalone
// binary without its resources still has the embedded notification-area art.
func appIconPNG(classic bool) []byte {
	if classic {
		return classicAppIcon
	}
	if dir, err := mygo.App.Path(mygo.PathResources); err == nil {
		if png, err := os.ReadFile(filepath.Join(dir, "icon.png")); err == nil {
			return png
		}
	}
	return trayColor
}

// tintedIconPNG keeps the artwork's alpha mask, including antialiased edges.
// The embedded and packaged icons are RGBA PNGs (decoded as straight alpha).
func tintedIconPNG(data []byte, tint ui.Color) []byte {
	if tint == logoGold {
		return data
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		log.Println("decode icon:", err)
		return data
	}
	img, ok := src.(*image.NRGBA)
	if !ok {
		log.Printf("unexpected icon format %T", src)
		return data
	}
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2] = tint.R, tint.G, tint.B
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		log.Println("encode icon:", err)
		return data
	}
	return buf.Bytes()
}

// applyAppIcon applies the saved artwork on the UI thread, after the app
// is ready. At startup it also creates the tray if enabled. Later switches
// keep the tray's identity and menus, and don't change Dock visibility.
func (a *app) applyAppIcon() {
	if !mygo.App.IsReady() {
		return
	}
	tint := a.settings.iconTint(mygo.Theme.IsDark())
	art := tintedIconPNG(appIconPNG(a.settings.ClassicIcon), tint)
	var err error
	switch runtime.GOOS {
	case "darwin":
		err = mygo.App.Dock.SetIcon(art)
	case "windows", "linux":
		if a.win != nil {
			err = a.setWindowAppIcon(art)
		}
	}
	if err != nil {
		log.Println("app icon:", err)
	}

	if a.tray == nil {
		a.applyTray()
	} else {
		icon, template := a.settings.trayIcon(tint)
		if err := a.tray.SetIcon(icon, template); err != nil {
			log.Println("tray icon:", err)
		}
	}
}
