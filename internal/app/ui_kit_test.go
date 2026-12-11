package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestClockAndPlays(t *testing.T) {
	if s := clock(185 * time.Second); s != "3:05" {
		t.Error(s)
	}
	if s := plays(123456789); s != "1.2亿" {
		t.Error(s)
	}
	if s := plays(56789); s != "6万" {
		t.Error(s)
	}
}

// appDialog animates both opening and closing over multiple frames and settles
// cleanly, while keeping clicks inside the panel and dismissing on backdrop or
// Escape. Previously DialogBase created and destroyed its backdrop on open and
// close, causing MyGo's ElementTransition to skip enter and drop exit.
func TestUIKitDialogAnimatesOpenAndClose(t *testing.T) {
	open := false
	confirmed := 0
	view := func(c *ui.Context) {
		ui.Column(c).Fill().Padding(24).Children(func() {
			if softButton(c.Key("open"), "打开弹窗").Clicked() {
				open = true
			}
		})
		appDialog(c, "sample", &open, ui.RGBA(0, 0, 0, 0.35), func(panel ui.Element) {
			panel.Width(320).Height(180).Padding(24).Radius(radiusPanel).Background(ui.Hex("#ffffff")).Label("示例弹窗")
			ui.Text(c, "内容区域").FontSize(15)
			if accentButton(c.Key("ok"), "确定").Clicked() {
				confirmed++
			}
		})
	}

	tt := ui.NewTester(view, 800, 600)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("closed dialog asked for idle frames before opening")
	}

	// Open via button click: bilateral enter transition must request frames.
	if err := tt.Click("打开弹窗"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !open {
		t.Fatal("dialog did not open")
	}
	if !tt.FramePending() {
		t.Fatal("dialog open did not start an enter animation")
	}
	enterFrames := 0
	for range 8 {
		tt.Advance(16 * time.Millisecond)
		if tt.FramePending() {
			enterFrames++
			tt.Frame()
		}
	}
	if enterFrames < 3 {
		t.Fatalf("expected multi-frame enter animation, got %d frames", enterFrames)
	}
	// Settle completely.
	tt.Advance(2 * time.Second)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("open dialog failed to settle after enter animation")
	}

	// Clicking inside the dialog panel (away from the button) must not dismiss it.
	if r, ok := tt.Find("内容区域"); !ok {
		t.Fatal("dialog content not found")
	} else {
		tt.Press(r.X+r.W/2, r.Y+r.H/2)
		tt.Release(r.X+r.W/2, r.Y+r.H/2)
		tt.Frame()
	}
	if !open {
		t.Fatal("click inside dialog panel dismissed it")
	}

	// Escape closes the dialog and must run an exit animation before settling.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if open {
		t.Fatal("Escape did not close the dialog")
	}
	if !tt.FramePending() {
		t.Fatal("dialog close did not start an exit animation")
	}
	exitFrames := 0
	for range 8 {
		tt.Advance(16 * time.Millisecond)
		if tt.FramePending() {
			exitFrames++
			tt.Frame()
		}
	}
	if exitFrames < 3 {
		t.Fatalf("expected multi-frame exit animation, got %d frames", exitFrames)
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("closed dialog failed to settle after exit animation")
	}

	// Backdrop click also dismisses and animates exit.
	if err := tt.Click("打开弹窗"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if !open {
		t.Fatal("dialog did not reopen")
	}
	tt.Press(12, 12)
	tt.Release(12, 12)
	tt.Frame()
	if open {
		t.Fatal("clicking the scrim backdrop did not dismiss the dialog")
	}
	if !tt.FramePending() {
		t.Fatal("backdrop dismiss did not start an exit animation")
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("dialog failed to settle after backdrop dismiss")
	}
}

// selectField and checkboxRow animate their transitions, update their bound
// values on click, and settle without asking for idle frames.
func TestUIKitSelectAndCheckbox(t *testing.T) {
	chosen := "极高"
	checked := false
	selectChanges := 0
	checkChanges := 0
	view := func(c *ui.Context) {
		// Keep overlayRoot persistent, as the app's dialogs/toasts do.
		ui.Overlay(c, func() {})
		ui.Column(c).Fill().Padding(24).Gap(16).Children(func() {
			if selectField(c.Key("quality"), &chosen, []string{"标准", "极高", "无损"}).Label("音质").Width(180).Changed() {
				selectChanges++
			}
			if checkboxRow(c.Key("daily"), &checked, "每日推荐").Changed() {
				checkChanges++
			}
		})
	}

	tt := ui.NewTester(view, 600, 400)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("idle controls asked for frames")
	}

	// Open select popup, verify animation, pick an option, verify settle.
	if err := tt.Click("音质"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("select popup did not animate on open")
	}
	tt.Advance(1 * time.Second)
	tt.Frame()
	if err := tt.Click("无损"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if chosen != "无损" || selectChanges != 1 {
		t.Fatalf("select chosen=%q changes=%d, want 无损 / 1", chosen, selectChanges)
	}
	if !tt.FramePending() {
		t.Fatal("select popup did not animate on close")
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("select did not settle after close")
	}

	// Toggle checkbox, verify animation and settle.
	if err := tt.Click("每日推荐"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !checked || checkChanges != 1 {
		t.Fatalf("checkbox checked=%v changes=%d, want true / 1", checked, checkChanges)
	}
	if !tt.FramePending() {
		t.Fatal("checkbox toggle did not animate")
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("checkbox did not settle")
	}
}
