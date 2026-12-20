//go:build !dot

package display

// echo-jarvis-os: the turn screen "Jarvis" (PLAN.md, Phase 8), our own heads-up design: blue-cyan
// circle segments turning against each other round a glowing core. No film assets.
//
//   - listening: the rings open out and the core swells with what the microphones hear;
//   - thinking: the segments race round against each other, as a loading mark does;
//   - replying: the core and a wave ring follow the voice;
//   - a failed turn flickers red.
//
// At night it is drawn in dim reds, as the orb is. Drawn on the CPU like the orb (turn_visual.go), from
// the same levels, ten frames a second.

import (
	"image"
	"image/color"
	"math"
	"time"
)

// The style values the config keeps: the turn screen here, the home page in jarvis_home.go (Show
// only; on the Spot it draws as the classic face).
const (
	turnStyleJarvis = "jarvis"
	styleJarvisHome = "jarvis_home"
)

// jarvisColors are the drawing's colors: line, bright and core.
func jarvisColors(night, failed bool, now time.Time) (line, bright, core color.RGBA) {
	switch {
	case night:
		return color.RGBA{150, 30, 20, 255}, color.RGBA{255, 110, 80, 255}, color.RGBA{255, 170, 140, 255}
	case failed:
		// A flicker: on and off a few times a second.
		if now.UnixMilli()/120%2 == 0 {
			return color.RGBA{200, 40, 40, 255}, color.RGBA{255, 90, 80, 255}, color.RGBA{255, 200, 190, 255}
		}
		return color.RGBA{0, 110, 170, 255}, color.RGBA{60, 210, 255, 255}, color.RGBA{220, 250, 255, 255}
	}
	return color.RGBA{0, 120, 190, 255}, color.RGBA{60, 210, 255, 255}, color.RGBA{220, 250, 255, 255}
}

// jarvisArc draws an arc round cx, cy from a0 to a1 (radians), w wide, as short soft lines.
func jarvisArc(dst *image.RGBA, cx, cy, rad, a0, a1, w float64, c color.RGBA, alpha float64) {
	if rad <= 0 || a1 <= a0 {
		return
	}
	n := max(int((a1-a0)*rad/7), 2)
	px, py := cx+rad*math.Cos(a0), cy+rad*math.Sin(a0)
	for i := 1; i <= n; i++ {
		a := a0 + (a1-a0)*float64(i)/float64(n)
		x, y := cx+rad*math.Cos(a), cy+rad*math.Sin(a)
		turnLine(dst, px, py, x, y, w, c, alpha)
		px, py = x, y
	}
}

// jarvisSegments draws n equal segments round a ring, each filling share of its part of the circle,
// turned by rot.
func jarvisSegments(dst *image.RGBA, cx, cy, rad float64, n int, share, rot, w float64, c color.RGBA, alpha float64) {
	part := 2 * math.Pi / float64(n)
	for i := range n {
		a0 := rot + float64(i)*part
		jarvisArc(dst, cx, cy, rad, a0, a0+part*share, w, c, alpha)
	}
}

// drawJarvis draws the whole picture in the middle of band.
func drawJarvis(dst *image.RGBA, band image.Rectangle, v *eqView, phase string, failed bool, now time.Time) {
	line, bright, core := jarvisColors(v.night, failed, now)
	t := float64(now.UnixMilli()%1000000) / 1000
	e := turnEnergy(v)
	cx, cy := float64(band.Min.X+band.Max.X)/2, float64(band.Min.Y+band.Max.Y)/2
	R := float64(min(band.Dx(), band.Dy())) * 0.46

	// How fast the rings turn, and how far they open.
	speed, open := 0.25, 0.0
	switch phase {
	case "listening":
		open = 0.06 + 0.10*e
	case "thinking":
		speed = 1.6
		e = 0.3 + 0.12*math.Sin(t*3)
	}

	// The outer scale: 72 ticks, every sixth longer, turning slowly.
	rOut := R * (1 + open*0.5)
	for i := range 72 {
		a := t*speed*0.2 + float64(i)*2*math.Pi/72
		in := rOut * 0.95
		if i%6 == 0 {
			in = rOut * 0.90
		}
		turnLine(dst, cx+in*math.Cos(a), cy+in*math.Sin(a), cx+rOut*math.Cos(a), cy+rOut*math.Sin(a), max(R*0.008, 1.5), line, 0.9)
	}

	// Three long segments one way, four shorter ones the other way, a thin full ring between.
	jarvisSegments(dst, cx, cy, R*(0.82+open), 3, 0.62, t*speed, R*0.035, bright, 0.85)
	jarvisArc(dst, cx, cy, R*(0.74+open*0.7), 0, 2*math.Pi, max(R*0.006, 1.2), line, 0.8)
	jarvisSegments(dst, cx, cy, R*(0.66+open*0.5), 4, 0.40, -t*speed*1.4, R*0.05, line, 0.9)
	if phase == "thinking" {
		// A bright short runner overtaking the segments.
		a := t * 4.2
		jarvisArc(dst, cx, cy, R*0.66, a, a+0.5, R*0.05, bright, 1)
	}

	// The wave ring: round the core, moving with the bands.
	if n := len(v.level); n > 0 {
		rw := R * 0.48
		var px, py float64
		for i := 0; i <= 96; i++ {
			a := float64(i) * 2 * math.Pi / 96
			k := (i % 96) * n / 96
			rr := rw * (1 + 0.16*v.level[k])
			x, y := cx+rr*math.Cos(a), cy+rr*math.Sin(a)
			if i > 0 {
				turnLine(dst, px, py, x, y, max(R*0.012, 2), bright, 0.75)
			}
			px, py = x, y
		}
	}

	// The core: a glow that swells with the voice, worked out 2 by 2 as the orb's.
	r0 := R * 0.2 * (0.75 + 0.6*e)
	reach := r0 * 2.2
	for y := int(cy - reach); y <= int(cy+reach); y += 2 {
		for x := int(cx - reach); x <= int(cx+reach); x += 2 {
			d := math.Hypot(float64(x)+1-cx, float64(y)+1-cy)
			if d > reach {
				continue
			}
			q := d / r0
			c, a := mix(core, bright, q*q), 1.0
			if q >= 1 {
				f := (q - 1) * 2.6
				c, a = bright, (0.5+0.4*e)/(1+f*f)
			}
			turnPut(dst, x, y, c, a)
			turnPut(dst, x+1, y, c, a)
			turnPut(dst, x, y+1, c, a)
			turnPut(dst, x+1, y+1, c, a)
		}
	}
}
