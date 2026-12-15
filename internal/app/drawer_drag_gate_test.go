package app

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

const (
	// drawerDragTargetFPS is the minimum sustained frame rate required while
	// dragging the Now Playing queue/comments floating drawer.
	drawerDragTargetFPS = 120
	// drawerDragFrameBudgetMs is the per-frame budget at 120 FPS (1000 / 120).
	drawerDragFrameBudgetMs = 1000.0 / drawerDragTargetFPS
	// drawerDragAvgBudgetMs keeps average UI CPU time well below half the
	// 120 FPS budget so GPU presentation and desktop composition still have
	// ample headroom on real displays.
	drawerDragAvgBudgetMs = 4.0
)

func newDrawerDragGateApp(nTracks, nHot, nLatest int, more bool) (*app, *int, func()) {
	fetches := 0
	oldFetch := threadComments
	threadComments = func(thread string, offset, limit int) (*netease.Comments, error) {
		fetches++
		return &netease.Comments{Total: 1499, More: false}, nil
	}

	a := newTestApp()
	a.settings = defaultSettings()
	tracks := make([]netease.Track, nTracks)
	for i := range tracks {
		tracks[i] = netease.Track{
			ID:       int64(i + 1),
			Name:     fmt.Sprintf("Track %d - 歌曲名称", i+1),
			Artists:  []netease.Artist{{ID: int64(i + 1), Name: fmt.Sprintf("Artist %d", i+1)}},
			Album:    netease.Album{ID: int64(i + 1), Name: "Album"},
			Duration: 240000,
		}
	}
	a.pl.Cue(tracks)
	a.pl.SetLyrics(nil)

	hot := make([]netease.Comment, nHot)
	for i := range hot {
		hot[i] = netease.Comment{
			ID:         int64(1000 + i),
			Content:    fmt.Sprintf("听得我想在工位抖臀，但是我坐太久，热门评论内容 %d。", i+1),
			Time:       time.Now().Add(-time.Duration(i+1) * time.Hour).UnixMilli(),
			LikedCount: 2350 - i,
		}
		hot[i].User.Nickname = fmt.Sprintf("热评用户%d", i+1)
		hot[i].IPLocation.Location = "上海"
		if i%3 == 0 {
			hot[i].BeReplied = make([]struct {
				User struct {
					Nickname string `json:"nickname"`
				} `json:"user"`
				Content string `json:"content"`
			}, 1)
			hot[i].BeReplied[0].User.Nickname = "被回复的人"
			hot[i].BeReplied[0].Content = "单曲循环一整天！"
		}
	}
	latest := make([]netease.Comment, nLatest)
	for i := range latest {
		latest[i] = netease.Comment{
			ID:         int64(2000 + i),
			Content:    fmt.Sprintf("这是一条普通测试评论内容 %d，用来验证拖动抽屉时的 120 FPS 门禁。", i+1),
			Time:       time.Now().Add(-time.Duration(i+1) * time.Minute).UnixMilli(),
			LikedCount: i * 3,
		}
		latest[i].User.Nickname = fmt.Sprintf("最新用户%d", i+1)
		latest[i].IPLocation.Location = "北京"
	}
	a.comments = commentState{
		track:  tracks[0].ID,
		thread: tracks[0].Thread(),
		hot:    hot,
		latest: latest,
		total:  1499,
		more:   more,
		loaded: true,
	}
	a.nowPlaying, a.npPane = true, paneQueue
	return a, &fetches, func() { threadComments = oldFetch }
}

