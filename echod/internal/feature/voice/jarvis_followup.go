package voice

// echo-jarvis-os: a limit on the questions asked back. The device listens after every reply that asks
// something, however many there were, and with a TV on that does not end by itself: the assistant takes
// a line from a film for a request, asks how it can help, and hears the next line. So a wake word opens
// one answer to a question; a question in reply to that answer is spoken, but not listened for.

import (
	"log/slog"

	"github.com/HuskerMinion/techo5/echod/internal/feature/wakeword"
)

// jarvisMaxAsked is how many follow-ups in a row a question asked back may open.
const jarvisMaxAsked = 1

// jarvisAskedEnough is whether the turn is already as many follow-ups away from the wake word as a
// question may open. A slot set to listen after every reply has its own limit (wakeword.FollowUps) and
// is left to it.
func (c *conversation) jarvisAskedEnough() bool {
	if wakeword.FollowUp(c.slot) > 0 || c.followUps < jarvisMaxAsked {
		return false
	}
	slog.Info("asked back again; not listening for this one", "slot", c.slot+1, "follow_ups", c.followUps)
	return true
}
