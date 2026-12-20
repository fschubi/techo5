package home

// echo-jarvis-os: the Jarvis Home page's tiles as settings in Home Assistant. Each of the three tiles
// is two texts on the device: the entity it shows ("sensor.outside_temperature") and the name over its
// value ("Außen"; empty is the entity's friendly name). An empty entity takes the tile away. The
// tiles' entities are followed like the glance strip's (want), so a tile changes as its entity does.

import (
	"fmt"
	"log/slog"
	"strings"

	esphome "github.com/ygelfand/go-esphome-device"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/hastate"
)

// jarvisTileTextMax is the longest an entity or a name may be.
const jarvisTileTextMax = 120

// jarvisTileTexts are the texts, the entity and the name of each tile in turn.
type jarvisTileTexts struct {
	entity, name [config.JarvisTileMax]*esphome.Text
	color        [config.JarvisTileMax]*esphome.Select
}

// jarvisColorLabels are the colors as Home Assistant offers them, in config.JarvisTileColors' order.
var jarvisColorLabels = []string{"White", "Green", "Cyan", "Orange", "Red", "Blue"}

// jarvisColorLabel is a kept color's label; an unknown one reads as White.
func jarvisColorLabel(c string) string {
	for i, v := range config.JarvisTileColors {
		if v == c {
			return jarvisColorLabels[i]
		}
	}
	return jarvisColorLabels[0]
}

// JarvisTileColor is the color kept for a label or a kept name, and whether it is one.
func JarvisTileColor(v string) (string, bool) {
	v = strings.TrimSpace(v)
	for i, c := range config.JarvisTileColors {
		if strings.EqualFold(v, c) || strings.EqualFold(v, jarvisColorLabels[i]) {
			return c, true
		}
	}
	return "", false
}

func (f *Feature) buildJarvisTiles() {
	for i := range config.JarvisTileMax {
		f.jarvisTiles.entity[i] = &esphome.Text{
			Base: esphome.Base{
				ObjectID: fmt.Sprintf("jarvis_home_tile_%d", i+1),
				Name:     fmt.Sprintf("Jarvis Home tile %d", i+1),
				Icon:     "mdi:view-grid-outline",
				Category: esphome.CategoryConfig,
			},
			MaxLength: jarvisTileTextMax,
			OnCommand: func(v string) { f.setJarvisTile(i, &v, nil, nil) },
		}
		f.jarvisTiles.name[i] = &esphome.Text{
			Base: esphome.Base{
				ObjectID: fmt.Sprintf("jarvis_home_tile_%d_name", i+1),
				Name:     fmt.Sprintf("Jarvis Home tile %d name", i+1),
				Icon:     "mdi:format-text",
				Category: esphome.CategoryConfig,
			},
			MaxLength: jarvisTileTextMax,
			OnCommand: func(v string) { f.setJarvisTile(i, nil, &v, nil) },
		}
		f.jarvisTiles.color[i] = &esphome.Select{
			Base: esphome.Base{
				ObjectID: fmt.Sprintf("jarvis_home_tile_%d_color", i+1),
				Name:     fmt.Sprintf("Jarvis Home tile %d color", i+1),
				Icon:     "mdi:palette",
				Category: esphome.CategoryConfig,
			},
			Options:   jarvisColorLabels,
			OnCommand: func(v string) { f.setJarvisTile(i, nil, nil, &v) },
		}
	}
}

// jarvisTileEntities are the texts, for Entities.
func (f *Feature) jarvisTileEntities() []esphome.Entity {
	var out []esphome.Entity
	for i := range config.JarvisTileMax {
		if f.jarvisTiles.entity[i] != nil {
			out = append(out, f.jarvisTiles.entity[i], f.jarvisTiles.name[i], f.jarvisTiles.color[i])
		}
	}
	return out
}

// jarvisTileEntity cleans what was typed for an entity: lowercased and trimmed, and nothing for what
// is no entity id.
func jarvisTileEntity(v string) (string, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" {
		return "", true
	}
	domain, object, ok := strings.Cut(v, ".")
	if !ok || domain == "" || object == "" || strings.ContainsAny(v, " ,=") {
		return "", false
	}
	return v, true
}

// setJarvisTile keeps a new entity or name for tile i and follows the tiles' entities again. An entity
// that is no entity id is refused, and the text goes back to what is kept.
func (f *Feature) setJarvisTile(i int, entity, name, color *string) {
	t := config.Get().Home.JarvisTileAt(i)
	if entity != nil {
		e, ok := jarvisTileEntity(*entity)
		if !ok {
			slog.Warn("home: jarvis home tile is not an entity", "tile", i+1, "text", *entity)
			f.restoreJarvisTiles(config.Get().Home)
			return
		}
		t.Entity = e
	}
	if name != nil {
		t.Name = strings.TrimSpace(*name)
	}
	if color != nil {
		c, ok := JarvisTileColor(*color)
		if !ok {
			f.restoreJarvisTiles(config.Get().Home)
			return
		}
		t.Color = c
	}
	if err := config.Set().Home().JarvisTile(i, t); err != nil {
		slog.Error("home: saving a jarvis home tile failed", "err", err)
		return
	}
	slog.Info("home: jarvis home tile", "tile", i+1, "entity", t.Entity, "name", t.Name, "color", t.Color)
	f.restoreJarvisTiles(config.Get().Home)
	f.rewire()
}

// restoreJarvisTiles shows the kept tiles in the texts.
func (f *Feature) restoreJarvisTiles(h config.Home) {
	for i := range config.JarvisTileMax {
		if f.jarvisTiles.entity[i] == nil {
			continue
		}
		t := h.JarvisTileAt(i)
		f.jarvisTiles.entity[i].Set(t.Entity)
		f.jarvisTiles.name[i].Set(t.Name)
		f.jarvisTiles.color[i].Set(jarvisColorLabel(t.Color))
	}
}

// jarvisTileKeys are what following the tiles takes: each entity's state and the attributes a tile is
// drawn from.
func jarvisTileKeys(h config.Home) []hastate.Key {
	var keys []hastate.Key
	for _, t := range h.JarvisTilesShown() {
		for _, a := range []string{"", "friendly_name", "unit_of_measurement", "icon", "device_class"} {
			keys = append(keys, hastate.Key{Entity: t.Entity, Attribute: a})
		}
	}
	return keys
}

// SetJarvisTiles keeps all the tiles at once, as the setup page sends them: each entity cleaned as
// a text from Home Assistant is, and refused whole when one is no entity id. The texts in Home
// Assistant follow.
func (f *Feature) SetJarvisTiles(tiles []config.JarvisTile) error {
	clean := make([]config.JarvisTile, config.JarvisTileMax)
	for i := range min(len(tiles), config.JarvisTileMax) {
		e, ok := jarvisTileEntity(tiles[i].Entity)
		if !ok {
			return fmt.Errorf("tile %d: %q is not an entity", i+1, tiles[i].Entity)
		}
		c, ok := JarvisTileColor(tiles[i].Color)
		if !ok {
			return fmt.Errorf("tile %d: %q is not a color", i+1, tiles[i].Color)
		}
		clean[i] = config.JarvisTile{Entity: e, Name: strings.TrimSpace(tiles[i].Name), Color: c}
	}
	for i, t := range clean {
		if err := config.Set().Home().JarvisTile(i, t); err != nil {
			return err
		}
	}
	slog.Info("home: jarvis home tiles set", "shown", len(config.Get().Home.JarvisTilesShown()))
	f.restoreJarvisTiles(config.Get().Home)
	f.rewire()
	return nil
}
