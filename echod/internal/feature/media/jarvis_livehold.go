package media

// echo-jarvis-os: live radio read on through a turn.
//
// A track waits unread while a turn or a reply holds the speaker (run, waitUnless), which is right for
// a song: it goes on where it stopped. Live radio has no "where it stopped": left unread, it falls
// behind the station by every turn's length and never catches up, while what it has not read piles up
// at the station and in Home Assistant's media proxy. On Dot A, with music set to pause for a turn,
// 1LIVE ended by itself each time some 70 seconds of turns had added up (2026-12-13 and 14, ten to
// twelve wakes), 11 to 18 seconds after the last turn: the stream had been dropped upstream and what
// was buffered played out.
//
// So a live track is read on while it is held up by a turn or a reply (holds), and what arrives
// meanwhile goes: offer drops what comes while the track is gated. After the turn the station is where
// it is now, as it is on any radio. A pause the listener asked for (paused) is not read on: nothing
// would be heard of it, and a station paused for an hour should not be fetched for that hour.
func (m *Stream) readOnLive(t *track) func() bool {
	return func() bool {
		if !t.live.Load() {
			return false
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.track == t && m.gate != nil && m.holds > 0 && !m.paused
	}
}
