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

func TestSureFrom(t *testing.T) {
	for v, want := range map[string]float64{"": 0, "0.99": 0.99, " 0,98 ": 0.98, "1": 1, "0": 0, "1.5": 0, "-1": 0, "off": 0, "NaN": 0} {
		if got := sureFrom(v); got != want {
			t.Errorf("sureFrom(%q) = %v, want %v", v, got, want)
		}
	}
	if (Confirm{At: 0.1}).Believes(1, 0) {
		t.Error("without Sure a crossing needs the second opinion however high it is")
	}
}
