package voice

// echo-jarvis-os: "Hey Jarvis" said again before any request starts the listening afresh. TECHO5 takes a
// wake word said while the device listens for part of the sentence, and drops it: right in the middle of a
// request, but after a bare "Hey Jarvis" the second one opened the gate (jarvis_gate.go) and went to
// speech-to-text as the request. To whoever said it, the device had not heard them: 5 of 21 calls from
// 3 m on the Show 8 (docs/messungen/2026-12-21-show8-20-rufe-3m.md).
//
// So while the gate is shut, or was only just opened (by the wake word itself, which is loud enough), a
// wake word takes the turn over, as it does once the device is thinking. Without a gate nothing changes.

import (
	"sync"
	"time"
)

// againWord is how long before a wake word is recognized the gate may have opened on it. Measured: 0.40
// to 0.57 s.
const againWord = time.Second

// waitingFor is the turn whose gate has nobody's request yet.
var waitingFor struct {
	sync.Mutex
	turn   string
	opened time.Time // when the gate opened; zero while it is shut
}

// waits is the gate holding back: nobody has begun a request in its turn.
func (g *jarvisGate) waits() {
	waitingFor.Lock()
	waitingFor.turn, waitingFor.opened = g.turn, time.Time{}
	waitingFor.Unlock()
}

// begins is the gate opening. Whoever talked straight on after the wake sound is in their request.
func (g *jarvisGate) begins(now time.Time) {
	waitingFor.Lock()
	defer waitingFor.Unlock()
	if waitingFor.turn != g.turn {
		return // another turn has begun since
	}
	if g.jg.talking {
		waitingFor.turn = ""
		return
	}
	waitingFor.turn, waitingFor.opened = g.turn, now
}

// jarvisAgain is whether a wake word heard now, while turn listens, is a new call and not part of a
// request.
func jarvisAgain(turn string) bool {
	waitingFor.Lock()
	defer waitingFor.Unlock()
	if turn == "" || waitingFor.turn != turn {
		return false
	}
	return waitingFor.opened.IsZero() || greetClock().Sub(waitingFor.opened) <= againWord
}
