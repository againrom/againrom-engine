package game

import (
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// loadSecondRecordsOnly LOADs content's first save by its records alone, and
// returns the front and its next save.
func loadSecondRecordsOnly(t *testing.T, content secondMissionContent) (*FrontEnd, func() []byte) {
	t.Helper()
	_, _, raw := startSecondMissionFixture(t, content)
	raw = editSecondRecordsOnly(t, raw, func(*sav.DocumentData) {})
	f, app := loadSecondMissionFixture(t, content, raw)
	if _, ok := f.live.world.SavedCellPlanes(); !ok {
		t.Fatal("the records LOAD holds no cell planes")
	}
	return f, func() []byte { t.Helper(); return secondPageSave(t, f, app) }
}

// strayFootprintCells are the cells with a unit's blocking bit that no unit
// stands on, holds or claims.
func strayFootprintCells(w *sim.World) (out []uint16) {
	p, _ := w.SavedCellPlanes()
	cover := map[uint16]bool{}
	for _, e := range w.Entities() {
		if e.OffMap {
			continue
		}
		side := int32(max(uint8(1), e.TokenSize))
		squares := []sim.CellPoint{{X: e.X, Y: e.Y}}
		if at, ok := w.EntityFootprintTarget(e.ID); ok {
			squares = append(squares, at)
		}
		for _, s := range squares {
			for y := s.Y; y < s.Y+side; y++ {
				for x := s.X; x < s.X+side; x++ {
					cover[uint16(x)|uint16(y)<<8] = true
				}
			}
		}
	}
	for k, d := range p.Dynamic {
		if d&0xc0 != 0 && !cover[uint16(k)] {
			out = append(out, uint16(k))
		}
	}
	return out
}

func secondHeroes(t *testing.T, w *sim.World) (heroes []sim.EntityID) {
	t.Helper()
	for _, e := range w.Entities() {
		if e.Owner == sim.SelfSlot {
			heroes = append(heroes, e.ID)
		}
	}
	if len(heroes) < 2 {
		t.Fatalf("the fixture holds party units %v, want two", heroes)
	}
	return heroes
}

func stepSecond(w *sim.World, n int, cmds ...sim.Command) {
	for i := range n {
		if i > 0 {
			cmds = nil
		}
		sim.Step(w, cmds)
	}
}

func TestSecondMissionSaveRedirectedStepsLeaveNoFootprint(t *testing.T) {
	f, _ := loadSecondRecordsOnly(t, secondMissionEventContent())
	w := f.live.world
	heroes := secondHeroes(t, w)
	for i, at := range []sim.CellPoint{{X: 30, Y: 34}, {X: 33, Y: 37}} {
		if err := w.HeadlessPlace(heroes[i], at.X, at.Y); err != nil {
			t.Fatal(err)
		}
	}
	var turned []sim.CellPoint
	for round := range 12 {
		e, _ := w.Entity(heroes[0])
		d := [][2]int32{{-4, 0}, {4, 0}, {0, 4}, {0, -4}, {-4, -4}, {4, 4}}
		to, back := d[round%6], d[(round+3)%6]
		stepSecond(w, 1+round%5, sim.MoveTo(heroes[0], sim.CellPoint{X: 30 + to[0], Y: 34 + to[1]}))
		if at, ok := w.EntityFootprintTarget(heroes[0]); ok && (at.X != e.X || at.Y != e.Y) {
			turned = append(turned, at)
		}
		sim.Step(w, []sim.Command{sim.MoveTo(heroes[0], sim.CellPoint{X: 30 + back[0], Y: 34 + back[1]})})
		for tick := range 200 {
			if stray := strayFootprintCells(w); len(stray) > 0 {
				t.Fatalf("round %d tick %d: blocking bits at %#04x, where no unit stands or steps", round, tick, stray)
			}
			sim.Step(w, nil)
		}
	}
	if len(turned) == 0 {
		t.Fatal("no round turned the hero toward a cell")
	}
	stepSecond(w, 300, sim.MoveTo(heroes[0], sim.CellPoint{X: 24, Y: 40}))
	to := turned[0]
	stepSecond(w, 600, sim.MoveTo(heroes[1], to))
	if e, _ := w.Entity(heroes[1]); e.X != to.X || e.Y != to.Y {
		t.Fatalf("the second unit ended at (%d,%d), want the once claimed cell %v", e.X, e.Y, to)
	}
}

func TestSecondMissionSaveMidStepRecordsClearTheAbandonedCell(t *testing.T) {
	content := secondMissionEventContent()
	f, save := loadSecondRecordsOnly(t, content)
	w := f.live.world
	hero := secondHeroes(t, w)[0]
	if err := w.HeadlessPlace(hero, 30, 34); err != nil {
		t.Fatal(err)
	}
	// The loaded hero finishes the step his records hold, so its other cell is
	// his until then (R2-ENGINE-3080).
	held := 0
	for _, ticks := range []int{3, 8, 14, 20} {
		stepSecond(w, ticks, sim.MoveTo(hero, sim.CellPoint{X: 36, Y: 34}))
		loaded, _ := loadSecondMissionFixture(t, content, withoutEngineDocument(t, save()))
		lw := loaded.live.world
		if _, stepping := lw.EntityFootprintTarget(secondHeroes(t, lw)[0]); stepping || len(strayFootprintCells(lw)) > 0 {
			held++
		}
		sim.Step(lw, nil)
		if stray := strayFootprintCells(lw); len(stray) > 0 {
			t.Fatalf("%d ticks into a step: the loaded World keeps blocking bits at %#04x", ticks, stray)
		}
	}
	if held == 0 {
		t.Fatal("no file held a step's other cell")
	}
}

func TestSecondMissionSaveWalkedCellsGetTheirBaselineBack(t *testing.T) {
	content := secondBuildingCellMission()
	f, save := loadSecondRecordsOnly(t, content)
	w := f.live.world
	hero := secondHeroes(t, w)[0]
	from, _ := w.Entity(hero)
	before, _ := openSecondCellsByKey(t, save())
	stepSecond(w, 300, sim.MoveTo(hero, sim.CellPoint{X: from.X + 6, Y: from.Y}))
	raw := save()
	cells, _ := openSecondCellsByKey(t, raw)
	blocks := openSecondBlocks(t, raw)
	if len(cells) != len(before) {
		t.Fatalf("the file holds %d cell entries after a walk, %d before", len(cells), len(before))
	}
	for x := from.X; x < from.X+6; x++ {
		key := uint16(x) | uint16(from.Y)<<8
		if c, ok := cells[key]; ok {
			t.Errorf("left cell %#04x keeps an entry %+v", key, c)
		}
		if b := blocks[key]; b.Static != 0 || b.Dyn != 0x20 {
			t.Errorf("left cell %#04x has key-list bytes %#02x and %#02x, want P1 0 and P2 0x20", key, b.Static, b.Dyn)
		}
	}
	key := uint16(from.X+6) | uint16(from.Y)<<8
	c, b := cells[key], blocks[key]
	if c.BaselineStatic != 0 || c.Ground == 0 || c.Ground != c.FootGround || b.Static != 0x20 || b.Dyn != 0x60 {
		t.Fatalf("entered cell %#04x: entry %+v, key-list bytes %#02x and %#02x, want baseline P1 0, the unit in both slots, 0x20 and 0x60", key, c, b.Static, b.Dyn)
	}
	back, _ := loadSecondMissionFixture(t, content, withoutEngineDocument(t, raw))
	stepSecond(back.live.world, 300, sim.MoveTo(hero, sim.CellPoint{X: from.X, Y: from.Y}))
	if e, _ := back.live.world.Entity(hero); e.X != from.X || e.Y != from.Y {
		t.Fatalf("after the second LOAD the hero walked to (%d,%d), want (%d,%d)", e.X, e.Y, from.X, from.Y)
	}
	if p, _ := back.live.world.SavedCellPlanes(); p.Static[key] != 0 {
		t.Fatalf("the cell left after the second LOAD has P1 %#02x, want 0", p.Static[key])
	}
}

// A unit that crosses the open footprint cells of a building leaves the
// building's entries as they were.
func TestSecondMissionSaveBuildingCellsSurviveAUnitCrossing(t *testing.T) {
	f, save := loadSecondRecordsOnly(t, secondBuildingCellMission())
	w := f.live.world
	hero := secondHeroes(t, w)[0]
	if err := w.HeadlessPlace(hero, 32, 29); err != nil {
		t.Fatal(err)
	}
	keys, entries := secondKeyList(t, save())
	crossed := false
	for _, to := range []sim.CellPoint{{X: 32, Y: 30}, {X: 32, Y: 29}, {X: 36, Y: 29}} {
		stepSecond(w, 200, sim.MoveTo(hero, to))
		e, _ := w.Entity(hero)
		crossed = crossed || e.X == 32 && e.Y == 30
	}
	if !crossed {
		t.Fatal("the hero never stood on the building's open cell")
	}
	gotKeys, gotEntries := secondKeyList(t, save())
	for at := range 6 {
		cell := uint16(30+at/3)<<8 | uint16(30+at%3)
		if gotKeys[cell] != keys[cell] || gotEntries[cell] != entries[cell] || entries[cell][0] == 0 {
			t.Errorf("building cell %#04x: key list %+v and entry %#x, before the crossing %+v and %#x", cell, gotKeys[cell], gotEntries[cell], keys[cell], entries[cell])
		}
	}
	if stray := strayFootprintCells(w); len(stray) > 0 {
		t.Fatalf("blocking bits at %#04x, where no unit stands", stray)
	}
}

func TestSecondMissionSaveScriptEventAfterLoadGetsItsPlaneRow(t *testing.T) {
	f, save := loadSecondRecordsOnly(t, secondMissionEventContent())
	w := f.live.world
	_, cells, _, _ := w.SavedActorMotions()
	if rows := w.SavedCellRecords(); len(cells) != len(rows) {
		t.Fatalf("the LOAD keeps %d cell entries of the file's %d", len(cells), len(rows))
	}
	prog, err := sim.NewROM2Script(nil, []sim.ScriptInstant{
		{Op: sim.ScriptInstantCellTail, Args: [10]int32{1, 5, 0x35, 0x35}},
	}, []sim.ScriptTrigger{{Once: true, Instants: [4]int32{0, sim.ScriptNone, sim.ScriptNone, sim.ScriptNone}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.RestoreScriptProgram(prog); err != nil {
		t.Fatal(err)
	}
	stepSecond(w, 16)
	raw := save()
	entries, _ := openSecondCellsByKey(t, raw)
	c, ok := entries[0x3535]
	b, listed := openSecondBlocks(t, raw)[0x3535]
	if !ok || c.Trigger[0] != 1 || c.BaselineStatic != 0 || !listed || b.Static != 0x20 || b.Dyn != 0x20 {
		t.Fatalf("script event entry %+v (%v), key-list row %+v (%v), want the event over baseline P1 0 and a 0x20, 0x20 row", c, ok, b, listed)
	}
}
