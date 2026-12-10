package voice

// echo-jarvis-os: German additions to noise, what Whisper writes when it gets only noise, silence or
// a TV after a wake by mistake. Taken from Dot A's log (heard lines, 21.11.–09.12.2026): of all the
// texts heard there, these came after false wakes from TV and radio and never as a request. Said on
// their own after the wake word they ask for nothing, so the turn ends quietly instead of the device
// answering "Tschüss, bis zum nächsten Mal!" to an empty room.

import "strings"

var jarvisNoise = []string{
	"das war's für heute",
	"das war's für heute bis zum nächsten mal",
	"das war's für heute bis zum nächsten mal tschüss",
	"das war's bis zum nächsten mal",
	"bis zum nächsten mal",
	"so dann bis zum nächsten mal",
	"vielen dank für's zuschauen",
	"vielen dank fürs zuschauen",
	"danke für's zuschauen",
	"danke fürs zuschauen",
	"vielen dank für's zuhören",
	"vielen dank fürs zuhören",
	"vielen dank",
	"danke schön",
	"dankeschön",
	"auf wiedersehen",
	"tschüss",
	"untertitel im auftrag des zdf",
	"untertitel der amara org community",
	"untertitelung des zdf für funk",
}

func init() {
	for _, p := range jarvisNoise {
		noise[p] = true
		// Whisper writes the apostrophe as ’ too, which onlyNoise splits on.
		if strings.Contains(p, "'") {
			noise[strings.ReplaceAll(p, "'", " ")] = true
		}
	}
}
