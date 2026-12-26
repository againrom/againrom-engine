package sim

import (
	"slices"
	"testing"
)

func TestSessionPickupConsumesOnlyTheScrollWithThePickedPower(t *testing.T) {
	haste := secondRow(SpellRule{ID: 21, TargetsUnit: true, SpellDuration: 5, EffectKind: EffectSpeed, EffectMode: EffectDuration})
	haste.Arm = 24
	w := spSecondWorld(t, 1, []SpellRule{haste}, spEnt(1, 2, 2))
	w.SetBuildRules(BuildRules{SessionMap: true, GameType: GameDeathmatch, SessionPickupActs: true})
	w.innMap.Rewards.Name = func(uint16) string { return "Scroll Haste" }
	picked := ItemInstance{Code: 0x0e01, Kind: 4, Effects: []ItemEffect{{Kind: 41, Operand: 21 | 50<<16}}}
	held := picked.Clone()
	held.Effects[0].Operand = 21 | 100<<16
	w.carried[0] = []ItemStack{StackItem(held, 1)}
	w.storeInsertIndex(0, 0)
	w.pourSack(2, 2, 0, []ItemInstance{picked})
	if _, outcome := w.PickUpSackUnderfoot(1); outcome != SackPickupTaken {
		t.Fatalf("pickup outcome %v", outcome)
	}
	if bag, _ := w.CarriedItems(1); len(bag) != 1 || !SameUnit(bag[0], held, UnitForm) {
		t.Fatalf("pickup replaced the stronger scroll: %+v", bag)
	}
	if len(w.attached) != 1 || w.attached[0].Magnitude != 4 {
		t.Fatalf("want Haste at power 50, got %+v", w.attached)
	}
	if acts := w.sackActs([]ItemInstance{picked, held, picked}); len(acts) != 2 || acts[0].Count != 2 || acts[1].Count != 1 {
		t.Fatalf("want one action per power, got %+v", acts)
	}
}

// In deathmatch and teamplay a sack's scroll of five names casts on the unit
// that takes it at the power of its record and is gone, a stack once; a Quest
// Meta item raises his five skills and is gone; every other item is bagged.
// Other game types and builds bag them all (R2-ENGINE-4566, R2-ENGINE-5615).
func TestSessionPickupActsOnThePicker(t *testing.T) {
	haste := secondRow(SpellRule{ID: 21, TargetsUnit: true, SpellDuration: 5, EffectKind: EffectSpeed, EffectMode: EffectDuration})
	shield := secondRow(SpellRule{ID: 27, TargetsUnit: true, SpellDuration: 5, EffectKind: EffectAbsorption, EffectMode: EffectDuration})
	haste.Arm, shield.Arm = 24, 18
	names := map[uint16]string{0x0e01: "Scroll Haste", 0x0e02: "SuperScroll Shield", 0x0e03: "Scroll Teleport", 0x0e58: "Quest Meta3"}
	scroll := func(code uint16, spell, power uint32) ItemInstance {
		return ItemInstance{Code: code, Kind: 4, Effects: []ItemEffect{{Kind: 41, Operand: spell | power<<16}}}
	}
	for _, tc := range []struct {
		name  string
		mode  GameType
		build bool
		acts  bool
	}{
		{"deathmatch", GameDeathmatch, true, true},
		{"teamplay", GameTeamplay, true, true},
		{"cooperative", GameCooperative, true, false},
		{"arena", GameArena, true, false},
		{"another build", GameDeathmatch, false, false},
	} {
		taker := spEnt(1, 2, 2)
		taker.Skill[1], taker.Skill[2] = 90, 10
		w := spSecondWorld(t, 1, []SpellRule{haste, shield}, taker)
		w.SetBuildRules(BuildRules{SessionMap: true, GameType: tc.mode, SessionBless: tc.build, SessionPickupActs: tc.build})
		w.innMap.Rewards.Name = func(code uint16) string { return names[code] }
		items := []ItemInstance{scroll(0x0e01, 21, 50), scroll(0x0e01, 21, 50), scroll(0x0e02, 27, 100), scroll(0x0e03, 23, 50), {Code: 0x0e58}}
		w.pourSack(2, 2, 7, items)
		if _, outcome := w.PickUpSackUnderfoot(1); outcome != SackPickupTaken || len(w.sacks) != 0 || w.Purse(0) != 7 {
			t.Fatalf("%s: outcome %v, sacks %+v, purse %d", tc.name, outcome, w.sacks, w.Purse(0))
		}
		bag, _ := w.Carried(1)
		if !tc.acts {
			if !slices.Equal(bag, itemCodes(items)) || len(w.attached) != 0 || w.entities[0].Skill[2] != 10 {
				t.Errorf("%s: bag %#x, effects %+v, skills %v", tc.name, bag, w.attached, w.entities[0].Skill)
			}
			continue
		}
		if !slices.Equal(bag, []uint16{0x0e03}) {
			t.Errorf("%s: bag %#x, want the Teleport scroll alone", tc.name, bag)
		}
		if got := w.entities[0].Skill; got != [skillSlots]int32{0, 100, 25, 15, 15, 15} || w.entities[0].SkillXP[2] != w.rules.SkillXP(25) {
			t.Errorf("%s: skills %v, experience %v", tc.name, got, w.entities[0].SkillXP)
		}
		if len(w.attached) != 2 {
			t.Fatalf("%s: effects %+v, want Haste and Shield", tc.name, w.attached)
		}
		for _, e := range w.attached {
			mag, ticks := int32(5), uint16(800)
			if e.Spell == 27 {
				mag, ticks = 30, 1600
			}
			if e.Magnitude != mag || e.Remaining != ticks {
				t.Errorf("%s: spell %d magnitude %d for %d ticks, want %d for %d", tc.name, e.Spell, e.Magnitude, e.Remaining, mag, ticks)
			}
		}
		// A sack of plain items alone, two units of one entry.
		w.pourSack(2, 2, 0, []ItemInstance{{Code: 0x0e58}, {Code: 0x0e58}})
		w.PickUpSackUnderfoot(1)
		if bag, _ := w.Carried(1); !slices.Equal(bag, []uint16{0x0e03}) || w.entities[0].Skill[2] != 40 {
			t.Errorf("%s: a second Quest Meta left bag %#x and skill %d, want 40", tc.name, bag, w.entities[0].Skill[2])
		}
	}
}
