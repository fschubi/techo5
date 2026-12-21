package voice

import (
	"testing"
	"time"
)

// Whether a second wake word is a new call: while the gate is shut, and just after it opened on the word
// itself; not in a request, in another turn, or with nobody waiting.
func TestAWakeWordAgainIsANewCallOnlyBeforeARequest(t *testing.T) {
	r := newGateRig(t, 500)
	r.g.jg.decided = false
	r.run(300, 1500)
	if jarvisAgain("turn") {
		t.Fatal("a new call while the wake sound is still judged")
	}
	r.g.jg.decided = true
	r.run(1000, 50)
	if !jarvisAgain("turn") {
		t.Fatal("not a new call while nobody has talked")
	}
	if jarvisAgain("another") || jarvisAgain("") {
		t.Fatal("a new call in a turn that is not waiting")
	}
	r.run(800, 1500) // the word: it opens the gate 300 ms in, and is recognized 500 ms after
	if !r.g.open || !jarvisAgain("turn") {
		t.Fatalf("open %v: the word that opened the gate is not a new call", r.g.open)
	}
	r.run(800, 1500) // still talking: a request
	if jarvisAgain("turn") {
		t.Fatal("a new call in the middle of a request")
	}
}

// Whoever talked straight on is in their request from the start.
func TestAWakeWordInARequestSaidStraightOnIsPartOfIt(t *testing.T) {
	r := newGateRig(t, 500)
	r.g.jg.talking, r.g.jg.loudest = true, dbfs(900)
	r.run(100, 900)
	if !r.g.open || jarvisAgain("turn") {
		t.Fatalf("open %v: a new call in a request said straight on", r.g.open)
	}
}

// The conversation: said again before a request, the turn is taken over and a new one listens; in a
// request it is dropped, as TECHO5 does.
func TestAWakeWordAgainStartsListeningAfresh(t *testing.T) {
	for _, before := range []bool{true, false} {
		r := newWakeRig(t, "Home Assistant 2026.12.1")
		r.at = time.Now().Truncate(time.Millisecond)
		r.handle(event{kind: evStart, slot: 0, woke: true, at: r.at})
		r.drain()
		if r.phase != phaseListening {
			t.Fatalf("phase %s, want listening", r.phase)
		}
		first := r.turn.ID()
		g := &jarvisGate{turn: first, jg: &jarvisGreeter{}}
		g.waits()
		if !before {
			g.begins(greetClock().Add(-2 * againWord))
		}
		r.handle(event{kind: evStart, slot: 0, woke: true, at: r.at.Add(3 * time.Second)})
		if before {
			r.handle(event{kind: evRunEnd}) // the run taken over closes
		}
		r.drain()
		if r.phase != phaseListening {
			t.Fatalf("phase %s after the second wake word, want listening", r.phase)
		}
		if again := r.turn.ID() != first; again != before {
			t.Fatalf("before a request %v: a new turn %v", before, again)
		}
	}
}

// Whoever is slow to talk on, too quietly for the gate to open at once, is in their request once it does.
func TestTalkingOnQuietlyIsARequestOnceTheGateOpens(t *testing.T) {
	r := newGateRig(t, 500)
	r.g.jg.talking, r.g.jg.loudest = true, dbfs(300)
	r.run(200, 300)
	if r.g.open || !jarvisAgain("turn") {
		t.Fatalf("open %v: not a new call while nobody has talked loud enough", r.g.open)
	}
	r.run(400, 900)
	if !r.g.open || jarvisAgain("turn") {
		t.Fatalf("open %v: a new call in a request", r.g.open)
	}
}
