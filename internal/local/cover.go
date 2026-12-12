package local

import (
	"net/url"
	"path/filepath"
	"strings"
)

const coverScheme = "file://"

// CoverURL names a local artwork file for the player and artwork cache.
func CoverURL(path string) string {
	return coverScheme + strings.ReplaceAll(filepath.ToSlash(path), "%", "%25")
}

// CoverPath returns the path named by CoverURL.
func CoverPath(coverURL string) (string, bool) {
	path, ok := strings.CutPrefix(coverURL, coverScheme)
	if !ok {
		return "", false
	}
	if decoded, err := url.PathUnescape(path); err == nil {
		path = decoded
	}
	// A standard file URL adds a slash before the Windows drive letter.
	if withoutSlash, ok := strings.CutPrefix(path, "/"); ok && filepath.VolumeName(withoutSlash) != "" && !strings.HasPrefix(path, "//") {
		path = withoutSlash
	}
	return filepath.FromSlash(path), true
}
