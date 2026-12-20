//go:build !dot && !spot

package display

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/timer"
)

// echo-jarvis-os: Jarvis Home and the Jarvis turn screen (jarvis_home.go, jarvis_turn.go).

func jarvisFake(values map[string]string) func(string, string) (string, bool) {
	return func(e, a string) (string, bool) {
		v, ok := values[e+"|"+a]
		return v, ok
	}
}

func TestAJarvisTileReadsItsEntity(t *testing.T) {
	v := jarvisFake(map[string]string{
		"sensor.wz|": "22.66", "sensor.wz|unit_of_measurement": "°C", "sensor.wz|friendly_name": "WZ Sensor",
		"sensor.out|":  "6,4 °C",
		"sensor.gone|": "unavailable",
		"sensor.hum|":  "48", "sensor.hum|unit_of_measurement": "%", "sensor.hum|device_class": "humidity",
	})
	for _, c := range []struct {
		tile              config.JarvisTile
		lang              string
		name, value, icon string
	}{
		{config.JarvisTile{Entity: "sensor.wz", Name: "Wohnzimmer"}, "de", "Wohnzimmer", "22,7 °C", "mdi:thermometer"},
		{config.JarvisTile{Entity: "sensor.wz", Name: ""}, "en", "WZ Sensor", "22.7 °C", "mdi:thermometer"},
		{config.JarvisTile{Entity: "sensor.out", Name: "Außen"}, "de", "Außen", "6,4 °C", "mdi:thermometer"},
		{config.JarvisTile{Entity: "sensor.gone", Name: "Weg"}, "de", "Weg", "–", "mdi:thermometer"},
		{config.JarvisTile{Entity: "sensor.never", Name: ""}, "de", "sensor.never", "–", "mdi:thermometer"},
		{config.JarvisTile{Entity: "sensor.hum", Name: "Luft"}, "de", "Luft", "48,0 %", "mdi:gauge"},
	} {
		got := jarvisReadingOf(c.tile, v, c.lang)
		if got.name != c.name || got.value != c.value || got.icon != c.icon {
			t.Errorf("%+v: got %+v", c.tile, got)
		}
	}
}

// Jarvis Home draws on the Show 5 and the Show 8 with two and three tiles, a missing value and a long
// name, and the Jarvis turn screen in each phase. With SHOW_PREVIEW set, each is written there.
func TestJarvisPagesDraw(t *testing.T) {
	useConfig(t, filepath.Join(t.TempDir(), "state.json"))
	previewFont(t)
	t.Cleanup(func() {
		_ = config.Set().Screen().ClockStyle("")
		_ = config.Set().Screen().Language("")
	})
	if err := config.Set().Screen().ClockStyle(styleJarvisHome); err != nil {
		t.Fatal(err)
	}
	_ = config.Set().Screen().Language("de")
	keepValue := jarvisValue
	t.Cleanup(func() { jarvisValue = keepValue })
	jarvisValue = jarvisFake(map[string]string{
		"sensor.echo_aussen|": "6,4 °C",
		"sensor.none|":        "-12.5", "sensor.none|unit_of_measurement": "°C",
		"sensor.wz|": "22.7", "sensor.wz|unit_of_measurement": "°C",
	})
	at := time.Date(2026, 12, 16, 20, 7, 0, 0, time.Local) // a Wednesday
	dir := os.Getenv("SHOW_PREVIEW")
	write := func(name string, img image.Image) {
		if dir == "" {
			return
		}
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
	panels := []struct {
		name       string
		wide, high int
	}{{"show5", showWide, showHigh}, {"show8", show8Wide, show8High}}
	for _, tiles := range []struct {
		name  string
		third config.JarvisTile
	}{
		{"0", config.JarvisTile{}},
		{"2", config.JarvisTile{}},
		{"3", config.JarvisTile{Entity: "sensor.none", Name: "Ein sehr langer Name für eine Kachel"}},
	} {
		first, second := config.JarvisTile{Entity: "sensor.echo_aussen", Name: "Außen", Color: "green"}, config.JarvisTile{Entity: "sensor.wz", Name: "Wohnzimmer"}
		if tiles.name == "0" {
			first, second = config.JarvisTile{}, config.JarvisTile{}
		}
		for i, tile := range []config.JarvisTile{first, second, tiles.third} {
			if err := config.Set().Home().JarvisTile(i, tile); err != nil {
				t.Fatal(err)
			}
		}
		if got := len(config.Get().Home.JarvisTilesShown()); fmt.Sprint(got) != tiles.name {
			t.Fatalf("%d tiles shown, want %s", got, tiles.name)
		}
		for _, p := range panels {
			img := image.NewRGBA(image.Rect(0, 0, p.wide, p.high))
			newRenderer(img).draw(scene{now: at, phase: "idle"})
			if !img.Bounds().Eq(image.Rect(0, 0, p.wide, p.high)) {
				t.Fatal("drawn outside")
			}
			write(fmt.Sprintf("jarvishome-%s-%s", p.name, tiles.name), img)
		}
	}
	// With a timer running, it is under the date and not at the foot.
	for _, p := range panels {
		img := image.NewRGBA(image.Rect(0, 0, p.wide, p.high))
		newRenderer(img).draw(scene{now: at, phase: "idle", timers: []timer.Countdown{{Name: "Nudeln", Active: true, Left: 7*time.Minute + 30*time.Second, Total: 10 * time.Minute}}})
		write("jarvishome-"+p.name+"-timer", img)
	}
	keepName := jarvisTurnName
	t.Cleanup(func() { jarvisTurnName = keepName })
	jarvisTurnName = func() string { return "Schubi" }
	for name, s := range eqScenes(at) {
		s.eq.style, s.eq.phase = turnStyleJarvis, s.phase
		for _, failed := range []bool{false, true} {
			if failed {
				if s.phase != "replying" {
					continue
				}
				s.failed = "error"
			}
			for _, p := range panels {
				img := image.NewRGBA(image.Rect(0, 0, p.wide, p.high))
				newRenderer(img).draw(s)
				suffix := ""
				if failed {
					suffix = "-failed"
				}
				write(fmt.Sprintf("jarvisturn-%s%s-%s", name, suffix, p.name), img)
			}
		}
	}
}
