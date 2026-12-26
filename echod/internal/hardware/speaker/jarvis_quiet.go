package speaker

// echo-jarvis-os: the answer to a whisper is quieter (feature/voice/jarvis_whisper.go).

// JarvisQuiet turns replies and announcements down by steps until it is called again, 0 for not at
// all. It adds to HushVoice, which the detector turns on and off for a few seconds of its own accord.
func (p *Player) JarvisQuiet(steps int) {
	p.jarvisQuiet.Store(int32(max(0, min(steps, VolumeSteps))))
}
