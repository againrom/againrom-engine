package mapload_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
)

// TestOriginalTerrainPlaneMatchesCellArms reads every installed map's original
// terrain plane against the one classifier's grid: the border ring stores
// 0x1f, scenery 5, any other blocked cell 1.
func TestOriginalTerrainPlaneMatchesCellArms(t *testing.T) {
	root := os.Getenv("AGAINROM_ASSETS")
	if root == "" {
		t.Skip("no AGAINROM_ASSETS: needs lawful install")
	}
	costs := originalTerrainCosts()
	checked := 0
	filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() || !strings.EqualFold(filepath.Ext(p), ".alm") {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		m, err := alm.OpenFormat(raw, alm.FormatOf(raw))
		if err != nil {
			return nil
		}
		planes, err := mapload.OriginalTerrainPlanes(m, costs)
		if err != nil {
			return nil
		}
		checked++
		grid := mapload.Passability(m)
		for y := 0; y < m.Height; y++ {
			for x := 0; x < m.Width; x++ {
				b, want := grid[y*m.Width+x], byte(0)
				switch {
				case b&2 != 0:
					want = 0x1f
				case b&1 != 0 && m.Overlay[y*m.Width+x] != 0:
					want = 5
				case b&1 != 0:
					want = 1
				}
				if got := planes.Static[y*256+x]; got != want {
					t.Fatalf("%s cell (%d,%d): plane %#x, classifier %#x", p, x, y, got, want)
				}
			}
		}
		return nil
	})
	if checked == 0 {
		t.Fatal("no installed map built a terrain plane")
	}
}
