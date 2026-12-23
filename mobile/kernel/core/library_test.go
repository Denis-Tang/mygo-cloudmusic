package core

import (
	"errors"
	"testing"

	"netease-music-mygo/internal/netease"
)

// The radio asks again where one answer is too short to go on with, gives up
// after a few, and passes a failure on.
func TestFMAsksAgain(t *testing.T) {
	defer func(old func() ([]netease.Track, error)) { personalFM = old }(personalFM)
	asked := 0
	answers := func(n ...int) func() ([]netease.Track, error) {
		asked = 0
		return func() ([]netease.Track, error) {
			asked++
			return make([]netease.Track, n[min(asked, len(n))-1]), nil
		}
	}
	for _, c := range []struct {
		gives       []int
		asks, songs int
	}{{[]int{3}, 1, 3}, {[]int{0, 1, 3}, 3, 4}, {[]int{0}, 4, 0}} {
		personalFM = answers(c.gives...)
		got, err := fm(request{})
		list, _ := got.([]Track)
		if asked != c.asks || len(list) != c.songs || (err != nil) != (c.songs == 0) {
			t.Errorf("%v: asked %d, got %d songs, %v", c.gives, asked, len(list), err)
		}
	}
	personalFM = func() ([]netease.Track, error) { return nil, errors.New("no network") }
	if _, err := fm(request{}); err == nil {
		t.Error("a failure was hidden")
	}
}
