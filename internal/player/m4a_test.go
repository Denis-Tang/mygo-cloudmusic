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

	aacm4a "github.com/tphakala/go-m4a/aacm4a"
	aacpcm "github.com/tphakala/go-aac/pcm"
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
	info, s, err := p.open(netease.Track{ID: -1 << 40, Duration: 1000}, "high", Local{}, false, rem, true)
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
