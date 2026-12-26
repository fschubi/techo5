//go:build !dot && !spot

package all

import "fmt"

// echo-jarvis-os: the tiles of Jarvis Home (feature/home/jarvis_tiles.go), on a device with a screen.
func init() {
	for i := 1; i <= 3; i++ {
		id := fmt.Sprintf("jarvis_home_tile_%d", i)
		deviceSpecific = append(deviceSpecific, id, id+"_name", id+"_color")
	}
}
