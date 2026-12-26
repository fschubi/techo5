//go:build !dot && !spot

package display

// echo-jarvis-os: the Jarvis turn screen with whose voice opened the turn over it ("Schubi"), as the
// voice recognition found it (voice.JarvisTurnName). A voice it does not know shows no name.

import (
	"image"
	"image/color"

	"github.com/HuskerMinion/techo5/echod/internal/feature/voice"
)

// jarvisTurnName is whose turn it is; tests put their own in its place.
var jarvisTurnName = voice.JarvisTurnName

// jarvisTurn draws the Jarvis picture in band, the name over it when there is one.
func (r *renderer) jarvisTurn(s scene, band image.Rectangle) {
	if name := jarvisTurnName(); name != "" {
		f := r.styleFace(true, 40)
		c := jarvisCyan
		if s.eq.night {
			c = color.RGBA{255, 110, 80, 255}
		}
		base := band.Min.Y + capHeight(f)
		name = r.clipTo(f, name, band.Dx())
		r.text(f, name, band.Min.X+(band.Dx()-r.width(f, name))/2, base, c)
		band.Min.Y = base + r.s(14)
	}
	drawJarvis(r.dst, band, s.eq, s.eq.phase, s.failed != "", s.now)
}
