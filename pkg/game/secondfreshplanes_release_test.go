package game

import (
	"os"
	"path/filepath"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/sim"
)

// TestReleaseSecondGameFreshMissionHoldsTheCellPlanes starts the second
// game's loose root maps fresh. Each World holds the cell planes from mission
// start under the installed map.reg table, built as a LOAD builds them, and a
// kind-2 mover (mask 0x44) meets every scenery cell outside a building and
// every closed cell of the building roster closed in both planes
// (R2-ENGINE-4390, R2-ENGINE-4393).
func TestReleaseSecondGameFreshMissionHoldsTheCellPlanes(t *testing.T) {
	f := releaseFront(t)
	if f.Archives.Game() != base.GameROM2 {
		t.Skip("second-game install only")
	}
	kind2 := sim.SecondGameMoveKindMasks()[1]
	root := os.Getenv("AGAINROM_ASSETS")
	opened := 0
	for _, name := range []string{"Beach.alm", "Fury.alm", "CROSS2.ALM"} {
		raw, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			continue
		}
		m, err := tableFiles(f.Table).openMap(raw)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		table := *f.Table
		table.StartSlots = true
		ms, err := startMissionFromWith(m, name, 0, &table, openDifficulty, nil, nil)
		if err == nil {
			err = constructCurrentBuildings(ms, f.Archives.Containers, f.Table.ModTerrain())
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		opened++
		p, ok := ms.World.SavedCellPlanes()
		if !ok {
			t.Fatalf("%s starts without cell planes", name)
		}
		if p.Costs != *f.Table.TerrainCosts {
			t.Fatalf("%s cost table %v, installed %v", name, p.Costs, *f.Table.TerrainCosts)
		}
		closed := func(key uint16) bool { return p.Static[key]&kind2 != 0 && p.Dynamic[key]&kind2 != 0 }
		roster := map[sim.StructureID]sim.Structure{}
		for _, s := range ms.World.Structures() {
			roster[s.ID] = s
		}
		held := map[uint16]bool{}
		buildings := 0
		for _, c := range ms.World.StructureOccupancy() {
			held[c.Cell] = true
			s := roster[c.ID]
			bit := uint32((int32(c.Cell>>8)-s.Row)*int32(s.Width)+int32(c.Cell&255)-s.Col) & 31
			if s.Blocking&(1<<bit) == 0 {
				continue
			}
			buildings++
			if !closed(c.Cell) {
				t.Errorf("%s: closed building cell %04x open to kind 2", name, c.Cell)
			}
		}
		scenery := 0
		for i, v := range m.Overlay {
			key := uint16(i/m.Width)<<8 | uint16(i%m.Width)
			if v == 0 || held[key] {
				continue
			}
			scenery++
			if !closed(key) {
				t.Errorf("%s: scenery cell %04x open to kind 2", name, key)
			}
		}
		if scenery == 0 || buildings == 0 {
			t.Errorf("%s: %d scenery and %d building cells checked", name, scenery, buildings)
		}
	}
	if opened == 0 {
		t.Skip("no loose second-game root map")
	}
}
