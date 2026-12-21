package voice

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestTheGateOverRecordings runs the greeter and the gate over a device's own turn recordings (16 kHz
// WAV, whole turns without a name said in them) in $JARVIS_GATE_REPLAY, and logs when the gate opens.
func TestTheGateOverRecordings(t *testing.T) {
	dir := os.Getenv("JARVIS_GATE_REPLAY")
	if dir == "" {
		t.Skip("JARVIS_GATE_REPLAY is not set")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.wav"))
	if len(files) == 0 {
		t.Fatal("no recordings in", dir)
	}
	for _, level := range []float64{500, 150} {
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil || len(b) < 44 {
				t.Fatal(f, err)
			}
			now := time.Unix(3000, 0)
			wasClock, wasLevel := greetClock, gateLevel
			greetClock, gateLevel = func() time.Time { return now }, level
			start := now
			jg := (*conversation)(nil).jarvisGreeter(0, false, now.Add(380*time.Millisecond))
			JarvisNamed(0, "", -25) // a wake word as loud as those measured; no name is said
			g := jarvisGateFor("turn", 0, jg)
			verdict := "still held back when the recording ends"
			for pcm := b[44:]; len(pcm) >= greetWindow*2; pcm = pcm[greetWindow*2:] {
				frame := make([]int16, greetWindow)
				for i := range frame {
					frame[i] = int16(binary.LittleEndian.Uint16(pcm[2*i:]))
				}
				now = now.Add(20 * time.Millisecond)
				_, quiet := g.frame(jg.frame(frame))
				if quiet {
					verdict = "ends quietly"
				}
				if g.open {
					verdict = "opens at " + now.Sub(start).String()
				}
				if quiet || g.open {
					break
				}
			}
			t.Logf("level %v %s: talking on %v, %s", level, filepath.Base(f), jg.talking, verdict)
			JarvisNamed(-1, "", 0)
			greetClock, gateLevel = wasClock, wasLevel
		}
	}
}
