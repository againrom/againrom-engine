package game

import (
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

func TestWorld1170ProjectileConstructorAndRetirement(t *testing.T) {
	t.Run("structure target keys", func(t *testing.T) {
		doc, w, buildings := structureProjectionFixture(t)
		target := buildings[4]
		d := sim.SavedProjectileDriver{ID: 7, HasTarget: true, TargetStructure: true, Target: sim.EntityID(target.ID), Phases: 1}
		state := &SnapshotSAVDocument{Document: &doc, WorldEffects: &SnapshotSAVWorldEffects{Projectiles: true, ProjectileIDs: []uint16{d.ID}}}
		for _, tc := range []struct {
			key   int32
			valid bool
		}{{int32(target.ID), true}, {int32(target.RuntimeID), true}, {int32(buildings[0].RuntimeID), false}, {int32(buildings[1].ID), false}} {
			p := sim.SavedProjectile{ID: d.ID, Action: 1, Picture: 3, ActionSegments: 4, ActionTarget: tc.key}
			store := sim.SavedProjectiles{FreeIndex: 8, IDs: []uint16{d.ID}, Items: []sim.SavedProjectile{p}}
			if err := w.ImportOriginalProjectiles(store); err != nil {
				t.Fatal(err)
			}
			if err := w.ImportOriginalWorldEffectDrivers(&sim.SavedWorldEffects{Projectiles: []sim.SavedProjectileDriver{d}}); err != nil {
				t.Fatal(err)
			}
			if err := projectSavedProjectiles(&doc, store, store.IDs); err != nil {
				t.Fatal(err)
			}
			if err := validateSavedWorldEffectsWorld(state, w); (err == nil) != tc.valid {
				t.Errorf("structure %d key %d, want valid=%v, got %v", target.ID, tc.key, tc.valid, err)
			}
		}
	})

	f := worldSpellFixtureFront(t)
	doc, err := sav.DecodeDocumentData(completeDocumentFixture1115(t, f))
	if err != nil {
		t.Fatal(err)
	}
	current := sim.SavedProjectiles{FreeIndex: 713, IDs: []uint16{11, 7, 11}, Items: []sim.SavedProjectile{{ID: 7, X: 1, Y: 2, Picture: 3, Phase: 1, Action: 2, ActionX: 5, ActionY: 6, ActionSegments: 4}, {ID: 11, X: 9, Y: 10, ActionTarget: 73, ActionPhase: 2, ActionSegments: 3}}}
	if err := projectSavedProjectiles(&doc, current, []uint16{7, 11}); err != nil {
		t.Fatal(err)
	}
	wire, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	file, err := sav.Open(wire)
	if err != nil {
		t.Fatal(err)
	}
	got, present, err := file.Projectiles()
	if err != nil || !present || got.FreeIndex != 713 || !slices.Equal(got.IDs, []uint16{11, 7}) || len(got.Items) != 2 {
		t.Fatal("current allocator/order/sections lost or a repeated ID written twice (SAV-1322)", got, err)
	}
	for _, p := range got.Items {
		if p.ID == 11 && (p.X != 9 || p.Y != 10 || p.ActionTarget != 73 || p.ActionSegments != 3) {
			t.Fatal("current fields lost", p)
		}
	}
	current.Items = current.Items[:1]
	current.IDs = []uint16{7}
	if err := projectSavedProjectiles(&doc, current, []uint16{7, 11}); err != nil {
		t.Fatal(err)
	}
	for _, r := range doc.State.DirectoryRecords {
		if r.Path == "/Prj11" {
			t.Fatal("retired projectile section resurrected")
		}
	}
	for i, r := range doc.State.ValueRecords {
		if r.Path == "/Prj7/x" {
			doc.State.ValueRecords = append(doc.State.ValueRecords[:i], doc.State.ValueRecords[i+1:]...)
			break
		}
	}
	if err := projectSavedProjectiles(&doc, current, []uint16{7, 11}); err == nil {
		t.Fatal("partial existing record accepted as a constructor")
	}
}
