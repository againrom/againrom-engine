package secondshop

import (
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/sim"
)

type bagTestCollection map[int][]int32

func (c bagTestCollection) Len() int                   { return 128 }
func (c bagTestCollection) EntryParams(i int) []int32  { return c[i] }
func (c bagTestCollection) EntryRaw(int) []byte        { return nil }
func (c bagTestCollection) EntryDoubles(int) []float64 { return nil }

// TestBagUnitsRoundTrip codes each item kind as bag units and reads them
// back: the armour ID is material<<12|part<<8|class<<5|row, the enchanted
// spell a castspell effect and a book a teachspell effect.
func TestBagUnitsRoundTrip(t *testing.T) {
	tables := Tables{
		Armors:  bagTestCollection{7: {0, 0, 0, 0, 9}, 8: {0, 0, 0, 0, -1}},
		Shields: bagTestCollection{2: {0, 0, 0, 0, 2}},
		Weapons: bagTestCollection{4: {0, 0, 0, 0, 1}},
	}
	items := []Item{
		{Table: Armor, Row: 7, Class: 3, Material: 5, Count: 1, Price: 4000},
		{Table: Weapon, Row: 4, Class: 1, Material: 2, Effects: []sim.ItemEffect{{Kind: 41, Operand: 9 | 3<<16}}, Count: 1, Price: 7000},
		{Table: Shield, Row: 2, Class: 0, Material: 1, Count: 1, Price: 300},
		{Table: Magic, Row: 70, Count: 3, Price: 83},
		{Table: Book, Spell: 12, Count: 1, Price: 1500},
	}
	var bag []sim.ItemInstance
	for _, it := range items {
		units, ok := tables.Units(it)
		if !ok {
			t.Fatalf("%+v has no bag form", it)
		}
		bag = append(bag, units...)
	}
	if bag[0].Code != 5<<12|9<<8|3<<5|7 || bag[0].Kind != 1 || bag[1].Kind != 2 || bag[1].Effects[0] != (sim.ItemEffect{Kind: 41, Operand: 9 | 3<<16}) {
		t.Fatalf("armour %#04x kind %d, weapon %+v", bag[0].Code, bag[0].Kind, bag[1])
	}
	got, ok := Stacks(bag)
	if !ok || !reflect.DeepEqual(got, items) {
		t.Fatalf("stacks %+v, want %+v", got, items)
	}
	left, taken, stack, ok := TakeUnits(bag, 3)
	if !ok || len(taken) != 3 || len(left) != 4 || !reflect.DeepEqual(stack, items[3]) {
		t.Fatalf("take: %d left, %d taken, %+v", len(left), len(taken), stack)
	}
	// An armour row with no body part has no ID form.
	if _, ok := tables.Instance(Item{Table: Armor, Row: 8, Count: 1}); ok {
		t.Fatal("a row with part -1 was coded")
	}
	// Loss control: a unit with an identity the bag never writes is refused.
	bad := bag[0]
	bad.ObjectID = 7
	if _, ok := FromInstance(bad); ok {
		t.Fatal("a unit with an object identity decoded")
	}
	// A worn copy of each unit, with the fields the bag never writes, comes
	// back as the unit Instance wrote.
	for _, u := range bag {
		worn := u.Clone()
		worn.ObjectID, worn.Weight, worn.WeightPresent, worn.Kind = 7, 9, true, 3
		worn.Effects = append(worn.Effects, sim.ItemEffect{Kind: 7, Mode: 1})
		if got := Unit(worn); !reflect.DeepEqual(got, u) {
			t.Fatalf("the unit of %+v is %+v, want %+v", worn, got, u)
		}
	}
}

// bagTestDecode stands for the engine's item decoder: a weapon takes type
// 2, armour and a shield type 1, magic item 0x0e01 is a potion of type 3
// with a health payload, and 0x0e1c a scroll of type 4 casting spell 1.
func bagTestDecode(code uint16) sim.ItemInstance {
	out := sim.ItemInstance{Code: code}
	switch part := code >> 8 & 0xf; {
	case part == 1:
		out.Kind = 2
	case part >= 2 && part <= 12:
		out.Kind = 1
	case code == 0x0e01:
		out.Kind, out.Price, out.Effects = 3, 7, []sim.ItemEffect{{Kind: 6, Operand: 30}}
	case code == 0x0e1c:
		out.Kind, out.Price, out.Effects = 4, 50, []sim.ItemEffect{{Kind: 41, Operand: 1 | 50<<16}}
	}
	return out
}

