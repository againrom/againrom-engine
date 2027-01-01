package mapload

import (
	"reflect"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

type wordScale []string

func (s wordScale) Len() int                 { return len(s) }
func (s wordScale) EntryName(i int) string   { return s[i] }
func (wordScale) EntryDoubles(int) []float64 { return []float64{1, 1, 1, 1, 1, 1, 1, 1, 1} }

func TestCheatItemKeepsFactoryEffectsAndExactInstalledNames(t *testing.T) {
	table := sourceActorConstructorTable()
	table.MagicItems = consumableRows{{}, {"Potion Custom", "health=+30", 47}}
	table.Names = data.ItemNames{0x0101: "Named Blade", 0x0201: "Named Blade"}
	for _, tc := range []struct {
		name string
		code uint16
		kind uint8
	}{
		{"Common Iron Blade", 0x0101, 2},
		{"Common Iron Shield", 0x0201, 1},
		{"Common Iron Coat", 0x0701, 1},
		{"Potion Custom", 0x0e01, 3},
		{"Named Blade", 0x0101, 2},
	} {
		item, ok := CheatItem(tc.name, table)
		if !ok || item.Code != tc.code || item.Kind != tc.kind {
			t.Errorf("%q: %+v present=%t", tc.name, item, ok)
		}
		if tc.code != 0x0e01 && (item.SourceEquipment.Class == 0 || !item.WeightPresent || item.Weight != 2) {
			t.Errorf("%q: constructor metadata is absent: %+v", tc.name, item)
		}
	}
	item, ok := CheatItem("Common Iron Blade {defence=7,defence=9}", table)
	if !ok || !reflect.DeepEqual(item.Effects, []sim.ItemEffect{{Kind: 15, Operand: 7}, {Kind: 15, Operand: 9}}) {
		t.Fatalf("equipment effects: %+v present=%t", item, ok)
	}
	if kind, typ, tier := unitFamily(&Table{Units: ghostResistanceCollection{{}, {name: "Orc_Shaman.3"}, {name: "Odd_One"}}}, 1); kind != "orc" || typ != "orc_shaman" || tier != 3 {
		t.Errorf("Orc_Shaman.3 is %q %q %d", kind, typ, tier)
	}
	families := &Table{Units: ghostResistanceCollection{{}, {name: "Odd_One"}, {name: "Wolf.1"}},
		Humans: ghostResistanceCollection{{}, {name: "NPC14_1"}}}
	families.Mods.Creatures = map[int]ModCreature{2: NewModCreature("white", "Wolf.1", "other", "hound", 3)}
	if kind, typ, tier := unitFamily(families, 2); kind != "hound" || typ != "white" || tier != 3 ||
		NewModCreature("white", "Wolf.1", "other", "", 3).Kind != "wolf" || NewModCreature("white", "Wolf.1", "", "", 3).Kind != "white" {
		t.Fatal(kind, typ, tier)
	}
	for _, pair := range [][2]string{{"kind", "hound"}, {"type", "white"}, {"kind", "odd_one"}, {"kind", "druid"}, {"type", "druid_male3"}, {"type", "npc14_1"}} {
		if !KnownUnitWord(families, pair[0], pair[1]) || KnownUnitWord(families, pair[0], pair[1]+"_typo") {
			t.Error(pair)
		}
	}
	people := scriptWords{table: families}
	for row, want := range []string{"", "npc14_1", ""} {
		if kind, typ, tier := people.Family(row, true); kind != "human" || typ != want || tier != 0 {
			t.Error("person", row, kind, typ, tier)
		}
	}
	potion, ok := CheatItem("Potion Custom", table)
	if !ok || potion.Price != 47 || !reflect.DeepEqual(potion.Effects, []sim.ItemEffect{{Kind: 6, Operand: 30}}) {
		t.Fatalf("potion payload: %+v present=%t", potion, ok)
	}
	for _, name := range []string{"", "potion custom", "unknown", "Common Iron Blade {unknown=7}", strings.Repeat("x", 4097)} {
		if _, ok := CheatItem(name, table); ok {
			t.Errorf("unsupported item name accepted: %q", name)
		}
	}
	// The word of each item reads back as the item, whatever the install shows.
	words := scriptWords{table: table}
	for _, name := range []string{"Common Iron Blade", "Common Iron Shield", "Common Iron Coat", "Potion Custom", "Common Iron Blade {defence=7,defence=9}"} {
		item, _ := CheatItem(name, table)
		word := words.ItemWord(&item)
		back, read := CheatItem(word, table)
		named, known := words.Named(word)
		if word == "" || !read || !known || !words.Same(&item, &back) || !words.Same(&item, &named) {
			t.Errorf("%q has the word %q, read %t %+v", name, word, read, back)
		}
	}
	if _, known := words.Named("Named Blade"); known {
		t.Error("a script knows a shown name, which differs by language")
	}
	pieces := sourceActorConstructorTable()
	pieces.Shapes, pieces.Materials = wordScale{"Common", "Uncommon"}, wordScale{"Iron", "Leather", "Wood", 15: "None"}
	pieces.Shields = ghostResistanceCollection{{}, {name: "Small", params: []int32{0, 0, 0, 2, 0, 0, 0, 0, 0, 7, 3}}, {name: "Wooden Small", params: []int32{0, 0, 0, 2, 0, 0, 0, 0, 0, 7, 3}}}
	pieces.Armors = ghostResistanceCollection{{}, {name: "Soft Helm", params: []int32{0, 0, 0, 2, 6, 0, 0, 0, 0, 7, 3}}}
	pieces.MagicItems = consumableRows{{}, {"Potion Custom", "health=+30", 47}, {"Book Custom", "health=+5", 9}}
	words = scriptWords{table: pieces}
	defence := []sim.ItemEffect{{Kind: 15, Operand: 7}}
	for _, tc := range []struct {
		material, class, shape, row int
		effects                     []sim.ItemEffect
		word                        string
	}{
		{0, 1, 0, 1, nil, "Iron Blade"},
		{0, 1, 1, 1, defence, "Uncommon Iron Blade {defence=7}"},
		{15, 1, 0, 1, nil, "Blade"},
		{0, 2, 0, 1, nil, "Iron Small Shield"},
		{2, 2, 0, 2, nil, "Wood Small Shield"},
		{1, 6, 0, 1, defence, "Leather Helm {defence=7}"},
		{0, 14, 0, 2, []sim.ItemEffect{{Kind: sim.ItemEffectTeach, Operand: 5}}, "Book Custom"},
		{0, 14, 0, 1, nil, "Potion Custom"},
	} {
		item := sim.ItemInstance{Code: uint16(data.ComposeItemCode(tc.material, tc.class, tc.shape, tc.row)), Effects: tc.effects}
		named, known := words.Named(tc.word)
		if word := words.ItemWord(&item); word != tc.word || !known || !words.Same(&item, &named) {
			t.Errorf("%#x has the word %q, want %q; that names %+v, %t", item.Code, word, tc.word, named, known)
		}
	}
	table.UnitKeys, table.SpellArms, table.FreshPlayers = ServerUnitKeys, SecondGameSpellArms, NoFreshPlayers
	if second, ok := CheatItem("Potion Custom", table); !ok || !reflect.DeepEqual(second, potion) {
		t.Fatalf("second-game item name = %+v, %t; want the shared factory's item", second, ok)
	}
}

func cheatActorParams(width int, values map[int]int32) []int32 {
	params := make([]int32, width)
	for i := range params {
		params[i] = -1
	}
	for i, value := range values {
		params[i] = value
	}
	return params
}

func TestCheatItemMatchesExactInstalledCP866Alias(t *testing.T) {
	table := sourceActorConstructorTable()
	raw := "\xac\xa5\xe7"
	table.Names = data.ItemNames{0x0101: raw, 0x0201: raw}
	item, ok := CheatItem(raw, table)
	if !ok || item.Code != 0x0101 || item.SourceEquipment.Class == 0 || !item.WeightPresent || item.Weight != 2 {
		t.Fatalf("raw alias did not construct the first exact installed name: %+v found=%t", item, ok)
	}
	for _, name := range []string{"меч", "\x8c\xa5\xe7"} {
		if _, ok := CheatItem(name, table); ok {
			t.Fatalf("factory changed alphabet or case for %q", name)
		}
	}
	if table.Names[0x0101] != raw || table.Names[0x0201] != raw {
		t.Fatal("lookup changed the installed byte alphabet")
	}
}

func cheatActorTable() *Table {
	table := sourceActorConstructorTable()
	table.Units = ghostResistanceCollection{
		{},
		{name: "First Creature", params: cheatActorParams(38, map[int]int32{0: 23, 4: 40, 29: 64, 30: 2})},
		{name: "Named Creature", params: cheatActorParams(38, map[int]int32{0: 23, 4: 80, 29: 64, 30: 2}), strings: []string{"Common Iron Blade"}},
	}
	table.Humans = ghostResistanceCollection{
		{},
		{name: "First Person", params: cheatActorParams(26, map[int]int32{0: 10, 16: 7, 17: 1, 18: 0, 24: 100})},
		{name: "Named Person", params: cheatActorParams(26, map[int]int32{0: 30, 16: 7, 17: 2, 18: 0, 24: 100}), strings: []string{"Common Iron Blade", "Common Iron Shield"}},
		{name: "Third Person", params: cheatActorParams(26, map[int]int32{0: 10, 16: 9, 17: 1, 18: 0, 24: 100})},
		{name: "Fourth Person", params: cheatActorParams(26, map[int]int32{0: 10, 16: 9, 17: 1, 18: 0, 24: 100})},
		// The row every person of a hero type is defined by.
		{name: "Hero Row", params: cheatActorParams(26, map[int]int32{0: 10, 16: 33, 17: 1, 18: 0, 24: 100})},
	}
	return table
}

func TestDeclareSpellCreaturesIncludesEveryRaiseTemplate(t *testing.T) {
	table := cheatActorTable()
	table.SpellArms = SecondGameSpellArms
	rows := ghostResistanceCollection{{}}
	for i, name := range sim.RaisedCreatureNames() {
		rows = append(rows, ghostResistanceEntry{name: name, params: cheatActorParams(38, map[int]int32{0: int32(23 + i), 4: int32(40 + i), 29: int32(64 + i), 30: 2})})
	}
	table.Units = rows
	w, err := sim.NewWorld(1, sim.Bounds{Width: 40, Height: 40}, sim.ModeCanonical, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	declareSpellCreatures(w, table, DifficultyNormal)
	got := w.SpellCreatures()
	if len(got) != 3 {
		t.Fatalf("raise templates=%d", len(got))
	}
	for i, c := range got {
		if c.Name != sim.RaisedCreatureNames()[i] || c.Actor.ActorLoad.Source.Class != 1 || c.Actor.ActorLoad.Source.Stats[0] != uint16(23+i) || c.Actor.MaxHP != int32(40+i) {
			t.Fatalf("template %d lost its Units row", i)
		}
	}
}

func TestCheatActorUsesItsExactRowAndCompleteConstructor(t *testing.T) {
	table := cheatActorTable()
	for _, tc := range []struct {
		name     string
		hero     bool
		humanoid bool
		typeID   int32
		body     uint16
		face     uint8
	}{
		{"Named Creature", false, false, 64, 23, 2},
		{"Named Creature", true, false, 64, 23, 2},
		{"Named Person", false, true, 7, 30, 2},
		{"Named Person", true, true, sim.HeroTypeID(false, false), 30, 2},
	} {
		t.Run(tc.name+fmtBool(tc.hero), func(t *testing.T) {
			e, pack, worn, err := CheatActor(tc.name, tc.hero, table, DifficultyNormal)
			if err != nil {
				t.Fatal(err)
			}
			if e.Humanoid != tc.humanoid || e.TypeID != tc.typeID || e.SourceBinding.TokenRow != 2 || e.SourceBinding.Face != tc.face || e.ActorLoad.Source.Stats[0] != tc.body {
				t.Fatalf("exact definition metadata: %+v", e)
			}
			if !e.ActorLoad.Present || !e.ActorLoad.ContainerPresent || e.ActorLoad.Source.Class == 0 || e.NativeBasis.HasValues() {
				t.Fatal("constructor has competing or missing source basis", e)
			}
			if err := e.SourceBinding.Validate(e); err != nil {
				t.Fatal(err)
			}
			if worn[0].Code != 0x0101 || worn[0].SourceEquipment.Class == 0 || !worn[0].WeightPresent {
				t.Fatal("ordinary worn weapon is missing", worn)
			}
			if e.Load != int32(e.ActorLoad.OwnWeight)+e.ActorLoad.Accumulator/2 || e.ActorLoad.Source.Stats[6] != uint16(e.Load) {
				t.Fatalf("constructor load does not carry its stock: %d %+v %v", e.Load, e.ActorLoad, pack)
			}
			if !tc.humanoid && (e.HP != 80 || e.MaxHP != 80) {
				t.Fatalf("duplicate type selected another row: HP=%d/%d", e.HP, e.MaxHP)
			}
		})
	}
	for _, tc := range []struct {
		name string
		hero bool
		diff Difficulty
	}{
		{"", false, DifficultyNormal},
		// A hero under a name no row holds is built (HERO-163, UNIT-741).
		{"named person", false, DifficultyNormal},
		{"unknown", false, DifficultyNormal},
		{"Named Creature", false, 0},
	} {
		if _, _, _, err := CheatActor(tc.name, tc.hero, table, tc.diff); err == nil {
			t.Errorf("unsupported actor accepted: %+v", tc)
		}
	}
	// A second-game placement resolves its row by the server id column. Both
	// persons carry server id 100; the named row is the one built. A creature
	// row too short to hold a server id cannot be keyed.
	table.UnitKeys, table.SpellArms, table.FreshPlayers = ServerUnitKeys, SecondGameSpellArms, NoFreshPlayers
	e, _, _, err := CheatActor("Named Person", true, table, DifficultyNormal)
	if err != nil || !e.Humanoid || e.SourceBinding.TokenRow != 2 || e.ActorLoad.Source.Stats[0] != 30 {
		t.Fatalf("second-game person = row %d body %d humanoid %t, %v; want the named row", e.SourceBinding.TokenRow, e.ActorLoad.Source.Stats[0], e.Humanoid, err)
	}
	if _, _, _, err := CheatActor("Named Creature", false, table, DifficultyNormal); err == nil {
		t.Fatal("second-game creature without a server id accepted")
	}
	// The creature built by server id carries its type as its class, the key
	// its figure is drawn by.
	table.Units = ghostResistanceCollection{
		{},
		{name: "Named Creature", params: cheatActorParams(56, map[int]int32{0: 23, 4: 80, 29: 64, 30: 2, 55: 300})},
	}
	if c, _, _, err := CheatActor("Named Creature", false, table, DifficultyNormal); err != nil || c.Class != 64 || c.TypeID != 64 {
		t.Fatalf("second-game creature class %d type %d, %v; want class 64 beside type 64", c.Class, c.TypeID, err)
	}
}

func TestCheatActorPrefersUnitsForSharedNamesAndHeroFlag(t *testing.T) {
	table := cheatActorTable()
	units := table.Units.(ghostResistanceCollection)
	humans := table.Humans.(ghostResistanceCollection)
	units[2].name, humans[2].name = "Shared Name", "Shared Name"
	for _, hero := range []bool{false, true} {
		e, _, _, err := CheatActor("Shared Name", hero, table, DifficultyNormal)
		if err != nil {
			t.Fatal(err)
		}
		if e.Humanoid || e.TypeID != 64 || e.ActorLoad.Source.Class != 1 || e.SourceBinding.ActorClass() != 1 || e.SourceBinding.TokenRow != 2 || e.HP != 80 || e.ActorLoad.Source.Stats[0] != 23 {
			t.Fatalf("hero=%t selected Human or changed the Units constructor: %+v", hero, e)
		}
	}

	// A script names a row or a type with its tier, a creature before a person.
	table = cheatActorTable()
	units = table.Units.(ghostResistanceCollection)
	units[1].name, units[2].name = "Orc_Bow", "Orc_Bow.3"
	table.Humans.(ghostResistanceCollection)[1].name = "Orc_Bow"
	words := NewScriptWords(table)
	for _, tc := range []struct {
		name    string
		tier    int32
		tiered  bool
		row     string
		refused string
		health  int32
	}{
		{"orc_bow", 0, false, "Orc_Bow", "", 40},
		{"ORC BOW.3", 0, false, "Orc_Bow.3", "", 80},
		{"orc_bow", 3, true, "Orc_Bow.3", "", 80},
		{"Orc_Bow.3", 3, true, "Orc_Bow.3", "", 80},
		{"orc_bow", 1, true, "Orc_Bow", "", 40},
		{"orc_bow", 2, true, "", "no tier 2", 0},
		{"named person", 0, false, "Named Person", "", 100},
		{"named person", 2, true, "", "no tier 2", 0},
		{"Hero Row", 0, false, "", "no unit is called", 0},
		{"orc_shaman", 0, false, "", "no unit is called", 0},
		{"", 0, false, "", "no unit is called", 0},
	} {
		c, err := words.Creature(rules.UnitName{Name: tc.name, Tier: tc.tier, Tiered: tc.tiered})
		if tc.refused != "" {
			if err == nil || !strings.Contains(err.Error(), tc.refused) {
				t.Errorf("%q %d: %v, want %q", tc.name, tc.tier, err, tc.refused)
			}
			continue
		}
		want, wantErr := CheatCreature(tc.row, false, table, DifficultyNormal)
		if err != nil || wantErr != nil || !reflect.DeepEqual(c, want) || tc.health != 100 && c.Actor.MaxHP != tc.health {
			t.Errorf("%q %d: %+v %v", tc.name, tc.tier, c, err)
		}
	}

	// The key decides between rows of one name.
	table = cheatActorTable()
	table.Units.(ghostResistanceCollection)[2].name = "First Creature"
	table.Mods.Creatures = map[int]ModCreature{1: {Key: "pet_one", Kind: "pet", Face: 1}, 2: {Key: "pet_two", Kind: "pet", Face: 1}}
	words = NewScriptWords(table)
	for key, health := range map[string]int32{"pet_one": 40, "pet_two": 80} {
		if c, err := words.Creature(rules.UnitName{Name: key}); err != nil || c.Actor.MaxHP != health {
			t.Errorf("%s: %d health, want %d (%v)", key, c.Actor.MaxHP, health, err)
		}
	}
}

func TestCheatActorFallsBackToHumansWhenUnitTypeIsZero(t *testing.T) {
	table := cheatActorTable()
	units := table.Units.(ghostResistanceCollection)
	humans := table.Humans.(ghostResistanceCollection)
	units[2].name, humans[2].name = "Shared Name", "Shared Name"
	units[2].params[29] = 0
	for _, hero := range []bool{false, true} {
		e, _, _, err := CheatActor("Shared Name", hero, table, DifficultyNormal)
		if err != nil {
			t.Fatal(err)
		}
		// The word hero builds the row in constructor mode 1 (HERO-252).
		want := int32(7)
		if hero {
			want = sim.HeroTypeID(false, false)
		}
		if !e.Humanoid || e.TypeID != want || e.ActorLoad.Source.Class != 2 || e.SourceBinding.ActorClass() != 2 || e.SourceBinding.TokenRow != 2 || e.ActorLoad.Source.Stats[0] != 30 {
			t.Fatalf("hero=%t did not take the type-zero Human fallback: %+v", hero, e)
		}
	}
}

// A name finds its row wherever the row stands in the table and however the
// name writes its spaces.
func TestANameFindsARowPastAByteInEitherSpelling(t *testing.T) {
	table := cheatActorTable()
	people := make(ghostResistanceCollection, 300)
	copy(people, table.Humans.(ghostResistanceCollection))
	people[290] = people[3]
	people[290].name = "Far_Person.2"
	table.Humans = people
	table.MagicItems = consumableRows{{}, {"Potion Custom", "health=+30", 47}}
	for _, name := range []string{"Far_Person.2", "Far Person.2"} {
		e, _, _, err := CheatActor(name, false, table, DifficultyNormal)
		if err != nil || !e.Humanoid || e.SourceBinding.TokenRow != 290 {
			t.Errorf("%q: row %d humanoid %t, %v; want the person of row 290", name, e.SourceBinding.TokenRow, e.Humanoid, err)
		}
	}
	for _, name := range []string{"Potion_Custom", "Potion Custom"} {
		if item, ok := CheatItem(name, table); !ok || item.Code != 0x0e01 || MagicItemRowByName(table, name) != 1 {
			t.Errorf("%q: item %#x found=%t, want the potion of row 1", name, item.Code, ok)
		}
	}
}

func fmtBool(value bool) string {
	if value {
		return "/hero"
	}
	return "/ordinary"
}

func TestCheatActorCanSummonAndColdLoadWithoutNativeBacking(t *testing.T) {
	for _, tc := range []struct {
		name string
		hero bool
	}{
		{"Named Creature", false},
		{"Named Creature", true},
		{"Named Person", false},
		{"Named Person", true},
	} {
		t.Run(tc.name+fmtBool(tc.hero), func(t *testing.T) {
			e, pack, worn, err := CheatActor(tc.name, tc.hero, cheatActorTable(), DifficultyNormal)
			if err != nil {
				t.Fatal(err)
			}
			e.Owner = sim.SelfSlot
			w, err := sim.NewWorld(Seed, sim.Bounds{Width: 40, Height: 40}, sim.ModeCanonical, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			BindSourceDerive(w)
			id, err := w.CheatSummon(e, pack, worn, 20, 20)
			if err != nil {
				t.Fatal(err)
			}
			live, found := w.Entity(id)
			if !found || live.ActorLoad.Source.Class == 0 {
				t.Fatal("summon did not retain its source constructor")
			}
			form, err := w.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			var cold sim.World
			if err := cold.UnmarshalBinary(form); err != nil {
				t.Fatal(err)
			}
			restored, found := cold.Entity(id)
			if !found || restored.ActorLoad.Source != live.ActorLoad.Source || restored.SourceBinding != live.SourceBinding || restored.NativeClass != (sim.NativeClass{}) || restored.NativeTraining != (sim.NativeTraining{}) || cold.Hash() != w.Hash() {
				t.Fatal("cold load changed source constructor or retained competing native backing")
			}
			held, _ := cold.CarriedStacks(id)
			equipped, _ := cold.EquippedItems(id)
			if !reflect.DeepEqual(held, pack) || !reflect.DeepEqual(equipped, worn) {
				t.Fatal("cold load changed constructor inventory or equipment")
			}
		})
	}
}

func TestCheatActorWithoutSpellsHasNoBook(t *testing.T) {
	for _, name := range []string{"Named Creature", "Named Person"} {
		e, _, _, err := CheatActor(name, false, cheatActorTable(), DifficultyNormal)
		if err != nil {
			t.Fatal(err)
		}
		if e.KnownSpells != 0 || e.Book.State != sim.BookAbsent || e.Book.WirePresent(e.KnownSpells) || e.ActorLoad.Source.HasSpellbook {
			t.Fatalf("%s: known %#x, book state %d, source spellbook flag %v", name, e.KnownSpells, e.Book.State, e.ActorLoad.Source.HasSpellbook)
		}
	}
}

func TestCheatCreatureKeepsOrdinaryDifficulty(t *testing.T) {
	for _, tc := range []struct {
		diff Difficulty
		hp   int32
	}{
		{DifficultyEasy, 52}, {DifficultyNormal, 80}, {DifficultyHard, 120},
	} {
		e, _, _, err := CheatActor("Named Creature", false, cheatActorTable(), tc.diff)
		if err != nil || e.HP != tc.hp || e.MaxHP != tc.hp || e.ActorLoad.Source.Stats[8] != uint16(tc.hp) {
			t.Errorf("difficulty %d: HP=%d/%d err=%v, want %d", tc.diff, e.HP, e.MaxHP, err, tc.hp)
		}
	}
}

// An installed Terrain cost table builds cell planes on a mission World; the
// summon's scratch World has no terrain and must still construct the actor.
// Loss control: the same scratch map under that table refuses its planes.
func TestCheatActorBuildsUnderAnInstalledCostTable(t *testing.T) {
	table := cheatActorTable()
	costs := [11]byte{255, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8}
	table.TerrainCosts = &costs
	if _, _, _, err := CheatActor(table.Units.EntryName(2), false, table, DifficultyNormal); err != nil {
		t.Fatal(err)
	}
	if terrain := Planes(&alm.Map{Width: 40, Height: 40}, table); terrain.BaseFault == nil {
		t.Fatal("a map without terrain built installed planes")
	}
}

func TestSummonedHeroWithoutARowOrUnderAHeroName(t *testing.T) {
	table := cheatActorTable()
	rows := table.Humans.(ghostResistanceCollection)
	table.Humans = append(rows, ghostResistanceEntry{name: "Man_Named",
		params: cheatActorParams(26, map[int]int32{0: 30, 16: 7, 17: 2, 18: 0, 24: 100}), strings: []string{"Common Iron Blade"}})
	if _, _, _, err := CheatActor("Nobody", false, table, DifficultyNormal); err == nil {
		t.Fatal("a name with no row built a person without the word hero")
	}
	for _, tc := range []struct {
		name   string
		hero   bool
		female bool
		row    uint16
	}{{"Nobody", true, true, 0}, {"Hero_Named", false, false, uint16(len(rows))}} {
		e, _, worn, err := CheatActor(tc.name, tc.hero, table, DifficultyNormal)
		if err != nil {
			t.Fatal(tc.name, err)
		}
		if !e.Humanoid || e.TypeID != sim.HeroTypeID(false, tc.female) || e.SourceBinding.TokenRow != tc.row || worn[0].Code != 0 {
			t.Fatalf("%s: type %d row %d worn %+v", tc.name, e.TypeID, e.SourceBinding.TokenRow, worn[0])
		}
		if _, ok := SummonedHero(tc.name, table); !ok {
			t.Fatal(tc.name, "no roster member")
		}
	}
}
