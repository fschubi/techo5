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
	// Every rig's turn has the same id: none may wait from the test before.
	waitingFor.Lock()
	waitingFor.turn, waitingFor.opened = "", time.Time{}
	waitingFor.Unlock()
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

// "Hey Jarvis, wie spät ist es?" in one go: the greeter heard them talk on, and what is left of the
// request, 200 ms, would never open the gate. It is sent, and the turn is not ended.
func TestTalkingOnIsNotHeldBack(t *testing.T) {
	r := newGateRig(t, 150)
	r.g.jg.talking, r.g.jg.loudest = true, dbfs(900)
	r.run(200, 900)
	r.run(5000, 20)
	if r.sent != 5200*16 || r.quiets != 0 {
		t.Fatalf("sent %d samples and ended %d times, want all and none", r.sent, r.quiets)
	}
}

// A quiet wake word, and a room close enough under it to pass for talking on: the gate judges, and with
// nobody talking the turn ends quietly.
func TestARoomThatPassesForTalkingOnIsHeldBack(t *testing.T) {
	r := newGateRig(t, 150)
	r.g.jg.talking, r.g.jg.loudest = true, -51.5 // as measured on Dot A
	r.run(4200, 40)
	if r.sent != 0 || r.quiets != 1 {
		t.Fatalf("sent %d samples and ended %d times, want none and once", r.sent, r.quiets)
	}
}

// voicelessTurn runs the greeter and the gate of one turn together, 20 ms at a time, with nobody ever
// saying whose voice it was: no voices learnt on the device, or too little heard. The wake sound is over
// after 400 ms. levels is what is heard after it, by the 100 ms.
func voicelessTurn(t *testing.T, levels []int16) (r *gateRig) {
	r = newGateRig(t, 150)
	JarvisNamed(-1, "", 0)
	r.g.jg = (*conversation)(nil).jarvisGreeter(0, false, r.now.Add(400*time.Millisecond))
	r.run2(400, 1000) // the wake sound
	for _, l := range levels {
		r.run2(100, l)
	}
	return r
}

// run2 is run through the greeter as well.
func (r *gateRig) run2(ms int, level int16) {
	for range ms / 20 {
		f := make([]int16, greetWindow)
		for i := range f {
			f[i] = level
		}
		if f = r.g.jg.frame(f); f != nil {
			out, quiet := r.g.frame(f)
			if quiet {
				r.quiets++
			}
			r.sent += len(out)
		}
		r.now = r.now.Add(20 * time.Millisecond)
	}
}

func roomAfter(request int) []int16 {
	l := make([]int16, 60)
	for i := range l {
		l[i] = 20
		if i < request {
			l[i] = 900
		}
	}
	return l
}

// A short request in one go on a device that cannot tell whose voice it was: it is over about when the
// greeter gives up waiting for the voice, and the turn must go on for it to be answered.
func TestARequestWithoutAVoiceResultIsNotLost(t *testing.T) {
	for _, request := range []int{3, 8, 11, 12} { // 100 ms each
		r := voicelessTurn(t, roomAfter(request))
		if r.quiets != 0 || r.sent != 6400*16 {
			t.Errorf("request of %d ms: ended %d times, sent %d ms of 6400", request*100, r.quiets, r.sent/16)
		}
	}
}

// Nobody talks after the wake sound on such a device: the turn still ends quietly.
func TestAnEmptyTurnWithoutAVoiceResultEndsQuietly(t *testing.T) {
	r := voicelessTurn(t, roomAfter(0))
	if r.quiets != 1 {
		t.Errorf("ended %d times, want once", r.quiets)
	}
	if jarvisAgain("turn") != true {
		t.Error("a second wake word would not start the listening afresh")
	}
}
