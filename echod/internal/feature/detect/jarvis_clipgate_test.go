package detect

// echo-jarvis-os: plays every saved wake clip through the engine itself, frame by frame as the
// microphone hands them over, once per setting, and counts which clips wake it. Spoken clips should,
// TV and radio clips should not. Reports only; skips without clips (see jarvis_clipreplay_test.go for
// where they live). Which clips were spoken is known from the measurement times (spokenAt).

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/hardware/mic"
	"github.com/HuskerMinion/techo5/echod/internal/jarvis"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

// spokenWindows are the measurements in which somebody said the word on purpose, in UTC as in the clip
// names. Everything else is TV, radio or film.
var spokenWindows = [][2]string{
	{"", "20261207-181000"},
	{"20261208-153000", "20261208-163500"},
	{"20261208-183500", "20261208-190500"},
	{"20261210-110400", "20261210-113500"},
	{"20261210-162730", "20261210-163500"},
}

func spokenAt(name string) bool {
	t := name[:15]
	for _, w := range spokenWindows {
		if t >= w[0] && t < w[1] {
			return true
		}
	}
	return false
}

func TestJarvisClipGate(t *testing.T) {
	dir := os.Getenv("JARVIS_CLIPS")
	if dir == "" {
		dir = filepath.Join("..", "..", "..", "..", "inputs", "jarvis-clips")
	}
	installed, err := wake.Installed(filepath.Join(dir, "models"))
	if err != nil {
		t.Skip("no clips:", err)
	}
	m, ok := wake.Find(installed, "hey_jarvis")
	if !ok {
		t.Skip("no hey_jarvis model")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*", "*.wav"))
	sort.Slice(files, func(i, j int) bool { return filepath.Base(files[i]) < filepath.Base(files[j]) })
	if len(files) == 0 {
		t.Skip("no clips in", dir)
	}
	clips := make(map[string][]int16, len(files))
	for _, f := range files {
		s, err := readClip(f)
		if err != nil {
			t.Fatal(err)
		}
		clips[f] = s
	}

	settings := []struct {
		name    string
		exact   bool
		cutoff  float64
		confirm bool
	}{
		{"approx 0.7", false, 0.7, false},
		{"exact 0.6", true, 0.6, false},
		{"approx 0.7 + exact >= 0.3", false, 0.7, true},
		{"exact 0.6 + approx >= 0.3", true, 0.6, true},
	}
	wasExact := ExactFrontEnd
	t.Cleanup(func() { ExactFrontEnd = wasExact })

	var b strings.Builder
	b.WriteString("\n")
	for _, set := range settings {
		withRule(t, set.confirm)
		confirmRule = jarvis.DefaultConfirm
		ExactFrontEnd = set.exact
		spoken, spokenWoke, other := 0, 0, 0
		var falseWakes []string
		for _, f := range files {
			name := strings.TrimSuffix(filepath.Base(f), ".wav")
			woke, err := wakes(m, clips[f], set.cutoff)
			if err != nil {
				t.Fatal(err)
			}
			if spokenAt(name) {
				spoken++
				if woke {
					spokenWoke++
				}
			} else {
				other++
				if woke {
					falseWakes = append(falseWakes, name[:15])
				}
			}
		}
		fmt.Fprintf(&b, "GATE\t%s\tspoken %d/%d\tTV/radio %d/%d\t%s\n", set.name, spokenWoke, spoken,
			len(falseWakes), other, strings.Join(falseWakes, " "))
	}
	t.Log(b.String())
}

// wakes is whether a fresh engine with m in slot 1 at cutoff wakes on the clip.
func wakes(m wake.Model, samples []int16, cutoff float64) (bool, error) {
	e := New(2, mic.New())
	defer e.Close()
	if err := e.Use(0, m); err != nil {
		return false, err
	}
	e.Threshold = func(int) float64 { return cutoff }
	for off := 0; off+mic.FrameSamples <= len(samples); off += mic.FrameSamples {
		e.score(samples[off:off+mic.FrameSamples], e.source)
		if p, _ := e.Detection(0); p > 0 {
			return true, nil
		}
	}
	return false, nil
}
