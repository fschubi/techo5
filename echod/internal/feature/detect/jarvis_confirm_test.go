package detect

// echo-jarvis-os: tests for the second opinion (jarvis_confirm.go).

import (
	"testing"
	"time"

	"github.com/zserge/microwakeword"

	"github.com/HuskerMinion/techo5/echod/internal/hardware/mic"
	"github.com/HuskerMinion/techo5/echod/internal/jarvis"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

// TECHO5's own tests count front ends and detections as TECHO5 makes them, so the rule is off in this
// test binary unless a test turns it on (withRule).
func init() { confirmOn = false }

// opinionBackend is fakeBackend with a second opinion per wake word.
type opinionBackend struct {
	fakeBackend
	other map[string]float64
}

func (b *opinionBackend) secondOpinion(id string) (float64, bool) {
	v, ok := b.other[id]
	return v, ok
}

func withRule(t *testing.T, on bool) {
	t.Helper()
	wasRule, wasOn := confirmRule, confirmOn
	confirmRule, confirmOn = jarvis.DefaultConfirm, on
	t.Cleanup(func() { confirmRule, confirmOn = wasRule, wasOn })
}

func opinionEngine(t *testing.T, slot int, id string) (*Engine, *opinionBackend, chan int) {
	t.Helper()
	ob := &opinionBackend{fakeBackend{scores: map[string]float64{}}, map[string]float64{}}
	wasBuild := build
	build = func(wake.Kind) (backend, error) { return ob, nil }
	t.Cleanup(func() { build = wasBuild })

	e := New(2, mic.New())
	t.Cleanup(func() { _ = e.Close() })
	if err := e.Use(slot, wake.Model{ID: id, Phrase: id, Kind: wake.KindMicroWakeWord}); err != nil {
		t.Fatal(err)
	}
	e.Threshold = func(int) float64 { return 0.7 }
	fired := make(chan int, 4)
	e.OnDetect = func(n int) { fired <- n }
	return e, ob, fired
}

// A wake word over its threshold does not wake the device while its twin is under the rule's At, and
// does once the twin agrees within the same utterance.
func TestJarvisVetoUntilTheTwinAgrees(t *testing.T) {
	withRule(t, true)
	e, ob, fired := opinionEngine(t, 0, "hey_jarvis")
	frame := make([]int16, mic.FrameSamples)

	ob.scores["hey_jarvis"], ob.other["hey_jarvis"] = 0.9, 0.1
	e.score(frame, e.source)
	if p, _ := e.Detection(0); p != 0 {
		t.Fatalf("vetoed crossing detected at %v", p)
	}
	if len(fired) != 0 {
		t.Fatal("OnDetect ran for a vetoed crossing")
	}
	if e.slots[0].peak != 0.9 {
		t.Errorf("vetoed peak %v, want 0.9 kept for the near miss", e.slots[0].peak)
	}

	ob.other["hey_jarvis"] = jarvis.DefaultConfirm.At
	e.score(frame, e.source)
	if p, _ := e.Detection(0); p != 0.9 {
		t.Fatalf("confirmed crossing: got %v, want 0.9", p)
	}
}

// A crossing at the rule's Sure wakes the device whatever the twin says; just under it, it does not.
func TestJarvisSureNeedsNoTwin(t *testing.T) {
	withRule(t, true)
	confirmRule.Sure = 0.99
	e, ob, _ := opinionEngine(t, 0, "hey_jarvis")
	frame := make([]int16, mic.FrameSamples)

	ob.scores["hey_jarvis"], ob.other["hey_jarvis"] = 0.98, 0
	e.score(frame, e.source)
	if p, _ := e.Detection(0); p != 0 {
		t.Fatalf("a crossing under Sure woke at %v", p)
	}
	ob.scores["hey_jarvis"] = 0.99
	e.score(frame, e.source)
	if p, _ := e.Detection(0); p != 0.99 {
		t.Fatalf("a sure crossing: got %v, want 0.99", p)
	}
}

// With the rule off, or for a word without a twin, or in the stop word's slot, a crossing wakes as
// TECHO5 has it.
func TestJarvisNoVeto(t *testing.T) {
	frame := make([]int16, mic.FrameSamples)
	for _, tc := range []struct {
		name  string
		on    bool
		slot  int
		twin  bool
		other float64
	}{
		{"rule off", false, 0, true, 0},
		{"no twin", true, 0, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withRule(t, tc.on)
			e, ob, _ := opinionEngine(t, tc.slot, "w")
			ob.scores["w"] = 0.9
			if tc.twin {
				ob.other["w"] = tc.other
			}
			e.score(frame, e.source)
			if p, _ := e.Detection(tc.slot); p != 0.9 {
				t.Fatalf("got %v, want 0.9", p)
			}
		})
	}
}

// The stop word is never vetoed: it has to stop a ring when told.
func TestJarvisStopWordNotVetoed(t *testing.T) {
	withRule(t, true)
	e := New(2, mic.New())
	t.Cleanup(func() { _ = e.Close() })
	if e.jarvisVeto(StopSlot, &slot{}, 0.9, 0.7, time.Now()) {
		t.Error("stop word vetoed")
	}
}

// fixedDet is a detector whose score is set by the test.
type fixedDet struct{ score float64 }

func (d *fixedDet) ProcessFeatures([][]int8) bool { return false }
func (d *fixedDet) SlidingAverage() float64       { return d.score }
func (d *fixedDet) Err() error                    { return nil }

// A twin runs on the other front end, keeps the best of its last Window scores, and its front end is
// dropped with it.
func TestJarvisTwinBookkeeping(t *testing.T) {
	withRule(t, true)
	confirmRule.Window = 3
	td := &fixedDet{}
	was := twinDetector
	twinDetector = func(microwakeword.Config) (microDetector, error) { return td, nil }
	t.Cleanup(func() { twinDetector = was })

	b := newMicroBackend(true)
	key := frontKey{20, true}
	b.dets["w"], b.step["w"] = &fixedDet{}, key
	b.front(key)
	b.loadTwin("w", wake.Model{ID: "w"}, key)

	tw := b.twins["w"]
	if tw == nil || tw.key != (frontKey{20, false}) {
		t.Fatalf("twin %+v, want one on the approximate front end", tw)
	}
	if len(b.fronts) != 2 {
		t.Fatalf("%d front ends, want the model's and the twin's", len(b.fronts))
	}
	for _, s := range []float64{0.2, 0.8, 0.1, 0.1, 0.1} {
		td.score = s
		b.noteTwins()
	}
	if v, ok := b.secondOpinion("w"); !ok || v != 0.1 {
		t.Errorf("after the 0.8 left the window: %v %v, want 0.1", v, ok)
	}
	td.score = 0.5
	b.noteTwins()
	if v, _ := b.secondOpinion("w"); v != 0.5 {
		t.Errorf("best %v, want 0.5", v)
	}

	b.unload("w")
	if len(b.twins) != 0 || len(b.fronts) != 0 {
		t.Errorf("after unload: %d twins, %d front ends, want none", len(b.twins), len(b.fronts))
	}
}

// With the rule off no twin is made.
func TestJarvisNoTwinWhenOff(t *testing.T) {
	withRule(t, false)
	b := newMicroBackend(false)
	b.loadTwin("w", wake.Model{ID: "w"}, frontKey{20, false})
	if len(b.twins) != 0 || len(b.fronts) != 0 {
		t.Errorf("rule off: %d twins, %d front ends", len(b.twins), len(b.fronts))
	}
}
