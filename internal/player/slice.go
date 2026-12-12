package player

import (
	"io"
	"time"
)

// slicedStream keeps absolute frame positions for seeks, but never
// reads across the slice's end, including during resampling lookahead.
type slicedStream struct {
	stream
	end int64
	pos int64
}

func limitSlice(s stream, start, end time.Duration) stream {
	if end <= start {
		return s
	}
	rate := int64(s.SampleRate())
	last := int64(end/time.Second)*rate + int64(end%time.Second)*rate/int64(time.Second)
	return &slicedStream{stream: s, end: last}
}

func (s *slicedStream) Len() int64 { return s.end }

func (s *slicedStream) SetPosition(frame int64) error {
	frame = min(frame, s.end)
	if err := s.stream.SetPosition(frame); err != nil {
		return err
	}
	s.pos = frame
	return nil
}

func (s *slicedStream) Read(dst []float32) (int, error) {
	if s.pos >= s.end {
		return 0, io.EOF
	}
	ch := s.Channels()
	samples := int(min(int64(len(dst)/ch), s.end-s.pos)) * ch
	n, err := s.stream.Read(dst[:samples])
	s.pos += int64(n / ch)
	if err == nil && s.pos == s.end {
		err = io.EOF
	}
	return n, err
}