// Structural gate: Now Playing's floating drawer must never nest a Scroll
// container around its virtualized lists or revert queuePane/commentsPane to
// unvirtualized loops that break 120 FPS dragging.
func TestNowPlayingDrawerDragStructuralGate(t *testing.T) {
	fset := token.NewFileSet()
	parseFunc := func(file, fnName string) *ast.FuncDecl {
		t.Helper()
		f, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == fnName {
				return fn
			}
		}
		t.Fatalf("%s missing func %s", file, fnName)
		return nil
	}
	hasCall := func(fn *ast.FuncDecl, pkg, name string) bool {
		found := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if ok && id.Name == pkg && sel.Sel.Name == name {
				found = true
				return false
			}
			return true
		})
		return found
	}
	hasRangeLoop := func(fn *ast.FuncDecl) bool {
		found := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if _, ok := n.(*ast.RangeStmt); ok {
				found = true
				return false
			}
			return true
		})
		return found
	}

	drawerListFn := parseFunc("ui_immersive.go", "drawerList")
	if hasCall(drawerListFn, "ui", "Scroll") {
		t.Fatal("drawerList must not wrap panes in ui.Scroll; nested scrolling breaks virtualization and comment pagination")
	}

	queuePaneFn := parseFunc("ui_nowplaying.go", "queuePane")
	if !hasCall(queuePaneFn, "ui", "List") {
		t.Fatal("queuePane must use virtualized ui.List")
	}
	if hasRangeLoop(queuePaneFn) {
		t.Fatal("queuePane must not iterate the entire queue outside ui.List")
	}

	commentsPaneFn := parseFunc("ui_comments.go", "commentsPane")
	if !hasCall(commentsPaneFn, "ui", "List") {
		t.Fatal("commentsPane must use virtualized ui.List")
	}
	if hasCall(commentsPaneFn, "ui", "Scroll") {
		t.Fatal("commentsPane must not use unvirtualized ui.Scroll")
	}
	if hasRangeLoop(commentsPaneFn) {
		t.Fatal("commentsPane must not iterate all loaded comments outside ui.List")
	}
}

// Deterministic 120 Hz work gate: dragging the drawer for 1 full second at
// 120 Hz must keep O(1) virtualized work regardless of queue/comment count,
// trigger zero unsolicited comment fetches, and keep the backdrop cached.
func TestNowPlayingDrawerDrag120HzWorkGate(t *testing.T) {
	run := func(nTracks, nHot, nLatest int) (texts int, qSpan, cSpan, buildsPerMove int) {
		a, fetches, cleanup := newDrawerDragGateApp(nTracks, nHot, nLatest, true)
		defer cleanup()

		builds := 0
		tt := ui.NewTester(func(c *ui.Context) { builds++; a.view(c) }, 1200, 800)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()

		grip, ok := tt.Find("移动更多面板")
		if !ok {
			t.Fatal("no panel grip")
		}
		backdropPaintedAt := a.backdropCache.at
		x, y := grip.X+grip.W/2, grip.Y+grip.H/2
		tt.Press(x, y)

		const (
			frames = drawerDragTargetFPS // 1 full second at 120 Hz
			stepDt = time.Second / drawerDragTargetFPS
		)
		buildsBefore := builds
		var curX, curY float32 = x, y
		for i := 1; i <= frames; i++ {
			tt.Advance(stepDt)
			// Sweep back and forth smoothly within bounds at 120 Hz.
			dx := float32(2)
			dy := float32(-1)
			if i > frames/2 {
				dx, dy = -2, 1
			}
			curX += dx
			curY += dy
			tt.Move(curX, curY)
		}
		buildsDuring := builds - buildsBefore
		tt.Release(curX, curY)
		tt.Advance(time.Second)
		tt.Frame()

		if *fetches != 0 {
			t.Fatalf("dragging with %d tracks / %d comments triggered %d unsolicited comment fetches", nTracks, nHot+nLatest, *fetches)
		}
		if a.backdropCache.at != backdropPaintedAt {
			t.Fatal("dragging the drawer unexpectedly repainted the cached backdrop canvas")
		}
		qFirst, qLast := a.npDrawer.queueList.Visible()
		cFirst, cLast := a.comments.list.Visible()
		if qLast < qFirst || cLast < cFirst {
			t.Fatalf("unexpected empty visible ranges: queue=[%d,%d] comments=[%d,%d]", qFirst, qLast, cFirst, cLast)
		}
		if n := framesAt(a, tt, 0); n > 3 {
			t.Fatalf("settled drawer asked for %d idle frames/s, want <= 3", n)
		}
		return len(tt.Texts()), qLast - qFirst + 1, cLast - cFirst + 1, (buildsDuring + frames - 1) / frames
	}

	smallTexts, smallQ, smallC, smallBuilds := run(20, 10, 20)
	largeTexts, largeQ, largeC, largeBuilds := run(1000, 15, 500)

	if largeQ > 12 {
		t.Fatalf("1000-track queue visible window = %d rows, want <= 12", largeQ)
	}
	if largeC > 12 {
		t.Fatalf("515-comment list visible window = %d rows, want <= 12", largeC)
	}
	if largeBuilds > 2 {
		t.Fatalf("drawer drag ran %d build passes per 120 Hz move, want <= 2", largeBuilds)
	}
	// Scaling from 20 tracks + 30 comments to 1000 tracks + 515 comments must
	// not grow rendered text elements proportionally (O(1) viewport bound).
	if largeTexts > smallTexts+30 {
		t.Fatalf("drawer UI work grew with list size: small=%d texts, large=%d texts (want O(1) bounded)", smallTexts, largeTexts)
	}
	if smallQ > 12 || smallC > 12 || smallBuilds > 2 {
		t.Fatalf("baseline small drag exceeded bounds: q=%d c=%d builds/move=%d", smallQ, smallC, smallBuilds)
	}
}

