package voice

import (
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
)

// greetRig runs one greeter on a clock the test moves: frames of 20 ms at level, the wake sound over
// 500 ms after the turn opens.
type greetRig struct {
	t      *testing.T
	now    time.Time
	g      *jarvisGreeter
	played []speaker.Note
}

func newGreetRig(t *testing.T, recording bool) *greetRig {
	r := &greetRig{t: t, now: time.Unix(1000, 0)}
	wasClock, wasPlay, wasNote, wasAfter := greetClock, greetPlay, greetNote, greetAfter
	greetClock = func() time.Time { return r.now }
	greetPlay = func(n speaker.Note) { r.played = append(r.played, n) }
	greetNote = func(name string) (speaker.Note, bool) { return speaker.Note{Ms: 800}, recording }
	greetAfter = func() time.Duration { return 200 * time.Millisecond }
	t.Cleanup(func() {
		JarvisNamed(-1, "", 0)
		greetClock, greetPlay, greetNote, greetAfter = wasClock, wasPlay, wasNote, wasAfter
	})
	JarvisNamed(-1, "", 0) // nothing left from another test
	r.g = (*conversation)(nil).jarvisGreeter(0, false, r.now.Add(500*time.Millisecond))
	return r
}

// run feeds ms of frames at level, and returns how many of them went out silent.
func (r *greetRig) run(ms int, level int16) (silent int) {
	for range ms / 20 {
		f := make([]int16, greetWindow)
		for i := range f {
			f[i] = level
			if i%2 == 1 {
				f[i] = -level
			}
		}
		out := r.g.frame(f)
		if out[0] == 0 && level != 0 {
			silent++
		}
		r.now = r.now.Add(20 * time.Millisecond)
	}
	return silent
}

// Quiet after the sound and a known voice: the name is said once, and the microphone sends silence
// for as long as it sounds.
func TestAQuietRoomIsAnsweredByName(t *testing.T) {
	r := newGreetRig(t, true)
	r.run(200, 3000)                   // the word's tail and the sound
	JarvisNamed(0, "one", dbfs(10000)) // worked out while the sound plays
	r.run(300, 3000)
	r.run(320, 50) // quiet after the sound: 300 ms and the deciding frame
	if len(r.played) != 1 {
		t.Fatalf("played %d names", len(r.played))
	}
	// Decided on the frame at 800 ms: silent up to 1800 ms, the name's 800 and greetAfter's 200.
	if silent := r.run(980, 3000); silent != 49 {
		t.Fatalf("%d of 49 frames silent while the name sounds", silent)
	}
	if silent := r.run(200, 3000); silent != 0 {
		t.Fatalf("%d frames silent after the name", silent)
	}
	r.run(2000, 50)
	if len(r.played) != 1 {
		t.Fatalf("said the name again: %d", len(r.played))
	}
}

// Talking on after the sound: no name, nothing held back.
func TestTalkingOnGetsTheSoundAlone(t *testing.T) {
	r := newGreetRig(t, true)
	JarvisNamed(0, "one", dbfs(10000))
	r.run(500, 3000)
	if silent := r.run(1000, 8000); silent != 0 || len(r.played) != 0 {
		t.Fatalf("played %d, %d frames silent", len(r.played), silent)
	}
}

// A voice it does not know, or a name with no recording: the sound alone.
func TestNoNameNoGreeting(t *testing.T) {
	r := newGreetRig(t, true)
	JarvisNamed(0, "", dbfs(10000))
	r.run(1500, 50)
	r2 := newGreetRig(t, false)
	JarvisNamed(0, "one", dbfs(10000))
	r2.run(1500, 50)
	if len(r.played)+len(r2.played) != 0 {
		t.Fatal("greeted without a known name and a recording")
	}
}

// The voice worked out late, after the quiet: still in time up to greetWait.
func TestALateNameIsWaitedFor(t *testing.T) {
	r := newGreetRig(t, true)
	r.run(1000, 50)
	JarvisNamed(0, "one", dbfs(10000))
	r.run(100, 50)
	if len(r.played) != 1 {
		t.Fatalf("played %d", len(r.played))
	}
}

// A follow-up, or a turn without a sound, has no greeter, and passes its frames as they are.
func TestAFollowUpIsNotGreeted(t *testing.T) {
	if g := (*conversation)(nil).jarvisGreeter(0, true, time.Now()); g != nil {
		t.Fatal("a follow-up got a greeter")
	}
	if g := (*conversation)(nil).jarvisGreeter(0, false, time.Time{}); g != nil {
		t.Fatal("a turn without a sound got a greeter")
	}
	f := []int16{1, 2}
	var g *jarvisGreeter
	if out := g.frame(f); &out[0] != &f[0] {
		t.Fatal("a nil greeter changed the frame")
	}
}
