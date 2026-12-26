package voice

// echo-jarvis-os: whoever whispers is answered quietly. A request is a whisper when next to nothing in
// it has a voice (internal/jarvis/whisper), and neither had the "Hey Jarvis" that opened it: a crowd
// cheering on television has no voice in it either, but nobody whispered the wake word at it. The wake
// word is told a moment after the turn opened (detect's jarvis_voice.go); where it is not known, as
// with Keep wake clips off or a turn the button opened, the request alone decides.
//
// The answer is turned down by JARVIS_WHISPER steps of 30, for that turn alone; unset, 0 or "off", all
// of this is off. The volume itself is not touched, nor is music or a ring. The wake sound has played
// by the time a whisper is known, so it is as loud as ever.
//
// A whisper is also too quiet for the gate (jarvis_gate.go), whose level is set for a voice, so after
// a whispered wake word it asks for a third of it.
//
// Home Assistant is told as "Letzte Anfrage geflüstert", before it has the request's text.

import (
	"log/slog"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"

	"github.com/HuskerMinion/techo5/echod/internal/component"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
	"github.com/HuskerMinion/techo5/echod/internal/jarvis/whisper"
)

// evJarvisWhisper is a turn's request heard to the end and taken for a whisper; text is the
// turn's id. Numbered like evJarvisQuiet.
const evJarvisWhisper eventKind = 1001

// whisperGate is what of the gate's level a whispered wake word leaves.
const whisperGate = 1.0 / 3

var (
	whisperSteps = whisperStepsFrom(os.Getenv("JARVIS_WHISPER"))
	quietReply   = func(steps int) { speaker.Get().JarvisQuiet(steps) }
)

func whisperStepsFrom(s string) int {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "off") {
		return 0
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > speaker.VolumeSteps {
		slog.Warn("jarvis whisper: JARVIS_WHISPER is not a number of volume steps, off", "value", s)
		return 0
	}
	return n
}

func init() {
	if whisperSteps > 0 {
		component.Register(component.Network, whispered)
	}
}

var whispered = &jarvisWhispered{sensor: &esphome.BinarySensor{Base: esphome.Base{
	ObjectID: "letzte_anfrage_gefluestert", Name: "Letzte Anfrage geflüstert", Icon: "mdi:account-voice-off",
}}}

type jarvisWhispered struct{ sensor *esphome.BinarySensor }

func (w *jarvisWhispered) Name() string { return "last request whispered" }

func (w *jarvisWhispered) Entities() []esphome.Entity { return []esphome.Entity{w.sensor} }

// word is how much of a voice the newest wake word had in it (JarvisWord).
var word struct {
	sync.Mutex
	slot  int
	share float64
	at    time.Time
}

// JarvisWord is the wake word on slot heard again for whether it was whispered: share is how much of it
// had a voice in it (whisper.Word).
func JarvisWord(slot int, share float64) {
	word.Lock()
	word.slot, word.share, word.at = slot, share, greetClock()
	word.Unlock()
}

// wordOf is the share for the wake word of a turn opened on slot at opened, if it is known.
func wordOf(slot int, opened time.Time) (share float64, ok bool) {
	word.Lock()
	defer word.Unlock()
	ok = slot == word.slot && !word.at.IsZero() &&
		!word.at.Before(opened.Add(-speakerEarly)) && !word.at.After(opened.Add(speakerLate))
	return word.share, ok
}

// wordWhispered is whether the wake word of that turn is known to have been whispered.
func wordWhispered(slot int, opened time.Time) bool {
	share, ok := wordOf(slot, opened)
	return whisperSteps > 0 && ok && share <= whisper.WordMost
}

// jarvisWhisper hears one turn's request.
type jarvisWhisper struct {
	slot     int
	opened   time.Time
	followUp bool
	heard    whisper.Listener
}

// jarvisWhisperFor is nil, which hears nothing, with all this off.
func jarvisWhisperFor(slot int, followUp bool) *jarvisWhisper {
	if whisperSteps <= 0 {
		return nil
	}
	return &jarvisWhisper{slot: slot, opened: greetClock(), followUp: followUp}
}

func (w *jarvisWhisper) frame(frame []int16) {
	if w != nil {
		w.heard.Feed(frame)
	}
}

// whispered is what the request is taken for, now it is over.
func (w *jarvisWhisper) whispered() bool {
	if w == nil {
		return false
	}
	r := w.heard.Result()
	share, known := wordOf(w.slot, w.opened)
	if w.followUp {
		known = false
	}
	yes := r.Whispered && (!known || share <= whisper.WordMost)
	args := []any{"slot", w.slot + 1, "whispered", yes, "speech_s", math.Round(r.Speech*10) / 10,
		"voiced", math.Round(r.Voiced*100) / 100}
	if known {
		args = append(args, "word_voiced", math.Round(share*100)/100)
	}
	slog.Info("jarvis whisper: request heard", args...)
	return yes
}

// jarvisWhisperOpens puts a new turn back to an answer at its usual level.
func jarvisWhisperOpens() {
	if whisperSteps > 0 {
		quietReply(0)
		whispered.sensor.Set(false)
	}
}

// jarvisWhispers is the request of the turn e names over. Late, for a turn that has ended since, it is
// nothing: the next one must not be answered quietly for it.
func (c *conversation) jarvisWhispers(e event) {
	if c.phase == phaseIdle || c.turn == nil || e.text != c.turn.ID() {
		return
	}
	quietReply(whisperSteps)
	whispered.sensor.Set(true)
}
