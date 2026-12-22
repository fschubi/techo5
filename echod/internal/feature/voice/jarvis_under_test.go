package voice

import (
	"testing"
	"time"
)

// underRig is a greeter with the gate behind it, as in pump: a known voice, the wake sound over after
// 500 ms, the name decided on at 800 ms and over 1000 ms later (greetRig).
type underRig struct {
	*greetRig
	gate *jarvisGate
	got  []int16 // what was sent
	skip int     // of it, what the end of speech is not to hear
	end  int     // how often the turn was ended for nobody talking
}

func newUnderRig(t *testing.T) *underRig {
	was := gateLevel
	gateLevel = 500
	t.Cleanup(func() { gateLevel = was })
	r := &underRig{greetRig: newGreetRig(t, true)}
	r.gate = jarvisGateFor("under", 0, r.g)
	JarvisNamed(0, "one", dbfs(5000))
	r.say(500, 20) // the sound
	r.say(320, 20) // the quiet the name is said after
	if len(r.played) != 1 {
		t.Fatalf("the name was said %d times", len(r.played))
	}
	r.got = nil // what went on before the name is not looked at here
	return r
}

func (r *underRig) say(ms int, level int16) {
	for range ms / 20 {
		f := make([]int16, greetWindow)
		for i := range f {
			f[i] = level
			if i%2 == 1 {
				f[i] = -level
			}
		}
		if out := r.g.frame(f); out != nil {
			r.g.fresh()
			gated, quiet := r.gate.frame(out)
			if quiet {
				r.end++
			}
			r.skip += r.gate.underName()
			r.got = append(r.got, gated...)
		}
		r.now = r.now.Add(20 * time.Millisecond)
	}
}

// ms is how much of what was sent is at level.
func (r *underRig) ms(level int16) int {
	n := 0
	for _, s := range r.got {
		if s == level || s == -level {
			n++
		}
	}
	return n * 1000 / 16000
}

// Seen live on the Show 8, 22 December: "Mach das Licht im Esszimmer an" begun while the name was said
// reached speech-to-text as "Zimmer an".
func TestARequestBegunUnderTheNameIsSentWhole(t *testing.T) {
	for _, into := range []int{100, 300, 600} { // ms into the name
		r := newUnderRig(t)
		r.say(into, 30)
		r.say(1700, 3000)
		if got := r.ms(3000); got < 1690 {
			t.Errorf("begun %d ms into the name: %d ms of 1700 were sent", into, got)
		}
		if r.skip == 0 {
			t.Errorf("begun %d ms into the name: the end of speech was given the name's time as well", into)
		}
	}
}

// What is left of the name itself is not a request, and does not go before one said after it.
func TestTheNameItselfIsNotSent(t *testing.T) {
	r := newUnderRig(t)
	r.say(980, 700) // the name, as the canceller leaves it
	r.say(5000, 30)
	if len(r.got) != 0 || r.end != 1 {
		t.Fatalf("nobody talked: %d samples sent, ended %d times", len(r.got), r.end)
	}

	r = newUnderRig(t)
	r.say(980, 700)
	r.say(500, 30) // someone who waited for the name
	r.say(1000, 3000)
	if got := r.ms(700); got != 0 {
		t.Errorf("%d ms of the name were sent before a request said after it", got)
	}
	if got := r.ms(3000); got != 1000 || r.skip != 0 {
		t.Errorf("%d ms of 1000 were sent, %d samples skipped", got, r.skip)
	}
}

// Through pump: the turn ends on the quiet after a request begun under the name, not before.
func TestATurnBegunUnderTheNameEndsAfterIt(t *testing.T) {
	was := gateLevel
	gateLevel = 500
	t.Cleanup(func() { gateLevel = was })
	var frames [][]int16
	add := func(n int, level float64) {
		for range n {
			frames = append(frames, voiceAt(1, level))
		}
	}
	add(2, 1500) // the end of the wake word
	for len(frames) < int(toneEnds(0, false)/(100*time.Millisecond))+1+3 {
		add(1, 20)
	}
	add(4, 700) // the name, then the request over it, and on
	add(18, 3000)
	played, ended := greetTurn(t, frames...)
	if played != 1 || ended {
		t.Fatalf("said the name %d times, ended while the request was said: %v", played, ended)
	}
	add(10, 20)
	be := &countingBackend{}
	if _, ended := greetTurnTo(t, be, frames...); !ended {
		t.Fatal("the quiet after the request did not end the turn")
	}
	// Home Assistant refuses a message that is too long, and with auto gain two channels go in one.
	for i, m := range be.got {
		if 2*len(m)+16 > noiseMessage {
			t.Errorf("message %d is %d bytes a channel, too large for two in one", i, len(m))
		}
	}
}
