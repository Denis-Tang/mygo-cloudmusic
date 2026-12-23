//go:build windows

package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/netease"
)

// The taskbar button's thumbnail card and playback controls: Windows keeps the
// main window's native DWM live preview for Snap Assist, Task View and Alt+Tab,
// while a hidden top-level proxy tab window registered via ITaskbarList3::RegisterTab
// supplies the square album cover card and thumbnail toolbar buttons when the
// pointer rests on the taskbar button.

var (
	taskbarOle32    = syscall.NewLazyDLL("ole32.dll")
	taskbarUser32   = syscall.NewLazyDLL("user32.dll")
	taskbarGdi32    = syscall.NewLazyDLL("gdi32.dll")
	taskbarComctl32 = syscall.NewLazyDLL("comctl32.dll")

	procCoInitializeEx         = taskbarOle32.NewProc("CoInitializeEx")
	procCoCreateInstance       = taskbarOle32.NewProc("CoCreateInstance")
	procRegisterWindowMessageW = taskbarUser32.NewProc("RegisterWindowMessageW")
	procSetWindowSubclass      = taskbarComctl32.NewProc("SetWindowSubclass")
	procRemoveWindowSubclass   = taskbarComctl32.NewProc("RemoveWindowSubclass")
	procDefSubclassProc        = taskbarComctl32.NewProc("DefSubclassProc")
	procDeleteObject           = taskbarGdi32.NewProc("DeleteObject")
	procGetAncestor            = taskbarUser32.NewProc("GetAncestor")
	procGetDpiForWindow        = taskbarUser32.NewProc("GetDpiForWindow")
	procDestroyIcon            = taskbarUser32.NewProc("DestroyIcon")
	procCreateIconFromResource = taskbarUser32.NewProc("CreateIconFromResourceEx")
)

// ITaskbarList3 / ITaskbarList4, and the messages of its thumbnail toolbar.
var (
	clsidTaskbarList = taskbarGUID{0x56FDF344, 0xFD6D, 0x11D0, [8]byte{0x95, 0x8A, 0x00, 0x60, 0x97, 0xC9, 0xA0, 0x90}}
	iidTaskbarList3  = taskbarGUID{0xEA1AFB91, 0x9E28, 0x4B86, [8]byte{0x90, 0xE9, 0x9E, 0x9F, 0x8A, 0x5E, 0xEF, 0xAF}}
	iidTaskbarList4  = taskbarGUID{0xC43DC798, 0x95D1, 0x4BEA, [8]byte{0x90, 0x30, 0xBB, 0x99, 0xE2, 0x98, 0x3A, 0x1A}}
)

const (
	taskbarListInit         = 3
	taskbarListRelease      = 2
	taskbarRegisterTab      = 11
	taskbarUnregisterTab    = 12
	taskbarSetTabOrder      = 13
	taskbarSetTabActive     = 14
	taskbarAddButtons       = 15
	taskbarUpdateButtons    = 16
	taskbarSetTabProperties = 21
	stpfUseAppPeekAlways    = 0x4
	thbnClicked             = 0x1800
	thbIcon                 = 0x2
	thbTooltip              = 0x4
	thbFlags                = 0x8
	thbfEnabled             = 0x0
	thbfHidden              = 0x8
	wmCommand               = 0x0111
)

type taskbarGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type taskbarIconInfo struct {
	FIcon    int32
	_        uint32
	HbmMask  uintptr
	HbmColor uintptr
}

// taskbarButton is THUMBBUTTON: the mask, the id, the bitmap, the icon,
// the tooltip and the flags, in that order. Windows refuses the buttons
// when the flags come before the tooltip, which is the order the fields
// once seemed to have.
type taskbarButton struct {
	Mask   uint32
	ID     uint32
	Bitmap uint32
	Icon   uintptr
	Tip    [260]uint16
	Flags  uint32
}

type taskbarState struct {
	valid   bool
	id      int64
	playing bool
	liked   bool
}

type taskbarIcons struct {
	made                 bool
	prev, play, pause    uintptr
	next, heart, heartOn uintptr
}

