package speaker

// echo-jarvis-os: the reply with a name ("Ja, <Name>?"). Each person learnt has a recording of their
// own in SoundsDir, jarvis-name-<Name>.wav, made once with the assistant's voice: a 16-bit WAVE at the
// output's rate, two seconds at most. Without one for a name nothing is said for it.

import (
	"strings"
	"sync"
	"unicode"
)

var nameClips sync.Map // name → *Clip

// JarvisNameNote is the recording for name as a note, and whether there is one. It is read again when
// the file changes, as an owner's recording is.
func JarvisNameNote(name string) (Note, bool) {
	if name == "" || strings.IndexFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && r != '-' }) >= 0 {
		return Note{}, false // a name is a file name here: never a path
	}
	v, _ := nameClips.LoadOrStore(name, &Clip{file: "jarvis-name-" + name, most: shortOwn})
	return v.(*Clip).ownNote()
}
