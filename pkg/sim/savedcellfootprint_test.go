package sim

import (
	"math/rand"
	"testing"
)

// footprintWorld is a second-game World as a records LOAD leaves it: cell
// planes, and an entry with a footprint under every actor.
func footprintWorld(t *testing.T, ents ...Entity) *World {
	t.Helper()
	w := trapWorld(t, ents...)
	p := w.CellPlanes(CellPlaneStart{})
	p.Costs[0] = 255
	for k := range p.CostKnown {
		p.CostKnown[k], p.Cost[k] = 1, 8
	}
	var rows []SavedCellRecord
	var cells []SavedActorCell
	for _, e := range w.entities {
		eachFootprintCell(e.TokenSize, e.X, e.Y, edgeKeepAll, func(x, y int32) bool {
			key, _ := savedPlaneKey(x, y)
			p.Static[key] |= 0x20
			p.Dynamic[key] = p.Static[key] | 0x40<<e.Domain.layer()
			row := SavedCellRecord{Cell: key, HasFootprints: true}
			slot := SavedCellActorSlot{Entity: e.ID, Bound: true}
			if e.Domain.layer() == 1 {
				row.Air, row.FootAir = slot, slot
			} else {
				row.Ground, row.FootGround = slot, slot
			}
			cell := SavedActorCell{Cell: key, Ground: SavedActorSlot(row.Ground), Air: SavedActorSlot(row.Air)}
			cell.Payload[0] = 8
			rows, cells = append(rows, row), append(cells, cell)
			return true
		})
	}
	if err := w.ImportOriginalActorMotions(nil, cells, nil); err != nil {
		t.Fatal(err)
	}
	if err := w.ImportOriginalCellRecords(rows); err != nil {
		t.Fatal(err)
	}
	if err := w.ImportOriginalCellPlanes(p); err != nil {
		t.Fatal(err)
	}
	return w
}

func footprintUnit(id EntityID, x, y int32, size uint8, d Domain) Entity {
	return Entity{ID: id, Owner: SelfSlot, Group: uint32(id), HP: 50, MaxHP: 50, X: x, Y: y, Domain: d, TokenSize: size, Speed: 20, RotationSpeed: 8}
}

// checkFootprints asks that the blocking bits and the footprint slots stand on
// the cells the actors hold or claim, and nowhere else.
func checkFootprints(t *testing.T, w *World, at string) {
	t.Helper()
	want := map[uint16]byte{}
	for i := range w.entities {
		e := &w.entities[i]
		squares, n := w.footprintSquares(i)
		for _, s := range squares[:n] {
			eachFootprintCell(e.TokenSize, s.x, s.y, edgeKeepAll, func(x, y int32) bool {
				if key, ok := savedPlaneKey(x, y); ok {
					want[key] |= 0x40 << e.Domain.layer()
				}
				return true
			})
		}
	}
	slots := map[uint16]byte{}
	for i := range w.savedCellRecords {
		r := &w.savedCellRecords[i]
		for layer := range 2 {
			if s := w.footprintLayerSlot(r, layer); r.HasFootprints && (s.Bound || s.Key != 0) {
				slots[r.Cell] |= 0x40 << layer
			}
		}
	}
	for key := range want {
		slots[key] |= 0
	}
	for k := range w.savedCellPlanes.Dynamic {
		d := w.savedCellPlanes.Dynamic[k]
		if key := uint16(k); d&0xc0 != 0 && d&0xc0 != want[key] {
			t.Fatalf("%s: cell %#04x has blocking bits %#02x, want %#02x", at, key, d&0xc0, want[key])
		}
	}
	for key, got := range slots {
		if d := w.savedCellPlanes.Dynamic[key] & 0xc0; d != want[key] {
			t.Fatalf("%s: cell %#04x has blocking bits %#02x, want %#02x", at, key, d, want[key])
		}
		if got != want[key] {
			t.Fatalf("%s: cell %#04x has footprints of layers %#02x, want %#02x", at, key, got, want[key])
		}
	}
}

func TestSavedFootprintsFollowWalkingWideAndFlyingUnits(t *testing.T) {
	for _, every := range []int{400, 7} {
		w := footprintWorld(t, footprintUnit(1, 10, 10, 1, DomainGround), footprintUnit(2, 14, 10, 1, DomainGround),
			footprintUnit(3, 18, 18, 2, DomainGround), footprintUnit(4, 24, 18, 1, DomainAir), footprintUnit(5, 12, 20, 2, DomainAir))
		checkFootprints(t, w, "after the records LOAD")
		r := rand.New(rand.NewSource(4))
		moved := map[EntityID]bool{}
		for i := range 1200 {
			var c []Command
			if i%every == 0 {
				for id := EntityID(1); id <= 5; id++ {
					c = append(c, MoveTo(id, CellPoint{X: int32(8 + r.Intn(16)), Y: int32(8 + r.Intn(16))}))
				}
			}
			before := w.Entities()
			Step(w, c)
			for k, e := range w.entities {
				moved[e.ID] = moved[e.ID] || e.X != before[k].X || e.Y != before[k].Y
			}
			checkFootprints(t, w, "in play")
			if i%60 == 0 {
				data, err := w.MarshalBinary()
				if err != nil {
					t.Fatal(err)
				}
				var back World
				if err := back.UnmarshalBinary(data); err != nil {
					t.Fatal(err)
				}
				if back.Hash() != w.Hash() {
					t.Fatalf("tick %d: the World read back has another hash", i)
				}
			}
		}
		if len(moved) != 5 || !moved[1] || !moved[2] || !moved[3] || !moved[4] || !moved[5] {
			t.Fatalf("orders every %d ticks moved %v, want all five units", every, moved)
		}
	}
}