// taskbarControls owns the taskbar proxy tab cover card and thumbnail toolbar.
type taskbarControls struct {
	app           *app
	hwnd          uintptr
	list          uintptr
	hasList4      bool
	tabRegistered bool
	showing       bool
	subclass      bool
	ready         bool
	added         bool
	failed        bool
	hidden        bool
	stopRetry     func()
	retryGen      int
	state         taskbarState
	iconSize      int
	icons         taskbarIcons
	appIcon       appWindowIcons
	mainTitle     string
	mainTitled    bool
	proxyTitle    string
	proxyTitled   bool
	thumb         taskbarThumbnail
}

var (
	taskbarApp              *app
	taskbarButtonCreatedMsg uint32
	taskbarSubclassCallback = syscall.NewCallback(taskbarWindowProc)
	taskbarCOM              = comCall
	taskbarWriteMainTitle   = func(a *app, title string) bool {
		if a.win == nil {
			return false
		}
		a.win.SetTitle(title)
		return true
	}
	taskbarWriteProxyTitle = func(hwnd uintptr, title string) bool {
		p, err := syscall.UTF16PtrFromString(title)
		if err != nil {
			return false
		}
		written, _, _ := procSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(p)))
		return written != 0
	}
	taskbarSubmitButtons = func(list, target uintptr, added bool, buttons []taskbarButton) bool {
		method := taskbarAddButtons
		if added {
			method = taskbarUpdateButtons
		}
		return !taskbarFailed(taskbarCOM(list, method, target, uintptr(len(buttons)), uintptr(unsafe.Pointer(&buttons[0]))))
	}
	taskbarRetryAfter = func(delay time.Duration, fn func()) func() {
		timer := time.AfterFunc(delay, fn)
		return func() { timer.Stop() }
	}
)

func (t *taskbarControls) init(hwnd uintptr, a *app) {
	if hwnd != 0 {
		root, _, _ := procGetAncestor.Call(hwnd, 2) // GA_ROOT
		if root != 0 {
			hwnd = root
		}
	}
	t.app, t.hwnd = a, hwnd
	taskbarApp = a
	taskbarButtonCreatedMsg = registerTaskbarMessage("TaskbarButtonCreated")
	if hwnd != 0 {
		dpi, _, _ := procGetDpiForWindow.Call(hwnd)
		if dpi == 0 {
			dpi = 96
		}
		t.iconSize = int((16*dpi + 48) / 96)
		if t.iconSize < 16 {
			t.iconSize = 16
		}
	}
	if hwnd == 0 {
		return
	}
	r, _, _ := procSetWindowSubclass.Call(hwnd, taskbarSubclassCallback, 1, 0)
	t.subclass = r != 0
	t.thumb.init(hwnd, taskbarTitle(a.pl.Current()))
	// The button may already be there, or Explorer may make it later.
	t.refresh()
}

func (t *taskbarControls) refresh() {
	if t.app == nil {
		return
	}
	t.thumb.copyIcons()
	t.cancelRetry()
	t.ready = false
	if !t.tabRegistered {
		t.proxyTitled = false
	}
	t.app.syncTaskbar()
}

// taskbarTitle formats the OS window title: "<track> - <app>" while a track
// is loaded, and "<app>" when idle.
func taskbarTitle(tr *netease.Track) string {
	appName := mygo.App.Name()
	if tr != nil {
		if name := strings.TrimSpace(tr.Name); name != "" {
			if appName == "" {
				return name
			}
			return name + " - " + appName
		}
	}
	return appName
}

// setTitle follows the track with the window's title, shown in Alt+Tab,
// Task View and the taskbar preview header.
func (t *taskbarControls) setTitle(tr *netease.Track) {
	title := taskbarTitle(tr)
	if (!t.mainTitled || title != t.mainTitle) && taskbarWriteMainTitle(t.app, title) {
		t.mainTitle, t.mainTitled = title, true
	}
	if t.thumb.hwnd != 0 && (!t.proxyTitled || title != t.proxyTitle) {
		if taskbarWriteProxyTitle(t.thumb.hwnd, title) {
			t.proxyTitle, t.proxyTitled = title, true
		}
	}
}

