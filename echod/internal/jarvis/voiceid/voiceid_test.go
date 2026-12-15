package voiceid

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// voice is four seconds that end as a wake clip does, with a buzz of the given pitch where the word is.
func voice(hz float64) []int16 {
	pcm := make([]int16, 4*rate)
	for i := len(pcm) - wordFrom; i < len(pcm)-wordTo; i++ {
		t, v := float64(i)/rate, 0.0
		for h := 1; h <= 10; h++ {
			v += math.Sin(2*math.Pi*hz*float64(h)*t) / float64(h)
		}
		pcm[i] = int16(6000 * v)
	}
	return pcm
}

func TestPitch(t *testing.T) {
	for _, hz := range []float64{95, 130, 210, 320} {
		f, ok := Describe(voice(hz))
		if !ok || len(f) != Features {
			t.Fatalf("%v Hz: ok %v, %d features", hz, ok, len(f))
		}
		if got := math.Exp(f[Features-2]); math.Abs(got-hz) > hz*0.03 {
			t.Errorf("%v Hz heard as %.1f", hz, got)
		}
	}
}

func TestSilenceAndShort(t *testing.T) {
	f, ok := Describe(make([]int16, 4*rate))
	if !ok {
		t.Fatal("silence is still audio")
	}
	for i, v := range f {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			t.Fatalf("feature %d of silence is %v", i, v)
		}
	}
	if _, ok := Describe(make([]int16, wordFrom-1)); ok {
		t.Error("less than the word needs was described")
	}
}

// byPitch are profiles that go by the middle pitch alone, parted at 150 Hz.
func byPitch() Profiles {
	p := Profiles{Version: FeatureVersion, Sure: 0.8, Mean: make([]float64, Features), Scale: make([]float64, Features)}
	for i := range p.Scale {
		p.Scale[i] = 1
	}
	p.Mean[Features-2] = math.Log(150)
	high := make([]float64, Features)
	high[Features-2] = 20
	p.People = []Person{{Name: "low", Weights: make([]float64, Features)}, {Name: "high", Weights: high}}
	return p
}

func TestWho(t *testing.T) {
	p := byPitch()
	for hz, want := range map[float64]string{95: "low", 210: "high"} {
		if g, ok := p.Who(voice(hz)); !ok || g.Name != want || !g.Sure {
			t.Errorf("%v Hz: %+v %v, want %s", hz, g, ok, want)
		}
	}
	if g, _ := p.Who(voice(152)); g.Sure {
		t.Errorf("between the two: %+v, want unsure", g)
	}
}

func TestLoadRefuses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "voices.json")
	for name, c := range map[string]struct {
		change func(*Profiles)
		ok     bool
	}{
		"good":          {func(*Profiles) {}, true},
		"other version": {func(p *Profiles) { p.Version++ }, false},
		"one person":    {func(p *Profiles) { p.People = p.People[:1] }, false},
		"short mean":    {func(p *Profiles) { p.Mean = p.Mean[1:] }, false},
		"zero scale":    {func(p *Profiles) { p.Scale[3] = 0 }, false},
		"short weights": {func(p *Profiles) { p.People[1].Weights = nil }, false},
	} {
		p := byPitch()
		c.change(&p)
		raw, _ := json.Marshal(p)
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func BenchmarkDescribe(b *testing.B) {
	pcm := voice(130)
	for b.Loop() {
		Describe(pcm)
	}
}

// TestDumpFeatures prints the features of every saved wake clip, for tools/stimme/anlernen.py to learn
// from, so that learning and listening use the same code. Skips without clips. Each clip is also
// described a little early and late: the word does not always end at the same moment.
func TestDumpFeatures(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("..", "..", "..", "..", "inputs", "jarvis-clips", "*", "*.wav"))
	if len(files) == 0 || !testing.Verbose() {
		t.Skip("no clips, or not asked for with -v")
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil || len(raw) < 44 {
			t.Fatal(f, err)
		}
		pcm := make([]int16, (len(raw)-44)/2)
		for i := range pcm {
			pcm[i] = int16(binary.LittleEndian.Uint16(raw[44+2*i:]))
		}
		for _, early := range []int{0, 800, 1600, 3200} { // samples cut off the end: 0, 50, 100, 200 ms
			feat, ok := Describe(pcm[:max(0, len(pcm)-early)])
			if !ok {
				continue
			}
			var b strings.Builder
			for _, v := range feat {
				fmt.Fprintf(&b, "\t%.6g", v)
			}
			fmt.Printf("FEAT\t%s\t%d%s\n", filepath.Base(f), early, b.String())
		}
	}
}
