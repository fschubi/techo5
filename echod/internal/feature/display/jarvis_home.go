//go:build !dot && !spot

package display

// echo-jarvis-os: the home screen "Jarvis Home" (PLAN.md, Phase 9). The top half is the time, large,
// with the date under it; the bottom half is two or three tiles of the same size, one Home Assistant
// entity each, its name, value and unit large enough to read across the room. A tile whose entity has
// no value says "–" rather than going away, so the page keeps its shape.
//
// Which entities: the tiles set from Home Assistant (config.Home.JarvisTiles, home/jarvis_tiles.go).
// With none set the page is the time and the date alone.

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"golang.org/x/image/font"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/hastate"
)

// jarvisReading is what a tile shows: its name, its value with the unit, and its icon.
type jarvisReading struct{ name, value, icon string }

// jarvisValue is a value Home Assistant last sent: an entity's state (attribute empty) or attribute.
// Tests put their own in its place.
var jarvisValue = func(entity, attribute string) (string, bool) {
	t := hastate.Get()
	if attribute == "" {
		v := t.State(entity)
		return v, v != ""
	}
	return t.Value(entity, attribute)
}

// jarvisReadingOf reads a tile's entity as Home Assistant last sent it. A value Home Assistant does
// not have is "–". A number is written with one decimal, with a comma in German; a state that is
// already text with its unit (a template sensor's "6,4 °C") is taken as it is. A temperature is
// written with the degree sign alone, close up ("6,4°"), so the figures can be larger.
func jarvisReadingOf(t config.JarvisTile, value func(entity, attribute string) (string, bool), lang string) jarvisReading {
	state, _ := value(t.Entity, "")
	unit, _ := value(t.Entity, "unit_of_measurement")
	icon, _ := value(t.Entity, "icon")
	class, _ := value(t.Entity, "device_class")
	name := t.Name
	if name == "" {
		name, _ = value(t.Entity, "friendly_name")
	}
	if name == "" {
		name = t.Entity
	}
	if icon == "" {
		icon = "mdi:thermometer"
		if class != "" && class != "temperature" {
			icon = "mdi:gauge"
		}
	}
	v := strings.TrimSpace(state)
	switch strings.ToLower(v) {
	case "", "unknown", "unavailable", "none":
		return jarvisReading{name, "–", icon}
	}
	if f, err := strconv.ParseFloat(v, 64); err == nil {
		v = strconv.FormatFloat(f, 'f', 1, 64)
		if lang == "de" {
			v = strings.Replace(v, ".", ",", 1)
		}
		if unit != "" {
			v += " " + unit
		}
	}
	return jarvisReading{name, jarvisDegrees(v), icon}
}

// jarvisCyan is the HUD's cyan, for the lines and icons; the tiles are the theme's ground tinted with it.
var jarvisCyan = color.RGBA{0x3c, 0xd2, 0xff, 0xff}

func jarvisTileFill() color.RGBA { return lerp(walnut, jarvisCyan, 0.10) }
func jarvisTileEdge() color.RGBA { return lerp(walnut, jarvisCyan, 0.40) }

// jarvisHomeStyle draws the page in box: the time and date in the top half, the tiles in the bottom.
func (r *renderer) jarvisHomeStyle(s scene, box image.Rectangle) {
	top := box.Min.Y - r.s(40) // no weather corner: the top is the time's
	split := top + (box.Max.Y-top)*52/100

	// The time, as large as the top half allows under its date.
	hm, ampm := clockHM(s.now), clockSuffix(s.now)
	dateF := r.styleFace(false, 34)
	// Running timers go under the date, in the top half, with the time made smaller for them.
	timers := timersAtFoot(s)
	under := r.s(70)
	if timers {
		under += r.s(64)
	}
	room := image.Rect(box.Min.X, top, box.Max.X, split-under)
	const ref = 400
	f := r.styleFace(true, ref)
	scale := min(float64(room.Dx())*0.8/float64(r.width(f, "88:88")), float64(room.Dy())*0.92/float64(capHeight(f)))
	f = r.styleFace(true, int(ref*scale))
	w, h := r.width(f, hm), capHeight(f)
	aw := 0
	if ampm != "" {
		aw = r.width(r.ampm, ampm) + r.s(14)
	}
	x := box.Min.X + (box.Dx()-w-aw)/2
	base := room.Min.Y + (room.Dy()+h)/2
	r.text(f, hm, x, base, cream)
	if ampm != "" {
		r.text(r.ampm, ampm, x+w+r.s(14), base-h+capHeight(r.ampm), r.ampmInk())
	}
	r.setDateAt(image.Rect(x, base-h, x+w+aw, base))
	r.styleDateIn(dateF, s, box.Min.X+box.Dx()/2, base+r.s(54), 0, box.Dx())
	if timers {
		r.timersFoot(s, base+r.s(54)+r.s(60))
	}

	// A thin HUD line across between the halves.
	lineY := split - r.s(6)
	r.roundRect(image.Rect(box.Min.X+box.Dx()/6, lineY, box.Max.X-box.Dx()/6, lineY+max(r.s(2), 2)), 0, jarvisTileEdge())

	// The tiles, side by side, all the same width.
	shown := config.Get().Home.JarvisTilesShown()
	n := len(shown)
	if n == 0 {
		return
	}
	gap := r.s(24)
	tiles := image.Rect(box.Min.X, split+r.s(14), box.Max.X, box.Max.Y)
	tw := (tiles.Dx() - gap*(n-1)) / n
	nameF := r.styleFace(false, 26)
	valueF := r.jarvisValueFace(image.Rect(0, 0, tw, tiles.Dy()), nameF)
	for i, tile := range shown {
		b := image.Rect(tiles.Min.X+i*(tw+gap), tiles.Min.Y, tiles.Min.X+i*(tw+gap)+tw, tiles.Max.Y)
		r.jarvisTileAt(b, jarvisReadingOf(tile, jarvisValue, screenLang()), nameF, valueF, jarvisTileInk(tile.Color))
	}
}

