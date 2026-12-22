package voice

// echo-jarvis-os: "Ja, <Name>?". After the wake sound the device answers a known voice by name, but
// only when the room is quiet just after the sound: whoever runs straight on into their request
// ("Hey Jarvis, mach das Licht an") gets the sound alone, so the name never talks over a request. While
// the name plays nothing is sent and nothing is fed to the device's own end of speech, so neither the
// name nor what the canceller leaves of it reaches speech-to-text. It is kept, though, for whoever was
// already in their request when the name ended (jarvis_gate.go). The end of speech starts afresh
// after it, as after the wake sound: the pause of someone waiting for the name is not the end of a
// request (fresh).
//
// Quiet is judged against the wake word itself (JarvisNamed): the same person at the same distance
// talking on is about as loud as the word, a room with nobody talking is well under it. Each decision
// is logged with both levels, to be measured.
//
// The name is not said unless JARVIS_GREET=on is in the daemon's environment. It cost more than it
// gave: people talk on into it, and then either the start of the request was lost or the name was in
// it ("Ja Schubi? Mach das Licht an.", which Home Assistant's own sentences do not match), and it took
// two seconds longer (docs/messungen/2026-12-22-show8-jarvis11.md). What the rest here finds out is
// still used: whose voice it was, for the screen, and whether they talked on, for the gate.

import (
	"log/slog"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/hardware/mic"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
)

const (
	// greetQuiet is how long after the wake sound the room is listened to before the name is said.
	greetQuiet = 300 * time.Millisecond
	// greetUnder is how far under the wake word the loudest moment of that time has to stay.
	greetUnder = 15.0
	// greetWait is how long after the turn opens the voice may take to be worked out.
	greetWait = 1500 * time.Millisecond
	// greetWindow is the length levels are measured over: 20 ms.
	greetWindow = mic.Rate / 50
)

// greetSpoken is JARVIS_GREET, read once: whether the name is said at all.
var greetSpoken = greetSpokenFrom(os.Getenv("JARVIS_GREET"))

func greetSpokenFrom(s string) bool { return strings.EqualFold(strings.TrimSpace(s), "on") }

// greetPlay and greetNote are the speaker, and greetClock the time, replaced in tests. Not the turn's
// clock: tests of the turn step that on every reading.
var (
	greetClock = time.Now
	greetPlay  = func(n speaker.Note) { speaker.Sound().Chime([]speaker.Note{n}) }
	greetNote  = speaker.JarvisNameNote
	// greetAfter is how long after a note is queued the room stops hearing it: the speaker's own
	// delay, and what the hardware plays on after the queue.
	greetAfter = func() time.Duration { return speaker.Get().Latency() + speaker.HardwareTail }
)

// named is whose voice the newest wake word was (JarvisNamed), for the turn it opened.
var named struct {
	sync.Mutex
	slot   int
	name   string
	wordDB float64
	at     time.Time
}

// JarvisNamed is the voice recognition saying whose voice the wake word on slot was, and how loud the
// word was (dBFS of its loudest 20 ms). An empty name is a voice it does not know.
func JarvisNamed(slot int, name string, wordDB float64) {
	at := greetClock()
	named.Lock()
	named.slot, named.name, named.wordDB, named.at = slot, name, wordDB, at
	named.Unlock()
	lastSpeaker.heard(slot, name, at)
}

// turnName is whose voice opened the turn now on (JarvisTurnName); empty for a voice not known.
var turnName struct {
	sync.Mutex
	name string
}

// JarvisTurnName is whose voice opened the turn now on, for the screen to show over its picture;
// empty while it is not known, and for a voice it does not know. A follow-up keeps the name of the turn
// it follows.
func JarvisTurnName() string {
	turnName.Lock()
	defer turnName.Unlock()
	return turnName.name
}

func setTurnName(name string) {
	turnName.Lock()
	turnName.name = name
	turnName.Unlock()
}

// jarvisGreeter is one turn's: it watches the frames after the wake sound and answers by name.
type jarvisGreeter struct {
	slot      int
	opened    time.Time
	soundEnds time.Time

	loudest float64 // dBFS, of the windows after the sound
	sum     float64
	n       int

	decided    bool
	talking    bool // decided, and whoever called was talking on just after the sound
	blankUntil time.Time
	greeted    bool // the name was said, and fresh has not yet been told

	under []int16 // what was heard while the name was said, for the gate
}