func (t *taskbarControls) sync(tr *netease.Track, playing, liked bool) {
	if t.hwnd == 0 || t.app == nil {
		return
	}
	t.thumb.show(t.app, tr)
	t.setTitle(tr)
	t.submit(tr, playing, liked, true)
}

func (t *taskbarControls) submit(tr *netease.Track, playing, liked, retry bool) {
	if t.hidden {
		return
	}
	if t.list == 0 {
		if t.failed {
			return
		}
		t.ensureList()
		if t.list == 0 {
			return
		}
	}
	t.ensureTabRegistered()
	if tr == nil {
		if t.state.valid {
			t.clear()
		}
		return
	}
	if t.ready && t.state.valid && t.state.id == tr.ID && t.state.playing == playing && t.state.liked == liked {
		return
	}
	if t.stopRetry != nil {
		return
	}
	if !t.apply(playing, liked) {
		t.ready = false
		if retry {
			t.scheduleRetry()
		}
		return
	}
	t.ready = true
	t.state = taskbarState{valid: true, id: tr.ID, playing: playing, liked: liked}
}

func (t *taskbarControls) cancelRetry() {
	t.retryGen++
	if t.stopRetry != nil {
		t.stopRetry()
		t.stopRetry = nil
	}
}

func (t *taskbarControls) scheduleRetry() {
	t.cancelRetry()
	gen, a := t.retryGen, t.app
	post := a.post
	t.stopRetry = taskbarRetryAfter(400*time.Millisecond, func() {
		post(func() {
			if gen != t.retryGen {
				return
			}
			t.cancelRetry()
			tr := a.pl.Current()
			t.submit(tr, a.pl.Playing(), tr != nil && a.isLiked(tr), false)
		})
	})
}

func (t *taskbarControls) ensureList() {
	if t.list != 0 || t.failed {
		return
	}
	// The window's thread: the toolbar belongs to it. CoInitializeEx may
	// answer that it is initialized already, as MyGo did.
	procCoInitializeEx.Call(0, 2) // COINIT_APARTMENTTHREADED
	var list uintptr
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidTaskbarList)), 0, 1, // CLSCTX_INPROC_SERVER
		uintptr(unsafe.Pointer(&iidTaskbarList4)), uintptr(unsafe.Pointer(&list)))
	if !taskbarFailed(hr) && list != 0 {
		t.hasList4 = true
	} else {
		hr, _, _ = procCoCreateInstance.Call(
			uintptr(unsafe.Pointer(&clsidTaskbarList)), 0, 1, // CLSCTX_INPROC_SERVER
			uintptr(unsafe.Pointer(&iidTaskbarList3)), uintptr(unsafe.Pointer(&list)))
	}
	if taskbarFailed(hr) || list == 0 {
		t.failed = true
		return
	}
	if taskbarFailed(taskbarCOM(list, taskbarListInit)) {
		taskbarCOM(list, taskbarListRelease)
		t.failed = true
		return
	}
	t.list = list
}

func (t *taskbarControls) ensureTabRegistered() {
	if t.tabRegistered || t.list == 0 || t.hwnd == 0 || t.thumb.hwnd == 0 || t.thumb.failed {
		return
	}
	if !t.showing {
		if vis, _, _ := procIsWindowVisible.Call(t.hwnd); vis == 0 {
			return
		}
	}
	if taskbarFailed(taskbarCOM(t.list, taskbarRegisterTab, t.thumb.hwnd, t.hwnd)) {
		return
	}
	taskbarCOM(t.list, taskbarSetTabOrder, t.thumb.hwnd, 0)
	taskbarCOM(t.list, taskbarSetTabActive, t.thumb.hwnd, t.hwnd, 0)
	if t.hasList4 {
		taskbarCOM(t.list, taskbarSetTabProperties, t.thumb.hwnd, stpfUseAppPeekAlways)
	}
	t.tabRegistered = true
	t.added = false
	t.ready = false
	t.thumb.refresh()
}

