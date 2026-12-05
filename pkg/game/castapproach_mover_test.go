package game

import (
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// castMoverFront is castEntryFront whose actors also carry the motion an
// original LOAD imports, so each keeps a stored mover while the caster
// approaches a cast out of reach.
func castMoverFront(t *testing.T, cell bool) *FrontEnd {
	t.Helper()
	f := castOrderFront(t)
	actors := f.live.world.Entities()
	actors[1].X = 25
	actors[0].Humanoid, actors[0].TypeID, actors[0].Class = true, 50, 50
	f.Table.Humans.(dbCollection)[5].params[16] = 50
	for i := range actors {
		class := sim.GeneratedUnitBinding
		if actors[i].Humanoid {
			class = sim.GeneratedHumanBinding
		}
		actors[i].SourceBinding = sim.SourceBinding{Class: class, Identity: 7001 + uint32(i), RuntimeID: 8001 + uint32(i), TokenRow: 1, TypeID: uint16(actors[i].TypeID), ClassFlags: 4}
		source := currentActorSource(actors[i], sim.SourceActor{})
		source.HasSpellbook, source.HasOwner, source.Sight, source.MoverSpeed = true, true, uint16(actors[i].ScanRange)<<8, uint8(actors[i].Speed)
		source.Reach, source.AttackCharge, source.AttackRelax = uint8(actors[i].Reach), uint8(actors[i].AttackCharge), uint8(actors[i].AttackRelax)
		actors[i].ActorLoad = sim.ActorLoad{Present: true, Source: source}
	}
	w, err := sim.NewStockedSpelledWorld(1, f.live.world.Bounds(), sim.ModeCanonical, sim.Terrain{}, actors, nil, sim.Relations{}, nil, nil, mapload.SpellRules(f.Table))
	if err != nil {
		t.Fatal(err)
	}
	f.live.world, f.live.mission.state.World = w, w
	mapload.BindSourceDerive(w)
	manifest := &SnapshotActorManifest{Version: actorManifestVersion}
	for _, e := range actors {
		manifest.Actors = append(manifest.Actors, SnapshotActor{ID: e.ID})
	}
	f.live.mission.state.ActorManifest = manifest
	importPursuitMotion(t, w, false)
	command := sim.Cast(1, 2, 6)
	if cell {
		command = sim.CastAt(1, 3, sim.CellPoint{X: 25, Y: 10})
	}
	sim.Step(w, []sim.Command{command})
	for range 6 {
		sim.Step(w, nil)
	}
	if books := w.Actions().Books; len(books) != 1 || books[0].Phase != sim.BookPhaseApproach {
		t.Fatalf("set-up: no armed approach: %+v", books)
	}
	if _, _, _, present := w.SavedActorMotions(); !present {
		t.Fatal("set-up: the caster keeps no stored mover")
	}
	return f
}

// A world saved during a cast approach loads into the same world: the stored
// mover the live world carries holds the bytes the SAV holds, so both worlds
// hash alike for the whole approach and the cast.
func TestCastApproachSaveLoadsIntoTheSameWorldWithAStoredMover(t *testing.T) {
	for _, cell := range []bool{false, true} {
		name := "unit"
		if cell {
			name = "cell"
		}
		t.Run(name, func(t *testing.T) {
			f := castMoverFront(t, cell)
			w := f.live.world
			raw, _, _ := saveCurrentEffect(t, f)
			cold := openCurrentEffectSave(t, f, raw)
			c := cold.live.world
			if w.Hash() != c.Hash() {
				logCurrentCarrierDiff(t, w, c)
				logStoredMoverDiff(t, w, c)
				t.Fatal("the loaded world differs from the saved one")
			}
			for tick := 1; tick <= 60; tick++ {
				sim.Step(w, nil)
				sim.Step(c, nil)
				if w.Hash() != c.Hash() {
					logCurrentCarrierDiff(t, w, c)
					logStoredMoverDiff(t, w, c)
					t.Fatalf("loaded world diverged from the uninterrupted one at tick %d", tick)
				}
			}
		})
	}
}

// An attack pursuit saved with a stored mover loads with the same stored
// mover bytes the live world carries.
func TestAttackPursuitSaveLoadsTheSameStoredMover(t *testing.T) {
	for _, at := range []int{importOrdered} {
		f := pursuitMoverFrontImporting(t, at)
		w := f.live.world
		raw, _, _ := saveCurrentEffect(t, f)
		c := openCurrentEffectSave(t, f, raw).live.world
		for tick := 0; tick <= 48; tick++ {
			left, _, _, _ := w.SavedActorMotions()
			right, _, _, _ := c.SavedActorMotions()
			for i := range min(len(left), len(right)) {
				if left[i].Mover != right[i].Mover {
					logStoredMoverDiff(t, w, c)
					t.Fatalf("import %d: stored mover of actor %d differs at tick %d", at, left[i].Entity, tick)
				}
			}
			sim.Step(w, nil)
			sim.Step(c, nil)
		}
	}
}

// logStoredMoverDiff names the stored mover bytes that differ between two
// worlds, per actor.
func logStoredMoverDiff(t *testing.T, a, b *sim.World) {
	t.Helper()
	left, _, _, _ := a.SavedActorMotions()
	right, _, _, _ := b.SavedActorMotions()
	for i := range min(len(left), len(right)) {
		for at := range left[i].Mover {
			if left[i].Mover[at] != right[i].Mover[at] {
				t.Logf("actor %d stored mover +%#x: %#x and %#x", left[i].Entity, at, left[i].Mover[at], right[i].Mover[at])
			}
		}
	}
}
