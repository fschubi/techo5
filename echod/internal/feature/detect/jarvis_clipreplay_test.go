package detect

// echo-jarvis-os: replays wake clips saved on a unit (Keep wake clips) through both feature front ends,
// the approximate one the Dot runs today and the exact one, and reports each clip's peak score. Reports
// only; skips when there are no clips. The clips live in techo5/inputs/jarvis-clips (never committed):
// one folder per kind (wake, nearmiss, mistake, noise) as on the unit, plus models/ with the model the
// unit ran. JARVIS_CLIPS points elsewhere. Clips before JARVIS_SPOKEN_UNTIL (UTC, default 2026-12-07
// 18:10) were spoken on purpose, later ones are TV, console and film.

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/zserge/microwakeword"

	"github.com/HuskerMinion/techo5/echod/internal/lib/mwwfront"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

func TestJarvisClipReplay(t *testing.T) {
	dir := os.Getenv("JARVIS_CLIPS")
	if dir == "" {
		dir = filepath.Join("..", "..", "..", "..", "inputs", "jarvis-clips")
	}
	installed, err := wake.Installed(filepath.Join(dir, "models"))
	if err != nil {
		t.Skip("no clips:", err)
	}
	id := os.Getenv("JARVIS_WAKE")
	if id == "" {
		id = "hey_jarvis"
	}
	m, ok := wake.Find(installed, id)
	if !ok {
		t.Skipf("no model %q in %s/models", id, dir)
	}
	spokenUntil, _ := time.Parse("20060102-150405", "20261207-181000")
	if s := os.Getenv("JARVIS_SPOKEN_UNTIL"); s != "" {
		if spokenUntil, err = time.Parse("20060102-150405", s); err != nil {
			t.Fatal(err)
		}
	}

	files, _ := filepath.Glob(filepath.Join(dir, "*", "*.wav"))
	sort.Slice(files, func(i, j int) bool { return filepath.Base(files[i]) < filepath.Base(files[j]) })
	if len(files) == 0 {
		t.Skip("no clips in", dir)
	}

	type row struct {
		name, kind string
		spoken     bool
		approx     float64
		exact      float64
	}
	var rows []row
	for _, f := range files {
		samples, err := readClip(f)
		if err != nil {
			t.Fatal(err)
		}
		base := filepath.Base(f)
		at, err := time.Parse("20060102-150405", base[:15])
		if err != nil {
			t.Fatal(err)
		}
		r := row{name: strings.TrimSuffix(base, ".wav"), kind: filepath.Base(filepath.Dir(f)), spoken: at.Before(spokenUntil)}
		if r.approx, err = clipPeak(m, samples, false); err != nil {
			t.Fatal(err)
		}
		if r.exact, err = clipPeak(m, samples, true); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, r)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "\nCLIP\tKIND\tSOURCE\tAPPROX\tEXACT\n")
	for _, r := range rows {
		src := "tv"
		if r.spoken {
			src = "spoken"
		}
		fmt.Fprintf(&b, "CLIP\t%s\t%s\t%s\t%.3f\t%.3f\n", r.name, r.kind, src, r.approx, r.exact)
	}
	for _, fe := range []string{"approx", "exact"} {
		var pos, neg []float64
		for _, r := range rows {
			v := r.approx
			if fe == "exact" {
				v = r.exact
			}
			if r.spoken {
				pos = append(pos, v)
			} else {
				neg = append(neg, v)
			}
		}
		sort.Float64s(pos)
		sort.Float64s(neg)
		fmt.Fprintf(&b, "SUMMARY\t%s\tspoken n=%d", fe, len(pos))
		if len(pos) > 0 {
			fmt.Fprintf(&b, " min=%.3f median=%.3f", pos[0], pos[len(pos)/2])
		}
		fmt.Fprintf(&b, "\ttv n=%d", len(neg))
		if len(neg) > 0 {
			fmt.Fprintf(&b, " max=%.3f median=%.3f", neg[len(neg)-1], neg[len(neg)/2])
		}
		for _, cut := range []float64{0.5, 0.7, 0.85, 0.9, 0.92, 0.95, 0.97, 0.98} {
			fmt.Fprintf(&b, "\t@%.2f spoken=%d tv=%d", cut, countAtLeast(pos, cut), countAtLeast(neg, cut))
		}
		b.WriteString("\n")
	}
	t.Log(b.String())
}

func countAtLeast(v []float64, cut float64) int {
	n := 0
	for _, x := range v {
		if x >= cut {
			n++
		}
	}
	return n
}

// clipPeak is the highest score the model reaches on the clip, through the front end the daemon builds
// (microBackend.front), fresh for each clip.
func clipPeak(m wake.Model, samples []int16, exact bool) (float64, error) {
	cfg := m.Config
	cfg.ProbabilityCutoff = neverFires
	det, err := microwakeword.NewDetector(cfg)
	if err != nil {
		return 0, err
	}
	f := newMicroBackend(exact).front(frontKey{mwwfront.StepMs(cfg.FeaturesStepMs), exact})
	peak := 0.0
	f.buf = append(f.buf, samples...)
	for len(f.buf) >= f.window {
		det.ProcessFeatures([][]int8{features(f.fe.ProcessFrame(f.buf[:f.window]))})
		if err := det.Err(); err != nil {
			return 0, err
		}
		if s := det.SlidingAverage(); s > peak {
			peak = s
		}
		f.buf = f.buf[f.step:]
	}
	return peak, nil
}

// readClip reads a 16 kHz 16-bit mono WAV as the unit writes it, finding the data chunk.
func readClip(path string) ([]int16, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, fmt.Errorf("%s: not a WAV", path)
	}
	for off := 12; off+8 <= len(data); {
		id, size := string(data[off:off+4]), int(binary.LittleEndian.Uint32(data[off+4:off+8]))
		off += 8
		if id == "data" {
			end := min(off+size, len(data))
			pcm := data[off:end]
			out := make([]int16, len(pcm)/2)
			for i := range out {
				out[i] = int16(binary.LittleEndian.Uint16(pcm[i*2:]))
			}
			return out, nil
		}
		off += size + size%2
	}
	return nil, fmt.Errorf("%s: no data chunk", path)
}
