package detect

// echo-jarvis-os: who said the wake word. For now it is only written to the log, to be held against
// who it really was; nothing acts on it. It hears what the wake clips hear (clips.go), so it is off
// with Keep wake clips off, and silent during a call or a talk. Off without a file of voices learnt.

import (
	"errors"
	"io/fs"
	"log/slog"
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/jarvis/voiceid"
	"github.com/HuskerMinion/techo5/echod/internal/layout"
	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
)

// voicesPath is the voices learnt (voiceid.Profiles), put there by hand for now.
var voicesPath = layout.StateDir + "/jarvis-voices.json"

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

// jarvisWho works out whose voice a wake was, off the audio path. pcm is only read.
func jarvisWho(slot int, pcm []int16) {
	safe.Go("wake voice", func() {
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
		slog.Info("wake voice", "slot", slot+1, "name", g.Name, "sure", g.Sure, "share", g.Share, "far", g.Far,
			"took_ms", time.Since(start).Milliseconds())
	})
}
