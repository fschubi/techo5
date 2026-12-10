package jarvis

import "testing"

func TestConfirmFrom(t *testing.T) {
	for _, tc := range []struct {
		in string
		on bool
		at float64
	}{
		{"", true, 0.3},
		{"off", false, 0},
		{"0", false, 0},
		{"0.5", true, 0.5},
		{"0,45", true, 0.45},
		{"rubbish", true, 0.3},
		{"1.5", true, 0.3},
		{"-1", true, 0.3},
	} {
		c, on := confirmFrom(tc.in)
		if on != tc.on || c.At != tc.at {
			t.Errorf("confirmFrom(%q) = %v %v, want at %v on %v", tc.in, c, on, tc.at, tc.on)
		}
		if on && c.Window != DefaultConfirm.Window {
			t.Errorf("confirmFrom(%q) window %d", tc.in, c.Window)
		}
	}
}