var mygoFrameStatsRe = regexp.MustCompile(
	`mygo: frame (\d+) took ([0-9.]+) ms: build ([0-9.]+)(?: \((\d+) passes\))?, layout ([0-9.]+), paint ([0-9.]+), present ([0-9.]+) \([^)]*\), other ([0-9.]+); meanwhile the process made about ([0-9]+) allocations, ([0-9.]+) KB, ([0-9]+) text layouts;`,
)

type parsedFrameStat struct {
	frame       int
	passes      int
	buildMs     float64
	layoutMs    float64
	paintMs     float64
	presentMs   float64
	otherMs     float64
	allocs      int
	textLayouts int
}

func (f parsedFrameStat) uiCPUMs() float64 {
	return f.buildMs + f.layoutMs + f.paintMs + f.otherMs
}

// Helper subprocess invoked by TestNowPlayingDrawerDrag120FPSBudgetGate with
// MYGO_FRAME_STATS=all enabled at process startup so MyGo logs exact per-phase
// timings for every 120 Hz drag frame.
func TestNowPlayingDrawerDrag120FPSHelper(t *testing.T) {
	if os.Getenv("NM_DRAWER_120FPS_HELPER") != "1" {
		t.Skip("helper invoked by TestNowPlayingDrawerDrag120FPSBudgetGate")
	}
	a, _, cleanup := newDrawerDragGateApp(500, 15, 300, true)
	defer cleanup()

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	grip, ok := tt.Find("移动更多面板")
	if !ok {
		t.Fatal("no panel grip")
	}
	x, y := grip.X+grip.W/2, grip.Y+grip.H/2
	tt.Press(x, y)

	const (
		warmup = 6
		sample = 60
		stepDt = time.Second / drawerDragTargetFPS
	)
	curX, curY := x, y
	for i := 1; i <= warmup+sample; i++ {
		if i == warmup+1 {
			runtime.GC()
			fmt.Println("GATE_SAMPLE_BEGIN")
		}
		tt.Advance(stepDt)
		dx, dy := float32(3), float32(-1.5)
		if i > (warmup+sample)/2 {
			dx, dy = -3, 1.5
		}
		curX += dx
		curY += dy
		tt.Move(curX, curY)
	}
	fmt.Println("GATE_SAMPLE_END")
	tt.Release(curX, curY)
}

