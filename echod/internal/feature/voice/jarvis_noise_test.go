package voice

import "testing"

// echo-jarvis-os: the German noise phrases from Dot A's log are noise, as Whisper writes them, and a
// request is not.
func TestJarvisNoise(t *testing.T) {
	for text, want := range map[string]bool{
		" Das war's für heute.":                                  true,
		" Das war's für heute.  Bis zum nächsten Mal.":           true,
		" Das war's für heute, bis zum nächsten Mal.":            true,
		" Das war’s für heute.  Bis zum nächsten Mal.  Tschüss.": true,
		" Vielen Dank für's Zuschauen!":                          true,
		" Vielen Dank fürs Zuschauen.":                           true,
		" Vielen Dank.":                                          true,
		" Auf Wiedersehen!":                                      true,
		" Schalte das Licht in der Küche aus.":                   false,
		" Wie ist das Wetter?":                                   false,
		" Das war's für heute mit dem Licht.":                    false,
	} {
		if got := onlyNoise(text); got != want {
			t.Errorf("onlyNoise(%q) = %v, want %v", text, got, want)
		}
	}
}
