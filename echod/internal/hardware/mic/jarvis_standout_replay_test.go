package mic

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestJarvisStandoutReplay logs how far the end of every WAV (16 kHz mono, before the leveler) in
// $JARVIS_NEAR stands out, which is what decides the nearest device (tools/naechstes-geraet.sh).
func TestJarvisStandoutReplay(t *testing.T) {
	dir := os.Getenv("JARVIS_NEAR")
	if dir == "" {
		t.Skip("JARVIS_NEAR is not set")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.wav"))
	for _, p := range files {
		b, err := os.ReadFile(p)
		if err != nil || len(b) < 44 || binary.LittleEndian.Uint32(b[24:]) != Rate {
			t.Fatal(p, err)
		}
		s := New()
		s.SetStandout(true)
		for b = b[44:]; len(b) >= 2*FrameSamples; b = b[2*FrameSamples:] {
			f := make([]int16, FrameSamples)
			for i := range f {
				f[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
			}
			s.standout.add(f, quietest(20))
		}
		const word = 1200 * time.Millisecond // nearest's heard
		t.Logf("NEAR\t%s\t%.1f\t%.1f", strings.TrimSuffix(filepath.Base(p), ".wav"), s.Standout(word), s.StandoutMean(word))
	}
}
