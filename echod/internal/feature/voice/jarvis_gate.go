package voice

// echo-jarvis-os: nothing goes to speech-to-text until somebody talks. Once the greeter has decided
// (the name was said, or only the sound was), what the microphones hear is held back until it is loud
// enough, for long enough, to be a request; then the second before it goes on with it, so the start of
// the request is not lost. If nobody talks for gateWait the turn ends quietly, as one with nothing
// said, and speech-to-text is never asked about a room's noise.
//
// Without it, a turn after a bare "Hey Jarvis" sent seconds of room noise, which Whisper on the server
// took 9 to 40 s over and wrote a sentence for that nobody said ("Das war's für heute."). Measured on
// the Show 8, 20 December: requests reach 1000 to 3000 (RMS over 100 ms, what is sent), the room 30 to
// 160 with single spikes up to 920 (docs/messungen/2026-12-20-show8-erste-rufe-schubi.md).
//
// Whoever talks straight on ("Hey Jarvis, wie spät ist es?") has said much of a short request by the
// time the greeter has decided, and what is left of it is too little to open the gate. So the windows
// from the end of the wake sound on count as well when the greeter heard them talk on. Not opened
// outright: on the Show 8 a noise in the room passed for talking on after 2 of 7 bare wakes
// (docs/messungen/2026-12-21-dot-a-sperre-eichen.md).
//
// The level is the device's, as what is sent is leveled differently on each: JARVIS_SPEECH_GATE in the
// daemon's environment, the RMS a window has to reach. Unset, or "off", there is no gate.

import (
	"log/slog"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/activity"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/mic"
)

const (
	// gateWindow is what one decision looks at: 100 ms.
	gateWindow = mic.Rate / 10
	// gateNeed of the last gateOf windows have to reach the level for the gate to open.
	gateNeed = 3
	gateOf   = 5
	// gateKeep is how much before the opening goes on with it.
	gateKeep = mic.Rate
	// gateWait is how long nobody may talk before the turn ends.
	gateWait = 4 * time.Second
)

// evJarvisQuiet ends a turn the gate heard nobody talk in; text is the turn's id. Far past the
// events TECHO5 numbers, so a new one of theirs never takes its number.
const evJarvisQuiet eventKind = 1000

// gateLevel is JARVIS_SPEECH_GATE, read once; 0 is no gate.
var gateLevel = gateLevelFrom(os.Getenv("JARVIS_SPEECH_GATE"))

func gateLevelFrom(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "off") {
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		slog.Warn("jarvis gate: JARVIS_SPEECH_GATE is not a level, no gate", "value", s)
		return 0
	}
	return v
}

// jarvisGate is one turn's.
type jarvisGate struct {
	turn  string // its id
	slot  int
	level float64
	jg    *jarvisGreeter

	started time.Time // the first frame held back
	open    bool
	ended   bool // the turn was told to end: nothing more to do

	kept    []int16 // the last gateKeep samples held back
	sum     float64
	n       int
	recent  [gateOf]bool
	windows int
	loudest float64
}

// jarvisGate is the gate for a turn with a greeter; nil (no gate) for a follow-up, a turn without a
// wake sound, or with no level set.
func jarvisGateFor(turn string, slot int, jg *jarvisGreeter) *jarvisGate {
	if jg == nil || gateLevel <= 0 {
		return nil
	}
	return &jarvisGate{turn: turn, slot: slot, level: gateLevel, jg: jg}
}

// frame is what of frame is sent now: frame itself, nothing (nil) while it is held back, or, as the
// gate opens, what was held back with it. quiet is true once, when the turn is to end for nobody
// talking.
func (g *jarvisGate) frame(frame []int16) (out []int16, quiet bool) {
	if g == nil || g.open {
		return frame, false
	}
	if !g.jg.decided {
		// Sent all the same; only counted, for whoever is already talking.
		if !greetClock().Before(g.jg.soundEnds) {
			g.count(frame)
		}
		return frame, false
	}
	if g.ended {
		return nil, false
	}
	now := greetClock()
	if g.started.IsZero() {
		g.started = now
		g.waits()
		if !g.jg.talking {
			// The name has been said since, or nobody was talking: from here on only.
			g.sum, g.n, g.recent, g.loudest = 0, 0, [gateOf]bool{}, 0
		}
	}
	g.kept = append(g.kept, frame...) // a copy: the frame's array is not ours to keep
	if over := len(g.kept) - gateKeep; over > 0 {
		g.kept = append(g.kept[:0], g.kept[over:]...)
	}
	if g.count(frame) {
		g.open = true
		g.begins(now)
		slog.Info("jarvis gate: somebody talks, sending", "slot", g.slot+1,
			"after_ms", now.Sub(g.started).Milliseconds(), "kept_ms", len(g.kept)*1000/mic.Rate,
			"level", g.level, "talking_on", g.jg.talking)
		out, g.kept = g.kept, nil
		return out, false
	}
	if now.Sub(g.started) >= gateWait {
		g.ended = true
		slog.Info("jarvis gate: nobody talked, ending quietly", "slot", g.slot+1,
			"waited_ms", now.Sub(g.started).Milliseconds(), "loudest", math.Round(g.loudest), "level", g.level)
		return nil, true
	}
	return nil, false
}

// count takes frame into the windows, and is whether enough of the last ones reach the level.
func (g *jarvisGate) count(frame []int16) bool {
	for _, s := range frame {
		g.sum += float64(s) * float64(s)
		g.n++
		if g.n < gateWindow {
			continue
		}
		rms := math.Sqrt(g.sum / gateWindow)
		g.sum, g.n = 0, 0
		g.loudest = max(g.loudest, rms)
		g.recent[g.windows%gateOf] = rms >= g.level
		g.windows++
	}
	loud := 0
	for _, r := range g.recent {
		if r {
			loud++
		}
	}
	return loud >= gateNeed
}

// jarvisQuiet ends the turn the gate heard nobody talk in, as one with nothing said.
func (c *conversation) jarvisQuiet(e event) {
	if c.phase == phaseListening && c.turn != nil && e.text == c.turn.ID() {
		c.idle("nothing said", activity.NoSpeech)
	}
}
