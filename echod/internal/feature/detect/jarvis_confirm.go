package detect

// echo-jarvis-os: the second opinion a wake word needs before it wakes the device (jarvis.Confirm).
// Every microWakeWord model also runs on the other feature front end, as a twin that only keeps
// its recent scores; a wake slot's crossing is believed only when its twin reached the rule's At in
// the last Window frames, or when it is itself as high as the rule's Sure, and either way only when the
// rule's Witness has heard the word too. The hooks into upstream code are marked "echo-jarvis-os:" in
// backends.go and engine.go and listed in JARVIS-CHANGES.md.

import (
	"log/slog"
	"time"

	"github.com/zserge/microwakeword"

	"github.com/HuskerMinion/techo5/echod/internal/jarvis"
	"github.com/HuskerMinion/techo5/echod/internal/lib/mwwfront"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

// confirmRule is the rule in force, read once at start like ExactFrontEnd; confirmOn false runs no
// twins and believes every crossing, which is TECHO5's own behaviour.
var confirmRule, confirmOn = jarvis.ConfirmFromEnv()

// twin is one model's second opinion: the same model on the other front end, and its last scores.
type twin struct {
	det    microDetector
	key    frontKey
	recent []float64 // ring of the last Window scores
	next   int
}

func (t *twin) note(score float64) {
	if len(t.recent) == 0 {
		return
	}
	t.recent[t.next] = score
	t.next = (t.next + 1) % len(t.recent)
}

// best is the highest score in the window.
func (t *twin) best() float64 {
	m := 0.0
	for _, v := range t.recent {
		m = max(m, v)
	}
	return m
}

// twinDetector builds a model's detector for its twin; a variable for the tests.
var twinDetector = func(cfg microwakeword.Config) (microDetector, error) {
	return microwakeword.NewDetector(cfg)
}

// loadTwin gives model id, already loaded on key, its twin on the other front end. A twin that cannot
// be made is logged and left out: the word still wakes, unconfirmed, as it would without the rule.
func (b *microBackend) loadTwin(id string, m wake.Model, key frontKey) {
	b.unloadTwin(id)
	if !confirmOn {
		return
	}
	cfg := m.Config
	cfg.ProbabilityCutoff = neverFires
	det, err := twinDetector(cfg)
	if err != nil {
		slog.Error("wake word runs without a second opinion", "id", id, "err", err)
		return
	}
	k := frontKey{key.step, !key.exact}
	if b.twins == nil {
		b.twins = map[string]*twin{}
	}
	b.twins[id] = &twin{det: det, key: k, recent: make([]float64, max(confirmRule.Window, 1))}
	b.front(k)
	b.loadWitness(id, key)
}

// witnessOf is the key a word's witness (jarvis.Confirm) is kept under among the twins: it is one more
// model that only keeps its recent scores, on the front end the word itself runs on.
func witnessOf(id string) string { return id + " witness" }

// findModel is an installed model by id; a variable for the tests.
var findModel = func(id string) (wake.Model, bool) { return wake.Find(wake.Lib().Ours(), id) }

// loadWitness gives id the rule's witness. Without it a crossing always needs the twin (ruleFor).
func (b *microBackend) loadWitness(id string, key frontKey) {
	if confirmRule.Witness == "" {
		return
	}
	w, ok := findModel(confirmRule.Witness)
	if !ok || w.Kind != wake.KindMicroWakeWord || mwwfront.StepMs(w.Config.FeaturesStepMs) != key.step {
		slog.Error("wake word runs without its witness: no such model here", "id", id, "witness", confirmRule.Witness)
		return
	}
	cfg := w.Config
	cfg.ProbabilityCutoff = neverFires
	det, err := twinDetector(cfg)
	if err != nil {
		slog.Error("wake word runs without its witness", "id", id, "witness", w.ID, "err", err)
		return
	}
	b.twins[witnessOf(id)] = &twin{det: det, key: key, recent: make([]float64, max(confirmRule.Window, 1))}
	slog.Info("wake word has a witness", "id", id, "witness", w.ID)
}

func (b *microBackend) unloadTwin(id string) {
	delete(b.twins, id)
	delete(b.twins, witnessOf(id))
}

// feedTwins hands one frame of features from the front end key to the twins on it. A twin that fails
// is dropped, not its model: the word goes on waking unconfirmed.
func (b *microBackend) feedTwins(key frontKey, feat [][]int8) {
	for id, t := range b.twins {
		if t.key != key {
			continue
		}
		if !b.runTwin(id, t, feat) {
			slog.Error("wake word's second opinion dropped: its model failed on live audio", "id", id)
			delete(b.twins, id)
		}
	}
}

func (b *microBackend) runTwin(id string, t *twin, feat [][]int8) (ok bool) {
	defer func() {
		if r := recover(); r != nil {
			ok = false
		}
	}()
	t.det.ProcessFeatures(feat)
	return t.det.Err() == nil
}

// noteTwins keeps each twin's score after a frame.
func (b *microBackend) noteTwins() {
	for _, t := range b.twins {
		t.note(t.det.SlidingAverage())
	}
}

// frontInUse is whether a model or a twin still reads the front end key.
func (b *microBackend) frontInUse(key frontKey) bool {
	for _, s := range b.step {
		if s == key {
			return true
		}
	}
	for _, t := range b.twins {
		if t.key == key {
			return true
		}
	}
	return false
}

// secondOpinion is the best score of id's twin in the window, and whether it has one.
func (b *microBackend) secondOpinion(id string) (float64, bool) {
	t, ok := b.twins[id]
	if !ok {
		return 0, false
	}
	return t.best(), true
}

// ruleFor is the rule for a word whose witness runs, or does not: then the twin alone confirms, as before
// there was a witness, and no crossing is sure. A word that waited for a witness that is not there would
// never wake the device.
func ruleFor(witnessRuns bool) jarvis.Confirm {
	r := confirmRule
	if r.Witness != "" && !witnessRuns {
		r.Witness, r.Sure = "", 0
	}
	return r
}

// secondOpinioner is a backend that keeps twins; microBackend is the only one.
type secondOpinioner interface {
	secondOpinion(id string) (float64, bool)
}

// jarvisSlot is a slot's state for the rule.
type jarvisSlot struct {
	vetoSaid time.Time // when the last "wake vetoed" line was written
	firedAt  time.Time // when the slot last woke the device
	sameAt   time.Time // the last frame taken for the rest of that word
}

// sameWord is how long after a wake a crossing is still the word that woke, and sameWordGap how long the
// score may dip before one that went on past it is over. The same word crossed again 1.10 to 1.13 s
// after its wake (Refractory is 0.8 s), and nobody says it twice in 1.5 s: Home Assistant dropped the
// second as a duplicate, and the request with it (docs/messungen/2026-12-22-modell-v4.md).
const (
	sameWord    = 1500 * time.Millisecond
	sameWordGap = 200 * time.Millisecond
)

// jarvisSame is whether a crossing now is the rest of the word that last woke the device.
func (j *jarvisSlot) jarvisSame(now time.Time) bool {
	if j.firedAt.IsZero() || now.Sub(j.firedAt) >= sameWord && now.Sub(j.sameAt) >= sameWordGap {
		return false
	}
	if now.Sub(j.sameAt) >= sameWordGap {
		slog.Info("wake word crossed again, the same word", "after_ms", now.Sub(j.firedAt).Milliseconds())
	}
	j.sameAt = now
	return true
}

// jarvisVeto is whether slot n's crossing at score is thrown out: it is the rest of the word that just
// woke the device, or its twin does not agree and it is not sure (jarvis.Confirm).
// A vetoed frame is followed like one under the threshold for the peak, so the utterance settles into
// a near miss, its line and its clip (kind nearmiss) as before. Held with mu.
func (e *Engine) jarvisVeto(n int, s *slot, score, cutoff float64, now time.Time) bool {
	if !confirmOn || !isWakeSlot(n) {
		return false
	}
	if s.jarvis.jarvisSame(now) {
		return true
	}
	if e.jarvisDoubts(n, s, score, cutoff, now) {
		return true
	}
	s.jarvis.firedAt = now
	return false
}

func (e *Engine) jarvisDoubts(n int, s *slot, score, cutoff float64, now time.Time) bool {
	so, ok := e.backends[s.model.Kind].(secondOpinioner)
	if !ok {
		return false
	}
	other, ok := so.secondOpinion(s.model.ID)
	witness, runs := so.secondOpinion(witnessOf(s.model.ID))
	if !ok || ruleFor(runs).Believes(score, other, witness) {
		return false
	}
	if score > s.peak {
		s.peak, s.peakAt = score, now
		s.peakFloor, s.peakCutoff = e.nearMissFloor(n, cutoff), cutoff
	}
	if now.Sub(s.jarvis.vetoSaid) >= Refractory {
		s.jarvis.vetoSaid = now
		slog.Info("wake vetoed", "slot", n+1, "id", s.model.ID, "score", score, "cutoff", cutoff,
			"second_opinion", other, "needed", confirmRule.At, "sure", confirmRule.Sure, "witness", witness)
	}
	return true
}
