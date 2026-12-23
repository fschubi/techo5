// Package jarvis holds echo-jarvis-os's own settings and rules that sit on top of TECHO5.
package jarvis

import (
	"os"
	"strconv"
	"strings"
)

// Confirm is the second opinion a wake word needs before it wakes the device: the same model, run at
// the same time on the other microWakeWord feature front end, has to have reached At within the last
// Window frames (20 ms each) when the slot's own score crosses its threshold.
//
// Measured on 246 clips from Dot A (docs/messungen/2026-12-09-radio-homepod-exact-0.6.md and the
// replays before it): approx at 0.7 with exact at 0.3 as the second opinion kept 182 of 204 spoken
// words and 4 of 42 TV and radio false wakes; exact at 0.6 alone kept 166 and 6. The second opinion
// mostly throws out sounds that only one front end mistakes for the word.
//
// A score of Sure or more needs no second opinion; 0 is for none so high. Over TV sound the second
// front end misses most words, and a crossing this high is seldom anything else: with jarvis_v4a, At 0.1
// and Sure 0.99 kept 204 of 244 words under loud TV sound where At alone kept 110, for one false wake
// more in 129 clips (docs/messungen/2026-12-22-modell-v4.md).
//
// Witness is another wake word model that has to have reached WitnessAt for Sure to count: a model can be
// just as certain of the wrong words, but two that were trained apart seldom are of the same ones. On its first
// morning jarvis_v4a gave 1.00 to two sentences of a conversation that jarvis_v3e gave 0.04 and 0.29.
//
// The second opinion needs the witness too, at the lower WitnessAgrees: on its first evening of TV jarvis_v4a
// woke three times on the second opinion alone (0.15 to 0.32), and jarvis_v3e gave those 0.12 to 0.19. It cost
// 1 of 244 words under loud TV sound (docs/messungen/2026-12-23-dartsabend.md).
type Confirm struct {
	At      float64
	Window  int
	Sure    float64
	Witness string
}

// WitnessAt is the witness's least score for Sure to count. It was 0.5 until a sentence of a darts commentator
// got 0.99 from jarvis_v4a and 0.73 from jarvis_v3e; 0.85 keeps 198 of 244 words under loud TV sound where
// 0.5 kept 202 (docs/messungen/2026-12-23-dartsabend.md).
const WitnessAt = 0.85

// WitnessAgrees is the witness's least score for the second opinion to count.
const WitnessAgrees = 0.3

// Believes is whether a crossing at score wakes the device when the second opinion's best is other and
// the witness's best is witness.
func (c Confirm) Believes(score, other, witness float64) bool {
	if c.Witness == "" {
		return other >= c.At || c.Sure > 0 && score >= c.Sure
	}
	return other >= c.At && witness >= WitnessAgrees || c.Sure > 0 && score >= c.Sure && witness >= WitnessAt
}

// DefaultConfirm is the rule measured above. The window is 1.5 s: a word takes about that long, and
// the two front ends peak within a few frames of each other on the same word.
var DefaultConfirm = Confirm{At: 0.3, Window: 75}

// ConfirmFromEnv is the rule JARVIS_CONFIRM asks for: "off" (or "0") for none, a number for another
// At, nothing for DefaultConfirm. A value that is not a number in (0, 1] is ignored. JARVIS_SURE is the
// rule's Sure, none without it or when it is not such a number, and JARVIS_WITNESS the id of its Witness.
func ConfirmFromEnv() (Confirm, bool) {
	c, on := confirmFrom(os.Getenv("JARVIS_CONFIRM"))
	c.Sure = sureFrom(os.Getenv("JARVIS_SURE"))
	c.Witness = strings.TrimSpace(os.Getenv("JARVIS_WITNESS"))
	return c, on
}

func sureFrom(v string) float64 {
	s, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(v), ",", "."), 64)
	if err != nil || !(s > 0 && s <= 1) {
		return 0
	}
	return s
}

func confirmFrom(v string) (Confirm, bool) {
	v = strings.TrimSpace(strings.ToLower(v))
	switch v {
	case "":
		return DefaultConfirm, true
	case "off", "0", "false", "no":
		return Confirm{}, false
	}
	at, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64)
	if err != nil || at <= 0 || at > 1 {
		return DefaultConfirm, true
	}
	c := DefaultConfirm
	c.At = at
	return c, true
}