// TestKeptUnitTakesAnEffectlessScrollHome takes home a scroll and a potion
// whose saved mission form holds no effects, as a save written before the
// decoder gave a scroll its spell holds them, as their bag forms, and still
// takes the scroll with its decoded spell and refuses one with another
// spell. Fails when the arrival asks an effect-less unit for the decoder's
// effects.
func TestKeptUnitTakesAnEffectlessScrollHome(t *testing.T) {
	spell := []sim.ItemEffect{{Kind: 41, Operand: 1 | 50<<16}}
	for _, tc := range []struct {
		in, want sim.ItemInstance
	}{
		{sim.ItemInstance{Code: 0x0e1c, Kind: 4, Price: 50000}, sim.ItemInstance{Code: 0x0e1c, Kind: 4, Price: 50000}},
		{sim.ItemInstance{Code: 0x0e1c, Kind: 4, Price: 100, Effects: spell}, sim.ItemInstance{Code: 0x0e1c, Kind: 4, Price: 100}},
		{sim.ItemInstance{Code: 0x0e01, Kind: 3, Price: 20}, sim.ItemInstance{Code: 0x0e01, Kind: 3, Price: 20}},
	} {
		if got, ok := KeptUnit(tc.in, bagTestDecode); !ok || !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("KeptUnit(%+v) = %+v, %v; want %+v", tc.in, got, ok, tc.want)
		}
	}
	for _, in := range []sim.ItemInstance{
		{Code: 0x0e1c, Kind: 4, Price: 100, Effects: []sim.ItemEffect{{Kind: 41, Operand: 2 | 50<<16}}},
		{Code: 0x0e1c, Kind: 3, Price: 100},
	} {
		if got, ok := KeptUnit(in, bagTestDecode); ok {
			t.Fatalf("KeptUnit(%+v) kept it as %+v", in, got)
		}
	}
}

// TestMissionUnitTakesTheDecodersForm gives a bought potion the decoder's
// type and payload at its own price, and keeps an enchanted weapon's
// castspell. Fails when the mission form is the bag form.
func TestMissionUnitTakesTheDecodersForm(t *testing.T) {
	potion := MissionUnit(sim.ItemInstance{Code: 0x0e01, Price: 20}, bagTestDecode)
	if want := (sim.ItemInstance{Code: 0x0e01, Kind: 3, Price: 20, Effects: []sim.ItemEffect{{Kind: 6, Operand: 30}}}); !reflect.DeepEqual(potion, want) {
		t.Fatalf("the potion's mission form is %+v, want %+v", potion, want)
	}
	cast := []sim.ItemEffect{{Kind: 41, Operand: 9 | 2<<16}}
	weapon := MissionUnit(sim.ItemInstance{Code: 0x2101, Kind: 2, Price: 40, Effects: cast}, bagTestDecode)
	if want := (sim.ItemInstance{Code: 0x2101, Kind: 2, Price: 40, Effects: cast}); !reflect.DeepEqual(weapon, want) {
		t.Fatalf("the weapon's mission form is %+v, want %+v", weapon, want)
	}
}

