package game

import (
	"encoding/binary"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// bookPhaseRelaxing is a book record's recovery phase in the continuation.
const bookPhaseRelaxing = 2

// A SAVE during a creature's charging or recovering cast whose order a draw
// rewrote writes the cast in flight in the actor fields and the rewritten
// order in the order block (AI-1093, MAGIC-240, SAV-UNITPROG-156); a LOAD
// takes the cast in flight back from the actor fields and continues both.
func TestASAVCarriesTheCastInFlightInTheActorFields(t *testing.T) {
	for _, tc := range []struct {
		name       string
		recovering bool
		phase      uint32
	}{{"charging", false, 5}, {"recovering", true, 7}} {
		t.Run(tc.name, func(t *testing.T) {
			f := castOrderFront(t)
			actors := f.live.world.Entities()
			actors[0].CreatureSpells[0] = sim.CreatureSpell{ID: 6}
			w, err := sim.NewSpelledWorld(1, f.live.world.Bounds(), sim.ModeCanonical, nil, actors, nil, mapload.SpellRules(f.Table))
			if err != nil {
				t.Fatal(err)
			}
			f.live.world, f.live.mission.state.World = w, w
			sim.Step(w, []sim.Command{sim.Cast(1, 2, 6)})
			a := w.Actions()
			if len(a.Books) != 1 {
				t.Fatal("fixture cast missing")
			}
			b := &a.Books[0]
			flight := sim.ActorCast{Target: 2, X: b.X, Y: b.Y, Spell: 6}
			b.Retained, b.Flight = true, &flight
			b.Spell, b.AtCell, b.Target, b.X, b.Y = 3, true, 0, 14, 10
			if tc.recovering {
				b.Phase, b.Remaining, b.Complete, b.Paid = bookPhaseRelaxing, 5, true, false
			}
			// The actor's selected spell follows the rewritten order.
			for i := range a.Actors {
				if a.Actors[i].Entity == 1 && a.Actors[i].Current != nil {
					a.Actors[i].Current.AdmittedBookSpell = 3
				}
			}
			if err := w.RestoreActions(a, nil); err != nil {
				t.Fatal(err)
			}
			raw, doc, actions := saveCurrentEffect(t, f)
			record := castOrderRecord(t, doc, actions, 1)
			victim := castOrderRecord(t, doc, actions, 2)
			victimKey, _ := savedStructureValue(&victim, "Identity")
			spellKey := func(spell int) (uint32, byte) {
				refs, _ := savedObjectRefs(&record, "Spells")
				sr := &doc.Objects[refs[spell-1]-1]
				key, _ := savedStructureValue(sr, "This")
				reach, _ := savedStructureValue(sr, "S09")
				return key, byte(reach)
			}
			healKey, _ := spellKey(6)
			areaKey, areaRange := spellKey(3)
			value := func(name string) uint32 { v, _ := savedStructureValue(&record, name); return v }
			action := binary.LittleEndian.Uint32(savedRecordRawForTest(t, record, "U54"))
			phase := binary.LittleEndian.Uint32(savedRecordRawForTest(t, record, "U58"))
			if action != 0xd || phase != tc.phase || value("U5C") != victimKey || value("U64") != healKey {
				t.Errorf("actor fields U54=%#x U58=%d U5C=%d U64=%d; want 0xd/%d/%d/%d (the Heal in flight at unit 2)",
					action, phase, value("U5C"), value("U64"), tc.phase, victimKey, healKey)
			}
			order := savedRecordRawForTest(t, record, "U158")
			var block [144]byte
			copy(block[:], order)
			if order[8] != 9 || order[0x60] != 1 || sim.ProjectCastOrderOperands(block, 0, areaKey, 14, 10, areaRange, true) != block {
				t.Errorf("order kind=%d retention=%d; want the retained area cast at cell 14,10 in the order block", order[8], order[0x60])
			}
			cold := openCurrentEffectSave(t, f, raw).live.world
			if got := cold.Actions().Books; len(got) != 1 || got[0].Flight == nil || *got[0].Flight != flight {
				t.Fatalf("LOAD restored %+v, want the cast in flight %+v", got, flight)
			}
			var casts []sim.CastEvent
			for tick := 1; tick <= 200; tick++ {
				events := sim.StepObserved(w, nil)
				sim.Step(cold, nil)
				if w.Hash() != cold.Hash() {
					t.Fatalf("LOAD continuation differs at tick %d", tick)
				}
				for _, e := range events {
					if e.Caster == 1 {
						casts = append(casts, e)
					}
				}
			}
			want := []sim.CastEvent{{Spell: 6, Target: 2}, {Spell: 3, AtCell: true}}
			if tc.recovering {
				want = want[1:]
			}
			if len(casts) < len(want) {
				t.Fatalf("casts %+v, want at least %d", casts, len(want))
			}
			for i, w := range want {
				if casts[i].Spell != w.Spell || casts[i].AtCell != w.AtCell || !w.AtCell && casts[i].Target != w.Target {
					t.Errorf("cast %d is spell %d at unit %d (cell %v), want spell %d at unit %d (cell %v)",
						i, casts[i].Spell, casts[i].Target, casts[i].AtCell, w.Spell, w.Target, w.AtCell)
				}
			}
		})
	}
}
