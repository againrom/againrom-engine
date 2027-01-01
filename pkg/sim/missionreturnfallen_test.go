package sim

import (
	"reflect"
	"slices"
	"testing"
)

// PARTY-ENDCULL-026 keeps every band actor of the participant without a health
// test. The fallen at 0 to -9 are raised: full pools, no stage, the halved
// defence (UNIT-709), their experience, pack and worn set. One at -10
// (PARTY-CULL-004), a creature and another slot's actor are not.
func TestMissionReturnRaisesARestorableBandBody(t *testing.T) {
	ents := []Entity{
		{ID: 1, X: 1, Y: 1, HP: 60, MaxHP: 100, Mana: 5, MaxMana: 40, Defence: 20, DyingTime: 8, Owner: SelfSlot, TypeID: HumanTypeID},
		{ID: 2, X: 3, Y: 1, HP: 70, MaxHP: 90, Mana: 3, MaxMana: 30, Defence: 53, DyingTime: 8, Owner: SelfSlot, TypeID: HumanTypeID},
		{ID: 3, X: 5, Y: 1, HP: 50, MaxHP: 80, Mana: 0, MaxMana: 20, Defence: 30, DyingTime: 8, Owner: SelfSlot, TypeID: HumanTypeID, Humanoid: true},
		{ID: 4, X: 7, Y: 1, HP: 40, MaxHP: 40, Defence: 10, DyingTime: 8, Owner: SelfSlot, TypeID: HumanTypeID},
		{ID: 5, X: 1, Y: 5, HP: 40, MaxHP: 40, Defence: 10, DyingTime: 8, Owner: SelfSlot, TypeID: PersistHigh},
		{ID: 6, X: 3, Y: 5, HP: 40, MaxHP: 40, Defence: 10, DyingTime: 8, Owner: SelfSlot + 1, TypeID: HumanTypeID},
	}
	ents[1].SkillXP[2] = 4321
	stock := []Stock{{ID: 2, Items: []uint16{0x101, 0x102}, Equipped: [EquipSlots]uint16{0x201, 0, 0x203}}}
	w := mustStockedWorld(t, 1, ents, stock)
	Step(w, []Command{Kill(2), Damage(3, 50), Damage(4, 50), Kill(5), Kill(6)})
	for id, hp := range map[EntityID]int32{2: -1, 3: 0, 4: -10, 5: -1, 6: -1} {
		if e := cmdEntity(t, w, id); e.HP != hp || e.Decay != DecayFallen {
			t.Fatalf("actor %d at health %d stage %d, want %d fallen", id, e.HP, e.Decay, hp)
		}
	}
	if e := cmdEntity(t, w, 2); e.Defence != 26 || !e.Restorable() {
		t.Fatalf("K left actor 2 at defence %d restorable=%v, want 26 and restorable", e.Defence, e.Restorable())
	}
	carried, _ := w.Carried(2)
	worn, _ := w.Equipped(2)
	hero := Entity{ID: 1, X: 2, Y: 2, HP: 50, MaxHP: 50, Owner: SelfSlot, TypeID: HumanTypeID, Humanoid: true, Defence: 53, DyingTime: 8}
	second, err := NewStockedSpelledWorld(1, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{}, []Entity{hero}, secondGameScript(t, nil, nil, nil), Relations{}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	Step(second, []Command{Damage(1, 51)})
	if e := cmdEntity(t, second, 1); e.Defence != 26 || !e.Restorable() {
		t.Fatalf("second game fall: %+v", e)
	}
	if err := second.NormalizeMissionSurvivors(SelfSlot); err != nil {
		t.Fatal(err)
	}
	if e := cmdEntity(t, second, 1); e.Defence != 53 || e.HP != 50 || e.Decay != DecayNone {
		t.Fatalf("second game victory: %+v", e)
	}
	left := map[EntityID]Entity{}
	for _, id := range []EntityID{4, 5, 6} {
		left[id] = cmdEntity(t, w, id)
	}

	// The end of an effect derives its bearer (UNIT-709).
	for _, spell := range []uint16{9, 10} {
		w.attached = append(w.attached, ActiveEffect{Target: 3, Spell: spell, Kind: EffectAbsorption, Mode: EffectDuration, Magnitude: 5, Remaining: 100})
	}
	placed := w.sourceMutationCopy(2)
	placed.entities[2].Derived = DerivedWords{Present: true, Defence: 40}
	if err := placed.NormalizeMissionSurvivors(SelfSlot); err != nil {
		t.Fatal(err)
	}
	if e := cmdEntity(t, &placed, 3); e.Defence != 40 {
		t.Fatalf("actor 3 with a map's values: defence %d, want the derived 40", e.Defence)
	}
	if err := w.NormalizeMissionSurvivors(SelfSlot); err != nil {
		t.Fatal(err)
	}
	if got := w.BoundarySurvivors(SelfSlot); !reflect.DeepEqual(got, []EntityID{1, 2, 3}) {
		t.Fatalf("the boundary keeps %v, want [1 2 3]", got)
	}
	for id, defence := range map[EntityID]int32{1: 20, 2: 26, 3: 30} {
		e := cmdEntity(t, w, id)
		if !e.Alive() || e.HP != e.MaxHP || e.Mana != e.MaxMana || e.Decay != DecayNone || e.Dwell != 0 || e.Defence != defence {
			t.Fatalf("actor %d health %d/%d mana %d/%d stage %d dwell %d defence %d, want full pools, no stage and defence %d",
				id, e.HP, e.MaxHP, e.Mana, e.MaxMana, e.Decay, e.Dwell, e.Defence, defence)
		}
	}
	if e := cmdEntity(t, w, 2); e.SkillXP[2] != 4321 {
		t.Fatalf("raised actor 2 has experience %v, want 4321 in slot 2", e.SkillXP)
	}
	if got, _ := w.Carried(2); !slices.Equal(got, carried) || len(got) != 2 {
		t.Fatalf("raised actor 2 carries %v, want %v", got, carried)
	}
	if got, _ := w.Equipped(2); got != worn || got[0] != 0x201 || got[2] != 0x203 {
		t.Fatalf("raised actor 2 wears %v, want %v", got, worn)
	}
	for id, before := range left {
		if got := cmdEntity(t, w, id); !reflect.DeepEqual(got, before) {
			t.Fatalf("actor %d changed at the boundary: before=%+v after=%+v", id, before, got)
		}
	}
}
