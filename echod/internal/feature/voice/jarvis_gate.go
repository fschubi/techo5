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
// Whoever talks straight on ("Hey Jarvis, wie spät ist es?") is not held back at all: the greeter has
// heard them already, and what is left of a short request by then is too little to open the gate
// (docs/messungen/2026-12-21-dot-a-sperre-eichen.md, call 6). Only when what the greeter heard reaches
// the gate's level, though: after a quiet or far-off wake word the room alone is close enough to it to
// pass for talking on (same place, second round, call 10), and then the gate judges as ever.
//
// Whoever begins their request while the name is said is in the middle of it when the gate begins to
// listen, and opens it within gateUnder: then what was heard under the name goes ahead of the rest.
// Before, it was thrown away, and "Mach das Licht im Esszimmer an" arrived as "Zimmer an"
// (docs/messungen/2026-12-22-show8-darts-rufe-befehle.md). Whoever waits for the name opens the gate
// later, and the name's time is dropped with what the canceller left of it.
//
// Counting the windows from the end of the wake sound on, with 3 of 5 still needed, was tried on the
// Show 8 instead: it held back most of a noise that passed for talking on, and lost 1 of 7 requests
// (docs/messungen/2026-12-21-show8-20-rufe-3m.md). A lost request is the worse of the two.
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
	// gateUnder is how soon after the name the gate has to open for the request to have begun under
	// it. Opening takes 300 ms of talk, so this leaves 200 for the gap between two words.
	gateUnder = 500 * time.Millisecond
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
	made  time.Time

	started time.Time // the first frame held back
	open    bool
	ended   bool // the turn was told to end: nothing more to do

	kept    []int16 // the last gateKeep samples held back
	under   int     // samples from under the name in what frame last gave, until underName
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
	return &jarvisGate{turn: turn, slot: slot, level: gateLevel, jg: jg, made: greetClock()}
}

// frame is what of frame is sent now: frame itself, nothing (nil) while it is held back, or, as the
// gate opens, what was held back with it. quiet is true once, when the turn is to end for nobody
// talking.
func (g *jarvisGate) frame(frame []int16) (out []int16, quiet bool) {
	if g == nil || g.open || !g.jg.decided {
		return frame, false
	}
	if g.ended {
		return nil, false
	}
	g.level = gateLevel
	if wordWhispered(g.slot, g.made) {
		g.level *= whisperGate
	}
	if g.jg.talking && g.jg.loudest >= dbfs(g.level) {
		g.open = true
		slog.Info("jarvis gate: talking on, sending", "slot", g.slot+1)
		return frame, false
	}
	now := greetClock()
	if g.started.IsZero() {
		g.started = now
		g.waits()
	}
	g.kept = append(g.kept, frame...) // a copy: the frame's array is not ours to keep
	if over := len(g.kept) - gateKeep; over > 0 {
		g.kept = append(g.kept[:0], g.kept[over:]...)
	}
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
		if g.count() >= gateNeed {
			g.open = true
			g.begins(now)
			under, underDB := g.jg.under, JarvisWordDB(g.jg.under)
			g.jg.under = nil
			if now.Sub(g.started) <= gateUnder {
				g.under = len(under)
			}
			// under_db is how loud it was under the name, sent or not: on a turn where nobody talked
			// over it, what the canceller leaves of the name.
			slog.Info("jarvis gate: somebody talks, sending", "slot", g.slot+1,
				"after_ms", now.Sub(g.started).Milliseconds(), "kept_ms", len(g.kept)*1000/mic.Rate,
				"under_name_ms", g.under*1000/mic.Rate, "under_db", math.Round(underDB*10)/10,
				"level", g.level)
			out, g.kept = append(under[:g.under:g.under], g.kept...), nil
			return out, false
		}
	}
	if now.Sub(g.started) >= gateWait {
		g.ended = true
		slog.Info("jarvis gate: nobody talked, ending quietly", "slot", g.slot+1,
			"waited_ms", now.Sub(g.started).Milliseconds(), "loudest", math.Round(g.loudest),
			"under_db", math.Round(JarvisWordDB(g.jg.under)*10)/10, "level", g.level)
		return nil, true
	}
	return nil, false
}

// underName is how many of the samples frame just gave were heard while the name was said, once: they
// are for speech-to-text alone. The end of speech is not to hear them, as it would take what is left
// of the name for the request and the pause after it for its end.
func (g *jarvisGate) underName() int {
	if g == nil {
		return 0
	}
	n := g.under
	g.under = 0
	return n
}

func (g *jarvisGate) count() int {
	c := 0
	for _, r := range g.recent {
		if r {
			c++
		}
	}
	return c
}

// jarvisQuiet ends the turn the gate heard nobody talk in, as one with nothing said.
func (c *conversation) jarvisQuiet(e event) {
	if c.phase == phaseListening && c.turn != nil && e.text == c.turn.ID() {
		c.idle("nothing said", activity.NoSpeech)
	}
}
