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

// A mono M4A decodes at its true speed and duplicates each sample to both
// channels. m4aStream.Read used to step by 4 bytes per frame even for 1-channel
// PCM, skipping every other sample and playing mono files at double speed.
func TestM4AMonoDecodesAtRealSpeed(t *testing.T) {
	const rate = 44100
	pcm := make([]byte, rate*2)
	for i := 0; i < rate; i++ {
		v := uint16(int16(12000 * math.Sin(2*math.Pi*440*float64(i)/float64(rate))))
		binary.LittleEndian.PutUint16(pcm[i*2:], v)
	}
	f, err := os.CreateTemp(t.TempDir(), "*.m4a")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cfg := aacpcm.Config{SampleRate: rate, BitDepth: 16, Channels: 1, Bitrate: 64000}
	if err := aacm4a.EncodeInterleaved(f, cfg, pcm); err != nil {
		t.Fatalf("encode mono: %v", err)
	}
	b, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	s, err := openM4AStream(downloaded(b))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	var samples []float32
	buf := make([]float32, 4096)
	for {
		n, err := s.Read(buf)
		samples = append(samples, buf[:n]...)
		if err != nil || n == 0 {
			break
		}
	}
	frames := len(samples) / 2
	if frames < rate*9/10 {
		t.Fatalf("decoded %d frames, want ~%d (mono stride bug halves duration)", frames, rate)
	}
	// Check L == R and estimate frequency via zero crossings in the steady middle.
	crossings := 0
	start, end := rate/4, rate*3/4
	for i := start; i < end && (i+1)*2+1 < len(samples); i++ {
		l, r := samples[i*2], samples[i*2+1]
		if l != r {
			t.Fatalf("frame %d: L=%v != R=%v", i, l, r)
		}
		if l <= 0 && samples[(i+1)*2] > 0 {
			crossings++
		}
	}
	freq := float64(crossings) * float64(rate) / float64(end-start)
	if freq < 400 || freq > 480 {
		t.Fatalf("estimated frequency %.1f Hz, want ~440 Hz", freq)
	}
}

// Closing a shared M4A stream leaves the primary stream playing and releases
// the underlying download once both streams close. openShared used to omit
// *m4aStream, so closing the shared stream called dl.Close() and aborted playback.
func TestSharedM4AStream(t *testing.T) {
	b := m4aFile(t, 44100)
	half := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(b)))
		w.Write(b[:len(b)/2])
		w.(http.Flusher).Flush()
		<-half
		w.Write(b[len(b)/2:])
	}))
	defer srv.Close()

	dl := startDownload(srv.URL, int64(len(b)), nil, nil)
	playingCh := make(chan stream, 1)
	go func() {
		s, err := openStream(dl, 1000)
		if err != nil {
			playingCh <- nil
			return
		}
		playingCh <- s
	}()
	close(half)
	playing := <-playingCh
	if playing == nil {
		t.Fatal("openStream failed")
	}
	shared, err := openShared(dl, 1000)
	if err != nil {
		playing.Close()
		t.Fatalf("openShared: %v", err)
	}
	shared.Close()

	buf := make([]float32, 4096)
	total := 0
	for {
		n, err := playing.Read(buf)
		total += n
		if err != nil || n == 0 {
			break
		}
	}
	if total/2 < 44100*9/10 {
		t.Fatalf("primary stream decoded only %d frames after shared close", total/2)
	}
	playing.Close()
	if _, err := openShared(dl, 1000); err == nil {
		t.Fatal("download was not released after both M4A streams closed")
	}
}
