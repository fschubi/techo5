package voice

import (
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// echo-jarvis-os: a question after the wake word's own turn is listened for, a question after the
// answer to it is not, and a slot set to listen after every reply keeps its own limit.
func TestJarvisListensForOneQuestionInARow(t *testing.T) {
	for _, tc := range []struct {
		name      string
		followUps int
		seconds   int
		want      bool
	}{
		{"after the wake word", 0, 0, true},
		{"after the first answer", 1, 0, false},
		{"after several", 3, 0, false},
		{"slot listens after every reply", 1, 5, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := thinkingTurn(t)
			if err := config.Set().Wake(0).FollowUp(tc.seconds); err != nil {
				t.Fatal(err)
			}
			c.followUps, c.followUp = tc.followUps, tc.followUps > 0
			c.handle(event{kind: evHeard, text: "Sie sind gefeiert."})
			c.handle(event{kind: evContinue})
			c.handle(event{kind: evReplyText, text: "Wie kann ich dir helfen?"})
			if got := c.pending != nil; got != tc.want {
				t.Errorf("listening for the answer = %v, want %v", got, tc.want)
			}
			if c.phase == phaseIdle {
				t.Error("the reply itself was dropped")
			}
		})
	}
}
