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
}

func TestBelieves(t *testing.T) {
	bare, sure := Confirm{At: 0.1}, Confirm{At: 0.1, Sure: 0.99}
	both := Confirm{At: 0.1, Sure: 0.99, Witness: "w"}
	for _, tc := range []struct {
		c                     Confirm
		score, other, witness float64
		want                  bool
	}{
		{bare, 0.7, 0.1, 0, true},
		{bare, 1, 0, 1, false},
		{sure, 0.98, 0, 0, false},
		{sure, 0.99, 0, 0, true},
		{both, 0.7, 0.1, 0.29, false}, // the second opinion needs the witness as well
		{both, 0.7, 0.1, 0.3, true},
		{both, 0.99, 0.32, 0.12, false}, // 23 December, 19:30, a commercial
		{both, 1, 0.1, 0.3, true},
		{both, 0.996, 0, 0.73, false},
		{both, 1, 0, 0.85, true},
		{both, 0.98, 0, 1, false},
	} {
		if got := tc.c.Believes(tc.score, tc.other, tc.witness); got != tc.want {
			t.Errorf("%+v at %v, %v, %v: %v", tc.c, tc.score, tc.other, tc.witness, got)
		}
	}
}
