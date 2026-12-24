package player

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"

	"netease-music-mygo/internal/diag"
	"netease-music-mygo/internal/netease"
)

// A load keeps its generation even after another selection supersedes it.
// Workers must not read the player's current generation or playback state.
// Successful loads don't log song IDs, so this isn't a second listening history.
func traceLoad(gen int, format string, args ...any) {
	diag.Logf("playback pid=%d gen=%d %s", os.Getpid(), gen, fmt.Sprintf(format, args...))
}

func traceLevel(level string) string {
	if slices.Contains(netease.Levels, level) {
		return level
	}
	return "unknown"
}

// On the UI thread only, at transitions, never on a timer or audio callback.
func (p *Player) traceState(event string) {
	traceLoad(p.gen, "event=%s playing=%t loading=%t ready=%t pos_ms=%d output_error=%t",
		event, p.playing, p.loading, p.out != nil, p.Position().Milliseconds(), audio.Err() != nil)
}

// Retain only project function names, not paths, arguments or a full stack.
// This also distinguishes callers of shared entry points like Next and Restore.
func loadOrigin() string {
	var pcs [8]uintptr
	n := runtime.Callers(3, pcs[:]) // skip Callers, loadOrigin and loadSkipping
	frames := runtime.CallersFrames(pcs[:n])
	var names []string
	for {
		f, more := frames.Next()
		_, name, ok := strings.Cut(f.Function, "/internal/")
		if !ok || !(strings.HasPrefix(name, "player.") || strings.HasPrefix(name, "app.")) {
			break
		}
		names = append(names, strings.Replace(name, "player.(*Player).", "", 1))
		if !more || strings.HasPrefix(name, "app.") || len(names) == 5 {
			break
		}
	}
	return strings.Join(names, "<-")
}

func mediaAction(cmd mygo.MediaCommand) string {
	switch cmd {
	case mygo.MediaPlay:
		return "media-play"
	case mygo.MediaPause:
		return "media-pause"
	case mygo.MediaPrevious:
		return "media-previous"
	case mygo.MediaNext:
		return "media-next"
	case mygo.MediaSeek:
		return "media-seek"
	}
	return "media-other"
}

// Network errors can contain a signed stream URL; API messages and local
// file errors can also include private data. Log causes, never their text.
func failureKind(err error) string {
	var api interface{ APIErrorCode() int }
	var status downloadStatus
	var dns *net.DNSError
	var network net.Error
	var request *url.Error
	switch {
	case errors.Is(err, netease.ErrUnavailable):
		return "unavailable"
	case errors.As(err, &api):
		return fmt.Sprintf("api:%d", api.APIErrorCode())
	case errors.As(err, &status):
		return fmt.Sprintf("http:%d", int(status))
	case errors.As(err, &network) && network.Timeout():
		return "timeout"
	case errors.As(err, &dns):
		return "dns"
	case errors.As(err, &request):
		return "connection"
	default:
		return fmt.Sprintf("%T", err)
	}
}
