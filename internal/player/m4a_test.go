package player

import (
	"encoding/binary"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"

	"netease-music-mygo/internal/netease"

	aacpcm "github.com/tphakala/go-aac/pcm"
	aacm4a "github.com/tphakala/go-m4a/aacm4a"
)

// m4aFile makes an MP4 of AAC, a second of a tone, as the test's song.
func m4aFile(t *testing.T, rate int) []byte {
	t.Helper()
	pcm := make([]byte, rate*4)
	for i := 0; i < rate; i++ {
		v := uint16(int16(8000 * math.Sin(2*math.Pi*440*float64(i)/float64(rate))))
		binary.LittleEndian.PutUint16(pcm[i*4:], v)
		binary.LittleEndian.PutUint16(pcm[i*4+2:], v)
	}
	f, err := os.CreateTemp(t.TempDir(), "*.m4a")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cfg := aacpcm.Config{SampleRate: rate, BitDepth: 16, Channels: 2, Bitrate: 128000}
	if err := aacm4a.EncodeInterleaved(f, cfg, pcm); err != nil {
		t.Fatalf("encode: %v", err)
	}
	b, err := os.ReadFile(f.Name())
	if err != nil || len(b) == 0 {
		t.Fatalf("m4a: %d bytes, %v", len(b), err)
	}
	return b
}

// An MP4 of AAC is opened from its container, decodes to sound, and seeks.
func TestM4AStream(t *testing.T) {
	const rate = 44100
	b := m4aFile(t, rate)
	dl := downloaded(b)
	s, err := openM4AStream(dl)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	if s.SampleRate() != rate || s.Channels() != 2 {
		t.Fatalf("stream %d Hz, %d channels, want %d and 2", s.SampleRate(), s.Channels(), rate)
	}
	if n := s.Len(); n < rate*9/10 || n > rate*11/10 {
		t.Fatalf("length %d frames, want about %d", n, rate)
	}
	dst := make([]float32, 4096)
	n, err := s.Read(dst)
	if err != nil && err != io.EOF {
		t.Fatalf("read: %v", err)
	}
	if n == 0 {
		t.Fatal("read no samples")
	}
	loud := false
	for _, v := range dst[:n] {
		if math.Abs(float64(v)) > 0.05 {
			loud = true
			break
		}
	}
	if !loud {
		t.Error("decoded silence")
	}
	if err := s.SetPosition(rate / 2); err != nil {
		t.Fatalf("seek: %v", err)
	}
	if n, err := s.Read(dst); n == 0 {
		t.Fatalf("read after seek: %v", err)
	}
}

// openStream reads the container's brand and decodes rather than trusting
// the name, as the lossless levels and Bilibili's tracks both make MP4s.
func TestOpenStreamSniffsM4A(t *testing.T) {
	b := m4aFile(t, 44100)
	s, err := openStream(downloaded(b), 1000)
	if err != nil {
		t.Fatalf("openStream: %v", err)
	}
	defer s.Close()
	if _, ok := s.(*m4aStream); !ok {
		t.Fatalf("stream %T, want an m4aStream", s)
	}
}

// Closing a second AAC decoder must not cancel the song still playing.
func TestSharedM4A(t *testing.T) {
	dl := downloaded(m4aFile(t, 44100))
	defer dl.Close()
	s, err := openShared(dl, 1000)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if dl.closed || dl.users != 1 {
		t.Fatalf("main download closed=%v, users=%d", dl.closed, dl.users)
	}
}

// NetEase MP4 audio used to be excluded from cache storage and accounting.
func TestCachedMP4(t *testing.T) {
	b := m4aFile(t, 44100)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(b) }))
	defer srv.Close()
	old := songURL
	defer func() { songURL = old }()
	for _, typ := range []string{"mp4", "m4a"} {
		p := &Player{Cache: NewCache(t.TempDir(), 1<<20)}
		calls := 0
		songURL = func(id int64, level string) (*netease.Stream, error) {
			calls++
			return &netease.Stream{URL: srv.URL, Size: int64(len(b)), Type: typ, Level: level}, nil
		}
		for range 2 {
			info, s, err := p.open(1, netease.Track{ID: 1, Duration: 1000}, "lossless", Local{}, false, Remote{}, false)
			if err != nil {
				t.Fatal(err)
			}
			n, err := s.Read(make([]float32, 2048))
			dl, _ := s.source()
			dl.waitFor(int64(len(b)) + 1) // Wait for EOF and the cache handoff.
			s.Close()
			if n == 0 || info.Type != typ || calls != 1 || p.Cache.Size() != int64(len(b)) {
				t.Fatalf("%s: %d samples, %v, %d requests, %d cached bytes", typ, n, err, calls, p.Cache.Size())
			}
		}
		p.Cache.Clear()
		if p.Cache.Size() != 0 {
			t.Fatal("did not clear cache")
		}
	}
}

// An unreadable MP4 gets one lower-quality attempt, but a download error gets none.
func TestNetEaseMP4Fallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bad":
			io.WriteString(w, "\x00\x00\x00\x10ftypisom\x00\x00\x00\x00")
		case "/mp3":
			http.ServeFile(w, r, "testdata/seek.mp3")
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer srv.Close()
	old := songURL
	defer func() { songURL = old }()
	for _, tc := range []struct {
		first, second string
		wantCalls     int
	}{
		{"/bad", "/mp3", 2},
		{"/bad", "/bad", 2},
		{"/denied", "", 1},
	} {
		calls := 0
		songURL = func(id int64, level string) (*netease.Stream, error) {
			calls++
			path, typ := tc.first, "mp4"
			if calls > 1 {
				if calls > tc.wantCalls || level != "exhigh" {
					t.Fatalf("unexpected request %d at %s", calls, level)
				}
				path = tc.second
				if path == "/mp3" {
					typ = "mp3"
				}
			}
			return &netease.Stream{URL: srv.URL + path, Level: level, Type: typ}, nil
		}
		p := &Player{}
		info, s, err := p.open(1, netease.Track{ID: 1, Duration: 30000}, "lossless", Local{}, false, Remote{}, false)
		if s != nil {
			s.Close()
		}
		if calls != tc.wantCalls || (err == nil) != (tc.second == "/mp3") || (err == nil && info.Level != "exhigh") {
			t.Fatalf("%+v: %d calls, stream %+v, error %v", tc, calls, info, err)
		}
	}
}

// A track of another source plays from its URL, with the headers its
// source asks for, and its audio is read without a size in advance.
func TestOpenRemoteM4A(t *testing.T) {
	b := m4aFile(t, 44100)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Referer") != "https://www.bilibili.com" {
			t.Errorf("referer %q", r.Header.Get("Referer"))
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(b)))
		w.Write(b)
	}))
	defer srv.Close()
	p := &Player{}
	rem := Remote{URL: srv.URL + "/audio.m4s", Headers: map[string]string{"Referer": "https://www.bilibili.com"}}
	info, s, err := p.open(1, netease.Track{ID: -1 << 40, Duration: 1000}, "high", Local{}, false, rem, true)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	if info.Type != "m4a" {
		t.Errorf("type %q, want m4a for .m4s", info.Type)
	}
	buf := make([]float32, 2048)
	if n, err := s.Read(buf); n == 0 {
		t.Fatalf("read: %v", err)
	}
}