// jarvisGreeter is the greeter for a turn whose wake sound is over at soundEnds; nil for a follow-up
// or a turn without a sound to wait out, which are not greeted.
func (c *conversation) jarvisGreeter(slot int, followUp bool, soundEnds time.Time) *jarvisGreeter {
	if followUp {
		return nil
	}
	setTurnName("") // a new turn: whose it is comes with the voice (decide)
	if soundEnds.IsZero() {
		return nil
	}
	return &jarvisGreeter{slot: slot, opened: greetClock(), soundEnds: soundEnds, loudest: math.Inf(-1)}
}

// frame is what of frame is sent: itself, or nil while the name is said, for nothing.
func (g *jarvisGreeter) frame(frame []int16) []int16 {
	if g == nil {
		return frame
	}
	now := greetClock()
	if g.decided {
		if now.Before(g.blankUntil) {
			g.under = append(g.under, frame...) // a copy: the frame's array is not ours to keep
			return nil
		}
		return frame
	}
	if now.Before(g.soundEnds) {
		return frame
	}
	for _, s := range frame {
		g.sum += float64(s) * float64(s)
		g.n++
		if g.n == greetWindow {
			g.loudest = max(g.loudest, dbfs(math.Sqrt(g.sum/float64(g.n))))
			g.sum, g.n = 0, 0
		}
	}
	if now.Before(g.soundEnds.Add(greetQuiet)) {
		return frame
	}
	g.decided = true
	return g.decide(now, frame)
}

func (g *jarvisGreeter) decide(now time.Time, frame []int16) []int16 {
	named.Lock()
	name, wordDB, at, slot := named.name, named.wordDB, named.at, named.slot
	named.Unlock()
	if slot != g.slot || at.Before(g.opened.Add(-time.Second)) {
		// Not worked out yet: the voice is asked a little after the turn opens. The room is listened
		// to on meanwhile, up to greetWait after it opened.
		g.decided = now.After(g.opened.Add(greetWait))
		if g.decided {
			// Nor will it be: no voices learnt on this device, or too little heard. There is no wake word
			// to hold what was heard against, so the gate's own level says whether they talked on; without
			// that it would shut on a request already said, and end the turn as if nobody had talked.
			g.talking = g.loudest >= dbfs(gateLevel)
		}
		return frame
	}
	// Known voice or not: the gate is told, as a short request is nearly over by now (jarvis_gate.go).
	g.talking = g.loudest > wordDB-greetUnder
	if name == "" {
		return frame // a voice it does not know: the sound alone
	}
	setTurnName(name)
	loud := math.Round(g.loudest*10) / 10
	if g.talking {
		slog.Info("jarvis greet: talking on, sound only", "slot", g.slot+1, "name", name,
			"after_db", loud, "word_db", math.Round(wordDB*10)/10)
		return frame
	}
	if !greetSpoken {
		slog.Info("jarvis greet: known voice, sound only", "slot", g.slot+1, "name", name,
			"after_db", loud, "word_db", math.Round(wordDB*10)/10)
		return frame
	}
	note, ok := greetNote(name)
	if !ok {
		slog.Info("jarvis greet: no recording for the name", "slot", g.slot+1, "name", name)
		return frame
	}
	greetPlay(note)
	g.blankUntil = now.Add(time.Duration(note.Ms)*time.Millisecond + greetAfter())
	g.greeted = true
	g.under = append(g.under, frame...)
	slog.Info("jarvis greet: answered by name", "slot", g.slot+1, "name", name, "ms", note.Ms,
		"after_db", loud, "word_db", math.Round(wordDB*10)/10)
	return nil
}

// fresh is whether the name has just been said: once, on the first frame after it, for the turn to
// start its end of speech over.
func (g *jarvisGreeter) fresh() bool {
	if g == nil || !g.greeted || greetClock().Before(g.blankUntil) {
		return false
	}
	g.greeted = false
	return true
}

// dbfs is a level as dB under full scale; silence is -100.
func dbfs(rms float64) float64 {
	if rms < 1 {
		return -100
	}
	return 20 * math.Log10(rms/32768)
}

// JarvisWordDB is the loudest 20 ms of pcm (16 kHz) as dBFS.
func JarvisWordDB(pcm []int16) float64 {
	loudest := -100.0
	for i := 0; i+greetWindow <= len(pcm); i += greetWindow {
		var sum float64
		for _, s := range pcm[i : i+greetWindow] {
			sum += float64(s) * float64(s)
		}
		loudest = max(loudest, dbfs(math.Sqrt(sum/greetWindow)))
	}
	return loudest
}
