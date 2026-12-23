package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/plugins/updater/cloudmusic"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/announcement"
)

type updatePreview struct {
	updatefront.Session
	v         updatefront.View
	responses []updatefront.Action
	prompt    int
	auto      bool
}

func (s *updatePreview) Current() (updatefront.View, <-chan struct{}) { return s.v, nil }
func (s *updatePreview) Texts() updatefront.Texts {
	return updatefront.Texts{AutomaticDownloads: updateCopy.AutomaticDownloads}
}
func (s *updatePreview) Fit(_, _ int) {}
func (s *updatePreview) Respond(prompt int, action updatefront.Action, auto bool) {
	s.responses = append(s.responses, action)
	s.prompt, s.auto = prompt, auto
}

func releasePreview(notes string) *updatePreview {
	return &updatePreview{v: updatefront.View{
		Prompt: 1, Release: true, Title: fmt.Sprintf(updateCopy.Available, "MyGo 云音乐"),
		Message: fmt.Sprintf(updateCopy.AvailableMessage, "MyGo 云音乐", "0.1.16", "0.1.15"),
		Notes:   updatefront.Parse(notes), Checkbox: true,
		Buttons: []updatefront.Button{
			{Action: "skip", Label: updateCopy.Skip, Aside: true},
			{Action: "later", Label: updateCopy.RemindLater, Cancel: true},
			{Action: "install", Label: updateCopy.Install, Default: true},
		},
	}}
}

// Old feeds keep their first change, while a release greeting moves into the header only once.
func TestUpdateGreeting(t *testing.T) {
	for _, prefix := range []string{"", announcement.DefaultOpening + "\n\n"} {
		greeting, notes := updateGreeting(updatefront.Parse(prefix + "- 保留原有图标"))
		if !announcement.IsOpening(greeting) || len(notes) != 1 || notes[0].Kind != updatefront.List {
			t.Fatalf("opening or first change lost: %q, %+v", greeting, notes)
		}
	}
	if greeting, notes := updateGreeting(nil); !announcement.IsOpening(greeting) || len(notes) != 0 {
		t.Fatal("empty feed didn't get a local greeting")
	}
}

// Each update prompt sends its checkbox and action once, even during a download transition.
func TestUpdateWindowResponses(t *testing.T) {
	s := releasePreview(strings.Repeat("- **更新** 一条可滚动的说明\n", 50))
	w := &updateWindow{app: newTestApp(), s: s}
	tt := ui.NewTester(w.view, 620, 440)
	tt.Frame()
	tt.Scroll(300, 230, 0, 800)
	tt.Frame()
	for _, label := range []string{updateCopy.AutomaticDownloads, updateCopy.Install} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(s.responses) != 1 || s.responses[0] != "install" || s.prompt != 1 || !s.auto {
		t.Fatalf("install: %+v", s)
	}
	s.v.Prompt++
	s.v.Buttons = []updatefront.Button{{Action: "cancel", Label: "取消", Cancel: true, Disabled: true}}
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if len(s.responses) != 1 {
		t.Fatal("Escape cancelled a non-cancellable installation")
	}
	s.v = releasePreview("更新").v
	s.v.Prompt = 3
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if len(s.responses) != 2 || s.responses[1] != "later" || s.auto || s.prompt != 3 {
		t.Fatalf("later: %+v", s)
	}
}

// Save the current changelog in both themes and representative compact update states.
func TestUpdateWindowFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	data, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.SplitN(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n## ", 3)
	_, notes, _ := strings.Cut(parts[1], "\n")
	s := releasePreview(notes)
	w := &updateWindow{app: newTestApp(), s: s}
	save := func(name string, dark bool, width, height int) {
		t.Helper()
		tt := ui.NewTester(w.view, width, height)
		tt.SetDark(dark)
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, "update-"+name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	save("release", false, 620, 440)
	save("release-dark", true, 620, 440)
	s.v = updatefront.View{Prompt: 2, Title: "正在下载更新…", Bar: true, Progress: 0.63, Message: "12.6 MB / 20 MB", Buttons: []updatefront.Button{{Action: "cancel", Label: "取消", Cancel: true}}}
	save("progress", false, 480, updateStatusHeight(s.v))
	s.v = updatefront.View{Prompt: 3, Title: updateCopy.Error, Message: "检查更新时出错，请稍后再试。", Detail: "网络连接超时。请检查网络连接，或稍后再试。", Buttons: []updatefront.Button{{Action: "ok", Label: updateCopy.OK, Default: true}}}
	save("error", true, 480, updateStatusHeight(s.v))
}
