package setup

import (
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// echo-jarvis-os: the Jarvis Home tiles on the setup page (jarvishome.go).
func TestTheJarvisHomeTilesAreSetOnThePage(t *testing.T) {
	if !hasScreen {
		t.Skip("no screen")
	}
	t.Cleanup(config.UseWithRestore(filepath.Join(t.TempDir(), "state.json")))
	post := func(v url.Values) string {
		r := httptest.NewRequest("POST", "/setup/save", strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return saveJarvisHome(r)
	}
	if p := post(url.Values{"entity1": {" Sensor.Echo_Aussen "}, "name1": {" Außen "}, "color1": {"green"}, "entity3": {"sensor.wz"}, "name3": {"Wohnzimmer"}}); p != "" {
		t.Fatal(p)
	}
	h := config.Get().Home
	if h.JarvisTileAt(0) != (config.JarvisTile{Entity: "sensor.echo_aussen", Name: "Außen", Color: "green"}) ||
		h.JarvisTileAt(1) != (config.JarvisTile{}) || h.JarvisTileAt(2).Entity != "sensor.wz" {
		t.Fatalf("tiles = %+v", h.JarvisTiles)
	}
	if p := post(url.Values{"entity1": {"kein sensor"}}); p == "" {
		t.Error("a text that is no entity was kept")
	}
	if got := config.Get().Home.JarvisTileAt(0).Entity; got != "sensor.echo_aussen" {
		t.Errorf("a refused save changed tile 1 to %q", got)
	}
	var b strings.Builder
	w := httptest.NewRecorder()
	jarvisHomeSection(w, "tok")
	b.WriteString(w.Body.String())
	for _, want := range []string{`id="sec-jarvishome"`, `value="sensor.echo_aussen"`, `value="Außen"`, `name="entity3"`, `<option value="green" selected>Grün</option>`} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("the section has no %s", want)
		}
	}
}
