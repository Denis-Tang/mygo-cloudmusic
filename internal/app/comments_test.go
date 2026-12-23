package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The count the panel's head shows holds the last song's while the next
// one's loads, for it to roll from one to the other, and goes once the
// next song turns out to have none.
func TestCommentCountHoldsWhileLoading(t *testing.T) {
	a, tt, _ := coverApp(t)
	a.comments = commentState{track: 2, loaded: true, total: 128}
	a.commentCount() // what the panel's head reads, as it shows
	tt.Frame()
	a.pl.Next()
	a.comments = commentState{track: 3, loading: true}
	tt.Frame()
	if got := a.commentsTab(); got != "评论 128" {
		t.Fatalf("the head read %q as the next song's loads", got)
	}
	a.comments.loading, a.comments.loaded, a.comments.total = false, true, 96
	tt.Frame()
	if got := a.commentsTab(); got != "评论 96" {
		t.Errorf("the head read %q once loaded", got)
	}
	a.pl.Next()
	a.comments = commentState{track: 1, loaded: true}
	tt.Advance(time.Second)
	tt.Frame()
	if got := a.commentsTab(); got != "评论" {
		t.Errorf("a song without comments reads %q", got)
	}
}

// Now Playing shows an episode's comments, the episode's and not its
// audio's, under a tab of their own beside what it is about, which stays
// chosen as the frames go.
func TestEpisodeComments(t *testing.T) {
	asked := make(chan string, 4)
	threadComments = func(thread string, offset, limit int) (*netease.Comments, error) {
		asked <- thread
		return &netease.Comments{}, nil
	}
	defer func() { threadComments = netease.ThreadComments }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 13, Name: "第一期", ProgramID: 3, PodcastID: 5, Duration: 600000}})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	if thread := wait(t, asked, "the comments"); thread != "A_DJ_1_3" {
		t.Fatalf("asked for the comments of %s", thread)
	}
	if a.npPane != paneProgram {
		t.Fatalf("opened on pane %d", a.npPane)
	}
	// An episode's comments open beside what it is about, the drawers of
	// its program, rather than the [...] of a song's.
	a.npPane = paneComments
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if a.npPane != paneComments {
		t.Errorf("on pane %d", a.npPane)
	}
}

// 赞 on a comment likes it at once, counting the listener in where it is
// hot and where it is latest, and asks NetEase to; again, it unlikes it.
func TestLikeComment(t *testing.T) {
	type call struct {
		thread string
		id     int64
		like   bool
	}
	calls := make(chan call, 4)
	likeComment = func(thread string, id int64, like bool) error { calls <- call{thread, id, like}; return nil }
	defer func() { likeComment = netease.LikeComment }()
	a, tt, _ := coverApp(t)
	a.profile = &netease.Profile{UserID: 1}
	cm := netease.Comment{ID: 9, Content: "好听", LikedCount: 41}
	a.comments = commentState{track: 2, thread: "R_SO_4_2", loaded: true, total: 1, hot: []netease.Comment{cm}, latest: []netease.Comment{cm}}
	a.npPane = paneComments
	tt.Frame()
	if err := tt.Click("赞"); err != nil {
		t.Fatal(err)
	}
	if c := wait(t, calls, "the like"); c != (call{"R_SO_4_2", 9, true}) {
		t.Errorf("asked NetEase for %+v", c)
	}
	for _, cm := range []netease.Comment{a.comments.hot[0], a.comments.latest[0]} {
		if !cm.Liked || cm.LikedCount != 42 {
			t.Fatalf("liked %v by %d", cm.Liked, cm.LikedCount)
		}
	}
	tt.Frame()
	if err := tt.Click("取消赞"); err != nil {
		t.Fatal(err)
	}
	if c := wait(t, calls, "the unlike"); c.like {
		t.Error("liked again")
	}
	for _, cm := range []netease.Comment{a.comments.hot[0], a.comments.latest[0]} {
		if cm.Liked || cm.LikedCount != 41 {
			t.Errorf("unliked: liked %v by %d", cm.Liked, cm.LikedCount)
		}
	}
}

// Opening the Now Playing drawer used to nest commentsPane's Scroll inside
// drawerList's Scroll, expanding it to full height and fetching every page
// immediately without scrolling.
func TestCommentsWaitForScrollToLoadMore(t *testing.T) {
	fetches := make(chan int, 8)
	oldFetch := threadComments
	threadComments = func(thread string, offset, limit int) (*netease.Comments, error) {
		fetches <- offset
		return &netease.Comments{Total: 1499, More: true}, nil
	}
	defer func() { threadComments = oldFetch }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	hot := make([]netease.Comment, 15)
	for i := range hot {
		hot[i] = netease.Comment{ID: int64(100 + i), Content: "热评内容"}
	}
	latest := make([]netease.Comment, 30)
	for i := range latest {
		latest[i] = netease.Comment{ID: int64(200 + i), Content: "最新评论内容"}
	}
	a.comments = commentState{
		track:  1,
		thread: "R_SO_4_1",
		hot:    hot,
		latest: latest,
		total:  1499,
		more:   true,
		loaded: true,
	}
	a.nowPlaying, a.npPane = true, paneQueue
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	select {
	case off := <-fetches:
		t.Fatalf("fetched next page at offset %d without scrolling", off)
	default:
	}

	a.comments.list.ScrollToEnd()
	tt.Frame()
	tt.Frame()
	if off := wait(t, fetches, "next comments page"); off != len(latest) {
		t.Errorf("scrolled to end fetched offset %d, want %d", off, len(latest))
	}
}

// Opening Now Playing on a local or Bilibili track (negative ID) skips NetEase
// comment fetches instead of requesting fake negative song threads.
func TestLocalTrackSkipsNetEaseComments(t *testing.T) {
	called := false
	threadComments = func(thread string, offset, limit int) (*netease.Comments, error) {
		called = true
		return &netease.Comments{}, nil
	}
	defer func() { threadComments = netease.ThreadComments }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: -42, Name: "本地歌曲", Duration: 180000}})
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if called {
		t.Fatal("local track triggered NetEase threadComments request")
	}
	if !a.comments.loaded {
		t.Fatal("local track comments state should be marked loaded")
	}
}

