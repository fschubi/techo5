package voice

import (
	"testing"
	"time"
)

// gateRig is a gate behind a greeter that has decided, on a clock the test moves, fed frames of 20 ms.
type gateRig struct {
	t      *testing.T
	now    time.Time
	g      *jarvisGate
	sent   int // samples that went on
	quiets int
	bursts []int // the size of each frame that went on, in samples
}

func newGateRig(t *testing.T, level float64) *gateRig {
	r := &gateRig{t: t, now: time.Unix(2000, 0)}
	wasClock, wasLevel := greetClock, gateLevel
	greetClock = func() time.Time { return r.now }
	gateLevel = level
	t.Cleanup(func() { greetClock, gateLevel = wasClock, wasLevel })
	r.g = jarvisGateFor("turn", 0, &jarvisGreeter{decided: true})
	return r
}

// run feeds ms of frames whose RMS is level.
func (r *gateRig) run(ms int, level int16) {
	for range ms / 20 {
		f := make([]int16, greetWindow)
		for i := range f {
			f[i] = level
			if i%2 == 1 {
				f[i] = -level
			}
		}
		out, quiet := r.g.frame(f)
		if quiet {
			r.quiets++
		}
		if out != nil {
			r.sent += len(out)
			r.bursts = append(r.bursts, len(out))
		}
		r.now = r.now.Add(20 * time.Millisecond)
	}
}

func TestTheGateLevelComesFromTheEnvironment(t *testing.T) {
	for in, want := range map[string]float64{"": 0, "off": 0, "OFF": 0, "500": 500, " 450.5 ": 450.5, "-3": 0, "loud": 0, "NaN": 0} {
		if got := gateLevelFrom(in); got != want {
			t.Errorf("gateLevelFrom(%q) = %v, want %v", in, got, want)
		}
	}
}

// No level, no gate: everything goes on as before.
func TestWithoutALevelNothingIsHeldBack(t *testing.T) {
	r := newGateRig(t, 0)
	if r.g != nil {
		t.Fatal("a gate without a level")
	}
	r.run(5000, 50)
	if r.sent != 5000*16 || r.quiets != 0 {
		t.Fatalf("sent %d samples and ended %d times, want all and none", r.sent, r.quiets)
	}
}

// A follow-up or a turn without a sound has no greeter, and so no gate.
func TestATurnWithoutAGreeterHasNoGate(t *testing.T) {
	wasLevel := gateLevel
	gateLevel = 500
	t.Cleanup(func() { gateLevel = wasLevel })
	if g := jarvisGateFor("turn", 0, nil); g != nil {
		t.Fatal("a gate without a greeter")
	}
	if out, quiet := (*jarvisGate)(nil).frame([]int16{1, 2}); len(out) != 2 || quiet {
		t.Fatal("a nil gate held something back")
	}
}

// Until the greeter has decided, the gate stays out of the way: the wake sound and the quiet after it
// are the greeter's to judge.
func TestTheGateWaitsForTheGreeter(t *testing.T) {
	r := newGateRig(t, 500)
	r.g.jg.decided = false
	r.run(1000, 50)
	if r.sent != 1000*16 || r.quiets != 0 {
		t.Fatalf("sent %d samples and ended %d times before the greeter decided, want all and none", r.sent, r.quiets)
	}
}

// A bare "Hey Jarvis": the room only, with a spike now and then. Nothing is sent, and the turn ends
// once, after gateWait.
func TestARoomWithNobodyTalkingEndsTheTurnQuietly(t *testing.T) {
	r := newGateRig(t, 500)
	r.run(1000, 100)
	r.run(200, 900) // two windows of a spike, as measured on the Show
	r.run(2700, 100)
	if r.sent != 0 || r.quiets != 0 {
		t.Fatalf("before gateWait: sent %d samples, ended %d times, want none", r.sent, r.quiets)
	}
	r.run(200, 100)
	if r.sent != 0 || r.quiets != 1 {
		t.Fatalf("at gateWait: sent %d samples, ended %d times, want none and once", r.sent, r.quiets)
	}
	r.run(2000, 100)
	if r.sent != 0 || r.quiets != 1 {
		t.Fatalf("after: sent %d samples, ended %d times, want none and still once", r.sent, r.quiets)
	}
}

// A request after the name: the gate opens on it, with the second before it, and everything after
// goes on as it comes.
func TestARequestOpensTheGateWithWhatCameBefore(t *testing.T) {
	r := newGateRig(t, 500)
	r.run(1400, 100)
	r.run(1000, 1500)
	if r.quiets != 0 {
		t.Fatal("a request ended the turn")
	}
	if len(r.bursts) == 0 || r.bursts[0] != gateKeep {
		t.Fatalf("the gate opened with %v samples first, want the last second (%d)", r.bursts, gateKeep)
	}
	// It opened on the third loud window, 300 ms in: those 300 ms are inside the second it kept, and
	// the 700 ms after came as they were.
	if want := gateKeep + 700*16; r.sent != want {
		t.Fatalf("sent %d samples, want %d", r.sent, want)
	}
	r.run(6000, 100) // a long pause afterwards is the end of speech's to judge, not the gate's
	if r.quiets != 0 {
		t.Fatal("the gate ended a turn it had opened")
	}
}

// A request said soon after the sound, before a full second was held back, goes on whole.
func TestAnEarlyRequestIsSentWhole(t *testing.T) {
	r := newGateRig(t, 500)
	r.run(100, 100)
	r.run(400, 1500)
	if r.quiets != 0 || len(r.bursts) == 0 {
		t.Fatal("the gate did not open")
	}
	if want := 100*16 + 300*16; r.bursts[0] != want {
		t.Fatalf("the gate opened with %d samples, want everything held back (%d)", r.bursts[0], want)
	}
}

// talkOn feeds the gate levels of 100 ms each from the end of the wake sound to the greeter's decision,
// which heard them talk on.
func (r *gateRig) talkOn(levels ...int16) {
	r.g.jg.decided = false
	for _, l := range levels {
		r.run(100, l)
	}
	r.g.jg.decided, r.g.jg.talking = true, true
}

// "Hey Jarvis, wie spät ist es?" in one go: what is left of the request after the greeter has decided,
// 200 ms, would not open the gate alone; with what came before it does, and nothing is lost.
func TestARequestSaidStraightOnOpensTheGate(t *testing.T) {
	r := newGateRig(t, 500)
	r.talkOn(700, 300, 700)
	r.run(200, 900)
	r.run(5000, 20)
	if r.sent != 5500*16 || r.quiets != 0 {
		t.Fatalf("sent %d samples and ended %d times, want all and none", r.sent, r.quiets)
	}
}

// A short noise that passes for talking on: not enough of it, and the turn ends quietly.
func TestANoiseThatPassesForTalkingOnIsHeldBack(t *testing.T) {
	r := newGateRig(t, 500)
	r.talkOn(140, 580, 740)
	r.run(4200, 100)
	if r.sent != 300*16 || r.quiets != 1 {
		t.Fatalf("sent %d samples and ended %d times, want the 300 ms before the decision and once", r.sent, r.quiets)
	}
}

// What came before the decision counts only when they talked on: not the end of the wake sound, or a
// noise before the name.
func TestWhatCameBeforeTheNameDoesNotCount(t *testing.T) {
	r := newGateRig(t, 500)
	r.talkOn(900, 900, 900)
	r.g.jg.talking = false
	r.run(4200, 100)
	if r.sent != 300*16 || r.quiets != 1 {
		t.Fatalf("sent %d samples and ended %d times, want the 300 ms before the decision and once", r.sent, r.quiets)
	}
}