func (t *taskbarControls) unregisterTab() {
	if t.tabRegistered && t.list != 0 && t.thumb.hwnd != 0 {
		taskbarCOM(t.list, taskbarUnregisterTab, t.thumb.hwnd)
	}
	t.tabRegistered = false
	t.added = false
	t.ready = false
	t.proxyTitled = false
	t.cancelRetry()
}

func (t *taskbarControls) barTarget() uintptr {
	if t.thumb.hwnd != 0 && !t.thumb.failed {
		if !t.tabRegistered {
			return 0
		}
		return t.thumb.hwnd
	}
	return t.hwnd
}

func (t *taskbarControls) apply(playing, liked bool) bool {
	target := t.barTarget()
	if t.list == 0 || target == 0 {
		return false
	}
	icons := t.makeIcons()
	buttons := make([]taskbarButton, 4)
	set := func(i int, id uint32, icon uintptr, tip string) {
		buttons[i].Mask = thbIcon | thbTooltip | thbFlags
		buttons[i].ID = id
		buttons[i].Icon = icon
		buttons[i].Flags = thbfEnabled
		buttons[i].Tip = taskbarTip(tip)
	}
	play := icons.play
	if playing {
		play = icons.pause
	}
	set(0, 1, icons.prev, "上一首")
	set(1, 2, play, "播放/暂停")
	set(2, 3, icons.next, "下一首")
	heart, tip := icons.heart, "喜欢"
	if liked {
		heart, tip = icons.heartOn, "取消喜欢"
	}
	set(3, 4, heart, tip)
	// The first time adds the buttons; after that their icons change in
	// place. Explorer makes the button again when it starts, which adds
	// them again from TaskbarButtonCreated.
	if !taskbarSubmitButtons(t.list, target, t.added, buttons) {
		return false
	}
	t.added = true
	return true
}

func (t *taskbarControls) clear() {
	// ITaskbarList3::ThumbBarAddButtons may only be called once per window;
	// hide the existing buttons via ThumbBarUpdateButtons so later playback
	// can re-enable them cleanly.
	if target := t.barTarget(); t.list != 0 && target != 0 && t.added {
		buttons := make([]taskbarButton, 4)
		for i := range buttons {
			buttons[i].Mask = thbFlags
			buttons[i].ID = uint32(i + 1)
			buttons[i].Flags = thbfHidden
		}
		taskbarSubmitButtons(t.list, target, true, buttons)
	}
	t.state = taskbarState{}
}

func (t *taskbarControls) handleThumbCommand(id uint32) {
	a := t.app
	if a == nil {
		return
	}
	switch id {
	case 1:
		a.pl.Prev()
	case 2:
		a.pl.TogglePlay()
	case 3:
		a.pl.Next()
	case 4:
		a.likeCurrent()
	}
	a.redraw()
}

func (t *taskbarControls) makeIcons() *taskbarIcons {
	if t.icons.made {
		return &t.icons
	}
	size := t.iconSize
	if size == 0 {
		size = 16
	}
	t.icons = taskbarIcons{
		made:    true,
		prev:    taskbarIcon(taskbarShapePrev, size),
		play:    taskbarIcon(taskbarShapePlay, size),
		pause:   taskbarIcon(taskbarShapePause, size),
		next:    taskbarIcon(taskbarShapeNext, size),
		heart:   taskbarIcon(taskbarShapeHeart, size),
		heartOn: taskbarIcon(taskbarShapeHeartOn, size),
	}
	return &t.icons
}

func (t *taskbarControls) close() {
	t.cancelRetry()
	if t.hwnd != 0 && t.subclass {
		procRemoveWindowSubclass.Call(t.hwnd, taskbarSubclassCallback, 1)
		t.subclass = false
	}
	t.clear()
	t.unregisterTab()
	t.thumb.close()
	t.appIcon.close(t.hwnd)
	if t.list != 0 {
		taskbarCOM(t.list, taskbarListRelease)
		t.list = 0
	}
	if t.icons.made {
		for _, icon := range []uintptr{t.icons.prev, t.icons.play, t.icons.pause, t.icons.next, t.icons.heart, t.icons.heartOn} {
			if icon != 0 {
				procDestroyIcon.Call(icon)
			}
		}
		t.icons = taskbarIcons{}
	}
	taskbarApp = nil
	t.app, t.hwnd = nil, 0
}

