package detect

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/jarvis/voiceid"
)

type lockedLog struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// A wake the clips keep is also asked whose voice it was, and the answer goes to the log.
func TestAWakeIsAskedWhoseVoiceItWas(t *testing.T) {
	wasVoices, wasLog := voices, slog.Default()
	log := &lockedLog{}
	slog.SetDefault(slog.New(slog.NewTextHandler(log, nil)))
	voices = func() *voiceid.Profiles {
		none := make([]float64, voiceid.Features)
		return &voiceid.Profiles{Version: voiceid.FeatureVersion,
			People: []voiceid.Person{{Name: "one", Bias: 5, Weights: none}, {Name: "two", Bias: -3, Weights: none}}}
	}
	t.Cleanup(func() { voices = wasVoices; slog.SetDefault(wasLog) })

	c := newClips(t.TempDir())
	c.blocked = func() bool { return false }
	c.after = func(time.Duration, func()) {}
	c.on.Store(true)
	for range 200 {
		c.frame(make([]int16, 320))
	}
	c.scored(0, 1, 0.7)
	for end := time.Now().Add(5 * time.Second); !strings.Contains(log.String(), "over_one=5 over_two=-3"); {
		if time.Now().After(end) {
			t.Fatalf("not in the log: %s", log)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestJarvisVoicesOnClips holds a learnt file against the saved clips (inputs/jarvis-voices-2.json).
func TestJarvisVoicesOnClips(t *testing.T) {
	path := filepath.Join("..", "..", "..", "..", "inputs", "jarvis-voices-2.json")
	if _, err := os.Stat(path); err != nil {
		t.Skip("no voices learnt here")
	}
	p, err := voiceid.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join("..", "..", "..", "..", "inputs", "jarvis-clips", "*", "*.wav"))
	for _, f := range files {
		s, err := readClip(f)
		if err != nil {
			t.Fatal(err)
		}
		if g, ok := p.Who(s); ok {
			t.Logf("WHO\t%s\t%s\t%.2f", filepath.Base(f), g.Name, g.Over)
		}
	}
}
