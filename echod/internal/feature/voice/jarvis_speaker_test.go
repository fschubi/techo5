package voice

import (
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// speakerSays is what Home Assistant is left with.
func speakerSays(t *testing.T, s *jarvisSpeaker, want, when string) {
	t.Helper()
	s.publish()
	if got := s.sensor.Get(); got != want {
		t.Fatalf("%s: %q, want %q", when, got, want)
	}
}

func speakerRig(t *testing.T) (*jarvisSpeaker, time.Time) {
	JarvisNamed(-1, "", 0)
	t.Cleanup(func() { JarvisNamed(-1, "", 0) })
	s := newJarvisSpeaker()
	s.Restore(config.Config{})
	speakerSays(t, s, speakerNobody, "at start-up")
	return s, time.Unix(1000, 0)
}

func namedAt(slot int, name string, at time.Time) {
	named.Lock()
	defer named.Unlock()
	named.slot, named.name, named.at = slot, name, at
}

func TestTheSpeakerIsWhoWokeTheTurn(t *testing.T) {
	s, t0 := speakerRig(t)
	s.opens(0, true, false, t0)
	speakerSays(t, s, speakerNobody, "voice not worked out yet")
	s.heard(0, "Schubi", t0.Add(500*time.Millisecond))
	speakerSays(t, s, "Schubi", "voice after the turn opened")

	s.opens(0, false, true, t0.Add(8*time.Second))
	speakerSays(t, s, "Schubi", "a follow-up")

	// The next turn never shows the one before, not for a voice nobody knows either.
	t1 := t0.Add(20 * time.Second)
	namedAt(0, "Schubi", t0.Add(500*time.Millisecond))
	s.opens(0, true, false, t1)
	speakerSays(t, s, speakerNobody, "a new turn")
	s.heard(0, "", t1.Add(500*time.Millisecond))
	speakerSays(t, s, speakerNobody, "a voice not known")
	s.heard(0, "Melli", t1.Add(time.Second))
	speakerSays(t, s, speakerNobody, "a second voice in the same turn")
}

func TestTheSpeakerKnownBeforeTheTurnOpens(t *testing.T) {
	s, t0 := speakerRig(t)
	namedAt(0, "Melli", t0.Add(500*time.Millisecond))
	s.opens(0, true, false, t0)
	speakerSays(t, s, "Melli", "voice before the turn opened")
	// The television, set off while the turn runs.
	s.heard(0, "Schubi", t0.Add(2*time.Second))
	speakerSays(t, s, "Melli", "another wake word in the turn")
}

func TestTheSpeakerOfNobodysWakeWord(t *testing.T) {
	s, t0 := speakerRig(t)
	namedAt(0, "Schubi", t0)
	s.opens(0, false, false, t0)
	speakerSays(t, s, speakerNobody, "the button")
	s.heard(0, "Schubi", t0.Add(time.Second))
	speakerSays(t, s, speakerNobody, "a wake word after the button")

	s.opens(0, true, false, t0.Add(10*time.Second))
	s.heard(1, "Melli", t0.Add(10*time.Second))
	speakerSays(t, s, speakerNobody, "the other wake word")
	s.heard(0, "Melli", t0.Add(14*time.Second))
	speakerSays(t, s, speakerNobody, "a voice too late to be the turn's")
}

// wakeableTurn is a conversation with nothing on, that a wake word can open.
func wakeableTurn(t *testing.T) *conversation {
	t.Helper()
	c := idleTurn(t)
	c.ha.ready = func() bool { return true }
	c.ha.start = func(string) error { return nil }
	c.ha.stop = func() error { return nil }
	c.ha.finished = func(bool) error { return nil }
	c.listen = func(string, time.Duration) (<-chan []int16, []int16, func()) {
		ch := make(chan []int16)
		close(ch) // no audio: nobody here empties the queue to Home Assistant
		return ch, nil, func() {}
	}
	was := wakeChime
	wakeChime = func(int, bool) {}
	t.Cleanup(func() {
		c.handle(event{kind: evCancel})
		streams.Wait()
		wakeChime = was
	})
	return c
}

// Through the conversation and the voice recognition's own call, in both orders.
func TestATurnTellsHomeAssistantWhoSpoke(t *testing.T) {
	was := lastSpeaker
	lastSpeaker = newJarvisSpeaker()
	JarvisNamed(-1, "", 0)
	t.Cleanup(func() { lastSpeaker = was; JarvisNamed(-1, "", 0) })

	c := wakeableTurn(t)
	if !c.start(nextTurn{slot: 0, woke: true, at: time.Now()}) {
		t.Fatal("the turn did not open")
	}
	speakerSays(t, lastSpeaker, speakerNobody, "opened")
	JarvisNamed(0, "Schubi", -20)
	speakerSays(t, lastSpeaker, "Schubi", "named")

	c = wakeableTurn(t)
	JarvisNamed(0, "Melli", -20)
	if !c.start(nextTurn{slot: 0, woke: true, at: time.Now()}) {
		t.Fatal("the second turn did not open")
	}
	speakerSays(t, lastSpeaker, "Melli", "named first")
}
