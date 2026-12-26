package detect

// echo-jarvis-os: who said the wake word. It is written to the log, to be held against who it really
// was, and it keeps a wake in a known voice out of mistake/ and noise/: "Hey Jarvis" said on its own,
// with nothing after it, is the word as this room says it, not one the model has to learn to leave
// alone. What the device does with the turn is not changed. It hears what the wake clips hear (clips.go), so it is off
// with Keep wake clips off, and silent during a call or a talk. Off without a file of voices learnt.

import (
	"errors"
	"io/fs"
	"log/slog"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/voice"
	"github.com/HuskerMinion/techo5/echod/internal/jarvis/voiceid"
	"github.com/HuskerMinion/techo5/echod/internal/jarvis/whisper"
	"github.com/HuskerMinion/techo5/echod/internal/layout"
	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
)

// voicesPath is the voices learnt (voiceid.Profiles), put there by hand for now. The first format, which
// could not say "nobody I know", was jarvis-voices.json: an older build set back to still finds its own.
var voicesPath = layout.StateDir + "/jarvis-voices-2.json"

// voices is read once, at the first wake: a new file counts from the next start.
var voices = sync.OnceValue(func() *voiceid.Profiles {
	p, err := voiceid.Load(voicesPath)
	if errors.Is(err, fs.ErrNotExist) {
		slog.Info("voices: none learnt on this device")
		return nil
	}
	if err != nil {
		slog.Warn("voices: not used", "err", err)
		return nil
	}
	slog.Info("voices loaded", "people", len(p.People))
	return p
})

// known are the newest wake clips said in a known voice. A turn calls its wake a mistake seconds
// after it, long after the voice is worked out; a handful is room enough.
var known struct {
	sync.Mutex
	clips []*clip
}

const knownKept = 8

// voiceWordFrom and voiceWordTo are where the wake word is in a clip, in samples from its end: 1.4 to
// 0.4 s, as voiceid measures it.
const (
	voiceWordFrom = 22400
	voiceWordTo   = 6400
)

// jarvisKnownVoice is whether cl was said in a voice of the ones learnt. A clip kept for it is logged,
// so the log tells it from a wake that was let through.
func jarvisKnownVoice(cl *clip) bool {
	known.Lock()
	defer known.Unlock()
	if !slices.Contains(known.clips, cl) {
		return false
	}
	slog.Info("wake voice: a known voice, kept as a wake", "slot", cl.slot+1)
	return true
}

func rememberKnown(cl *clip) {
	known.Lock()
	defer known.Unlock()
	known.clips = append(known.clips, cl)
	if len(known.clips) > knownKept {
		known.clips = slices.Delete(known.clips, 0, len(known.clips)-knownKept)
	}
}

// jarvisWho works out whose voice a wake was, off the audio path. The clip's pcm is only read.
func jarvisWho(slot int, cl *clip) {
	pcm := cl.pcm
	safe.Go("wake voice", func() {
		// The word itself, where the voice is measured (voiceid): what the greeting holds a quiet room
		// against, and what tells a whisper (voice/jarvis_whisper.go).
		word := pcm[max(len(pcm)-voiceWordFrom, 0):max(len(pcm)-voiceWordTo, 0)]
		voice.JarvisWord(slot, whisper.Word(word))
		p := voices()
		if p == nil {
			return
		}
		start := time.Now()
		g, ok := p.Who(pcm)
		if !ok {
			slog.Info("wake voice: too little heard", "slot", slot+1)
			return
		}
		voice.JarvisNamed(slot, g.Name, voice.JarvisWordDB(word))
		name := g.Name
		if name == "" {
			name = "unknown"
		} else {
			rememberKnown(cl)
		}
		args := []any{"slot", slot + 1, "name", name, "took_ms", time.Since(start).Milliseconds()}
		for i, w := range p.People {
			args = append(args, "over_"+w.Name, math.Round(g.Over[i]*10)/10)
		}
		slog.Info("wake voice", args...)
	})
}
