package mapload_test

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// noModUnitNumbersHash is the World's hash at the end of the test below.
const noModUnitNumbersHash uint64 = 0x42b6fd6c71b16ab1

// Without a mod a creature holds the numbers of its row, or of the map's
// author, and a party's protection, skill and spell leave the same World.
func TestNoModUnitNumbers(t *testing.T) {
	tbl := initialModifierTable(1, nil)
	row := func(typeID int32) []int32 {
		return defRow(map[int]int32{0: 30, 1: 25, 2: 20, 3: 80, slotHealthMax: 40, 6: 12, 8: 11, 9: 21, 10: 6, 11: 3, 12: 9,
			14: 47, 15: 13, 16: 4, 19: 5, 20: 25, 21: 60, 22: 90, 23: 100, slotUnitType: typeID, slotUnitFace: 1})
	}
	tbl.Units = defCollection{{}, {name: "row-creature", params: row(200)}, {name: "authored-creature", params: row(201)}}
	protect := spellRow(3, 1, 1, 8, -1, -1, 1)
	protect[14] = 30
	tbl.Spells = defCollection{{}, {name: "One", params: spellRow(1, 1, 1, 1, -1, -1, 0)}, {name: "Two", params: spellRow(1, 1, 1, 1, -1, -1, 0)},
		{name: "Three", params: spellRow(1, 1, 1, 1, -1, -1, 0)}, {name: "Four", params: spellRow(1, 1, 1, 1, -1, -1, 0)},
		{name: "Protection from Fire", params: protect, strings: []string{"protectionfire=50:duration 50"}}}

	m := startMap(t, 40, 40, mapload.Cell{X: 6, Y: 6})
	at := func(x, y uint32, class int16) alm.Unit {
		return alm.Unit{Owner: 1, X: x<<8 | 0x80, Y: y<<8 | 0x80, ClassID: class, ClassSubID: 1}
	}
	authored := at(34, 34, 201)
	authored.Tail = alm.UnitTail{Defence: 33, Absorption: 7, Speed: 14, Sight: 9, ManaMax: 50, Protection: [5]uint8{1: 70, 4: 15}}
	m.Units = []alm.Unit{at(34, 6, 200), authored, at(6, 34, 7)}

	weapon, err := data.ResolveWeapon("HistoryWeapon", tbl.Shapes, tbl.Materials, tbl.Weapons)
	if err != nil {
		t.Fatal(err)
	}
	warrior := mapload.PartyMember{Class: 3, Weapon: &weapon, Profile: data.Profile{Fighter: true, HealthColumn: true},
		Hero: data.Hero{Body: 39, Reaction: 31, Mind: 29, Spirit: 19, Skill: [6]int32{79, 13, 23, 31, 41, 53}}}
	warrior.WornItems[0] = mapload.SourceConstructedItem(sim.PlainItem(0x0101), tbl)
	warrior.WornItems[0].Effects = []sim.ItemEffect{{Kind: 21, Operand: 60}}
	mage := mapload.PartyMember{Class: 4, KnownSpells: 1 << 5, Profile: data.Profile{HealthColumn: true, ManaColumn: true},
		Hero: data.Hero{Body: 20, Reaction: 25, Mind: 35, Spirit: 40, Skill: [6]int32{0, 20}}}
	w, st, err := mapload.StartMissionScripted(m, tbl, mapload.DifficultyNormal, []mapload.PartyMember{warrior, mage}, nil)
	if err != nil {
		t.Fatal(err)
	}
	entity := func(id sim.EntityID) sim.Entity {
		t.Helper()
		e, ok := w.Entity(id)
		if !ok {
			t.Fatalf("no unit %d", id)
		}
		return e
	}

	type numbers struct {
		toHit, defence, absorption, speed, turn, sight, mana, manaMax int32
		protection                                                    [5]int32
	}
	for id, want := range []numbers{
		{47, 13, 4, 11, 21, 6, 12, 12, [5]int32{5, 25, 60, 90, 100}},
		{47, 33, 7, 14, 21, 9, 50, 50, [5]int32{5, 70, 60, 90, 15}},
	} {
		e := entity(sim.EntityID(id))
		if got := (numbers{e.ToHit, e.Defence, e.Absorption, e.Speed, e.RotationSpeed, int32(e.ScanRange), e.Mana, e.MaxMana, e.Protection}); got != want {
			t.Errorf("creature %d holds %+v, want %+v", id, got, want)
		}
	}

	fighter, caster := st.IDs[0], st.IDs[1]
	rearm := func(why string, protection int32) {
		t.Helper()
		if _, ok := mapload.RearmWithLayers(w, fighter, warrior.Hero, warrior.Profile, nil, true, tbl, mapload.RotationSpeedBase(false, 0, 3, tbl), nil); !ok {
			t.Fatalf("%s: no rearm", why)
		}
		if got := entity(fighter).Protection[0]; got != protection {
			t.Fatalf("%s: protection %d, want %d", why, got, protection)
		}
	}
	// Spirit 19 gives 9 of its own, the worn thing 60 more.
	rearm("worn", 69)
	sim.Step(w, []sim.Command{sim.Unequip(fighter, 1)})
	rearm("taken off", 9)
	sim.Step(w, []sim.Command{sim.Equip(fighter, 0, 1)})
	rearm("worn again", 69)

	before := entity(fighter)
	levels := before.Skill
	if before.XPSlot != 1 {
		t.Fatalf("the weapon trains slot %d, want 1", before.XPSlot)
	}
	levels[1] = 18
	if !w.RepairNativeSkillLevels(fighter, levels) {
		t.Fatal("no skill rise")
	}
	if e := entity(fighter); e.ToHit != before.ToHit+15 || e.DamageBase != before.DamageBase+1 {
		t.Fatalf("level 13 to 18: to-hit %d to %d, damage %d to %d; want 15 and 1 more", before.ToHit, e.ToHit, before.DamageBase, e.DamageBase)
	}
	warrior.Hero.Skill[1] = 18

	commands := []sim.Command{sim.Cast(caster, fighter, 5)}
	for range 400 {
		if entity(fighter).Protection[0] != 69 {
			break
		}
		sim.Step(w, commands)
		commands = nil
	}
	held := entity(fighter).Protection[0]
	if held <= 69 || held > 79 {
		t.Fatalf("protection %d under the spell, want 70 to the ceiling 79", held)
	}
	rearm("under the spell", held)
	if got := w.Hash(); got != noModUnitNumbersHash {
		t.Errorf("the World hashes to %#x, want %#x", got, noModUnitNumbersHash)
	}
}