// TestKeptUnitLosesNothing takes home a unit its bag form's mission form
// gives back, with the weight a mission derives, a found potion among them,
// and refuses one that would lose a price, an effect or a binding. Fails
// when KeptUnit takes every Unit with a bag form, or compares the unit with
// its bag form instead of its mission form.
func TestKeptUnitLosesNothing(t *testing.T) {
	cast := []sim.ItemEffect{{Kind: 41, Operand: 9 | 2<<16}}
	both := []sim.ItemEffect{{Kind: 41, Operand: 9 | 2<<16}, {Kind: 7}}
	// The Gold Crown a map's type-9 record gives five effects.
	crown := sim.ItemInstance{Code: 0x46c6, Kind: 1, Price: 9999999, Effects: []sim.ItemEffect{{Kind: 25, Operand: 70}, {Kind: 23, Operand: 70}, {Kind: 2, Operand: 10}, {Kind: 16, Operand: 10}, {Kind: 1, Operand: 1000000}}}
	for _, tc := range []struct {
		in, want sim.ItemInstance
	}{
		{sim.ItemInstance{Code: 0x2101, Kind: 2, Price: 40, Weight: 9, WeightPresent: true, Effects: cast}, sim.ItemInstance{Code: 0x2101, Kind: 2, Price: 40, Effects: cast}},
		{sim.ItemInstance{Code: 0x4201, Kind: 1, Price: 15}, sim.ItemInstance{Code: 0x4201, Kind: 1, Price: 15}},
		{sim.ItemInstance{Code: 0x0e8c, Price: 1500, Effects: []sim.ItemEffect{{Kind: 42, Operand: 12}}}, sim.ItemInstance{Code: 0x0e01, Kind: 5, Price: 1500, Effects: []sim.ItemEffect{{Kind: 42, Operand: 12}}}},
		{sim.ItemInstance{Code: 0x0e01, Kind: 3, Price: 20, Effects: []sim.ItemEffect{{Kind: 6, Operand: 30}}}, sim.ItemInstance{Code: 0x0e01, Kind: 3, Price: 20}},
		{crown, crown},
		// A piece keeps its castspell beside its other effects.
		{sim.ItemInstance{Code: 0x5321, Kind: 1, Price: 80, Effects: both}, sim.ItemInstance{Code: 0x5321, Kind: 1, Price: 80, Effects: both}},
		// Equipment keeps a price below 0 and one past the cap (R2-ENGINE-2337).
		{sim.ItemInstance{Code: 0x2101, Kind: 2, Price: -40, Effects: cast}, sim.ItemInstance{Code: 0x2101, Kind: 2, Price: -40, Effects: cast}},
		{sim.ItemInstance{Code: 0x2101, Kind: 2, Price: 30_000_000, Effects: cast}, sim.ItemInstance{Code: 0x2101, Kind: 2, Price: 30_000_000, Effects: cast}},
	} {
		if got, ok := KeptUnit(tc.in, bagTestDecode); !ok || !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("KeptUnit(%+v) = %+v, %v; want %+v", tc.in, got, ok, tc.want)
		}
	}
	for _, in := range []sim.ItemInstance{
		{Code: 0x0e4d, Price: -1},
		{Code: 0x5321, Kind: 1, Price: 80, Effects: append(both, sim.ItemEffect{Kind: 41, Operand: 1 | 2<<16})},
		{Code: 0x5321, Kind: 1, Price: 80, Effects: []sim.ItemEffect{{Kind: 41, Mode: 1, Operand: 9 | 2<<16}}},
		{Code: 0x0e01, Kind: 3, Price: 20, Effects: []sim.ItemEffect{{Kind: 6, Operand: 50}}},
		{Code: 0x0e01, Price: 20, Effects: cast},
		{ObjectID: 3, Code: 0x2101, Kind: 2, Price: 40},
	} {
		if got, ok := KeptUnit(in, bagTestDecode); ok {
			t.Fatalf("KeptUnit(%+v) kept it as %+v", in, got)
		}
	}
}

// TestUnitTakesTheBagForm puts worn items into the bag's form: a bag unit is
// kept as it is, and a worn item built from a row loses the fields the bag
// does not keep and takes the type byte of its part.
func TestUnitTakesTheBagForm(t *testing.T) {
	book := sim.ItemInstance{Code: 0x0e01, Kind: 5, Price: 1500, Effects: []sim.ItemEffect{{Kind: 42, Operand: 12}}}
	if got := Unit(book); !reflect.DeepEqual(got, book) {
		t.Fatalf("the book unit became %+v", got)
	}
	for _, tc := range []struct {
		in   sim.ItemInstance
		kind uint8
	}{
		{sim.ItemInstance{ObjectID: 3, Code: 0x2101, Kind: 1, Price: 40, Weight: 9, WeightPresent: true}, 2},
		{sim.ItemInstance{Code: 0x4201, Kind: 1, Price: 15}, 1},
		{sim.ItemInstance{Code: 0x5321, Kind: 3, Price: 80, Effects: []sim.ItemEffect{{Kind: 41, Operand: 9 | 2<<16}, {Kind: 7}}}, 1},
	} {
		got := Unit(tc.in)
		if got.Code != tc.in.Code || got.Kind != tc.kind || got.Price != tc.in.Price || got.ObjectID != 0 || got.WeightPresent {
			t.Fatalf("Unit(%+v) = %+v, want kind %d", tc.in, got, tc.kind)
		}
		if _, ok := FromInstance(got); !ok {
			t.Fatalf("Unit(%+v) = %+v has no bag form", tc.in, got)
		}
	}
	want := []sim.ItemEffect{{Kind: 41, Operand: 9 | 2<<16}, {Kind: 7}}
	if got := Unit(sim.ItemInstance{Code: 0x5321, Effects: append(slices.Clone(want), sim.ItemEffect{Kind: 41, Operand: 1 | 2<<16})}); !reflect.DeepEqual(got.Effects, want) {
		t.Fatalf("the enchanted armour's effects are %+v, want its first castspell and the other effect", got.Effects)
	}
}

