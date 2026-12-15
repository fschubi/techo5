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
	Version int       `json:"features"` // FeatureVersion they were learnt on
	Mean    []float64 `json:"mean"`     // of every feature, and
	Scale   []float64 `json:"scale"`    // its spread, over all the clips learnt from
	Sure    float64   `json:"sure"`     // the least share a name is given at
	People  []Person  `json:"people"`
}

// Person is one voice: a weight for each feature.
type Person struct {
	Name    string    `json:"name"`
	Bias    float64   `json:"bias"`
	Weights []float64 `json:"weights"`
}

// Guess is who said the word. Share is how the model splits between the people it knows, so it says
// nothing about somebody it does not know: a guest is given to whoever sounds nearest. Far is how
// unlike all the clips learnt from this one is, 1 being as unlike as they are from each other.
type Guess struct {
	Name  string
	Share float64
	Sure  bool
	Far   float64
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
	if len(p.People) < 2 || len(p.Mean) != Features || len(p.Scale) != Features {
		return nil, fmt.Errorf("voices: %d people, %d means, %d scales", len(p.People), len(p.Mean), len(p.Scale))
	}
	for _, s := range p.Scale {
		if s <= 0 {
			return nil, fmt.Errorf("voices: a scale of %v", s)
		}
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
	far := 0.0
	for i := range f {
		f[i] = (f[i] - p.Mean[i]) / p.Scale[i]
		far += f[i] * f[i]
	}
	scores := make([]float64, len(p.People))
	best := 0
	for i, w := range p.People {
		scores[i] = w.Bias
		for j, v := range f {
			scores[i] += w.Weights[j] * v
		}
		if scores[i] > scores[best] {
			best = i
		}
	}
	sum := 0.0
	for _, s := range scores {
		sum += math.Exp(s - scores[best])
	}
	share := 1 / sum
	return Guess{Name: p.People[best].Name, Share: share, Sure: share >= p.Sure, Far: math.Sqrt(far / Features)}, true
}
