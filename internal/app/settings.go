package app

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

// settings are the listener's choices, kept in settings.json in the user
// data directory.
type settings struct {
	// Notch shows the quick player around the notch: the listener turns
	// it on.
	Notch bool `json:"notch"`
	// NotchActivity shows the cover and the music's levels beside the
	// notch while music plays, which hides the menu bar there.
	NotchActivity bool `json:"notchActivity"`
	// NotchVirtual keeps a notch of the app's own showing at the top of a
	// display without one; else it shows only while the pointer asks.
	NotchVirtual bool `json:"notchVirtual"`
	// NotchGreeted says the notch showed itself, once, as the first song
	// played (greet).
	NotchGreeted bool `json:"notchGreeted"`
	// Quality is the level of the streams: standard, higher, exhigh,
	// lossless or hires.
	Quality string `json:"quality"`
	// Appearance is light, dark, or system to follow the system.
	Appearance string `json:"appearance"`
	// AccentColor selects an accent pair for light and dark themes.
	AccentColor string `json:"accentColor"`
	// ClassicIcon opts into the original record instead of the natural sign.
	ClassicIcon bool `json:"classicIcon"`
	// IconColor uses the accent palette independently; empty keeps the original gold.
	IconColor string `json:"iconColor,omitempty"`
	// PlaylistBackdrop shows a clean blurred cover backdrop behind playlist,
	// daily recommendation, album, and Bilibili playlist headers.
	PlaylistBackdrop bool `json:"playlistBackdrop"`
	// TopEdgeStyle chooses how the top navigation area blends over scrolling
	// pages: topEdgeMist (progressive blur & tinted mist) or topEdgeIslands
	// (frameless canvas with floating Liquid Glass control capsules).
	TopEdgeStyle string `json:"topEdgeStyle,omitempty"`
	// NowPlayingStyle chooses the visual design of the full-window Now Playing
	// stage: poster (default full-bleed cover), glass (Liquid Glass), or
	// cinema (Lyric Cinema).
	NowPlayingStyle string `json:"nowPlayingStyle,omitempty"`
	// Sidebar shows the sidebar of the pages; without it, the pages fill
	// the window, and a button of the page top's brings the sidebar back.
	Sidebar bool `json:"sidebar"`
	// SidebarWidth is the listener's chosen sidebar width in points; 0 uses
	// the default (fullSidebar).
	SidebarWidth float32 `json:"sidebarWidth,omitempty"`
	// Volume is where the volume was left, from 0 to 1.
	Volume float64 `json:"volume"`
	// Normalize evens out the loudness of tracks, by what NetEase
	// measured of each.
	Normalize bool `json:"normalize"`
	// HotComments shows a song's hot comments in its quiet parts, in
	// place of the lyrics (quietComment): the listener turns it on.
	HotComments bool `json:"hotComments"`
	// CoverTranslation shows the translation of the line the cover sings at.
	// The reading page keeps its own, whatever this says.
	CoverTranslation bool `json:"coverTranslation"`
	// AppIcon is where the app's icon shows on macOS (appIcons); elsewhere
	// it is always in the notification area.
	AppIcon string `json:"appIcon"`
	// Captions writes down episodes as they play, for their captions,
	// once the listener has downloaded the model.
	Captions bool `json:"captions"`
	// CacheMB is how many megabytes the songs kept on disk may take; 0
	// keeps none.
	CacheMB int `json:"cacheMB"`
	// LocalFolders are the folders of the listener's own music, listed
	// under 本地音乐.
	LocalFolders []string `json:"localFolders,omitempty"`
	// SearchHistory keeps submitted keywords, most recent first.
	SearchHistory []string `json:"searchHistory,omitempty"`
	// FilterDaily, FilterFM and FilterOther choose where the publish-date cutoff applies.
	FilterDaily bool `json:"filterDaily"`
	FilterFM    bool `json:"filterFM"`
	FilterOther bool `json:"filterOther"`
	// FilterAI enables smart artist-cadence and metadata AI-song filtering in
	// daily recommendations and personal FM.
	FilterAI bool `json:"filterAI"`
	// BlockedArtists holds artists the listener explicitly muted.
	BlockedArtists []blockedArtist `json:"blockedArtists,omitempty"`
	// CollectTo is where a Bilibili playlist is collected: here, on this
	// machine (collectHere), or on the site (collectCloud).
	CollectTo string `json:"collectTo"`
	// UpdateSeen is the newer version the listener opened the update window
	// for, which the account row no longer hints at.
	UpdateSeen string `json:"updateSeen,omitempty"`
	// MineOrder and SavedOrder are the order the sidebar lists the site's
	// playlists in: only this machine keeps it, the site never hears of it.
	MineOrder  []int64 `json:"mineOrder,omitempty"`
	SavedOrder []int64 `json:"savedOrder,omitempty"`
	// RecordHistory controls whether playback inside this client is saved to
	// lightweight local JSONL files under PathUserData/history (never uploaded).
	RecordHistory bool `json:"recordHistory"`
	// DismissedCampaigns remembers annual report campaign IDs whose promo banner
	// the listener dismissed; the report remains reachable in Settings during the
	// campaign window.
	DismissedCampaigns []string `json:"dismissedCampaigns,omitempty"`

	path string // where they were loaded from, and are saved to
}

