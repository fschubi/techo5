package mic

import (
	"math"
	"time"
)

// echo-jarvis-os: which device a whisper was nearest to. A whisper has nothing in the band a voice is
// measured in (standout), so every device hears it stand out by 0 dB, and a contest of zeros went to
// the name that sorts first. What it has is hiss: that is measured here the same way, over a floor of
// its own, and stands in for the mean, which decides between equal scores (nearest's better). What a
// voice scores is as it was.

const (
	// hissTilt takes away what lies below the hiss.
	hissTilt = 0.95
	// hissLeast is the least the floor may be, one step of the converter.
	hissLeast = 1
	// hissUnder is the standout under which hiss is asked: what rounds to 0, as better rounds it.
	hissUnder = 0.5
)

// hissOnly is a frame with everything below the hiss taken away. prev is the last sample before it.
func hissOnly(frame []int16, prev *float32) float32 {
	var sum float64
	last := *prev
	for _, v := range frame {
		x := float32(v)
		d := x - hissTilt*last
		last = x
		sum += float64(d) * float64(d)
	}
	*prev = last
	return float32(math.Sqrt(sum / float64(len(frame))))
}

// hiss is how far the hiss in the last d stood over its floor, in dB: the average of the readings that
// stood over it.
type hiss struct {
	prev, floor float32
	sum         float64
	blocks      [standoutBlocks]float32
}

// add takes a frame. Like the standout's own, all but blocks is the reader's alone.
func (h *hiss) add(frame []int16, down, up float32) {
	rms := hissOnly(frame, &h.prev)
	if h.floor == 0 {
		h.floor = max(rms, hissLeast)
	}
	h.floor = follow(h.floor, rms, down, up, hissLeast)
	h.sum += float64(rms) * float64(rms)
}

// reading ends a block of n frames and is how far it stood over the floor.
func (h *hiss) reading(n int) float32 {
	mean := math.Sqrt(h.sum / float64(n))
	h.sum = 0
	if h.floor <= 0 || mean <= float64(h.floor) {
		return 0
	}
	return float32(min(20*math.Log10(mean/float64(h.floor)), standoutMax))
}

// hissOver is the average of the hiss readings in the last d that stood over the floor, in dB.
func (s *standout) hissOver(d time.Duration) float64 {
	want := int(d / (standoutBlock * FrameSamples * time.Second / Rate))
	s.mu.Lock()
	defer s.mu.Unlock()
	have := s.at
	if s.filled {
		have = len(s.blocks)
	}
	want = min(max(want, 1), have)
	sum, n := 0.0, 0
	for i := 1; i <= want; i++ {
		if v := float64(s.hiss.blocks[(s.at-i+len(s.blocks))%len(s.blocks)]); v > 0 {
			sum += v
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}
