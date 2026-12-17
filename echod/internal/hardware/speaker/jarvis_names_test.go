package speaker

import (
	"path/filepath"
	"testing"
)

// A name's recording is found by the name; a name that could be a path, or one with no file, has none.
func TestJarvisNameNote(t *testing.T) {
	dir := ownSounds(t)
	writeWAV(t, filepath.Join(dir, "jarvis-name-Eins.wav"), Rate, 1, 900)
	if n, ok := JarvisNameNote("Eins"); !ok || n.Ms != 900 {
		t.Fatalf("Eins: %+v %v", n, ok)
	}
	for _, name := range []string{"Zwei", "", "../Eins", "a/b"} {
		if _, ok := JarvisNameNote(name); ok {
			t.Fatalf("%q has a recording", name)
		}
	}
	// At another rate it would play at the wrong speed: not played.
	writeWAV(t, filepath.Join(dir, "jarvis-name-Drei.wav"), 16000, 1, 900)
	if _, ok := JarvisNameNote("Drei"); ok {
		t.Fatal("a 16 kHz recording is played")
	}
}
