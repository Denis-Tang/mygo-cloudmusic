package app

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Icon and accent choices take effect independently and survive a settings reload.
func TestAppearanceIconAndAccent(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.appearanceOpen = true
	tt := ui.NewTester(a.view, 880, 580)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	saved := func() settings {
		t.Helper()
		data, err := os.ReadFile(a.settings.path)
		if err != nil {
			t.Fatal(err)
		}
		s := defaultSettings()
		if err := json.Unmarshal(data, &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	click("经典唱片")
	before := a.pal.accent
	click("图标颜色：" + accentOptionFor("blue").label)
	if a.pal.accent != before || a.settings.iconTint(false) != accentOptionFor("blue").light {
		t.Fatal("icon picker did not change the icon independently of the theme")
	}
	click("主题色：" + accentOptionFor("sage").label)
	if a.pal.accent == before || !a.settings.ClassicIcon {
		t.Fatal("accent did not change live or reset the classic icon")
	}
	if s := saved(); !s.ClassicIcon || s.AccentColor != "sage" || s.IconColor != "blue" {
		t.Fatal("classic icon, icon color and accent did not persist together")
	}
	click("还原号")
	if s := saved(); s.ClassicIcon || s.AccentColor != "sage" || s.IconColor != "blue" {
		t.Fatal("switching back to the natural sign lost a color choice")
	}
	click("图标颜色：暖金")
	if s := saved(); s.iconTint(true) != logoGold || s.AccentColor != "sage" {
		t.Fatal("restoring gold changed the theme or failed to persist")
	}
}

// The dedicated "界面" entry sits alongside 我的主页, 设置… and 退出登录 in the
// account menu, opens a standalone dialog isolated from Settings, guards
// Space from toggling playback, and mutates all UI beautification settings live.
func TestAppearanceEntryAndSettingsSeparation(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "小明"}
	a.pl.Cue([]netease.Track{{ID: 1, Name: "春日影", Duration: 180000}})
	a.pl.Hold(10 * time.Second)

	tt := ui.NewTester(a.view, 1100, 760)
	tt.Frame()

	// 1. Account menu exposes 界面… alongside 我的主页, 设置…, 退出登录.
	if err := tt.Click("小明"); err != nil {
		t.Fatalf("open account menu: %v", err)
	}
	tt.Frame()
	for _, item := range []string{"我的主页", "界面…", "设置…", "退出登录"} {
		if _, ok := tt.Find(item); !ok {
			t.Fatalf("account menu missing %q", item)
		}
	}

	// 2. Clicking 界面… dismisses the account menu and opens Appearance dialog.
	if err := tt.Click("界面…"); err != nil {
		t.Fatalf("click 界面…: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.accountOpen || !a.appearanceOpen || a.settingsOpen {
		t.Fatalf("after clicking 界面…: accountOpen=%v appearanceOpen=%v settingsOpen=%v",
			a.accountOpen, a.appearanceOpen, a.settingsOpen)
	}

	// 3. Space must not toggle playback or dismiss the Appearance dialog.
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !a.pl.Playing() {
		t.Fatal("Space paused playback while Appearance dialog was open")
	}
	if !a.appearanceOpen {
		t.Fatal("Space accidentally dismissed the Appearance dialog")
	}

	// 4. All beautification controls live in 界面 and mutate settings immediately.
	if err := tt.Click("深色"); err != nil {
		t.Fatalf("click 深色 in 界面: %v", err)
	}
	tt.Frame()
	if a.settings.Appearance != "dark" {
		t.Fatalf("Appearance = %q, want dark", a.settings.Appearance)
	}
	if err := tt.Click("浅色"); err != nil {
		t.Fatalf("click 浅色 in 界面: %v", err)
	}
	tt.Frame()
	if a.settings.Appearance != "light" {
		t.Fatalf("Appearance = %q, want light", a.settings.Appearance)
	}
	panelRect, ok := tt.Find("界面")
	if !ok {
		t.Fatal("Appearance dialog panel not found")
	}
	backdropRow, ok := tt.Find("歌单封面背景")
	if !ok {
		t.Fatal("歌单封面背景 row not found in 界面")
	}
	tt.ClickAt(panelRect.X+panelRect.W-24-20-22.5, backdropRow.Y+backdropRow.H/2)
	tt.Frame()
	if a.settings.PlaylistBackdrop {
		t.Fatal("PlaylistBackdrop remained true after toggling off")
	}
	if err := tt.Click("液态玻璃浮岛"); err != nil {
		t.Fatalf("click 液态玻璃浮岛 in 界面: %v", err)
	}
	tt.Frame()
	if a.settings.TopEdgeStyle != topEdgeIslands {
		t.Fatalf("TopEdgeStyle = %q, want %q", a.settings.TopEdgeStyle, topEdgeIslands)
	}

	// 5. Opening Settings closes Appearance (mutual exclusion) and must not
	// contain any stripped beautification controls while keeping playback ones.
	a.openSettings()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.appearanceOpen || !a.settingsOpen {
		t.Fatalf("mutual exclusion broken: appearanceOpen=%v settingsOpen=%v", a.appearanceOpen, a.settingsOpen)
	}
	for _, stripped := range []string{"跟随系统", "浅色", "深色", "歌单封面背景", "渐进雾幕", "液态玻璃浮岛"} {
		if _, ok := tt.Find(stripped); ok {
			t.Fatalf("beautification control %q leaked back into Settings dialog", stripped)
		}
	}
	for _, kept := range []string{"间奏时显示热评", "封面歌词显示翻译", "音量均衡"} {
		if _, ok := tt.Find(kept); !ok {
			t.Fatalf("playback control %q missing from Settings dialog", kept)
		}
	}

	// 6. Tray menu exposes 界面… directly alongside 设置… (with click handlers wired),
	// and opening Appearance from Settings preserves mutual exclusion.
	var appearanceIdx, settingsIdx = -1, -1
	for i, item := range a.trayMenu().Items() {
		switch item.Label {
		case "界面…":
			if item.Click == nil {
				t.Fatal("tray 界面… item has nil Click handler")
			}
			appearanceIdx = i
		case "设置…":
			settingsIdx = i
		}
	}
	if appearanceIdx < 0 || settingsIdx < 0 || appearanceIdx+1 != settingsIdx {
		t.Fatalf("tray menu parity: 界面… at %d, 设置… at %d", appearanceIdx, settingsIdx)
	}
	a.openAppearance()
	if !a.appearanceOpen || a.settingsOpen {
		t.Fatalf("openAppearance from Settings: appearanceOpen=%v settingsOpen=%v", a.appearanceOpen, a.settingsOpen)
	}

	// 7. Escape dismisses the Appearance dialog.
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.appearanceOpen {
		t.Fatal("Escape left Appearance dialog open")
	}
}

// Clicking the GitHub repository link at the bottom of Settings opens the
// project's GitHub page.
func TestSettingsGitHubLinkOpensRepo(t *testing.T) {
	orig := openExternal
	defer func() { openExternal = orig }()
	var opened string
	openExternal = func(url string) error {
		opened = url
		return nil
	}

	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.settingsView, 560, 2200)
	tt.Frame()
	if err := tt.Click("前往 GitHub"); err != nil {
		t.Fatalf("click 前往 GitHub: %v", err)
	}
	if opened != githubRepoURL {
		t.Fatalf("opened URL = %q, want %q", opened, githubRepoURL)
	}
}

// Structural ownership gate: every UI beautification field in
// appearanceSettingFields must exist on settings, be controlled exclusively in
// ui_appearance.go, and never be referenced in ui_settings.go. Any new setting
// mutated in ui_appearance.go must also be registered in appearanceSettingFields.
func TestAppearanceSettingsOwnershipGate(t *testing.T) {
	fset := token.NewFileSet()
	parse := func(name string) *ast.File {
		t.Helper()
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		return f
	}

	settingsFile := parse("settings.go")
	appearanceFile := parse("ui_appearance.go")
	settingsUIFile := parse("ui_settings.go")

	// 1. Collect all field names declared on `type settings struct`.
	structFields := map[string]bool{}
	ast.Inspect(settingsFile, func(n ast.Node) bool {
		ts, ok := n.(*ast.TypeSpec)
		if !ok || ts.Name.Name != "settings" {
			return true
		}
		st, ok := ts.Type.(*ast.StructType)
		if !ok {
			return false
		}
		for _, field := range st.Fields.List {
			for _, name := range field.Names {
				structFields[name.Name] = true
			}
		}
		return false
	})
	if len(structFields) == 0 {
		t.Fatal("failed to locate fields of type settings struct in settings.go")
	}

	// 2. Validate registry entries exist on settings and have no duplicates.
	registered := map[string]bool{}
	for _, name := range appearanceSettingFields {
		if !structFields[name] {
			t.Fatalf("appearanceSettingFields contains unknown settings field %q", name)
		}
		if registered[name] {
			t.Fatalf("appearanceSettingFields contains duplicate field %q", name)
		}
		registered[name] = true
	}

	// Helper to find `s.<Field>` / `a.settings.<Field>` references.
	isSettingsSelector := func(sel *ast.SelectorExpr) (string, bool) {
		if !structFields[sel.Sel.Name] {
			return "", false
		}
		switch x := sel.X.(type) {
		case *ast.Ident:
			if x.Name == "s" {
				return sel.Sel.Name, true
			}
		case *ast.SelectorExpr:
			if x.Sel.Name == "settings" {
				return sel.Sel.Name, true
			}
		}
		return "", false
	}

	// 3. Every registered beautification field must be bound or assigned in ui_appearance.go,
	// and every settings field bound or assigned in ui_appearance.go must be registered.
	boundInAppearance := map[string]bool{}
	ast.Inspect(appearanceFile, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range node.Lhs {
				if sel, ok := lhs.(*ast.SelectorExpr); ok {
					if field, ok := isSettingsSelector(sel); ok {
						boundInAppearance[field] = true
					}
				}
			}
		case *ast.UnaryExpr:
			if node.Op == token.AND {
				if sel, ok := node.X.(*ast.SelectorExpr); ok {
					if field, ok := isSettingsSelector(sel); ok {
						boundInAppearance[field] = true
					}
				}
			}
		}
		return true
	})
	for field := range registered {
		if !boundInAppearance[field] {
			t.Errorf("registered beautification setting %q is not controlled in ui_appearance.go", field)
		}
	}
	for field := range boundInAppearance {
		if !registered[field] {
			t.Errorf("settings field %q is controlled in ui_appearance.go but missing from appearanceSettingFields", field)
		}
	}

	// 4. Zero registered beautification fields may appear in ui_settings.go.
	ast.Inspect(settingsUIFile, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if field, ok := isSettingsSelector(sel); ok && registered[field] {
			pos := fset.Position(sel.Pos())
			t.Errorf("beautification setting %q leaked into %s:%d; move it to ui_appearance.go", field, pos.Filename, pos.Line)
		}
		return true
	})
}

// With NM_FRAMES set, saves visual audit screenshots of the account menu with
// the new 界面… entry and the standalone 界面 dialog in light and dark themes.
func TestAppearanceVisualAuditFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	save := func(name string, tt *ui.Tester) {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}

	checks, downloads, checked := true, false, 0
	defer fakeUpdater(&checks, &downloads, &checked)()
	for _, dark := range []bool{false, true} {
		suffix := "light"
		if dark {
			suffix = "dark"
		}
		a := newTestApp()
		a.settings = defaultSettings()
		a.profile = &netease.Profile{UserID: 1, Nickname: "小明"}
		a.updates = true
		tt := ui.NewTester(a.view, 1180, 820)
		tt.SetDark(dark)
		tt.Frame()
		_ = tt.Click("小明")
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		save("appearance-menu-"+suffix, tt)

		_ = tt.Click("界面…")
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		save("appearance-dialog-"+suffix, tt)

		a.openSettings()
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		save("settings-top-"+suffix, tt)

		tt.Scroll(590, 410, 0, 1200)
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		save("settings-bottom-"+suffix, tt)
	}
}
