package whisper

import (
	"encoding/binary"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The clips are the household's own and not in the repository; without them there is nothing to test.
func clips(t *testing.T, env string) map[string][]int16 {
	dirs := os.Getenv(env)
	if dirs == "" {
		t.Skip(env + " is not set")
	}
	out := map[string][]int16{}
	for _, d := range strings.Split(dirs, ":") {
		files, _ := filepath.Glob(filepath.Join(d, "*.wav"))
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil || len(b) < 44 {
				continue
			}
			b = b[44:]
			pcm := make([]int16, len(b)/2)
			for i := range pcm {
				pcm[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
			}
			out[f] = pcm
		}
	}
	return out
}

func hear(pcm []int16) Result {
	var l Listener
	l.Feed(pcm)
	return l.Result()
}

// breathe makes a whisper of speech: the mouth's shape (linear prediction) stays, and noise as loud as
// what drove it takes the place of the voice. Low tones are weaker in a whisper, so they are cut.
func breathe(pcm []int16, r *rand.Rand, gainDB, roomRMS float64) []int16 {
	const n, step, order = 480, 240, 18
	x := make([]float64, len(pcm))
	for i, s := range pcm {
		x[i] = float64(s)
		if i > 0 {
			x[i] -= 0.9 * float64(pcm[i-1])
		}
	}
	out := make([]float64, len(x)+n)
	for at := 0; at+n <= len(x); at += step {
		var w [n]float64
		for i := range w {
			w[i] = x[at+i] * (0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/n))
		}
		var ac [order + 1]float64
		for k := range ac {
			for i := k; i < n; i++ {
				ac[k] += w[i] * w[i-k]
			}
		}
		ac[0] = ac[0]*1.0001 + 1
		var a [order + 1]float64
		a[0] = 1
		e := ac[0]
		for i := 1; i <= order; i++ {
			k := ac[i]
			for j := 1; j < i; j++ {
				k += a[j] * ac[i-j]
			}
			k = -k / e
			b := a
			for j := 1; j < i; j++ {
				a[j] = b[j] + k*b[i-j]
			}
			a[i] = k
			e *= 1 - k*k
		}
		g := math.Sqrt(e / n * 2.67)
		var y [n]float64
		for i := range y {
			y[i] = g * r.NormFloat64()
			for j := 1; j <= order && j <= i; j++ {
				y[i] -= a[j] * y[i-j]
			}
			out[at+i] += y[i] * (0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/n))
		}
	}
	gain := math.Pow(10, gainDB/20)
	pc := make([]int16, len(pcm))
	for i := range pc {
		pc[i] = int16(max(-32000, min(32000, out[i]*gain+r.NormFloat64()*roomRMS)))
	}
	return pc
}

func spread(v []float64) []float64 {
	slices.Sort(v)
	var o []float64
	for _, q := range []float64{0, .01, .05, .25, .5, .75, .95, .99, 1} {
		o = append(o, math.Round(v[int(q*float64(len(v)-1))]*100)/100)
	}
	return o
}

func TestClips(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	all := clips(t, "WHISPER_CLIPS")
	var said, breath []float64
	wrong, short, right, n := 0, 0, 0, 0
	for f, pcm := range all {
		h := hear(pcm)
		if h.Speech < 0.4 {
			short++
			continue
		}
		n++
		said = append(said, h.Voiced)
		if h.Whispered {
			wrong++
			t.Logf("taken for a whisper: %s %+v", filepath.Base(f), h)
		}
		w := hear(breathe(pcm, r, -12, 15))
		breath = append(breath, w.Voiced)
		if w.Whispered {
			right++
		}
	}
	t.Logf("%d with speech, %d too short; said %d taken for whispers; made whispers found %d", n, short, wrong, right)
	t.Logf("voiced share, said:    %v", spread(said))
	t.Logf("voiced share, whisper: %v", spread(breath))
}

// The wake word alone, 1.4 to 0.4 s before the end of a wake clip, as detect gives it to Word.
func TestWakeClips(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	var said, breath []float64
	loud := 0
	for _, pcm := range clips(t, "WHISPER_WAKES") {
		if len(pcm) < 22400 {
			continue
		}
		word := pcm[len(pcm)-22400 : len(pcm)-6400]
		v := Word(word)
		said = append(said, v)
		if v > WordMost {
			loud++
		}
		breath = append(breath, Word(breathe(word, r, -12, 15)))
	}
	t.Logf("%d words, %d with a voice", len(said), loud)
	t.Logf("voiced share, said:    %v", spread(said))
	t.Logf("voiced share, whisper: %v", spread(breath))
}
