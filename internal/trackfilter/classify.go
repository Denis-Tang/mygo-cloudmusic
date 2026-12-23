package trackfilter

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"netease-music-mygo/internal/netease"
)

// Classify evaluates an artist's release cadence, label coverage, and
// metadata signals to detect AI bulk-upload factories without penalizing
// prolific human artists (such as jazz/classical reissues or signed artists).
func Classify(snap *netease.ArtistSnapshot) (bool, string) {
	if snap == nil {
		return false, ""
	}
	if kw := matchExplicitAIMark(snap.BriefDesc); kw != "" {
		return true, "歌手简介含 AI 标记：" + kw
	}
	for _, al := range snap.Albums {
		if kw := matchExplicitAIMark(al.Description); kw != "" {
			return true, "专辑简介含 AI 标记：" + kw
		}
		if kw := matchExplicitAIMark(al.Name); kw != "" {
			return true, "专辑名含 AI 标记：" + kw
		}
	}

	var dates []int64
	singles := 0
	noCompany := 0
	total := len(snap.Albums)
	if total == 0 {
		return false, ""
	}
	for _, al := range snap.Albums {
		if al.PublishTime != 0 {
			dates = append(dates, al.PublishTime)
		}
		if al.Size <= 2 || strings.EqualFold(al.Type, "Single") {
			singles++
		}
		if strings.TrimSpace(al.Company) == "" {
			noCompany++
		}
	}
	singleRatio := float64(singles) / float64(total)
	noCompanyRatio := float64(noCompany) / float64(total)

	// Protect signed artists and multi-track album catalogs (e.g. jazz/OST).
	if noCompanyRatio < 0.70 || singleRatio < 0.75 {
		return false, ""
	}

	slices.Sort(dates)
	var avgGapDays float64 = -1
	recent30dSingles := 0
	if len(dates) >= 2 {
		latest := dates[len(dates)-1]
		spanDays := float64(latest-dates[0]) / float64(24*time.Hour/time.Millisecond)
		avgGapDays = spanDays / float64(len(dates)-1)
		cutoff30d := latest - int64(30*24*time.Hour/time.Millisecond)
		for _, al := range snap.Albums {
			if al.PublishTime != 0 && al.PublishTime >= cutoff30d && (al.Size <= 2 || strings.EqualFold(al.Type, "Single")) {
				recent30dSingles++
			}
		}
	}

	// Rule A: Sustained single-release factory cadence (e.g. 10+ recent singles
	// averaging <= 5.5 days apart without a label).
	if len(dates) >= 10 && singleRatio >= 0.80 && avgGapDays >= 0 && avgGapDays <= 5.5 {
		return true, "高频无厂牌单曲流水线"
	}

	// Rule B: Short-term burst of 6+ unlabeled singles within 30 days.
	if recent30dSingles >= 6 && singleRatio >= 0.80 {
		return true, "30 天内密集发布无厂牌单曲"
	}

	// Rule C: Massive unlabeled single-only catalog (80+ albums averaging <= 2.3
	// tracks each), distinct from prolific human catalogs like jazz reissues.
	if snap.AlbumSize >= 80 && snap.MusicSize > 0 && singleRatio >= 0.85 {
		tracksPerAlbum := float64(snap.MusicSize) / float64(snap.AlbumSize)
		if tracksPerAlbum <= 2.3 {
			return true, "海量无厂牌纯单曲曲库"
		}
	}

	// Rule D: LLM markdown artifacts in bio combined with frequent unlabeled singles.
	if hasLLMFormattingArtifact(snap.BriefDesc) && len(dates) >= 4 && avgGapDays >= 0 && avgGapDays <= 14 {
		return true, "高频单曲且简介含大模型格式残留"
	}

	return false, ""
}

// matchExplicitAIMark checks for clear AI-music tags while respecting Latin
// word boundaries so words like "audio" or "Cláudio" never match "udio".
func matchExplicitAIMark(text string) string {
	if text == "" {
		return ""
	}
	lower := strings.ToLower(text)
	cnTerms := []string{"ai生成", "ai 作曲", "ai作曲", "ai作词", "ai演唱", "ai翻唱", "ai音乐", "海绵音乐", "网易天音", "天工音乐"}
	for _, term := range cnTerms {
		if strings.Contains(lower, term) {
			return term
		}
	}
	wordTerms := []string{"suno", "udio", "aigc"}
	for _, term := range wordTerms {
		if containsWord(lower, term) {
			return term
		}
	}
	return ""
}

func containsWord(s, word string) bool {
	isWord := func(r rune) bool {
		return unicode.Is(unicode.Latin, r) || unicode.IsDigit(r)
	}
	for i := 0; i < len(s); {
		idx := strings.Index(s[i:], word)
		if idx < 0 {
			return false
		}
		start := i + idx
		end := start + len(word)
		leftOK := true
		if start > 0 {
			r, _ := utf8.DecodeLastRuneInString(s[:start])
			leftOK = !isWord(r)
		}
		rightOK := true
		if end < len(s) {
			r, _ := utf8.DecodeRuneInString(s[end:])
			rightOK = !isWord(r)
		}
		if leftOK && rightOK {
			return true
		}
		i = start + 1
	}
	return false
}

// hasLLMFormattingArtifact detects raw ChatGPT-style separators and markdown
// bold markers frequently pasted verbatim into AI-artist bios.
func hasLLMFormattingArtifact(text string) bool {
	if strings.Contains(text, "⸻") {
		return true
	}
	if strings.Count(text, "**") >= 2 && (strings.Contains(text, "：**") || strings.Contains(text, ":**")) {
		return true
	}
	return false
}
