// Package whisper tells whispered speech from speech with a voice in it, by whether the voice is there
// at all: a whisper is breath, with no pitch, however loud it is. How loud it is says nothing here, as
// somebody far off is as quiet as somebody whispering near.
//
// Each 40 ms is looked at on its own: how strongly it repeats at a pitch a person speaks at, and how
// loud it is above the room. What is well above the room is speech, and speech in which next to
// nothing repeats is a whisper. A television with somebody talking in it repeats too, so over one a
// whisper is taken for ordinary speech, which only costs the quiet answer.
package whisper

import (
	"math"
	"slices"
)

const (
	rate = 16000
	// The pitch is looked for at a quarter of the rate: a voice's is far below what that leaves.
	down   = 4
	low    = rate / down
	window = low / 25 // 40 ms
	hop    = low / 50 // 20 ms
	// shortest and longest are the pitches looked for, 400 to 75 Hz, as lags.
	shortest = low / 400
	longest  = low / 75

	// voicedAt is how strongly a frame repeats when there is a voice in it, 1 being exactly.
	voicedAt = 0.6
	// aboveRoom and underPeak bound what counts as speech, in dB: that far above the quietest tenth of
	// what was heard, and no further than that under its loudest.
	aboveRoom = 8
	underPeak = 22
	// least is how many frames of speech it takes to say anything: 0.4 s.
	least = 20
	// Most is the share of the speech frames that may have a voice in them for it to be a whisper.
	Most = 0.12
)

// Listener takes a request as it is heard. Not safe for use from more than one goroutine.
type Listener struct {
	sum  float64
	n    int
	prev float64   // the last sample, for the loudness without the hum below speech
	hiss float64   // energy of that, over the hop so far
	buf  []float64 // the last window at the low rate
	new  int       // samples at the low rate since the last frame

	level []float64 // each frame's loudness, dB
	pitch []float64 // and how strongly it repeats
}

// Result is what was heard.
type Result struct {
	Whispered bool
	// Speech is how many seconds of it were speech, Voiced the share of those with a voice in them.
	Speech, Voiced float64
}

// Feed hears samples, 16 kHz mono.
func (l *Listener) Feed(pcm []int16) {
	for _, s := range pcm {
		v := float64(s)
		d := v - 0.95*l.prev
		l.prev = v
		l.hiss += d * d
		l.sum += v
		if l.n++; l.n < down {
			continue
		}
		l.buf = append(l.buf, l.sum/down)
		l.sum, l.n = 0, 0
		if len(l.buf) > window {
			l.buf = append(l.buf[:0], l.buf[len(l.buf)-window:]...)
		}
		if l.new++; l.new < hop || len(l.buf) < window {
			continue
		}
		l.level = append(l.level, 10*math.Log10(l.hiss/float64(l.new*down)+1e-9))
		l.pitch = append(l.pitch, repeats(l.buf))
		l.new, l.hiss = 0, 0
	}
}

// repeats is how strongly x repeats at the best pitch, 0 to 1.
func repeats(x []float64) float64 {
	var y [window]float64
	mean := 0.0
	for _, v := range x {
		mean += v
	}
	mean /= float64(len(x))
	for i, v := range x {
		y[i] = v - mean
	}
	best := 0.0
	for lag := shortest; lag <= longest; lag++ {
		var xy, xx, yy float64
		for i := lag; i < window; i++ {
			a, b := y[i], y[i-lag]
			xy += a * b
			xx += a * a
			yy += b * b
		}
		if xx > 0 && yy > 0 {
			best = max(best, xy/math.Sqrt(xx*yy))
		}
	}
	return best
}

// Result is what everything heard so far is taken for.
func (l *Listener) Result() Result {
	if len(l.level) < least {
		return Result{}
	}
	sorted := slices.Clone(l.level)
	slices.Sort(sorted)
	from := max(sorted[len(sorted)/10]+aboveRoom, sorted[len(sorted)-1]-underPeak)
	speech, voiced := 0, 0
	for i, v := range l.level {
		if v < from {
			continue
		}
		speech++
		if l.pitch[i] >= voicedAt {
			voiced++
		}
	}
	if speech == 0 {
		return Result{}
	}
	r := Result{Speech: float64(speech) * hop / low, Voiced: float64(voiced) / float64(speech)}
	r.Whispered = speech >= least && r.Voiced <= Most
	return r
}

// WordMost is the share of a wake word's loudest frames that may have a voice in them for the word to
// have been whispered.
const WordMost = 0.25

// Word is the share of a wake word's loudest half with a voice in it. A word is too short for a
// Listener's Result, which wants the room around it.
func Word(pcm []int16) float64 {
	var l Listener
	l.Feed(pcm)
	if len(l.level) == 0 {
		return 1
	}
	sorted := slices.Clone(l.level)
	slices.Sort(sorted)
	from := sorted[len(sorted)/2]
	n, voiced := 0, 0
	for i, v := range l.level {
		if v >= from {
			n++
			if l.pitch[i] >= voicedAt {
				voiced++
			}
		}
	}
	return float64(voiced) / float64(n)
}