func TestSavedFootprintsFollowEveryPositionWriter(t *testing.T) {
	w := footprintWorld(t, footprintUnit(1, 10, 10, 1, DomainGround), footprintUnit(2, 14, 10, 1, DomainGround), footprintUnit(3, 30, 10, 2, DomainGround))
	rule := SpellRule{ID: 26, MaxRange: 16}
	if !spellArmOf(rule.arm()).teleport {
		t.Fatal("the rule is no Teleport")
	}
	for _, m := range []struct {
		name string
		move func()
		x, y int32
	}{
		{"Teleport scroll", func() { w.releaseScroll(0, ScrollCast{Caster: 1, AtCell: true, X: 20, Y: 20}, rule, 10, nil) }, 20, 20},
		{"cell event", func() { w.relocateActor(0, 30, 30, nil) }, 30, 30},
		{"placement", func() {
			if !w.takeOffMap(0) || !w.placeAt(0, 12, 30) {
				t.Fatal("the unit was not placed")
			}
		}, 12, 30},
	} {
		oldX, oldY := w.entities[0].X, w.entities[0].Y
		m.move()
		e := w.entities[0]
		if e.X != m.x || e.Y != m.y {
			t.Fatalf("%s: unit at (%d,%d), want (%d,%d)", m.name, e.X, e.Y, m.x, m.y)
		}
		checkFootprints(t, w, m.name)
		oldKey, _ := savedPlaneKey(oldX, oldY)
		newKey, _ := savedPlaneKey(m.x, m.y)
		if c := w.motionCell(oldKey); c != nil {
			t.Errorf("%s: the left cell keeps an entry %+v", m.name, c)
		}
		if w.savedCellPlanes.Static[oldKey] != 0 {
			t.Errorf("%s: the left cell has P1 %#02x, want its baseline 0", m.name, w.savedCellPlanes.Static[oldKey])
		}
		if c := w.motionCell(newKey); c == nil || !c.Ground.Bound || c.Ground.Entity != 1 || c.Payload[1] != 0 {
			t.Errorf("%s: the entered cell's entry is %+v, want the unit with baseline P1 0", m.name, c)
		}
		s := tickRouteScratch(w)
		if !w.cellsOpen(s, 1, oldX, oldY, 1, true) {
			t.Errorf("%s: the left cell is closed to another unit", m.name)
		}
		releaseRouteScratch(s)
	}
	Step(w, []Command{MoveTo(1, CellPoint{X: 16, Y: 30})})
	scriptTicks(w, 300, nil)
	if e := w.entities[0]; e.X != 16 || e.Y != 30 {
		t.Fatalf("the placed unit walked to (%d,%d), want (16,30)", e.X, e.Y)
	}
	w.headlessKillIndex(2)
	for range 5000 {
		Step(w, nil)
		checkFootprints(t, w, "after a wide unit's death")
	}
}

func TestSavedEventWriteCreatesItsCellEntry(t *testing.T) {
	w := footprintWorld(t, footprintUnit(1, 10, 10, 1, DomainGround))
	w.setCellTail(trapNode())
	key := tailKey(trapNode().Args[2], trapNode().Args[3])
	p := w.savedCellPlanes
	c := w.motionCell(key)
	if c == nil || c.Payload[1]&0x20 != 0 || p.Static[key]&0x20 == 0 || p.Dynamic[key]&0x20 == 0 {
		t.Fatalf("event cell %#04x: entry %+v, planes %#02x and %#02x, want an entry of baseline without 0x20 and both planes with it", key, c, p.Static[key], p.Dynamic[key])
	}
	if w.deleteEmptySavedCell(key) {
		t.Fatal("an entry with a live event was deleted")
	}
	before := len(w.cellRecords)
	if err := w.ImportOriginalCellTails([]CellTail{{X: 40, Y: 40, Bytes: [cellTailLen]byte{1, 1}}}); err != nil {
		t.Fatal(err)
	}
	if len(w.cellRecords) != before {
		t.Fatal("a loaded event made a cell entry of its own")
	}
}

func TestCellFootprintsOneTableHoldsOccupiedFootprintOnlyAndLoadedCells(t *testing.T) {
	w := trapWorld(t, Entity{ID: 1, X: 5, Y: 5}, Entity{ID: 2, X: 9, Y: 9, TokenSize: 2})
	w.SetSavedCellRecords([]SavedCellRecord{
		{Cell: cellKey(7, 7), HasFootprints: true, FootGround: SavedCellActorSlot{Key: 77}, FootAir: SavedCellActorSlot{Key: 78}},
		{Cell: cellKey(9, 9), HasFootprints: true, FootGround: SavedCellActorSlot{Key: 5, Entity: 2, Bound: true}},
		{Cell: cellKey(3, 3), FootGround: SavedCellActorSlot{Key: 99}},
	})
	got := w.CellFootprints(map[EntityID]uint32{1: 0xA1, 2: 0xA2})
	want := map[uint16][2]uint32{
		cellKey(5, 5):   {0xA1, 0},
		cellKey(9, 9):   {0xA2, 0},
		cellKey(10, 9):  {0xA2, 0},
		cellKey(9, 10):  {0xA2, 0},
		cellKey(10, 10): {0xA2, 0},
		cellKey(7, 7):   {77, 78},
	}
	if len(got) != len(want) {
		t.Fatal("table", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatal("cell", k, got[k], v)
		}
	}
	if got := w.CellFootprints(map[EntityID]uint32{})[cellKey(9, 9)]; got != [2]uint32{5, 0} {
		t.Fatal("bound slot without a live key keeps its own", got)
	}
}