// taskbarWindowProc answers the taskbar button's clicks before MyGo's own
// window procedure sees them, and keeps the proxy tab synchronized with main
// window visibility and Explorer restarts.
func taskbarWindowProc(hwnd, msg, wParam, lParam, id, ref uintptr) uintptr {
	if a := taskbarApp; a != nil && a.taskbar.handleMessage(msg, wParam, lParam) {
		return 0
	}
	r, _, _ := procDefSubclassProc.Call(hwnd, msg, wParam, lParam)
	return r
}

func (t *taskbarControls) handleMessage(msg, wParam, lParam uintptr) bool {
	switch {
	case msg == wmCommand && uint32(wParam)>>16 == thbnClicked:
		t.handleThumbCommand(uint32(wParam) & 0xFFFF)
		return true
	case msg == wmShowWindow && lParam == 0:
		t.hidden, t.showing = wParam == 0, wParam != 0
		if t.hidden {
			t.unregisterTab()
		} else {
			t.refresh()
		}
	case msg == wmDPIChanged && t.appIcon.png != nil:
		// The new horizontal DPI is in the low word of WM_DPICHANGED.
		if err := t.setAppIcon(t.appIcon.png, wParam&0xffff); err != nil {
			log.Println("app icon:", err)
		}
	case taskbarButtonCreatedMsg != 0 && uint32(msg) == taskbarButtonCreatedMsg:
		// Explorer may already have a tab registered by WM_SHOWWINDOW.
		t.unregisterTab()
		t.refresh()
	}
	return false
}

func registerTaskbarMessage(name string) uint32 {
	p, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0
	}
	r, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(p)))
	return uint32(r)
}

func comCall(obj uintptr, index int, args ...uintptr) uintptr {
	if obj == 0 {
		return 0
	}
	vtbl := *(*uintptr)(*(*unsafe.Pointer)(unsafe.Pointer(&obj)))
	slot := vtbl + uintptr(index)*unsafe.Sizeof(uintptr(0))
	fn := *(*uintptr)(*(*unsafe.Pointer)(unsafe.Pointer(&slot)))
	all := append([]uintptr{obj}, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

func taskbarFailed(hr uintptr) bool { return int32(uint32(hr)) < 0 }

func taskbarTip(s string) [260]uint16 {
	var out [260]uint16
	for i, r := range utf16.Encode([]rune(s)) {
		if i >= len(out)-1 {
			break
		}
		out[i] = r
	}
	return out
}

// The taskbar's icons: white shapes on transparent, drawn at the size the
// display asks for (16 DIPs at its scale) so Windows does not resample a
// small bitmap, and encoded as PNG icon resources. A DIB icon drew as an
// empty button. A bigger bitmap (20 DIPs at 100%) is shrunk by Explorer with
// a cheap filter, which is what left the glyphs jagged.
// The shapes are drawn on a 16 unit grid: one unit is one pixel of the icon
// at 100% scale, which is the size Explorer draws a thumbnail toolbar's icon.
const taskbarShapeSize = 16

const (
	taskbarShapePlay = iota
	taskbarShapePause
	taskbarShapePrev
	taskbarShapeNext
	taskbarShapeHeart
	taskbarShapeHeartOn
)

func taskbarIconImage(shape, size int) *image.NRGBA {
	if size < 16 {
		size = 16
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	const ss = 16
	scale := float64(taskbarShapeSize) / float64(size)
	for y := range size {
		for x := range size {
			hits := 0
			for sy := range ss {
				for sx := range ss {
					px := (float64(x) + (float64(sx)+0.5)/ss) * scale
					py := (float64(y) + (float64(sy)+0.5)/ss) * scale
					if taskbarShapeAt(shape, px, py) {
						hits++
					}
				}
			}
			if hits == 0 {
				continue
			}
			img.SetNRGBA(x, y, color.NRGBA{255, 255, 255, uint8(255 * hits / (ss * ss))})
		}
	}
	return img
}

// taskbarIconPNG encodes the icon the way Windows reads it: as a PNG, so its
// alpha stays the glyph's coverage rather than a mask.
func taskbarIconPNG(shape, size int) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, taskbarIconImage(shape, size)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func taskbarIcon(shape, size int) uintptr {
	data, err := taskbarIconPNG(shape, size)
	if err != nil {
		return 0
	}
	icon, _, _ := procCreateIconFromResource.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)),
		1, 0x00030000, uintptr(max(16, size)), uintptr(max(16, size)), 0)
	return icon
}