// Hard 120 FPS gate: measures per-frame UI CPU cost (build + layout + paint +
// other, excluding Tester's software raster present) over 60 consecutive 120 Hz
// drag moves on a 500-track / 315-comment drawer and fails if sustained frame
// time exceeds the 8.33 ms (120 FPS) frame budget.
func TestNowPlayingDrawerDrag120FPSBudgetGate(t *testing.T) {
	if raceDetectorEnabled {
		t.Skip("wall-time 120 FPS budget skipped under -race; deterministic work and structural gates still run")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("locate test binary: %v", err)
	}
	cmd := exec.Command(exe, "-test.run=^TestNowPlayingDrawerDrag120FPSHelper$", "-test.v")
	cmd.Env = append(os.Environ(), "MYGO_FRAME_STATS=all", "NM_DRAWER_120FPS_HELPER=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("120 FPS helper failed: %v\n%s", err, out)
	}

	inSample := false
	var frames []parsedFrameStat
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "GATE_SAMPLE_BEGIN") {
			inSample = true
			continue
		}
		if strings.Contains(line, "GATE_SAMPLE_END") {
			break
		}
		if !inSample {
			continue
		}
		m := mygoFrameStatsRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		parseF := func(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }
		parseI := func(s string) int { v, _ := strconv.Atoi(s); return v }
		passes := 1
		if m[4] != "" {
			passes = parseI(m[4])
		}
		frames = append(frames, parsedFrameStat{
			frame:       parseI(m[1]),
			passes:      passes,
			buildMs:     parseF(m[3]),
			layoutMs:    parseF(m[5]),
			paintMs:     parseF(m[6]),
			presentMs:   parseF(m[7]),
			otherMs:     parseF(m[8]),
			allocs:      parseI(m[9]),
			textLayouts: parseI(m[11]),
		})
	}
	if len(frames) < 50 {
		t.Fatalf("captured only %d drag frames from MYGO_FRAME_STATS (want >= 50):\n%s", len(frames), out)
	}

	uiTimes := make([]float64, len(frames))
	allocs := make([]int, len(frames))
	var sumUI float64
	totalTextLayouts := 0
	for i, f := range frames {
		uiMs := f.uiCPUMs()
		uiTimes[i] = uiMs
		allocs[i] = f.allocs
		sumUI += uiMs
		totalTextLayouts += f.textLayouts
	}
	slices.Sort(uiTimes)
	slices.Sort(allocs)

	p50 := uiTimes[len(uiTimes)/2]
	p75 := uiTimes[(len(uiTimes)*75)/100]
	p95 := uiTimes[(len(uiTimes)*95)/100]
	avg := sumUI / float64(len(frames))
	medianAllocs := allocs[len(allocs)/2]

	t.Logf("120 FPS drawer drag gate (%d frames, 500 tracks + 315 comments): avg=%.2f ms (%.0f FPS), p50=%.2f ms, p75=%.2f ms, p95=%.2f ms (budget <= %.2f ms), medianAllocs=%d, textLayouts=%d",
		len(frames), avg, 1000.0/max(avg, 0.01), p50, p75, p95, drawerDragFrameBudgetMs, medianAllocs, totalTextLayouts)

	if p50 > drawerDragAvgBudgetMs {
		t.Fatalf("drawer drag failed 120 FPS median headroom gate: p50 UI CPU = %.2f ms (%.1f FPS), exceeds %.2f ms budget",
			p50, 1000.0/p50, drawerDragAvgBudgetMs)
	}
	if p75 > drawerDragFrameBudgetMs {
		t.Fatalf("drawer drag failed 120 FPS sustained gate: p75 UI CPU = %.2f ms (%.1f FPS), exceeds %.2f ms (120 FPS) budget",
			p75, 1000.0/p75, drawerDragFrameBudgetMs)
	}
	if avg > drawerDragFrameBudgetMs {
		t.Fatalf("drawer drag failed 120 FPS average gate: avg UI CPU = %.2f ms (%.1f FPS), exceeds %.2f ms (120 FPS) budget",
			avg, 1000.0/avg, drawerDragFrameBudgetMs)
	}
	if totalTextLayouts != 0 {
		t.Fatalf("steady drawer drag triggered %d text layouts, want 0", totalTextLayouts)
	}
	if medianAllocs > 1500 {
		t.Fatalf("steady drawer drag median allocations = %d/frame, want <= 1500", medianAllocs)
	}
}
