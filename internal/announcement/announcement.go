// Package announcement defines the opening shared by the release gate and the update window.
package announcement

import (
	"fmt"
	"strings"
	"unicode"
)

const DefaultOpening = "谢谢你来听歌。更新不急，听完这首再说。"

// These are complete sentences, not keywords that can be tacked onto a demand.
func IsOpening(line string) bool {
	switch line {
	case DefaultOpening,
		"谢谢你一直在听，愿今天也有好歌相伴。",
		"很高兴又见到你。愿这次的小改动，让你听歌更自在。",
		"谢谢你把听歌的时间留给我们。想更新时，随时都可以。":
		return true
	}
	return false
}

// Check validates the actual notes sent to existing installations, including
// clients that predate the new update window.
func Check(notes string) error {
	notes = strings.TrimSpace(strings.ReplaceAll(notes, "\r\n", "\n"))
	opening, body, _ := strings.Cut(notes, "\n")
	if !IsOpening(opening) {
		return fmt.Errorf("公告首段请使用 internal/announcement 中的友好开场，例如：%s", DefaultOpening)
	}
	if !strings.HasPrefix(body, "\n") || strings.TrimSpace(body) == "" {
		return fmt.Errorf("开场后请空一行，说明这次更新给听歌的人带来什么变化")
	}
	// Ignore spacing and Markdown emphasis inside a phrase.
	plain := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) || strings.ContainsRune("*_`~", r) {
			return -1
		}
		return r
	}, body)
	for _, demand := range []string{"必须", "立即", "立刻", "赶紧", "赶快", "马上"} {
		if strings.Contains(plain, demand+"更新") || strings.Contains(plain, demand+"升级") {
			return fmt.Errorf("公告中请不要用「%s」催促更新，说明用户能得到的改善即可", demand)
		}
	}
	for _, phrase := range []string{"不更新就", "再不更新", "后果自负", "别再抱怨", "都是你的错", "还不快", "错过就没了"} {
		if strings.Contains(plain, phrase) {
			return fmt.Errorf("公告含有催促或责备措辞 %q，请说明变化并把选择留给用户", phrase)
		}
	}
	return nil
}