// The glyphs follow the official client's: a play triangle with rounded
// points, a bar beside it for skipping, and a heart drawn as an outline.
const (
	taskbarGlyphTop    = 2.5
	taskbarGlyphBottom = 13.5
	taskbarPoint       = 0.7
)

func taskbarShapeAt(shape int, x, y float64) bool {
	switch shape {
	case taskbarShapePlay:
		return taskbarInRoundedTriangle(x, y, 4.5, taskbarGlyphTop, 13.5, 8, 4.5, taskbarGlyphBottom, taskbarPoint)
	case taskbarShapePause:
		return taskbarInRoundedRect(x, y, 3, taskbarGlyphTop, 6, taskbarGlyphBottom, 0.7) ||
			taskbarInRoundedRect(x, y, 10, taskbarGlyphTop, 13, taskbarGlyphBottom, 0.7)
	case taskbarShapePrev:
		return taskbarInRoundedRect(x, y, 1.5, taskbarGlyphTop, 4, taskbarGlyphBottom, 0.6) ||
			taskbarInRoundedTriangle(x, y, 14, taskbarGlyphTop, 6, 8, 14, taskbarGlyphBottom, taskbarPoint)
	case taskbarShapeNext:
		return taskbarInRoundedRect(x, y, 12, taskbarGlyphTop, 14.5, taskbarGlyphBottom, 0.6) ||
			taskbarInRoundedTriangle(x, y, 2, taskbarGlyphTop, 10, 8, 2, taskbarGlyphBottom, taskbarPoint)
	case taskbarShapeHeart:
		return math.Abs(taskbarHeartDistance(x, y)) <= 0.85
	case taskbarShapeHeartOn:
		return taskbarHeartDistance(x, y) <= 0
	}
	return false
}

func taskbarInTriangle(px, py, ax, ay, bx, by, cx, cy float64) bool {
	d1 := (px-bx)*(ay-by) - (ax-bx)*(py-by)
	d2 := (px-cx)*(by-cy) - (bx-cx)*(py-cy)
	d3 := (px-ax)*(cy-ay) - (cx-ax)*(py-ay)
	hasNeg := d1 < 0 || d2 < 0 || d3 < 0
	hasPos := d1 > 0 || d2 > 0 || d3 > 0
	return !(hasNeg && hasPos)
}

// taskbarInRoundedRect is the rectangle grown by r with round corners.
func taskbarInRoundedRect(x, y, x0, y0, x1, y1, r float64) bool {
	cx := min(max(x, x0+r), x1-r)
	cy := min(max(y, y0+r), y1-r)
	dx, dy := x-cx, y-cy
	return dx*dx+dy*dy <= r*r
}

