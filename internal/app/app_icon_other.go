//go:build !windows

package app

func (a *app) setWindowAppIcon(png []byte) error {
	return a.win.SetIcon(png)
}
