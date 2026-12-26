package voice

import (
	"testing"
	"time"
)

func TestTheNameIsSaidOnlyWhenAskedFor(t *testing.T) {
	for s, want := range map[string]bool{"": false, "off": false, "0": false, "on": true, " ON ": true} {
		if got := greetSpokenFrom(s); got != want {
			t.Errorf("JARVIS_GREET=%q: said %v, want %v", s, got, want)
		}
	}
}

// Without the name: nothing is said or held back for it, however long the pause after the sound, the
// request goes up whole, the turn ends on the quiet after it, and the voice is known all the same.
func TestWithoutTheNameARequestIsSentWhole(t *testing.T) {
	was := gateLevel
	gateLevel = 500
	t.Cleanup(func() { gateLevel = was })
	sayName(t, false)
	for _, pause := range []int{0, 3, 5, 9, 15, 30} { // frames of 100 ms after the sound
		var frames [][]int16
		add := func(n int, level float64) {
			for range n {
				frames = append(frames, voiceAt(1, level))
			}
		}
		add(2, 1500) // the end of the wake word
		for len(frames) < int(toneEnds(0, false)/(100*time.Millisecond))+1 {
			add(1, 20)
		}
		add(pause, 20)
		add(18, 3000)
		be := &countingBackend{}
		played, ended := greetTurnAs(t, be, frames...)
		if played != 0 || ended {
			t.Errorf("pause %d: said the name %d times, ended in the request: %v", pause, played, ended)
		}
		loud := 0
		for _, m := range be.got {
			for i := 0; i+1 < len(m); i += 2 {
				if v := int16(uint16(m[i]) | uint16(m[i+1])<<8); v > 1000 || v < -1000 {
					loud++
				}
			}
		}
		want := 0
		for _, f := range frames[len(frames)-18:] {
			for _, v := range f {
				if v > 1000 || v < -1000 {
					want++
				}
			}
		}
		if loud < want {
			t.Errorf("pause %d: %d of %d loud samples were sent", pause, loud, want)
		}
		if name := JarvisTurnName(); name != "one" {
			t.Errorf("pause %d: the turn is %q's", pause, name)
		}
		add(10, 20)
		if _, ended := greetTurnAs(t, &countingBackend{}, frames...); !ended {
			t.Errorf("pause %d: the quiet after the request did not end the turn", pause)
		}
	}
}
