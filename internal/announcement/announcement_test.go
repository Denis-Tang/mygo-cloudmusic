package announcement

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Check the current release in normal CI and the exact extracted payload before creating a draft.
func TestReleaseAnnouncement(t *testing.T) {
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(data), "\r\n", "\n")
	}
	var app struct{ Version string }
	if err := json.Unmarshal([]byte(read("../../mygo.json")), &app); err != nil {
		t.Fatal(err)
	}
	log := read("../../CHANGELOG.md")
	heading := "\n## " + app.Version + "\n"
	if app.Version == "" || strings.Count(log, heading) != 1 {
		t.Fatalf("CHANGELOG.md 必须有且仅有一个版本标题：## %s", app.Version)
	}
	_, section, _ := strings.Cut(log, heading)
	notes, _, _ := strings.Cut(section, "\n## ")
	if path := os.Getenv("NM_RELEASE_NOTES_FILE"); path != "" && strings.TrimSpace(read(path)) != strings.TrimSpace(notes) {
		t.Fatal("发布公告与 CHANGELOG.md 对应版本不一致")
	}
	if err := Check(notes); err != nil {
		t.Fatalf("%s：%v", app.Version, err)
	}
}

// A warm opening cannot mask a coercive body, and neutral security advice is still allowed.
func TestAnnouncementTone(t *testing.T) {
	for _, bad := range []string{
		"- 修复已知问题。", "谢谢！\n\n- 后果自负。", DefaultOpening,
		DefaultOpening + "\n\n- 请**立即**更新。", DefaultOpening + "\n\n- 再不更新，后果自负。",
	} {
		if Check(bad) == nil {
			t.Errorf("unexpectedly accepted %q", bad)
		}
	}
	if err := Check(DefaultOpening + "\r\n\r\n- 修复了一个安全问题，建议你在方便时更新。"); err != nil {
		t.Fatal(err)
	}
}
