package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/player"
)

// newSongCache returns the cache of songs played, in the app's cache
// directory, or nil without one.
func newSongCache(mb int) *player.Cache {
	dir, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		return nil
	}
	return player.NewCache(filepath.Join(dir, "songs"), int64(mb)<<20)
}

// applyCacheLimit gives the cache the limit the settings say.
func (a *app) applyCacheLimit() {
	if cache := a.pl.Cache; cache != nil {
		limit := int64(a.settings.CacheMB) << 20
		go func() {
			cache.SetLimit(limit)
			a.measureCache()
		}()
	}
}

// measureCache finds how much the cache takes, on a goroutine, for the
// settings to show.
func (a *app) measureCache() {
	cache := a.pl.Cache
	if cache == nil {
		return
	}
	go func() {
		n := cache.Size()
		a.post(func() {
			a.cacheUsed = n
		})
	}()
}

func (a *app) clearCache() {
	// Drop cached whole-video audio references on the main thread and remove
	// the files off the UI thread alongside the NetEase song cache.
	biliDir, biliErr := biliAudioDir()
	if biliErr == nil && biliDir != "" {
		cleanBase := filepath.Clean(biliDir)
		cleanPrefix := cleanBase + string(filepath.Separator)
		for id, loc := range a.biliLocals {
			if loc.File == "" {
				continue
			}
			cleanFile := filepath.Clean(loc.File)
			if cleanFile == cleanBase || strings.HasPrefix(cleanFile, cleanPrefix) {
				delete(a.biliLocals, id)
			}
		}
	}
	cache := a.pl.Cache
	if cache != nil {
		a.cacheUsed = 0
	}
	go func() {
		if biliErr == nil && biliDir != "" {
			_ = os.RemoveAll(biliDir)
		}
		if cache != nil {
			cache.Clear()
			a.measureCache()
		}
	}()
}

// cacheUsage says how much the cache takes, once measured.
func (a *app) cacheUsage() string {
	switch n := a.cacheUsed; {
	case n < 0:
		return "正在计算已用空间…"
	case n >= 1<<30:
		return fmt.Sprintf("已用 %.1f GB", float64(n)/(1<<30))
	default:
		return fmt.Sprintf("已用 %d MB", n>>20)
	}
}
