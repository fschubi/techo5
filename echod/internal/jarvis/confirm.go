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
type Confirm struct {
	At     float64
	Window int
}

// DefaultConfirm is the rule measured above. The window is 1.5 s: a word takes about that long, and
// the two front ends peak within a few frames of each other on the same word.
var DefaultConfirm = Confirm{At: 0.3, Window: 75}

// ConfirmFromEnv is the rule JARVIS_CONFIRM asks for: "off" (or "0") for none, a number for another
// At, nothing for DefaultConfirm. A value that is not a number in (0, 1] is ignored.
func ConfirmFromEnv() (Confirm, bool) {
	return confirmFrom(os.Getenv("JARVIS_CONFIRM"))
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
