package config

// echo-jarvis-os: the tiles of the Jarvis Home page (display/jarvis_home.go), set from Home Assistant
// through the device's Jarvis Home tile texts (home/jarvis_tiles.go).

// JarvisTileMax is how many tiles the page has room for.
const JarvisTileMax = 3

// JarvisTile is one tile: the Home Assistant entity it shows, and the name it says over the value
// (empty: the entity's friendly name). A tile with no entity is not shown.
type JarvisTile struct {
	Entity string `json:"entity,omitempty"`
	Name   string `json:"name,omitempty"`
	// Color is the value's color: one of JarvisTileColors, empty for the page's own text color.
	Color string `json:"color,omitempty"`
}

// JarvisTileColors are the colors a tile's value may have, by the names the config keeps; the first,
// empty, is the page's own text color.
var JarvisTileColors = []string{"", "green", "cyan", "orange", "red", "blue"}

// JarvisTileAt is tile i (0 to JarvisTileMax-1), empty when there is none.
func (h Home) JarvisTileAt(i int) JarvisTile {
	if i < 0 || i >= len(h.JarvisTiles) {
		return JarvisTile{}
	}
	return h.JarvisTiles[i]
}

// JarvisTilesShown are the tiles that have an entity, in order.
func (h Home) JarvisTilesShown() []JarvisTile {
	var out []JarvisTile
	for _, t := range h.JarvisTiles {
		if t.Entity != "" {
			out = append(out, t)
		}
	}
	return out
}

// JarvisTile sets tile i; the list keeps its places, and loses empty ones at its end.
func (w HomeWriter) JarvisTile(i int, t JarvisTile) error {
	if i < 0 || i >= JarvisTileMax {
		return nil
	}
	return w.st.Update(func(c *Config) {
		tiles := append([]JarvisTile(nil), c.Home.JarvisTiles...)
		for len(tiles) <= i {
			tiles = append(tiles, JarvisTile{})
		}
		tiles[i] = t
		for len(tiles) > 0 && tiles[len(tiles)-1] == (JarvisTile{}) {
			tiles = tiles[:len(tiles)-1]
		}
		c.Home.JarvisTiles = tiles
	})
}
