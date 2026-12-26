package voice

import (
	"math"
	"math/rand"
	"testing"
	"time"
)

// echo-jarvis-os: a whispered request is answered quietly, and only that one.

func whisperOn(t *testing.T) (steps *int) {
	t.Helper()
	wasSteps, wasReply := whisperSteps, quietReply
	steps = new(int)
	whisperSteps, quietReply = 8, func(n int) { *steps = n }
	word.Lock()
	word.at = time.Time{}
	word.Unlock()
	t.Cleanup(func() {
		whisperSteps, quietReply = wasSteps, wasReply
		word.Lock()
		word.at = time.Time{}
		word.Unlock()
	})
	return steps
}

// sayInto is two seconds of a request in a quiet room: breath, or a voice at 120 Hz.
func sayInto(w *jarvisWhisper, voiced bool) {
	r := rand.New(rand.NewSource(1))
	pcm := make([]int16, 48000)
	for i := range pcm {
		v := r.NormFloat64() * 10
		if i > 8000 && i < 40000 {
			if voiced {
				v += 3000 * (math.Mod(float64(i)*120/16000, 1) - 0.5)
			} else {
				v += r.NormFloat64() * 400
			}
		}
		pcm[i] = int16(v)
	}
	for ; len(pcm) > 0; pcm = pcm[320:] {
		w.frame(pcm[:320])
	}
}

func TestAWhisperIsToldFromAVoice(t *testing.T) {
	whisperOn(t)
	for _, c := range []struct {
		name     string
		voiced   bool
		word     float64 // -1 not known
		followUp bool
		want     bool
	}{
		{"whispered, word too", false, 0, false, true},
		{"whispered, word not known", false, -1, false, true},
		{"a crowd after a word with a voice", false, 0.8, false, false},
		{"whispered in answer to a question", false, 0.8, true, true},
		{"said", true, 0, false, false},
	} {
		word.Lock()
		word.at = time.Time{}
		word.Unlock()
		if c.word >= 0 {
			JarvisWord(0, c.word)
		}
		w := jarvisWhisperFor(0, c.followUp)
		sayInto(w, c.voiced)
		if got := w.whispered(); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if jarvisWhisperFor(0, false).whispered() {
		t.Error("nothing said is a whisper")
	}
}

func TestOnlyTheWhisperedTurnIsAnsweredQuietly(t *testing.T) {
	steps := whisperOn(t)
	c := wakeableTurn(t)
	if !c.start(nextTurn{slot: 0, woke: true, at: time.Now()}) {
		t.Fatal("the turn did not open")
	}
	id := c.turn.ID()
	c.handle(event{kind: evJarvisWhisper, text: "another"})
	if *steps != 0 || whispered.sensor.Get() {
		t.Fatal("another turn's whisper turned this one down")
	}
	c.handle(event{kind: evJarvisWhisper, text: id})
	if *steps != 8 || !whispered.sensor.Get() {
		t.Fatalf("a whisper is answered at %d steps down, want 8", *steps)
	}
	c.handle(event{kind: evCancel})
	c.handle(event{kind: evJarvisWhisper, text: id}) // late
	if !c.start(nextTurn{slot: 0, woke: true, at: time.Now()}) {
		t.Fatal("the second turn did not open")
	}
	if *steps != 0 || whispered.sensor.Get() {
		t.Error("the turn after a whisper is quiet too")
	}
}

func TestAWhisperedWordLowersTheGate(t *testing.T) {
	whisperOn(t)
	if wordWhispered(0, greetClock()) {
		t.Error("a word nobody said was whispered")
	}
	JarvisWord(0, 0.1)
	if !wordWhispered(0, greetClock()) {
		t.Error("a whispered word was not")
	}
	if wordWhispered(1, greetClock()) || wordWhispered(0, greetClock().Add(time.Minute)) {
		t.Error("another turn's word counted")
	}
	JarvisWord(0, 0.8)
	if wordWhispered(0, greetClock()) {
		t.Error("a word with a voice in it was whispered")
	}
	JarvisWord(0, 0.1)
	whisperSteps = 0
	if wordWhispered(0, greetClock()) || jarvisWhisperFor(0, false).whispered() {
		t.Error("not off when it is off")
	}
}

func TestWhisperSteps(t *testing.T) {
	for in, want := range map[string]int{"": 0, "off": 0, " 8 ": 8, "0": 0, "-1": 0, "31": 0, "leise": 0} {
		if got := whisperStepsFrom(in); got != want {
			t.Errorf("whisperStepsFrom(%q) = %d, want %d", in, got, want)
		}
	}
}
