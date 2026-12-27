package game

import (
	"testing"
	"time"

	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func TestMissingClientRecordsStayInWorldOnly(t *testing.T) {
	units := &terrain.UnitSet{Classes: map[int32]*terrain.UnitClass{64: nil, 301: {}}}
	buildings := &terrain.StructureSet{}
	buildings.Classes[65] = &terrain.StructureClass{ID: 65}
	grid := terrain.Grid{Width: 32, Height: 32, Tiles: make([]uint16, 32*32),
		Structures: []terrain.StructureRecord{{ID: 1, Key: 64, X: 11 << 8, Y: 12 << 8}, {ID: 2, Key: 65, X: 13 << 8, Y: 12 << 8}}}
	var peer uint64
	for _, trace := range []bool{false, true} {
		w, err := sim.NewStructuredWorld(1, sim.Bounds{Width: 32, Height: 32}, sim.ModeCanonical, sim.Terrain{},
			[]sim.Entity{
				{ID: 1, Owner: sim.SelfSlot, X: 11, Y: 10, Class: 64, TypeID: 64, HP: 7, MaxHP: 10},
				{ID: 2, Owner: sim.SelfSlot, X: 12, Y: 10, Class: 64, TypeID: 64, HP: 8, MaxHP: 10},
				{ID: 3, Owner: sim.SelfSlot, X: 13, Y: 10, Class: 1, TypeID: 32, Humanoid: true, HP: 9, MaxHP: 10},
				{ID: 4, Owner: sim.SelfSlot, X: 14, Y: 10, Class: 301, TypeID: 301, HP: 10, MaxHP: 10},
			}, nil, sim.Relations{}, nil, nil, nil, sim.GhostTemplate{},
			[]sim.Structure{{ID: 1, Kind: 64, Col: 11, Row: 12}, {ID: 2, Kind: 65, Col: 13, Row: 12}})
		if err != nil {
			t.Fatal(err)
		}
		before := w.Hash()
		v, err := ui.NewViewerWithStatics("records", grid, &terrain.Tileset{}, nil, false, false, false, buildings, true)
		if err != nil {
			t.Fatal(err)
		}
		mw := newMapWorld(w, nil, units, v)
		app := ui.NewApp("records", nil, nil, nil)
		if err := app.OpenMission(openPrepared(preparedMap{viewer: v}, func() {})); err != nil {
			t.Fatal(err)
		}
		app.Layout(1024, 768)
		v.Camera().X, v.Camera().Y = 0, 0
		mw.setTraceFlags(traceFlags{trace, false})
		if placements := mw.projectEntities(drawForEditor); len(placements) != 4 || placements[0].ID != 1 || placements[1].ID != 2 {
			t.Fatalf("editor lost authored units without records: %v", placements)
		}
		mw.push()
		mw.push()
		if rows := mw.structureDraws(); len(rows) != 1 || rows[0].ID != 2 {
			t.Fatalf("building records gave %v", rows)
		}
		if _, _, err := v.InspectionPoint(ui.InspectionSubject{Kind: ui.InspectionStructure, ID: 1}); err == nil {
			t.Error("hover found the missing building")
		}
		selection := ui.SaveApplicationState{Structures: []uint32{1, 2}}
		mw.projectSavedSelection(&selection)
		if len(selection.Structures) != 1 || selection.Structures[0] != 2 {
			t.Errorf("saved building selection gave %v", selection.Structures)
		}
		if local, other, err := app.HeadlessMinimapMarkAt(11, 12); err != nil || local || other {
			t.Errorf("missing building minimap mark %t/%t %v", local, other, err)
		}
		for _, e := range w.Entities() {
			id, want := uint32(e.ID), e.ID >= 3
			_, shown := v.EntityOf(id)
			_, _, hover := v.InspectionPoint(ui.InspectionSubject{Kind: ui.InspectionUnit, ID: id})
			local, other, err := app.HeadlessMinimapMarkAt(int(e.X), int(e.Y))
			selected := v.SelectUnit(id)
			if shown != want || (hover == nil) != want || selected != want || err != nil || local != want || other {
				t.Errorf("unit %d want %t, shown %t, hover %v, selected %t, minimap %t/%t %v", id, want, shown, hover, selected, local, other, err)
			}
		}
		var want []string
		if trace {
			want = []string{"Invalid unit type 64.", "Invalid building type 64."}
		}
		lines := v.MessageLines()
		if len(lines) != len(want) {
			t.Fatalf("trace %t gave %v, want %v", trace, lines, want)
		}
		for i, line := range lines {
			if line.Text != want[i] || line.Ink != ui.MessageGrey || line.Life != 5*time.Second {
				t.Errorf("trace line %d = %+v", i, line)
			}
		}
		if len(w.Entities()) != 4 || len(w.Structures()) != 2 || w.Hash() != before || trace && w.Hash() != peer {
			t.Fatal("presentation changed the world or its hash")
		}
		peer = w.Hash()
	}

	source := currentManifestFront(t, false)
	saved, ok := source.live.world.Entity(3)
	if !ok || saved.TypeID != 3 || saved.SourceBinding.RuntimeID != 502 || !source.live.view.SelectUnit(uint32(saved.ID)) {
		t.Fatal("cannot select the unit before removing its record")
	}
	raw := currentRuntimeSave(t, source)
	for cycle := range 2 {
		f := actorRegistryFront(t)
		delete(f.Units.Classes, 3)
		open, town, err := f.RestoreOriginal(raw)
		if err != nil || town {
			t.Fatal(town, err)
		}
		if err := f.App("missing record").OpenMission(open); err != nil {
			t.Fatal(err)
		}
		e, ok := f.live.world.Entity(saved.ID)
		if !ok {
			t.Fatal("LOAD lost the hidden unit")
		}
		if _, shown := f.live.view.EntityOf(uint32(e.ID)); shown || len(f.live.view.SelectedUnits()) != 0 {
			t.Fatal("LOAD exposed type 3 without its record")
		}
		if e.ID != saved.ID || e.Class != saved.Class || e.TypeID != saved.TypeID || e.HP != saved.HP ||
			e.X != saved.X || e.Y != saved.Y || e.SourceBinding.RuntimeID != saved.SourceBinding.RuntimeID {
			t.Fatalf("SAV changed the hidden unit from %+v to %+v", saved, e)
		}
		if cycle == 0 {
			raw = currentRuntimeSave(t, f)
		}
	}
}