func defaultSettings() settings {
	return settings{NotchActivity: true, Quality: "exhigh", Appearance: "system", AccentColor: defaultAccentID, PlaylistBackdrop: true, TopEdgeStyle: topEdgeMist, NowPlayingStyle: npStylePoster, Volume: 0.8, Normalize: true, AppIcon: "dock-and-menubar", CacheMB: 2048, Captions: true, Sidebar: true, FilterDaily: true, FilterFM: true, FilterAI: true, CollectTo: collectHere, RecordHistory: true}
}

// Top scroll edge visual styles selectable in Appearance settings.
const (
	topEdgeMist    = "mist"
	topEdgeIslands = "islands"
)

func (s settings) topEdgeStyle() string {
	if s.TopEdgeStyle == topEdgeIslands {
		return topEdgeIslands
	}
	return topEdgeMist
}

// Now Playing stage styles selectable in Appearance settings and live inside Now Playing.
const (
	npStylePoster = "poster"
	npStyleGlass  = "glass"
	npStyleCinema = "cinema"
)

func (s settings) nowPlayingStyle() string {
	switch s.NowPlayingStyle {
	case npStyleGlass, npStyleCinema:
		return s.NowPlayingStyle
	default:
		return npStylePoster
	}
}

// Where collecting a Bilibili playlist puts it.
const (
	collectHere  = "here"
	collectCloud = "cloud"
)

func settingsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.json"), nil
}

// oldName is what the app was called before it took its bundle's name, and
// kept its data under.
const oldName = "网易云音乐"

// moveOldData moves the user data and the song cache kept under oldName to
// the directories of the app's name, unless those hold something already:
// the login, settings and where playback was left go on. It must run before
// anything reads them.
func moveOldData() {
	for _, name := range []mygo.PathName{mygo.PathUserData, mygo.PathCache} {
		dir, err := mygo.App.Path(name)
		if err != nil {
			continue
		}
		moveDir(filepath.Join(filepath.Dir(dir), oldName), dir)
	}
}

// moveDir moves the directory old to dir when dir is empty, as Path made
// it, and old exists.
func moveDir(old, dir string) {
	if old == dir {
		return
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) > 0 {
		return
	}
	if _, err := os.Stat(old); err != nil {
		return
	}
	if os.Remove(dir) == nil {
		if err := os.Rename(old, dir); err != nil {
			os.MkdirAll(dir, 0o700)
		}
	}
}

// loadSettings reads the settings, or returns the defaults.
func loadSettings() settings {
	path, err := settingsPath()
	if err != nil {
		return defaultSettings()
	}
	return loadSettingsFile(path)
}

func loadSettingsFile(path string) settings {
	s := defaultSettings()
	s.path = path
	b, err := os.ReadFile(path)
	if err != nil {
		return s
	}

	var fields *struct {
		AccentColor json.RawMessage `json:"accentColor"`
		ClassicIcon json.RawMessage `json:"classicIcon"`
		IconColor   json.RawMessage `json:"iconColor"`
	}
	if err := json.Unmarshal(b, &fields); err != nil || fields == nil {
		return s
	}
	loaded := s
	if err := json.Unmarshal(b, &loaded); err != nil {
		return s
	}
	// Stable releases had none of these fields. Previews always wrote
	// accentColor, even when they omitted classicIcon for the natural sign.
	if fields.AccentColor == nil && fields.ClassicIcon == nil && fields.IconColor == nil {
		loaded.ClassicIcon = true
	}
	return loaded
}

// writeFileAtomic writes data to a unique temporary file in path's directory
// and renames it into place so crashes never leave a truncated JSON file.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// save keeps the settings where they were loaded from; defaults that were
// never loaded, as in tests, are not saved.
func (s settings) save() error {
	path := s.path
	if path == "" {
		return nil
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, b, 0o600)
}

// applyAppearance makes the windows light, dark, or follow the system.
func (s settings) applyAppearance() {
	switch s.Appearance {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

// qualityLevel is the stream level NetEase names a quality by.
var qualityLevels = []struct{ level, label string }{
	{"standard", "标准（128k）"},
	{"higher", "较高（192k）"},
	{"exhigh", "极高（320k）"},
	{"lossless", "无损（FLAC）"},
	{"hires", "Hi-Res"},
	{"jymaster", "超清母带"},
}

// cacheLimits are the sizes the song cache may take, in megabytes.
var cacheLimits = []struct {
	mb    int
	label string
}{
	{0, "关闭"},
	{1024, "1 GB"},
	{2048, "2 GB"},
	{5120, "5 GB"},
	{10240, "10 GB"},
}