// taskbarInRoundedTriangle is the triangle shrunk by r and grown by r:
// its edges stay where they were, its points turn with a radius.
func taskbarInRoundedTriangle(px, py, ax, ay, bx, by, cx, cy, r float64) bool {
	// The incenter, and how far each vertex moves toward it to inset the
	// edges by r.
	la := math.Hypot(bx-cx, by-cy) // the side opposite a
	lb := math.Hypot(ax-cx, ay-cy) // opposite b
	lc := math.Hypot(ax-bx, ay-by) // opposite c
	per := la + lb + lc
	if per == 0 {
		return false
	}
	ix := (la*ax + lb*bx + lc*cx) / per
	iy := (la*ay + lb*by + lc*cy) / per
	move := func(vx, vy, side1, side2, opposite float64) (float64, float64) {
		if side1 == 0 || side2 == 0 {
			return vx, vy
		}
		// sin of half the angle at the vertex: sqrt((s1+s2-o)(s1+s2+o))/(2 sqrt(s1 s2)).
		sinHalf := math.Sqrt(max(0, (side1+side2-opposite)*(side1+side2+opposite))) / (2 * math.Sqrt(side1*side2))
		if sinHalf <= 0 {
			return vx, vy
		}
		d := r / sinHalf
		dx, dy := ix-vx, iy-vy
		l := math.Hypot(dx, dy)
		if l == 0 || d >= l {
			return ix, iy
		}
		return vx + dx/l*d, vy + dy/l*d
	}
	nax, nay := move(ax, ay, lc, lb, la)
	nbx, nby := move(bx, by, lc, la, lb)
	ncx, ncy := move(cx, cy, lb, la, lc)
	if taskbarInTriangle(px, py, nax, nay, nbx, nby, ncx, ncy) {
		return true
	}
	return taskbarSegment(px, py, nax, nay, nbx, nby) <= r ||
		taskbarSegment(px, py, nbx, nby, ncx, ncy) <= r ||
		taskbarSegment(px, py, ncx, ncy, nax, nay) <= r
}

func taskbarSegment(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	l := dx*dx + dy*dy
	t := 0.0
	if l > 0 {
		t = min(max(((px-ax)*dx+(py-ay)*dy)/l, 0), 1)
	}
	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}

// taskbarHeart is the outline the official client draws: two round lobes, a
// shallow notch between them, and a point at the bottom. It is 13.4 wide and
// 12.3 tall, built from cubic curves so the stroke is the same weight all the
// way round.
var taskbarHeart = taskbarHeartPath()

func taskbarHeartPath() [][2]float64 {
	// start, and then a cubic curve for each of the six sides.
	curves := [][8]float64{
		{8, 14.1, 5.0, 11.6, 1.3, 8.9, 1.3, 5.9},
		{1.3, 5.9, 1.3, 3.4, 3.3, 1.8, 5.3, 1.8},
		{5.3, 1.8, 6.9, 1.8, 7.7, 2.7, 8, 4.3},
		{8, 4.3, 8.3, 2.7, 9.1, 1.8, 10.7, 1.8},
		{10.7, 1.8, 12.7, 1.8, 14.7, 3.4, 14.7, 5.9},
		{14.7, 5.9, 14.7, 8.9, 11.0, 11.6, 8, 14.1},
	}
	const steps = 10
	pts := make([][2]float64, 0, len(curves)*steps+1)
	pts = append(pts, [2]float64{curves[0][0], curves[0][1]})
	for _, c := range curves {
		for i := 1; i <= steps; i++ {
			t := float64(i) / steps
			u := 1 - t
			x := u*u*u*c[0] + 3*u*u*t*c[2] + 3*u*t*t*c[4] + t*t*t*c[6]
			y := u*u*u*c[1] + 3*u*u*t*c[3] + 3*u*t*t*c[5] + t*t*t*c[7]
			pts = append(pts, [2]float64{x, y})
		}
	}
	return pts
}

// taskbarHeartDistance is the distance, in icon pixels, from x, y to the
// heart's outline. Negative is inside.
func taskbarHeartDistance(x, y float64) float64 {
	edge := math.Inf(1)
	for i := 0; i+1 < len(taskbarHeart); i++ {
		a, b := taskbarHeart[i], taskbarHeart[i+1]
		edge = min(edge, taskbarSegment(x, y, a[0], a[1], b[0], b[1]))
	}
	if taskbarInPolygon(x, y, taskbarHeart) {
		return -edge
	}
	return edge
}

// taskbarInPolygon says whether x, y is inside the closed polygon.
func taskbarInPolygon(x, y float64, pts [][2]float64) bool {
	in := false
	for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
		yi, yj := pts[i][1], pts[j][1]
		if (yi > y) == (yj > y) {
			continue
		}
		xi, xj := pts[i][0], pts[j][0]
		if x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			in = !in
		}
	}
	return in
}
