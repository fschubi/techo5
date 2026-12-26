package mic

import (
	"math/rand/v2"
	"testing"
	"time"
)

// echo-jarvis-os: a whisper stands out by its hiss, so the nearer device is known by the mean.

func heardWhisper(loud, gain float64) (score, mean float64) {
	s := New()
	s.SetStandout(true)
	r := rand.New(rand.NewPCG(1, 2))
	last := 0.0
	for i := range 160 {
		f := make([]int16, FrameSamples)
		for j := range f {
			v := r.NormFloat64()
			x := 6 * r.NormFloat64()
			if i >= 110 {
				x += loud * (v - last) // what is left of a breath without its low part
			}
			last = v
			f[j] = int16(x * gain)
		}
		s.standout.add(f, 400)
	}
	const word = 1200 * time.Millisecond
	return s.Standout(word), s.StandoutMean(word)
}

func TestTheNearerDeviceHearsAWhisperBetter(t *testing.T) {
	nearScore, near := heardWhisper(60, 1)
	farScore, far := heardWhisper(8, 1)
	if nearScore != 0 || farScore != 0 {
		t.Fatalf("a whisper stands out by %.1f and %.1f in the voice's band, want 0", nearScore, farScore)
	}
	if near < far+6 {
		t.Errorf("near %.1f dB, far %.1f dB: not told apart", near, far)
	}
	if _, hot := heardWhisper(8, 4); hot > near-6 {
		t.Errorf("a hotter microphone hears the far whisper at %.1f dB, the near one is %.1f", hot, near)
	}
}

// A voice's mean is its own, whatever its hiss.
func TestAVoiceIsNotMeasuredByItsHiss(t *testing.T) {
	s := New()
	s.SetStandout(true)
	r := rand.New(rand.NewPCG(1, 2))
	for range 100 {
		s.standout.add(roomFrame(r), quietest(20))
	}
	for i := range 25 {
		s.standout.add(toneFrame(i, 4000), quietest(20))
	}
	const word = 1200 * time.Millisecond
	if _, want := s.standout.over(word); s.StandoutMean(word) != want {
		t.Errorf("mean %.1f, want the voice's %.1f", s.StandoutMean(word), want)
	}
}
