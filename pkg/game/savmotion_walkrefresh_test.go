package game

import (
	"encoding/binary"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

func TestSaveMotionProjectsLiveWalkRefreshCountersIntoU154(t *testing.T) {
	const actorID sim.EntityID = 41
	actor := sim.Entity{
		ID: actorID, Owner: 2, X: 4, Y: 5, HP: 30, MaxHP: 30,
		Speed: 1000, Facing: 64, DesiredFacing: 64, RotationSpeed: 19,
		ActorLoad: sim.ActorLoad{Present: true, Source: sim.SourceActor{Class: 1, MoverSpeed: 19}},
	}
	world, err := sim.NewWorld(1, sim.Bounds{Width: 16, Height: 16}, sim.ModeCanonical, nil, []sim.Entity{actor})
	if err != nil {
		t.Fatal(err)
	}
	world.ConstructMissionMovers(nil)
	sim.Step(world, []sim.Command{sim.MoveTo(actorID, sim.CellPoint{X: 12, Y: 5})})
	for range 30 {
		sim.Step(world, nil)
		e, _ := world.Entity(actorID)
		if e.Walk.Searches >= 2 && e.Transit == 0 {
			break
		}
	}
	e, _ := world.Entity(actorID)
	if !e.HasTarget || e.Walk.Searches == 0 {
		t.Fatalf("fixture did not produce an active walk: %+v", e)
	}
	actions := world.Actions()
	actions.Actors[0].Walk = &sim.WalkRefresh{Age: 11, Searches: 4, Listed: true, NextX: e.X + 1, NextY: e.Y}
	if err := world.RestoreActions(actions, nil); err != nil {
		t.Fatal(err)
	}
	e, _ = world.Entity(actorID)

	state := walkSaveState(actorID)
	if err := projectMotion(state, world); err != nil {
		t.Fatal(err)
	}
	written, err := savedMotionRaw(&state.Document.Objects[0], "U154", 180)
	if err != nil {
		t.Fatal(err)
	}
	if written[0x09] != 4 || written[0x78] != 11 {
		t.Fatalf("saved U154 (+09/+78) = (%#x, %#x), want (0x04, 0x0b)", written[0x09], written[0x78])
	}

	bare, err := sim.NewWorld(1, sim.Bounds{Width: 16, Height: 16}, sim.ModeCanonical, nil, []sim.Entity{actor})
	if err != nil {
		t.Fatal(err)
	}
	written[0x09], written[0x78] = 5, 32
	motion, err := readSavedActorMotion(&state.Document.Objects[0], actorID)
	if err != nil {
		t.Fatal(err)
	}
	if err := bare.ImportOriginalActorMotions([]sim.SavedActorMotion{motion}, nil, nil); err != nil {
		t.Fatal(err)
	}
	loaded, _ := bare.Entity(actorID)
	if loaded.Walk.Age != 32 || loaded.Walk.Searches != 5 {
		t.Fatalf("bare import walk refresh = %+v, want age 32 searches 5", loaded.Walk)
	}
}

func walkSaveState(id sim.EntityID) *SnapshotSAVDocument {
	return &SnapshotSAVDocument{
		Document: &sav.DocumentData{
			World: &sav.DocumentWorldData{TerrainIdentity: 0x1234},
			Objects: []sav.DocumentRecordData{{
				Class:  "Unit",
				Values: []sav.DocumentValueData{{Name: "Identity", Value: 0x4100}},
				Counts: []sav.DocumentCountData{{Name: "U15C"}, {Name: "U178"}},
				Raw: []sav.DocumentRawData{
					{Name: "Block12", Bytes: make([]byte, 12)},
					{Name: "U154", Bytes: make([]byte, 180)},
					{Name: "U158", Bytes: make([]byte, 148)},
					{Name: "U15C"}, {Name: "U178"},
					{Name: "U54", Bytes: make([]byte, 4)},
					{Name: "U58", Bytes: make([]byte, 4)},
				},
			}},
		},
		Actors: []SnapshotSAVActor{{EntityID: id, ObjectIndex: 1}},
	}
}

func TestLoadedWaitingWalkerIsSavedWithItsLiveCounts(t *testing.T) {
	w, err := sim.NewWorld(1, sim.Bounds{Width: 32, Height: 32}, sim.ModeCanonical, nil, []sim.Entity{
		{ID: 1, Owner: sim.SelfSlot, X: 10, Y: 10, HP: 100, MaxHP: 100, Speed: 1000, Facing: 64, DesiredFacing: 64, RotationSpeed: 100, TokenSize: 1},
		{ID: 2, Owner: sim.SelfSlot, X: 11, Y: 10, HP: 100, MaxHP: 100, Speed: 10, Facing: 64, DesiredFacing: 64, TokenSize: 1, HasTarget: true, TargetX: 20, TargetY: 10, Transit: 200, TransitTotal: 220},
	})
	if err != nil {
		t.Fatal(err)
	}
	m := sim.SavedActorMotion{Entity: 1, Position: sim.SavedActorPosition{Cell: 0x0a0a, PackedCell: 0x0a0a, FineX: 128, FineY: 128, TerrainKey: 1},
		StaticRoute: []uint16{0x0a0b, 0x0a0c, 0x0a0d}}
	m.Mover[0], m.Mover[1], m.Mover[10], m.Mover[9], m.Mover[0x78] = 64, 64, 100, 2, 3
	cells := []sim.SavedActorCell{{Cell: 0x0a0a, Ground: sim.SavedActorSlot{Key: 1, Entity: 1, Bound: true}}}
	binary.LittleEndian.PutUint32(cells[0].Payload[4:], 1)
	if err := w.ImportOriginalActorMotions([]sim.SavedActorMotion{m}, cells, nil); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		sim.Step(w, nil)
	}
	state := walkSaveState(1)
	if err := projectMotion(state, w); err != nil {
		t.Fatal(err)
	}
	written, err := savedMotionRaw(&state.Document.Objects[0], "U154", 180)
	if err != nil {
		t.Fatal(err)
	}
	if e, _ := w.Entity(1); e.Walk.Age != 13 || written[0x09] != 2 || written[0x78] != 13 {
		t.Fatalf("live %+v, written U154 (+09/+78) = (%d, %d), want (2, 13)", e.Walk, written[0x09], written[0x78])
	}
}
