package voice

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/mic"

	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
)

// greetRig runs one greeter on a clock the test moves: frames of 20 ms at level, the wake sound over
// 500 ms after the turn opens.
type greetRig struct {
	t      *testing.T
	now    time.Time
	g      *jarvisGreeter
	played []speaker.Note
	fresh  int
}

func newGreetRig(t *testing.T, recording bool) *greetRig {
	r := &greetRig{t: t, now: time.Unix(1000, 0)}
	wasClock, wasPlay, wasNote, wasAfter := greetClock, greetPlay, greetNote, greetAfter
	sayName(t, true)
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

// run feeds ms of frames at level, and returns how many of them were held back.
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
		if out == nil {
			silent++
		} else if r.g.fresh() {
			r.fresh++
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
	if silent := r.run(200, 3000); silent != 0 || r.fresh != 1 {
		t.Fatalf("%d frames held back after the name, fresh %d times", silent, r.fresh)
	}
	r.run(2000, 50)
	if len(r.played) != 1 || r.fresh != 1 {
		t.Fatalf("said the name again: %d, fresh %d", len(r.played), r.fresh)
	}
}

// Talking on after the sound: no name, nothing held back.
func TestTalkingOnGetsTheSoundAlone(t *testing.T) {
	r := newGreetRig(t, true)
	JarvisNamed(0, "one", dbfs(10000))
	r.run(500, 3000)
	if silent := r.run(1000, 8000); silent != 0 || len(r.played) != 0 || r.fresh != 0 {
		t.Fatalf("played %d, %d frames silent", len(r.played), silent)
	}
	if !r.g.talking {
		t.Fatal("the gate is not told that they talk on")
	}
}

// A voice it does not know: the gate is told whether they talk on all the same.
func TestTalkingOnIsToldForAnyVoice(t *testing.T) {
	for level, want := range map[int16]bool{8000: true, 50: false} {
		r := newGreetRig(t, true)
		JarvisNamed(0, "", dbfs(10000))
		r.run(500, 3000)
		r.run(1000, level)
		if r.g.talking != want {
			t.Errorf("level %d: talking %v, want %v", level, r.g.talking, want)
		}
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
	if out := g.frame(f); &out[0] != &f[0] || g.fresh() {
		t.Fatal("a nil greeter changed the frame")
	}
}

// greetTurn runs a whole turn, with a wake sound and the canceller, through pump: frames of 100 ms, a
// known voice whose name has a recording, and a clock that moves 100 ms with every frame sent.
func greetTurn(t *testing.T, frames ...[]int16) (played int, ended bool) {
	t.Helper()
	return greetTurnTo(t, &sink{}, frames...)
}

func greetTurnTo(t *testing.T, be backend, frames ...[]int16) (played int, ended bool) {
	t.Helper()
	sayName(t, true)
	return greetTurnAs(t, be, frames...)
}

// sayName sets JARVIS_GREET for a test.
func sayName(t *testing.T, on bool) {
	was := greetSpoken
	greetSpoken = on
	t.Cleanup(func() { greetSpoken = was })
}

func greetTurnAs(t *testing.T, be backend, frames ...[]int16) (played int, ended bool) {
	t.Helper()
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	_ = config.Set().Wake(0).Tone(config.ToneHA)
	_ = config.Set().Microphone().Cancel(true)
	var sent atomic.Int64
	base := time.Unix(1000, 0)
	at := func() time.Time { return base.Add(time.Duration(sent.Load()) * 100 * time.Millisecond) }
	wasClock, wasGreet, wasPlay, wasNote, wasAfter := clock, greetClock, greetPlay, greetNote, greetAfter
	clock, greetClock = at, at
	var plays atomic.Int32
	greetPlay = func(speaker.Note) { plays.Add(1) }
	greetNote = func(string) (speaker.Note, bool) { return speaker.Note{Ms: 900}, true }
	greetAfter = func() time.Duration { return 200 * time.Millisecond }
	t.Cleanup(func() {
		JarvisNamed(-1, "", 0)
		clock, greetClock, greetPlay, greetNote, greetAfter = wasClock, wasGreet, wasPlay, wasNote, wasAfter
	})
	JarvisNamed(0, "one", dbfs(5000))

	c := &conversation{source: mic.New(), out: make(chan func() error, 1024), events: make(chan event, 64)}
	ch := make(chan []int16)
	go func() {
		for _, f := range frames {
			ch <- f
			sent.Add(1)
		}
		close(ch)
	}()
	c.pump(context.Background(), be, 0, false, false, holdsForTone(0, false), "turn", -1, 0, nil, ch)
	for len(c.out) > 0 {
		_ = (<-c.out)()
	}
	for len(c.events) > 0 {
		if (<-c.events).kind == evSpokeEnd {
			ended = true
		}
	}
	return int(plays.Load()), ended
}

// "Hey Jarvis", a pause for the name, the name, a pause, the request: the turn ends on the quiet after
// the request, not in the pauses around the name (seen live: it ended while the name was said).
func TestARequestAfterTheNameIsHeard(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	_ = config.Set().Wake(0).Tone(config.ToneHA)
	_ = config.Set().Microphone().Cancel(true)
	sound := int(toneEnds(0, false)/(100*time.Millisecond)) + 1

	var frames [][]int16
	frames = append(frames, voiceAt(1, 1500), voiceAt(1, 1500)) // the end of the wake word
	for len(frames) < sound+3+11+5 {                            // the sound, the quiet, the name, a pause
		frames = append(frames, voiceAt(1, 20))
	}
	played, ended := greetTurn(t, frames...)
	if played != 1 {
		t.Fatalf("the name was said %d times", played)
	}
	if ended {
		t.Fatal("the turn ended before the request, in the pauses around the name")
	}
	for range 15 {
		frames = append(frames, voiceAt(1, 1500))
	}
	if _, ended := greetTurn(t, frames...); ended {
		t.Fatal("the turn ended while the request was being said")
	}
	for range 10 {
		frames = append(frames, voiceAt(1, 20))
	}
	if _, ended := greetTurn(t, frames...); !ended {
		t.Fatal("the quiet after the request did not end the turn")
	}
}

// The turn's name is the voice's once it is known, and a new turn starts without one.
func TestTheTurnNameIsTheVoices(t *testing.T) {
	setTurnName("Melli")
	c := &conversation{}
	if g := c.jarvisGreeter(0, true, time.Now()); g != nil || JarvisTurnName() != "Melli" {
		t.Fatalf("a follow-up: greeter %v, name %q", g, JarvisTurnName())
	}
	c.jarvisGreeter(0, false, time.Time{})
	if JarvisTurnName() != "" {
		t.Fatalf("a new turn kept %q", JarvisTurnName())
	}
}
