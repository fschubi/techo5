package setup

// echo-jarvis-os: the tiles of the Jarvis Home page (display/jarvis_home.go) on the setup page, as Home
// Assistant sets them through the device's texts (home/jarvis_tiles.go): an entity and a name for each
// of the three. An empty entity takes the tile away.

import (
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
)

// jarvisHomeSection is the tiles' form, on the Screen tab.
func jarvisHomeSection(w http.ResponseWriter, token string) {
	if !hasScreen {
		return
	}
	h := config.Get().Home
	var summary []string
	for _, t := range h.JarvisTilesShown() {
		summary = append(summary, jarvisTileLabel(t))
	}
	if len(summary) == 0 {
		summary = []string{"keine Kacheln"}
	}
	sectionOpen(w, "jarvishome", "Jarvis Home: Kacheln", summary...)
	fmt.Fprint(w, `<form method="post" action="/setup/save">`)
	hidden(w, token, "jarvishome")
	fmt.Fprint(w, `<p class="note" style="margin:0">Die untere Hälfte der Startseite „Jarvis Home“ (Uhrstil): bis zu drei Kacheln, je eine Home-Assistant-Entität. Eine leere Entität blendet die Kachel aus; ein leerer Name nimmt den Namen aus Home Assistant. Dieselben Felder gibt es in Home Assistant am Gerät.</p>`)
	for i := range config.JarvisTileMax {
		t := h.JarvisTileAt(i)
		n := strconv.Itoa(i + 1)
		fmt.Fprintf(w, `<label for="jt%[1]s">Kachel %[1]s: Entität</label>
	 <input id="jt%[1]s" name="entity%[1]s" value="%[2]s" placeholder="sensor.aussentemperatur" autocomplete="off" spellcheck="false">
	 <label for="jn%[1]s">Kachel %[1]s: Name</label>
	 <input id="jn%[1]s" name="name%[1]s" value="%[3]s" placeholder="Außen" autocomplete="off">
	 <label for="jc%[1]s">Kachel %[1]s: Farbe des Werts</label>
	 <select id="jc%[1]s" name="color%[1]s">%[4]s</select>`,
			n, html.EscapeString(t.Entity), html.EscapeString(t.Name), jarvisColorOptions(t.Color))
	}
	fmt.Fprintf(w, `<p><button type="submit">%s</button></p></form>`, tr("web_save"))
	sectionClose(w)
}

// jarvisColorNames are the colors as the page says them, in config.JarvisTileColors' order.
var jarvisColorNames = []string{"Weiß", "Grün", "Cyan", "Orange", "Rot", "Blau"}

// jarvisColorOptions are the color select's options, the kept one chosen.
func jarvisColorOptions(kept string) string {
	var b strings.Builder
	for i, c := range config.JarvisTileColors {
		fmt.Fprintf(&b, `<option value="%s"%s>%s</option>`, c, selected(c == kept), jarvisColorNames[i])
	}
	return b.String()
}

// jarvisTileLabel is a tile on the shut card: its name, or its entity.
func jarvisTileLabel(t config.JarvisTile) string {
	if t.Name != "" {
		return t.Name
	}
	return t.Entity
}

// saveJarvisHome keeps the three tiles as the form has them.
func saveJarvisHome(r *http.Request) string {
	if !hasScreen {
		return tr("web_screen_no_screen")
	}
	tiles := make([]config.JarvisTile, config.JarvisTileMax)
	for i := range tiles {
		n := strconv.Itoa(i + 1)
		tiles[i] = config.JarvisTile{Entity: strings.TrimSpace(r.PostFormValue("entity" + n)), Name: r.PostFormValue("name" + n), Color: r.PostFormValue("color" + n)}
	}
	if err := home.Get().SetJarvisTiles(tiles); err != nil {
		return "Nicht gespeichert: " + err.Error()
	}
	return ""
}