type namedMagicTestCollection map[int]string

func (c namedMagicTestCollection) Len() int                   { return 128 }
func (c namedMagicTestCollection) EntryParams(int) []int32    { return nil }
func (c namedMagicTestCollection) EntryRaw(int) []byte        { return nil }
func (c namedMagicTestCollection) EntryDoubles(int) []float64 { return nil }
func (c namedMagicTestCollection) EntryName(i int) string     { return c[i] }

// TestItemTypeAndIDFollowClaim checks R2-ENGINE-2670 IDs, types and old saves.
func TestItemTypeAndIDFollowClaim(t *testing.T) {
	tables := Tables{
		Weapons: bagTestCollection{4: {0, 0, 0, 0, 1}},
		Shields: bagTestCollection{2: {0, 0, 0, 0, 2}},
		MagicItems: namedMagicTestCollection{
			1:  "Book Fire",
			6:  "Scroll Fire Arrow",
			35: "SuperScroll Fire Arrow",
			40: "Big Potion",
			41: "Ring of Speed",
			70: "Potion Big Healing",
		},
	}
	for _, tc := range []struct {
		name     string
		item     Item
		wantCode uint16
		wantKind uint8
	}{
		{"weapon", Item{Table: Weapon, Material: 2, Class: 1, Row: 4, Price: 100}, 2<<12 | 1<<8 | 1<<5 | 4, 2},
		{"shield", Item{Table: Shield, Material: 5, Class: 3, Row: 2, Price: 200}, 5<<12 | 2<<8 | 3<<5 | 2, 1},
		{"potion row >= 32", Item{Table: Magic, Row: 70, Price: 83}, 0x0e00 | 70, 3},
		{"book row", Item{Table: Magic, Row: 1, Price: 500}, 0x0e00 | 1, 5},
		{"scroll row", Item{Table: Magic, Row: 6, Price: 50}, 0x0e00 | 6, 4},
		{"superscroll row >= 32", Item{Table: Magic, Row: 35, Price: 250}, 0x0e00 | 35, 4},
		{"non-prefix Potion", Item{Table: Magic, Row: 40, Price: 10}, 0x0e00 | 40, 0},
		{"other magic row", Item{Table: Magic, Row: 41, Price: 10}, 0x0e00 | 41, 0},
	} {
		got, ok := tables.Instance(tc.item)
		if !ok || got.Code != tc.wantCode || got.Kind != tc.wantKind {
			t.Errorf("%s: Instance = (%#04x, kind %d, ok %v), want (%#04x, kind %d)", tc.name, got.Code, got.Kind, ok, tc.wantCode, tc.wantKind)
		}
		if key, ok := tables.NameKey(tc.item); !ok || key != tc.wantCode {
			t.Errorf("%s: NameKey = (%#04x, %v), want %#04x", tc.name, key, ok, tc.wantCode)
		}
		if _, ok := FromInstance(got); !ok {
			t.Errorf("%s: FromInstance refused new unit %+v", tc.name, got)
		}
	}
	// Old saves hold type 0 for shields and magic items.
	for _, old := range []sim.ItemInstance{
		{Code: 5<<12 | 2<<8 | 3<<5 | 2, Kind: 0, Price: 200},
		{Code: 0x0e00 | 70, Kind: 0, Price: 83},
	} {
		if _, ok := FromInstance(old); !ok {
			t.Errorf("FromInstance refused pre-fix unit %+v", old)
		}
	}
	for _, bad := range []sim.ItemInstance{
		{Code: 5<<12 | 2<<8 | 3<<5 | 2, Kind: 2, Price: 200},
		{Code: 0x0e00 | 70, Kind: 1, Price: 83},
		{Code: 2<<12 | 1<<8 | 1<<5 | 4, Kind: 1, Price: 100},
	} {
		if _, ok := FromInstance(bad); ok {
			t.Errorf("FromInstance accepted invalid kind %+v", bad)
		}
	}
}
