package home

import (
	"path/filepath"
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// echo-jarvis-os: the Jarvis Home tiles set from Home Assistant (jarvis_tiles.go).

func TestAJarvisTileEntityIsAnEntityID(t *testing.T) {
	for in, want := range map[string]string{
		" Sensor.Echo_Aussen ": "sensor.echo_aussen",
		"":                     "",
		"sensor.a b":           "!",
		"nodot":                "!",
		"sensor.":              "!",
		".x":                   "!",
		"sensor.a,sensor.b":    "!",
	} {
		got, ok := jarvisTileEntity(in)
		if want == "!" {
			if ok {
				t.Errorf("%q taken as %q", in, got)
			}
			continue
		}
		if !ok || got != want {
			t.Errorf("%q = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestJarvisTilesAreSetOneTextAtATime(t *testing.T) {
	if !hasScreen {
		t.Skip("no screen")
	}
	t.Cleanup(config.UseWithRestore(filepath.Join(t.TempDir(), "state.json")))
	f := &Feature{poke: make(chan struct{}, 1)}
	f.buildJarvisTiles()
	if n := len(f.jarvisTileEntities()); n != 3*config.JarvisTileMax {
		t.Fatalf("%d texts", n)
	}
	f.setJarvisTile(1, ptr("sensor.wz"), nil, nil)
	f.setJarvisTile(1, nil, ptr(" Wohnzimmer "), nil)
	f.setJarvisTile(0, ptr("sensor.echo_aussen"), nil, ptr("Green"))
	f.setJarvisTile(0, nil, nil, ptr("Purple"))
	f.setJarvisTile(2, ptr("not an entity"), nil, nil)
	h := config.Get().Home
	want := []config.JarvisTile{{Entity: "sensor.echo_aussen", Color: "green"}, {Entity: "sensor.wz", Name: "Wohnzimmer"}}
	if len(h.JarvisTiles) != 2 || h.JarvisTiles[0] != want[0] || h.JarvisTiles[1] != want[1] {
		t.Fatalf("tiles = %+v", h.JarvisTiles)
	}
	if keys := jarvisTileKeys(h); len(keys) != 10 {
		t.Errorf("%d keys followed", len(keys))
	}
	// Emptying the first keeps the second in its place; emptying the second too leaves none.
	f.setJarvisTile(0, ptr(""), nil, ptr("White"))
	if h := config.Get().Home; len(h.JarvisTilesShown()) != 1 || h.JarvisTileAt(1).Entity != "sensor.wz" {
		t.Fatalf("tiles = %+v", h.JarvisTiles)
	}
	f.setJarvisTile(1, ptr(""), ptr(""), nil)
	if h := config.Get().Home; len(h.JarvisTiles) != 0 {
		t.Fatalf("tiles = %+v", h.JarvisTiles)
	}
}

func ptr(s string) *string { return &s }
