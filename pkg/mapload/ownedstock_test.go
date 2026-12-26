package mapload_test

import (
	"reflect"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

func TestZeroOwnedStockKeepsItsDecodedForm(t *testing.T) {
	table := wearTable([]string{"Sword"}, wearWeapons(), wearShields(), wearArmors())
	code := uint16(0x0101)
	want := mapload.ItemInstanceFromCode(code, table)
	if reflect.DeepEqual(want, mapload.SourceConstructedItem(want, table)) {
		t.Fatal("fixture must distinguish decoded and source forms")
	}
	m := humanMap()
	m.Units[0].UnitID = 7
	m.FormatVersion, m.Meta.Word2C = 990, 1
	m.LootSection = alm.LootSection{Body: llJoin(llHead(2, 7, 0, 0, 0),
		llElement(uint32(code), 0, 0), llElement(uint32(code), 0, 0))}
	for _, difficulty := range []mapload.Difficulty{mapload.DifficultyEasy, mapload.DifficultyNormal, mapload.DifficultyHard} {
		w, err := mapload.FromALMWith(m, table, difficulty)
		if err != nil {
			t.Fatal(err)
		}
		items, _ := w.CarriedItems(0)
		if len(items) != 2 || !reflect.DeepEqual(items[0], want) || !reflect.DeepEqual(items[1], want) {
			t.Fatalf("zero element changed decoded form: %+v", items)
		}
		table.StockUse = mapload.StockUse{Suited: true, CreatureShieldOnly: true}
		second, err := mapload.FromALMWith(m, table, difficulty)
		table.StockUse = mapload.StockUse{}
		if err != nil || second.Hash() != w.Hash() {
			t.Fatal("zero elements read the use rule", difficulty, err)
		}
	}
}

// TestOwnedStockGoldIsTheUnitsPurse: an owned record's gold reaches its unit
// as the purse its death drops; no owned gold leaves the purse empty
// (DIV-4946).
func TestOwnedStockGoldIsTheUnitsPurse(t *testing.T) {
	table := wearTable([]string{"Sword"}, wearWeapons(), wearShields(), wearArmors())
	m := humanMap()
	m.Units[0].UnitID = 7
	m.FormatVersion, m.Meta.Word2C = 990, 1
	m.LootSection = alm.LootSection{Body: llHead(0, 7, 0, 0, 250)}
	w, err := mapload.FromALMWith(m, table, mapload.DifficultyNormal)
	if err != nil {
		t.Fatal(err)
	}
	if got := w.Entities()[0].Purse; got != 250 {
		t.Fatalf("purse %d, want the owned record's 250", got)
	}
	m.LootSection = alm.LootSection{Body: llHead(0, 7, 0, 0, 0)}
	if w, err = mapload.FromALMWith(m, table, mapload.DifficultyNormal); err != nil || w.Entities()[0].Purse != 0 {
		t.Fatalf("no owned gold: purse %d err %v, want 0", w.Entities()[0].Purse, err)
	}
}

// The second game's owned record gold reaches no purse, so neither the unit
// nor its death sack carries it (R2-ENGINE-2912).
func TestSecondGameOwnedStockGoldReachesNoPurse(t *testing.T) {
	table := wearTable([]string{"Sword"}, wearWeapons(), wearShields(), wearArmors())
	table.CreatureDifficulty = mapload.SecondGameCreatureDifficulty
	m := humanMap()
	m.Units[0].UnitID = 7
	m.FormatVersion, m.Meta.Word2C = 990, 1
	m.LootSection = alm.LootSection{Body: llHead(0, 7, 0, 0, 250)}
	w, err := mapload.FromALMWith(m, table, mapload.DifficultyNormal)
	if err != nil {
		t.Fatal(err)
	}
	if got := w.Entities()[0].Purse; got != 0 {
		t.Fatalf("purse %d, want 0", got)
	}
}

// Goods of a unit number two placements hold go whole to the later placement
// (ITEM-270, R2-ENGINE-2345).
func TestOwnedStockOfARepeatedUnitNumberGoesToTheLaterUnit(t *testing.T) {
	for _, g := range []base.Game{base.GameROM1, base.GameROM2} {
		edition := g.Edition()
		table := wearTable([]string{"Sword"}, wearWeapons(), wearShields(), wearArmors())
		table.Edition = &edition
		m := humanMap()
		m.Units[0].UnitID = 7
		m.Units = append(m.Units, m.Units[0])
		m.Units[1].X += 4 << 8
		m.FormatVersion, m.Meta.Word2C = 990, 1
		m.LootSection = alm.LootSection{Body: llJoin(llHead(1, 7, 0, 0, 250), llElement(0x0101, 0, 0))}
		w, err := mapload.FromALMWith(m, table, mapload.DifficultyNormal)
		if err != nil {
			t.Fatal(err)
		}
		e := w.Entities()
		first, _ := w.CarriedItems(e[0].ID)
		later, _ := w.CarriedItems(e[1].ID)
		if e[0].Purse != 0 || e[1].Purse != 250 || len(first) != 0 || len(later) != 1 {
			t.Errorf("%s: purses %d and %d, packs %v and %v; want the goods on the later unit", g, e[0].Purse, e[1].Purse, first, later)
		}
		if id, ok := mapload.ScriptUnits(m, nil, table)[7]; !ok || id != 1 {
			t.Fatalf("%s: script bound %d, present %v, want the later unit", g, id, ok)
		}
		m.Units[1].X = m.Units[0].X
		w, err = mapload.FromALMWith(m, table, mapload.DifficultyNormal)
		if err != nil {
			t.Fatal(err)
		}
		e = w.Entities()
		first, _ = w.CarriedItems(e[0].ID)
		if id, ok := mapload.ScriptUnits(m, nil, table)[7]; !ok || id != 0 || e[0].Purse != 250 || len(first) != 1 {
			t.Errorf("%s: refused duplicate, binding %d present %v, first purse %d pack %v", g, id, ok, e[0].Purse, first)
		}
	}
}

// A unit's own loot link takes the record whatever owner its head names, a
// ground record's 0 too; of two units naming one record the later has it, and
// a link past the records names none (ALM-LINK-321, R2-ASSET-119).
func TestAUnitsLootLinkOutranksTheRecordsOwner(t *testing.T) {
	for _, g := range []base.Game{base.GameROM1, base.GameROM2} {
		edition := g.Edition()
		table := wearTable([]string{"Sword"}, wearWeapons(), wearShields(), wearArmors())
		table.Edition = &edition
		for _, c := range []struct {
			links  [2]uint32
			owner  uint32
			gold   [2]uint32
			ground int
		}{
			{links: [2]uint32{0, 0}, owner: 7, gold: [2]uint32{250, 0}},
			{links: [2]uint32{0, 1}, owner: 7, gold: [2]uint32{0, 250}},
			{links: [2]uint32{1, 1}, owner: 7, gold: [2]uint32{0, 250}},
			{links: [2]uint32{1, 0}, owner: 0, gold: [2]uint32{250, 0}},
			{links: [2]uint32{2, 0xffffffff}, owner: 0, ground: 1},
		} {
			m := humanMap()
			m.Units[0].UnitID, m.Units[0].LootLink = 7, c.links[0]
			m.Units = append(m.Units, m.Units[0])
			m.Units[1].UnitID, m.Units[1].LootLink = 8, c.links[1]
			m.Units[1].X += 4 << 8
			m.FormatVersion, m.Meta.Word2C = 990, 1
			m.LootSection = alm.LootSection{Body: llHead(0, c.owner, 0, 0, 250)}
			w, err := mapload.FromALMWith(m, table, mapload.DifficultyNormal)
			if err != nil {
				t.Fatal(err)
			}
			e := w.Entities()
			if got := [2]uint32{e[0].Purse, e[1].Purse}; got != c.gold || len(w.Sacks()) != c.ground {
				t.Errorf("%s: links %v, owner %d: purses %v and %d sacks, want %v and %d", g, c.links, c.owner, got, len(w.Sacks()), c.gold, c.ground)
			}
		}
	}
}

func TestOwnedStockUsesEquipmentDispatchAfterTheRow(t *testing.T) {
	table := wearTable([]string{"Sword", "Buckler"}, wearWeapons(), wearShields(), wearArmors())
	pike, err := data.ResolveWeapon("Pike", table.Shapes, table.Materials, table.Weapons)
	if err != nil {
		t.Fatal(err)
	}
	sword, _ := data.ResolveWeapon("Sword", table.Shapes, table.Materials, table.Weapons)
	shield, _ := data.ResolveShield("Buckler", table.Shapes, table.Materials, table.Shields)
	magic := make(defCollection, 9)
	magic[8] = defEntry{name: "PotionHealth", params: []int32{1}, strings: []string{"health=5"}}
	table.MagicItems = magic
	for _, dispatch := range []uint16{1, 2, 65535} {
		m := humanMap()
		if dispatch == 2 {
			m.Units[0].HasCurrentHP, m.Units[0].CurrentHP = true, 3
		}
		m.Units[0].UnitID = 7
		m.FormatVersion, m.Meta.Word2C = 990, 1
		m.LootSection = alm.LootSection{Body: llJoin(llHead(3, 7, 0, 0, 999),
			llElement(uint32(pike.Code), dispatch, 0), llElement(0x0e08, dispatch, 0), llElement(0x0e08, 0, 0))}
		if dispatch == 2 {
			m.LootSection.Body = llJoin(llHead(3, 7, 0, 0, 999),
				llElement(0x0e08, dispatch, 0), llElement(uint32(pike.Code), dispatch, 0), llElement(0x0e08, 0, 0))
		}
		w, err := mapload.FromALMWith(m, table, mapload.DifficultyNormal)
		if err != nil {
			t.Fatal(err)
		}
		worn, _ := w.Equipped(0)
		pack, _ := w.Carried(0)
		if worn[0] != uint16(pike.Code) || worn[1] != 0 || len(pack) != 3 || pack[0] != uint16(sword.Code) || pack[1] != uint16(shield.Code) || pack[2] != 0x0e08 {
			t.Fatalf("dispatch=%d: worn=%x pack=%x", dispatch, worn, pack)
		}
		if w.Tick() != 0 {
			t.Fatal("stock dispatch advanced the clock")
		}
		if dispatch == 2 && w.Entities()[0].HP != 8 {
			t.Fatal("stock potion did not apply through Item use", w.Entities()[0].HP)
		}
		// The second game's person wears only what suits his class: the
		// fixture's Pike row states no class, so it lies in the bag.
		table.StockUse = mapload.StockUse{Suited: true, CreatureShieldOnly: true}
		second, err := mapload.FromALMWith(m, table, mapload.DifficultyNormal)
		table.StockUse = mapload.StockUse{}
		if err != nil {
			t.Fatal(err)
		}
		before, _ := second.Equipped(0)
		carried, _ := second.Carried(0)
		if before[0] != uint16(sword.Code) || before[1] != uint16(shield.Code) || len(carried) != 2 || carried[0] != uint16(pike.Code) || carried[1] != 0x0e08 {
			t.Fatal("an unsuited weapon was worn or lost", before, carried)
		}
	}
	// A stock weapon derives its wearer before play, so the map's own numbers
	// end; in the bag it leaves them (UNIT-PLACEFRONTIER-099, UNIT-351).
	piece := pike.Code
	build := func(dispatch uint16, tail alm.UnitTail) sim.Entity {
		m := humanMap()
		m.Units[0].UnitID, m.Units[0].Tail = 7, tail
		m.FormatVersion, m.Meta.Word2C = 990, 1
		m.LootSection = alm.LootSection{Body: llJoin(llHead(1, 7, 0, 0, 999), llElement(uint32(piece), dispatch, 0))}
		w, err := mapload.FromALMWith(m, table, mapload.DifficultyNormal)
		if err != nil {
			t.Fatal(err)
		}
		return w.Entities()[0]
	}
	tail := alm.UnitTail{Mana: -1, Defence: 91, Absorption: 92, Skill: [5]uint8{61, 62, 63, 64, 65}, Protection: [5]uint8{71, 72, 73, 74, 75}}
	none := alm.UnitTail{Mana: -1}
	if armed, plain := build(1, tail), build(1, none); armed.Derived.Present || tailFields(armed) != tailFields(plain) {
		t.Fatalf("with a stock weapon in hand: %+v, held %v; want the derived %+v", tailFields(armed), armed.Derived.Present, tailFields(plain))
	}
	want := tailFields(build(0, none))
	want.Defence, want.Absorption, want.Skill, want.Protection = 91, 92, [6]int32{want.Skill[0], 61, 62, 63, 64, 65}, [5]int32{71, 72, 73, 74, 75}
	if got := build(0, tail); !got.Derived.Present || tailFields(got) != want {
		t.Fatalf("with a stock weapon in the bag: %+v, want the map's %+v", tailFields(got), want)
	}
	// Armour derives nobody: its block goes on top of the map's words (UNIT-764).
	armors := wearArmors()
	armors[1].params[slotArmorAbsorption-1], armors[1].params[slotArmorAbsorption] = 9, 7
	table.Armors = armors
	coat, err := data.ResolveArmor("Arm3", table.Shapes, table.Materials, table.Armors)
	if err != nil {
		t.Fatal(err)
	}
	piece = coat.Code
	bare, dressed := build(0, none), build(1, none)
	defence, absorption := dressed.Defence-bare.Defence, dressed.Absorption-bare.Absorption
	if got := build(1, tail); defence == 0 || absorption == 0 || !got.Derived.Present || got.Defence != 91+defence || got.Absorption != 92+absorption {
		t.Fatalf("in stock armour of %d and %d: defence %d, absorption %d, want both on top of 91 and 92", defence, absorption, got.Defence, got.Absorption)
	}
}
