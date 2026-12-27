package game

import (
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// Each row writes one field after play and reads it back.
func TestSaveKeepsWhatPlayLeft(t *testing.T) {
	for _, row := range []struct {
		name  string
		check func(t *testing.T)
	}{
		{"trace flags", func(t *testing.T) {
			f := currentPoolFixtureFront(t, 91, 92)
			if err := f.App("trace").OpenMission(f.MissionOpener(10)); err != nil {
				t.Fatal(err)
			}
			for _, want := range []traceFlags{{true, false}, {false, true}, {}} {
				f.live.setTraceFlags(want)
				raw := currentRuntimeSave(t, f)
				doc, err := sav.DecodeDocumentData(raw)
				if err != nil || (traceFlags{doc.Trailer[0] != 0, doc.Trailer[1] != 0}) != want {
					t.Fatalf("SAVE writes %v of %v: %v", doc.Trailer[:2], want, err)
				}
				cold := currentPoolFixtureFront(t, 91, 92)
				opener, _, err := cold.RestoreOriginal(raw)
				if err == nil {
					err = cold.App("trace LOAD").OpenMission(opener)
				}
				if err != nil || cold.live.traceFlags() != want {
					t.Fatalf("LOAD gives %v of %v: %v", cold.live.traceFlags(), want, err)
				}
			}
		}},
		{"held book Spell", func(t *testing.T) {
			f, s, source := currentPlayerSlotFixture(t, 1)
			entities := source.Entities()
			entities[0].KnownSpells = 2 | 4
			w, err := sim.NewWorld(31, source.Bounds(), sim.ModeCanonical, nil, entities)
			if err != nil {
				t.Fatal(err)
			}
			if s.World, err = w.MarshalBinary(); err != nil {
				t.Fatal(err)
			}
			s.heldSpells = map[sim.EntityID]uint16{0: 1}
			raw, err := f.ExportCurrentSave(s, "held Spell")
			if err != nil {
				t.Fatal(err)
			}
			// The World decides after a LOAD: the same Spell, another, none.
			holds := []uint16{1, 1, 2, 0}
			for cycle, slot := range holds {
				doc, err := sav.DecodeDocumentData(raw)
				if err != nil {
					t.Fatal(err)
				}
				a, err := readCurrentActions(&doc)
				if err != nil {
					t.Fatal(err)
				}
				for _, b := range a.Bindings {
					if b.ID != 0 || b.Structure || b.Missing {
						continue
					}
					actor := &doc.Objects[b.Object-1]
					want := uint32(0)
					if slot != 0 {
						want, _ = savedStructureValue(bookSpellAt(&doc, actor, slot), "This")
					}
					if got, _ := savedStructureValue(actor, "U64"); got != want || (want == 0) != (slot == 0) {
						t.Fatalf("SAVE %d: U64 holds %#x, want the Spell's key %#x", cycle, got, want)
					}
				}
				cold := cellStateFront(t)
				cold.Campaign, cold.Table = f.Campaign, f.Table
				open, _, err := cold.RestoreOriginal(raw)
				if err == nil {
					err = cold.App("held Spell").OpenMission(open)
				}
				if err != nil || cold.live.world.HeldSpells()[0] != slot {
					t.Fatalf("LOAD %d holds %v: %v", cycle, cold.live.world.HeldSpells(), err)
				}
				if cycle+1 < len(holds) {
					cold.live.world.SetHeldSpells(map[sim.EntityID]uint16{0: holds[cycle+1]})
				}
				raw = currentRuntimeSave(t, cold)
			}
		}},
		{"hired engine", func(t *testing.T) {
			table := &mapload.Table{Units: dbCollection{{}, unitsRow("Catapult", map[int]int32{4: 70, 0x20: 2})}}
			u, err := nativeCitySiegeUnit(5, 7, mapload.PartyMember{Name: "Catapult", Class: unitsArmKey, MercenaryType: 1}, table)
			if err != nil {
				t.Fatal(err)
			}
			head := sim.MoverHeadOf(u.Raw154)
			if head.Facing != head.Desired || head.Facing < 0x40 || head.Facing >= 0xc0 || u.Raw158[0x71] != 1 {
				t.Fatalf("facing %#x/%#x, order byte %d", head.Facing, head.Desired, u.Raw158[0x71])
			}
			back := keptFromCharacter(sav.Character{Town: sav.TownActorState{State: townBuiltState, Done: townBuiltDone, Mover: u.Raw154, Order: u.Raw158}})
			if back != nil {
				t.Fatalf("a hire loads as %+v, want a town-built actor", back)
			}
		}},
		{"damage waiting for a torn down body", func(t *testing.T) {
			for owner, falls := range map[uint32]bool{0: false, 2: true} {
				bolt := sim.SpellRule{ID: 1, ManaCost: 10, School: 1, TargetsUnit: true, Damaging: true, MaxRange: 15, DamageMin: 20, DamageMax: 20, Delivery: 2, EffectSpeed: 32}
				w, err := sim.NewSpelledWorld(3, sim.Bounds{Width: 16, Height: 16}, sim.ModeCanonical, nil, []sim.Entity{
					{ID: 1, X: 1, Y: 1, HP: 100, MaxHP: 100, Mana: 100, MaxMana: 100, KnownSpells: 2, ScanRange: 19, Owner: sim.SelfSlot, TypeID: sim.HumanTypeID, TokenSize: 1, AttackCharge: 8},
					{ID: 2, X: 11, Y: 1, HP: -12, MaxHP: 40, Owner: owner, DyingTime: 200, Decay: sim.DecayFallen, Dwell: 30},
				}, nil, []sim.SpellRule{bolt})
				if err != nil {
					t.Fatal(err)
				}
				commands, launched, struck, before := []sim.Command{sim.Cast(1, 2, 1)}, false, false, int32(-12)
				for n := 0; n < 200; n++ {
					sim.Step(w, commands)
					commands = nil
					launched = launched || w.PendingSpellDeliveries() != 0
					body, _ := w.Entity(2)
					if before-body.HP >= 15 {
						struck = body.CorpseDecayed
					}
					before = body.HP
				}
				if !launched || struck != falls {
					t.Fatalf("owner %d: launched %t, a torn down body struck %t, want %t", owner, launched, struck, falls)
				}
			}
		}},
		{"a strike at the mission's end", func(t *testing.T) {
			f, screen, _ := sourceCityEquipment(t)
			i := screen.shopMemberIndex()
			weapon := sim.ItemInstance{Code: 0x101, Kind: 2, Price: 10, WeightPresent: true, Weight: 2,
				SourceEquipment: sim.SourceEquipment{Class: sim.SourceWeapon, DefinitionRow: 1, OwnKind: 1,
					Definition: sim.SourceWeaponDefinition{Present: true, AttackType: 1, Hands: 1, Charge: 8, Relax: 4}}}
			cityShopSetTestPack(t, f, i, sim.StackItem(weapon, 1))
			cityShopGraph(t, f)
			ids := make([]sim.EntityID, len(f.Carried))
			for k := range ids {
				ids[k] = sim.EntityID(k)
				f.Carried[k].Kept = &mapload.KeptActor{}
			}
			keepStriking(f.Carried, f.Carried, ids, map[sim.EntityID]bool{ids[i]: true})
			if a := screen.shopEquipFromPack(screen.packCell(0)); a.Msg != "" || !f.Carried[i].Carry.EquippedItems[0].Empty() {
				t.Fatalf("a hero left in his blow: %q, holds %+v", a.Msg, f.Carried[i].Carry.EquippedItems[0])
			}
			f.Carried[i].Kept = nil // what a LOAD of a town-built record gives
			if a := screen.shopEquipFromPack(screen.packCell(0)); a.Msg != "worn" {
				t.Fatalf("after a LOAD: %q", a.Msg)
			}
			f.Carried[i].Kept = &mapload.KeptActor{Striking: true}
			screen.shopUnequipDoll(1)
			screen.shopUnequipToTable(1)
			if !screen.shopWears(1) {
				t.Fatal("a weapon left a striking hand")
			}
		}},
	} {
		t.Run(row.name, row.check)
	}
}

// A script's unit number names the last holder of the dead list, then of the
// Players' lists, whichever holder took the map unit's own entity.
func TestSavedNumberNamesItsLastHolder(t *testing.T) {
	m := &alm.Map{Units: []alm.Unit{{UnitID: 22, ClassID: 80, Owner: 3}}}
	holder := func(index archiveIndex, off int, number uint16, dead bool) sav.ActorRecord {
		a := registrySource(index, off, number)
		a.DeadList = dead
		return a
	}
	for _, tc := range []struct {
		name   string
		number uint16
		actors []sav.ActorRecord
		want   int
	}{
		{"last in list order", 22, []sav.ActorRecord{holder(6, 60, 22, false), holder(4, 40, 22, false)}, 40},
		{"a Player's list after the dead", 22, []sav.ActorRecord{holder(4, 40, 22, false), holder(9, 90, 22, true)}, 40},
		{"dead alone", 22, []sav.ActorRecord{holder(4, 40, 7, false), holder(9, 90, 22, true)}, 90},
		{"no map unit", 500, []sav.ActorRecord{holder(4, 40, 500, false), holder(6, 60, 500, false)}, 60},
	} {
		r, _, err := planOriginalActors(m, sav.SavedActorGraph{Actors: tc.actors}, nil, nil)
		if err != nil {
			t.Fatal(tc.name, err)
		}
		want, _ := r.actor(tc.want)
		if got, ok := r.numbered()[tc.number]; !ok || got != want.ID {
			t.Fatalf("%s: number %d names %d, want %d", tc.name, tc.number, got, want.ID)
		}
	}
}
