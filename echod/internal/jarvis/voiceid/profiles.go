package voiceid

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
)

// Profiles are the voices learnt, one entry a person, as tools/stimme/anlernen.py writes them. The
// file holds numbers worked out from recordings, never a recording.
type Profiles struct {
	Version int      `json:"features"` // FeatureVersion they were learnt on
	People  []Person `json:"people"`
}

// Person is one voice, learnt against the rest of the household and many strangers: a weight for each
// feature, whose sum says how much a voice is this one.
type Person struct {
	Name    string    `json:"name"`
	Bias    float64   `json:"bias"`
	Weights []float64 `json:"weights"`
	// At is the least sum the name is given at, set so that nine in ten of their own calls reach it.
	At float64 `json:"at"`
}

// Guess is who said the word. Each person is asked about on their own, so it can be none of them.
type Guess struct {
	// Name is whose voice it is, "" for somebody not known.
	Name string
	// Over is how far each person's sum is over the least theirs is given at, in the order of People:
	// under 0 is not them.
	Over []float64
}

// Load reads profiles and refuses any this code cannot use.
func Load(path string) (*Profiles, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	p := &Profiles{}
	if err := json.Unmarshal(raw, p); err != nil {
		return nil, err
	}
	if p.Version != FeatureVersion {
		return nil, fmt.Errorf("voices learnt on features %d, this version makes %d", p.Version, FeatureVersion)
	}
	if len(p.People) == 0 {
		return nil, fmt.Errorf("voices: nobody in it")
	}
	for _, w := range p.People {
		if w.Name == "" || len(w.Weights) != Features {
			return nil, fmt.Errorf("voices: %q has %d weights", w.Name, len(w.Weights))
		}
	}
	return p, nil
}

// Who is whose voice said the word in pcm (Describe). Not ok when there is too little audio.
func (p *Profiles) Who(pcm []int16) (Guess, bool) {
	f, ok := Describe(pcm)
	if !ok {
		return Guess{}, false
	}
	g := Guess{Over: make([]float64, len(p.People))}
	best := math.Inf(-1)
	for i, w := range p.People {
		sum := w.Bias - w.At
		for j, v := range f {
			sum += w.Weights[j] * v
		}
		g.Over[i] = sum
		if sum >= 0 && sum > best {
			best, g.Name = sum, w.Name
		}
	}
	return g, true
}