// jarvisTileAt draws one tile in b: a see-through card with a cyan edge, the icon and the name along
// its top, the value large under them.
func (r *renderer) jarvisTileAt(b image.Rectangle, rd jarvisReading, nameF, valueF font.Face, ink color.RGBA) {
	k := r.s(18)
	edge := max(r.s(2), 2)
	r.roundRect(b, k, jarvisTileEdge())
	r.roundRect(b.Inset(edge), max(k-edge, 0), jarvisTileFill())

	pad := r.s(jarvisTilePad)
	icon := 28
	nameBase := b.Min.Y + pad + capHeight(nameF)
	r.mdiAt(rd.icon, b.Min.X+pad+r.s(icon)/2, nameBase-capHeight(nameF)/2, icon, jarvisCyan)
	nx := b.Min.X + pad + r.s(icon) + r.s(12)
	// A long name is made smaller first, down to two thirds, and cut only past that.
	nf, room := nameF, b.Max.X-pad-nx
	for size := capHeight(nameF) * 10 / 7; r.width(nf, rd.name) > room && size > capHeight(nameF)*10/7*2/3; size -= 4 {
		nf = r.pxFace(false, size-4)
	}
	r.text(nf, r.clipTo(nf, rd.name, room), nx, nameBase, dim)

	// The value fills what is left, centered, made smaller only when it would not fit across.
	vf := valueF
	if w := r.width(vf, rd.value); w > b.Dx()-2*pad {
		vf = r.pxFace(true, capHeight(valueF)*10/7*(b.Dx()-2*pad)/w)
	}
	vw, vh := r.width(vf, rd.value), capHeight(vf)
	below := nameBase + r.s(10)
	// Centered with its comma's tail, so the tail keeps clear of the tile's foot.
	desc := vf.Metrics().Descent.Ceil() / 2
	vb := below + (b.Max.Y-pad-below+vh-desc)/2
	r.text(vf, rd.value, b.Min.X+(b.Dx()-vw)/2, vb, ink)
}

// jarvisDegrees writes a temperature's unit as the degree sign alone: "6,4 °C" is "6,4°".
func jarvisDegrees(v string) string {
	for _, u := range []string{" °C", " °F", "°C", "°F"} {
		if rest, ok := strings.CutSuffix(v, u); ok {
			return rest + "°"
		}
	}
	return v
}

// jarvisTilePad is the room inside a tile's edge, in the Show 5's pixels.
const jarvisTilePad = 18

// jarvisValueRef is the widest value a tile is sized for (a temperature, unit shortened): every tile's value is drawn in the face that
// fills a tile across with it, so they are all one size and the usual readings are as large as can be.
const jarvisValueRef = "99,9°"

// jarvisValueFace is the face the values are drawn in, for tiles of b's size under names in nameF: as
// wide as the tile has room for jarvisValueRef, and no taller than the room under the name.
func (r *renderer) jarvisValueFace(b image.Rectangle, nameF font.Face) font.Face {
	pad := r.s(jarvisTilePad)
	const ref = 200
	f := r.pxFace(true, r.s(ref))
	px := float64(r.s(ref))
	across := float64(b.Dx()-2*pad) / float64(r.width(f, jarvisValueRef))
	high := float64(b.Dy()-3*pad-capHeight(nameF)-r.s(10)) * 0.84 / float64(capHeight(f))
	return r.pxFace(true, int(px*min(across, high)))
}

// jarvisTileInk is the color a tile's value is drawn in (config.JarvisTileColors).
func jarvisTileInk(c string) color.RGBA {
	switch c {
	case "green":
		return color.RGBA{0x5c, 0xe0, 0x7a, 0xff}
	case "cyan":
		return jarvisCyan
	case "orange":
		return color.RGBA{0xff, 0xa4, 0x3c, 0xff}
	case "red":
		return color.RGBA{0xff, 0x5a, 0x5a, 0xff}
	case "blue":
		return color.RGBA{0x5a, 0x9c, 0xff, 0xff}
	}
	return cream
}
