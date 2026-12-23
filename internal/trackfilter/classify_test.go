package trackfilter

import (
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

// Classify flags single mills and explicit AI markers while sparing human catalogs.
func TestClassifyArtistAI(t *testing.T) {
	day := int64(24 * time.Hour / time.Millisecond)
	base := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC).UnixMilli()

	makeAlbums := func(n int, gapDays int, size int, company string) []netease.AlbumRelease {
		out := make([]netease.AlbumRelease, n)
		for i := range n {
			typ := "Single"
			if size > 2 {
				typ = "专辑"
			}
			out[i] = netease.AlbumRelease{
				ID:          int64(i + 1),
				Name:        "Track",
				PublishTime: base - int64(i*gapDays)*day,
				Size:        size,
				Company:     company,
				Type:        typ,
			}
		}
		return out
	}

	// 1. AI bulk factory (15 unlabeled singles in 15 days).
	if ai, _ := Classify(&netease.ArtistSnapshot{
		ID: 1, Name: "AI Mill", MusicSize: 2391, AlbumSize: 1203,
		Albums: makeAlbums(15, 1, 2, ""),
	}); !ai {
		t.Error("expected high-frequency unlabeled single factory to be flagged as AI")
	}

	// 2. Short-term burst of 6 unlabeled singles within 30 days.
	if ai, _ := Classify(&netease.ArtistSnapshot{
		ID: 2, Name: "New AI", MusicSize: 12, AlbumSize: 6,
		Albums: makeAlbums(6, 4, 2, ""),
	}); !ai {
		t.Error("expected 6 unlabeled singles within 30 days to be flagged as AI")
	}

	// 3. Explicit AI keyword in bio / album name.
	if ai, _ := Classify(&netease.ArtistSnapshot{
		ID: 3, Name: "Suno Creator", BriefDesc: "使用 Suno 制作原创音乐",
		Albums: makeAlbums(2, 30, 1, ""),
	}); !ai {
		t.Error("expected explicit Suno tag to be flagged as AI")
	}

	// 4. LLM markdown formatting artifact + rapid unlabeled singles.
	if ai, _ := Classify(&netease.ArtistSnapshot{
		ID: 4, Name: "GPT Bio", BriefDesc: "简介\n⸻\n**平台合作：**已入驻",
		Albums: makeAlbums(5, 10, 2, ""),
	}); !ai {
		t.Error("expected LLM bio artifact with rapid unlabeled singles to be flagged as AI")
	}

	// 5. Must NOT flag "audio" as "udio".
	if ai, reason := Classify(&netease.ArtistSnapshot{
		ID: 5, Name: "Studio Band", BriefDesc: "High resolution audio studio recording",
		Albums: makeAlbums(3, 180, 10, "Indie Records"),
	}); ai {
		t.Errorf("false positive on 'audio': %s", reason)
	}

	// 6. Must NOT flag prolific jazz catalog (e.g. Bill Evans: 903 albums, multi-track, signed).
	if ai, reason := Classify(&netease.ArtistSnapshot{
		ID: 6, Name: "Bill Evans", MusicSize: 14759, AlbumSize: 903,
		Albums: makeAlbums(15, 30, 14, "Riverside"),
	}); ai {
		t.Errorf("false positive on prolific jazz artist: %s", reason)
	}

	// 7. Must NOT flag slow-releasing unlabeled indie band.
	if ai, reason := Classify(&netease.ArtistSnapshot{
		ID: 7, Name: "Indie Band", MusicSize: 24, AlbumSize: 3,
		Albums: makeAlbums(3, 600, 8, ""),
	}); ai {
		t.Errorf("false positive on indie band: %s", reason)
	}
}

// Non-ASCII Latin letters such as "á" in "Cláudio" stay part of the word so
// they do not falsely match "udio", while CJK-adjacent AI keywords still match.
func TestClassifyRespectsUnicodeWordBoundaries(t *testing.T) {
	for _, bio := range []string{"Cláudio Arrau plays Chopin", "Gravação de áudio ao vivo"} {
		if ai, reason := Classify(&netease.ArtistSnapshot{ID: 8, BriefDesc: bio}); ai {
			t.Errorf("false positive on %q: %s", bio, reason)
		}
	}
	if ai, _ := Classify(&netease.ArtistSnapshot{ID: 9, BriefDesc: "用suno创作的独立单曲"}); !ai {
		t.Error("expected CJK-adjacent 'suno' tag to still be flagged")
	}
}
