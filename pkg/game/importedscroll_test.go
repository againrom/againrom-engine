package game

import (
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

func TestOriginalScrollWindUpUsesDetachedItemOnce(t *testing.T) {
	for _, shared := range []bool{false, true} {
		rule := sim.SpellRule{ID: 1, ManaCost: 100, School: 1, MaxRange: 3, DamageMin: 10, DamageMax: 10, TargetsUnit: true, Damaging: true}
		w, err := sim.NewSpelledWorld(1, sim.Bounds{Width: 16, Height: 16}, sim.ModeCanonical, nil, []sim.Entity{
			{ID: 1, X: 4, Y: 4, HP: 40, MaxHP: 40, AttackCharge: 4, AttackRelax: 2},
			{ID: 2, X: 5, Y: 4, HP: 100, MaxHP: 100}}, nil, []sim.SpellRule{rule})
		if err != nil {
			t.Fatal(err)
		}
		caster := castRecoveryActor(0x100, 0x200, 0x701, 2)
		mustSetRaw(&caster, "U58", []byte{5, 0, 0, 0})
		caster.RefSlots = []sav.DocumentRefsData{{Name: "U68", Objects: []uint16{3}}}
		if shared {
			caster.RefSlots = append(caster.RefSlots, sav.DocumentRefsData{Name: "Inventory", Objects: []uint16{3}})
		}
		item := literalItemRecord1115("Item", 0x0e10, 1, 0x300, []uint16{4}, 0)
		newGroupSetValue1115(t, &item, "F44", 4)
		effect := literalSavedEffectRecord(0x400)
		newGroupSetValue1115(t, &effect, "E3C", 41)
		newGroupSetValue1115(t, &effect, "E40", 1|60<<16)
		state := &SnapshotSAVDocument{
			Document: &sav.DocumentData{Objects: []sav.DocumentRecordData{
				caster, loadedLinksActor("Human", 0x200, 0, 0, 0, 0, 0, 0xc, 0), item, effect}},
			Actors: []SnapshotSAVActor{{EntityID: 1, ObjectIndex: 1}, {EntityID: 2, ObjectIndex: 2}},
		}
		if err := importSavedActorActions(&Mission{World: w}, state); err != nil {
			t.Fatal(err)
		}
		casts := w.ScrollCasts()
		if shared {
			if len(casts) != 0 {
				t.Fatal("an item still in the pack was spent twice")
			}
			continue
		}
		if len(casts) != 1 || !casts[0].Started || casts[0].Remaining != 2 || casts[0].Target != 2 {
			t.Fatalf("restored casts %+v", casts)
		}
		raw, err := w.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		var cold sim.World
		if err := cold.UnmarshalBinary(raw); err != nil {
			t.Fatal(err)
		}
		for tick := 1; tick <= 3; tick++ {
			events := sim.StepObserved(&cold, nil)
			if tick == 2 {
				if len(events) != 1 || events[0].Spell != 1 || events[0].Target != 2 || len(cold.ScrollCasts()) != 0 {
					t.Fatalf("release %+v, scrolls %+v", events, cold.ScrollCasts())
				}
			} else if len(events) != 0 {
				t.Fatalf("cast at tick %d", tick)
			}
		}
	}
}
