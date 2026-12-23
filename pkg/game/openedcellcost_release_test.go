package game

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// TestReleaseOpenedBuildingCellsHaveOneCost starts every shipped map of the
// install. On each cell the route search and the step read one cost, and a
// cell a Building opens has the install's cracked-ground cost
// (TERR-STRUCT-071, R2-ENGINE-4545). The log is the census of opened cells.
func TestReleaseOpenedBuildingCellsHaveOneCost(t *testing.T) {
	f := releaseFront(t)
	files := map[string][]byte{}
	var names []string
	for n := 1; n <= 150; n++ {
		addr, _ := MissionMap(n)
		if raw, err := f.Archives.Containers.ReadFile(addr); err == nil {
			files[addr], names = raw, append(names, addr)
		}
	}
	root := os.Getenv("AGAINROM_ASSETS")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !strings.EqualFold(filepath.Ext(e.Name()), ".alm") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[e.Name()], names = raw, append(names, e.Name())
	}
	maps, total := 0, 0
	for _, name := range names {
		m, err := tableFiles(f.Table).openMap(files[name])
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		table := *f.Table
		table.StartSlots = true
		ms, err := startMissionFromWith(m, name, 0, &table, openDifficulty, nil, nil)
		if err == nil {
			err = constructCurrentBuildings(ms, f.Archives.Containers, f.Table.ModTerrain())
		}
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		planes, ok := ms.World.SavedCellPlanes()
		if !ok {
			t.Errorf("%s starts without cell planes", name)
			continue
		}
		ground := mapload.CostWith(m, planes.Costs)
		for y := range m.Height {
			for x := range m.Width {
				key := uint16(y)<<8 | uint16(x)
				if got := ms.World.RouteCost(int32(x), int32(y)); got != planes.Cost[key] {
					t.Errorf("%s cell %04x: route cost %d, step cost %d", name, key, got, planes.Cost[key])
				}
			}
		}
		kinds := map[string][]string{}
		cells := 0
		roster := map[sim.StructureID]sim.Structure{}
		for _, s := range ms.World.Structures() {
			roster[s.ID] = s
		}
		for _, c := range ms.World.StructureOccupancy() {
			x, y := int(c.Cell&255), int(c.Cell>>8)
			s := roster[c.ID]
			if bit := ((y-int(s.Row))*int(s.Width) + x - int(s.Col)) & 31; s.Blocking>>bit&1 != 0 {
				continue
			}
			was, now := ground[y*m.Width+x], ms.World.RouteCost(int32(x), int32(y))
			if now != planes.Costs[5] {
				t.Errorf("%s: opened cell %04x costs %d, want %d", name, c.Cell, now, planes.Costs[5])
			}
			if was == now {
				continue
			}
			cells++
			_, kind, _ := mapload.BuildingName(f.Table, uint32(s.Kind))
			if at := fmt.Sprintf("(%d,%d) from %d", s.Col, s.Row, was); !slices.Contains(kinds[kind], at) {
				kinds[kind] = append(kinds[kind], at)
			}
		}
		maps++
		total += cells
		t.Logf("%s: %d cells change cost: %v", name, cells, kinds)
	}
	if maps == 0 || total == 0 {
		t.Fatalf("%d maps, %d opened cells", maps, total)
	}
	t.Logf("%d maps, %d cells", maps, total)
}
