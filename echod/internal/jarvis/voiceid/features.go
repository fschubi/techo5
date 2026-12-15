// Package voiceid tells the people of a household apart by how they say the wake word: the sound of
// the voice (cepstral features) and its pitch over the one second that holds the word, weighed by a
// linear model learnt from their own wake clips. No neural network, and nothing leaves the device.
package voiceid

import (
	"math"
	"slices"

	"github.com/HuskerMinion/techo5/echod/internal/lib/fft"
)

const (
	rate = 16000
	// A wake is scored a Hold after it fired. The word lies 1.4 to 0.4 s before that moment in the wake
	// clips this was measured on; nearer the end the device's own wake sound begins.
	wordFrom = rate * 14 / 10
	wordTo   = rate * 4 / 10

	frameLen = 512
	hop      = 160
	mels     = 40
	ceps     = 19 // cepstral coefficients 1 to 19: the zeroth is loudness, which is distance
	deltaRad = 4

	pitchLen = 1024
	pitchHop = 2 * hop // pitch moves slowly, and is the dear part
	pitchLow = 70
	pitchTop = 400
	yinGood  = 0.1

	// FeatureVersion names how the features are made. A profile learnt on others is refused.
	FeatureVersion = 1
	// Features is how many numbers describe one word.
	Features = 3*ceps + 3
)

var (
	spectrum = fft.New(frameLen)
	window   = hann(frameLen)
	bank     = melBank()
)

func hann(n int) []float64 {
	w := make([]float64, n)
	for i := range w {
		w[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n))
	}
	return w
}

// melBank is the triangular filters, each over the bins of a frameLen transform, evenly spaced in mel
// from 0 to half the rate.
func melBank() [][]float64 {
	mel := func(hz float64) float64 { return 2595 * math.Log10(1+hz/700) }
	hz := func(m float64) float64 { return 700 * (math.Pow(10, m/2595) - 1) }
	edge := make([]float64, mels+2)
	for i := range edge {
		edge[i] = hz(mel(rate/2) * float64(i) / (mels + 1))
	}
	out := make([][]float64, mels)
	for m := range out {
		out[m] = make([]float64, frameLen/2+1)
		lo, mid, hi := edge[m], edge[m+1], edge[m+2]
		for k := range out[m] {
			f := float64(k) * rate / frameLen
			out[m][k] = max(0, min((f-lo)/(mid-lo), (hi-f)/(hi-mid))) * 2 / (hi - lo)
		}
	}
	return out
}

// Describe is the features of the wake word in pcm, 16 kHz mono ending as the wake was scored. Not ok
// when there is less audio than the word needs.
func Describe(pcm []int16) (features []float64, ok bool) {
	if len(pcm) < wordFrom {
		return nil, false
	}
	word := make([]float64, 0, wordFrom-wordTo)
	for _, s := range pcm[len(pcm)-wordFrom : len(pcm)-wordTo] {
		word = append(word, float64(s)/32768)
	}

	frames := cepstra(word)
	features = make([]float64, 0, Features)
	var spread, movement []float64
	for c := range ceps {
		track := make([]float64, len(frames))
		for i, f := range frames {
			track[i] = f[c]
		}
		mean, dev := meanDev(track)
		_, moves := meanDev(slope(track))
		features = append(features, mean)
		spread, movement = append(spread, dev), append(movement, moves)
	}
	features = append(append(features, spread...), movement...)

	p := pitches(word)
	slices.Sort(p)
	for _, q := range []float64{0.2, 0.5, 0.8} {
		features = append(features, p[int(q*float64(len(p)-1)+0.5)])
	}
	return features, true
}

// cepstra is coefficients 1 to ceps of every frame.
func cepstra(x []float64) [][ceps]float64 {
	buf := make([]complex64, frameLen)
	var out [][ceps]float64
	for at := 0; at+frameLen <= len(x); at += hop {
		for i := range buf {
			buf[i] = complex(float32(x[at+i]*window[i]), 0)
		}
		spectrum.Forward(buf)
		var logs [mels]float64
		for m, filter := range bank {
			sum := 0.0
			for k, w := range filter {
				if w > 0 {
					re, im := float64(real(buf[k])), float64(imag(buf[k]))
					sum += w * (re*re + im*im)
				}
			}
			logs[m] = 10 * math.Log10(sum+1e-8)
		}
		var c [ceps]float64
		for n := range c {
			for m, l := range logs {
				c[n] += l * math.Cos(math.Pi*float64(n+1)*(float64(m)+0.5)/mels)
			}
			c[n] *= math.Sqrt(2.0 / mels)
		}
		out = append(out, c)
	}
	return out
}

// slope is how fast the track moves at each frame that has deltaRad others on both sides.
func slope(x []float64) []float64 {
	norm := 0.0
	for d := 1; d <= deltaRad; d++ {
		norm += float64(2 * d * d)
	}
	var out []float64
	for i := deltaRad; i < len(x)-deltaRad; i++ {
		s := 0.0
		for d := 1; d <= deltaRad; d++ {
			s += float64(d) * (x[i+d] - x[i-d])
		}
		out = append(out, s/norm)
	}
	return out
}

// pitches is the natural log of the voice's pitch in every frame, by YIN.
func pitches(x []float64) []float64 {
	const shortest, longest = rate / pitchTop, rate / pitchLow
	const n = pitchLen - longest
	var out []float64
	diff := make([]float64, longest+1)
	short := make([]float32, len(x)) // the same samples: half the work for a 32-bit core
	for i, v := range x {
		short[i] = float32(v)
	}
	for at := 0; at+pitchLen <= len(x); at += pitchHop {
		f := short[at : at+pitchLen]
		sum := 0.0
		for lag := 1; lag <= longest; lag++ {
			var sq float32
			late := f[lag : lag+n]
			for i, v := range f[:n] {
				e := v - late[i]
				sq += e * e
			}
			d := float64(sq)
			sum += d
			diff[lag] = 1
			if sum > 0 {
				diff[lag] = d * float64(lag) / sum
			}
		}
		best := shortest
		for lag := shortest; lag < longest; lag++ {
			if diff[lag] < diff[best] {
				best = lag
			}
			if diff[lag] < yinGood && diff[lag+1] >= diff[lag] {
				best = lag
				break
			}
		}
		out = append(out, math.Log(rate/float64(best)))
	}
	return out
}

func meanDev(x []float64) (mean, dev float64) {
	for _, v := range x {
		mean += v
	}
	mean /= float64(len(x))
	for _, v := range x {
		dev += (v - mean) * (v - mean)
	}
	return mean, math.Sqrt(dev / float64(len(x)))
}
