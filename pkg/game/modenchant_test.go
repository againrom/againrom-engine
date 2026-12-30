package game

import (
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

func enchantTable() *mapload.Table {
	table := forgeTable()
	table.Shapes.(fixtureScale).doubles[0][8] = 12
	magic := table.Magic.(*fixtureCollection)
	for _, kind := range []int{2, 15, 44} {
		magic.names[kind] = sim.WornEffectOf(uint8(kind)).Word
		magic.params[kind] = []int32{2, 1, 100, 3, int32(kind)}
	}
	magic.params[2][2] = 5
	magic.params[15][1] = 2
	magic.params[sim.ItemEffectCast][2] = 0
	return table
}

func enchantTown(t *testing.T) (*FrontEnd, *townScreen) {
	t.Helper()
	f, s := shopRoom(t, nil)
	f.Table = enchantTable()
	townPotionMember(&f.Carried[0], f.Table)
	dagger, ok := mapload.ItemByWord("Iron Dagger", f.Table)
	if !ok {
		t.Fatal("no dagger")
	}
	carry := f.Carried[0].Carry
	carry.Equipped[0], carry.EquippedItems[0] = dagger.Code, dagger
	return f, s
}

func enchantPress(t *testing.T, s *townScreen, i int, base, body string) string {
	t.Helper()
	entry := townCommandEntry(t, base, body)
	view := modui.View{Snapshot: s.memberValues(s.sess.Carried[i], i).Snapshot}
	page, err := entry.Fill(view)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := entry.Press(view, page.Children[0], -1, modui.Press{State: s.ModAct(), Word: func(key string) string { return key }})
	if err != nil {
		t.Fatal(body, err)
	}
	return strings.Join(answer.Messages, "")
}

func emberThing(t *testing.T, table *mapload.Table, piece sim.ItemInstance) mapload.Thing {
	t.Helper()
	table.Mods.Things = new(mapload.Things)
	thing, err := table.Mods.Things.Add(mapload.Thing{Key: "ember", Name: "Ember", Code: mapload.CodeOf(piece),
		Effects: []sim.ItemEffect{{Kind: 2, Operand: 2}}}, 1, func(data.ItemCode) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if table.Names == nil {
		table.Names = data.ItemNames{}
	}
	table.Names[thing.Face] = thing.Name
	return thing
}

func TestWornEnchantments(t *testing.T) {
	f, s := enchantTown(t)
	book := mapload.NewScriptWords(f.Table)
	w, e := unitBlow(t, 1)
	w.SetScriptWords(book)
	const questions = `    choices = enchant_choices(item)
    if len(choices) != 3 or choices[0].word != "body" or choices[0].value != 0 or choices[0].limit != 5: fail("choices")
    if choices[1].word != "defence" or choices[1].minimum != 2: fail("minimum")
    if enchanted(item,"body",6) or enchanted(item,"defence",1) or enchanted(item,"castspell",1): fail("bounds")
    if enchanted(item,"body",1,replace="mind") or enchanted(find_item("Iron Dagger"),"body",1): fail("source")
    made = enchanted(item,"defence",6)
    if not made or made.free != 0 or made.effects[0].value != 6 or made.price <= 100: fail("full")
    if enchanted(item,"defence",7) or enchanted(made,"body",1): fail("over")
`
	unitScripts(t, modrt.Options{Report: func(s string) { t.Error(s) }}, "def on_attack_finished(e):\n    item = e.attacker.worn[0]\n"+questions).Decision(rules.AttackFinished).Decide(e, false)
	run := townPageMod(t, "rom1-en", `ui.entry("town","Magic",room,hero="any")
def room(v):
    item = v.hero.worn[0]
`+questions+`    return ui.window(choices[0].name,ui.text(made.name),ui.text(made.lines[0]))
`)
	start := s.memberValues(f.Carried[0], 0)
	if _, err := run.Views[0].Fill(modui.View{Snapshot: start.Snapshot}); err != nil {
		t.Fatal(err)
	}
	for expr, call := range map[string]string{
		`enchanted(x, "no", 1)`:                 "enchanted",
		`enchanted(x, "body", 0)`:               "enchanted",
		`enchant_choices(x, foo=2)`:             "enchant_choices",
		`enchant_choices(x, 2)`:                 "enchant_choices",
		`enchanted(2,"body",1)`:                 "enchanted",
		`enchant_choices(x)[0].name`:            "use word",
		`enchanted(x,"body",1).lines`:           "use word",
		`enchanted(x,"body",1).effects[0].name`: "use word",
	} {
		var faults []string
		unitScripts(t, modrt.Options{Report: func(s string) { faults = append(faults, s) }}, "def on_attack_finished(e):\n    x = e.attacker.worn[0]\n    y = "+expr+"\n").Decision(rules.AttackFinished).Decide(e, false)
		if len(faults) != 1 || !strings.Contains(faults[0], call) {
			t.Error(expr, faults)
		}
	}
	check := townCommandMod(t, "rom1-en", `x = hero.worn[0]
enchant_choices(x, replace="bad1")
enchanted(x,"bad2",1)
enchant_item(hero,x,"bad3",1)`)
	warnings, err := f.checkPageItems(check)
	if len(warnings) != 2 || err == nil || !strings.Contains(err.Error(), "bad3") || !strings.Contains(err.Error(), "main.star:") {
		t.Fatal(warnings, err)
	}
	piece := mapload.MemberItemEquipment(f.Carried[0], f.Table)[0]
	wish := rules.Enchantment{Effect: 2, Amount: 1}
	for _, tc := range []struct {
		kind     uint8
		op, want uint32
	}{
		{sim.ItemEffectCast, shopstock.PackCast(1, 2), shopstock.PackCast(1, 3)},
		{44, shopstock.PackRange(1, 2, 0), shopstock.PackRange(2, 2, 0)},
	} {
		x := piece.Clone()
		x.Effects = []sim.ItemEffect{{Kind: tc.kind, Operand: tc.op}}
		got, _ := book.Enchant(x, rules.Enchantment{Effect: tc.kind, Amount: 1})
		if len(got.Effects) != 1 || got.Effects[0].Operand != tc.want || x.Effects[0].Operand != tc.op {
			t.Fatal(tc, got)
		}
	}
	thing := emberThing(t, f.Table, piece)
	original, ok := mapload.ItemByWord(thing.Key, f.Table)
	t.Run("gear cells", func(t *testing.T) {
		table := f.Table
		const shown = "Shown Dagger"
		table.Names[thing.Code] = shown
		defer delete(table.Names, thing.Code)
		rare := data.ComposeItemCode(0, 1, 1, 1)
		table.Names[rare] = "Iron Dagger"
		defer delete(table.Names, rare)
		blade, _ := book.Enchant(piece, rules.Enchantment{Effect: 2, Amount: 3})
		ember, _ := book.Enchant(original, wish)
		for _, tc := range []struct {
			name, full string
			face       data.ItemCode
			want       sim.ItemInstance
		}{
			{shown, "Common Iron Dagger", thing.Code, blade},
			{"Iron Dagger", "Iron Dagger", thing.Code, blade},
			{thing.Key, thing.Key, thing.Face, ember},
			{thing.Name, thing.Name, thing.Face, ember},
		} {
			var cell string
			check := func(got, want sim.ItemInstance) {
				t.Helper()
				if mapload.CodeOf(got) != thing.Code || mapload.ItemFace(table, got) != tc.face ||
					!slices.Equal(got.Effects, want.Effects) || got.Price != want.Price {
					t.Fatalf("%q: got %+v, want %+v", cell, got, want)
				}
			}
			for _, tail := range []string{"  {body=3}", " {body=3,}"} {
				cell = tc.name + tail
				if got := mapload.ModItemCell(cell, table); got != tc.full+tail {
					t.Fatalf("%q written as %q", cell, got)
				}
				word := tc.name == thing.Key || tc.name == "Iron Dagger"
				if _, read := mapload.ItemByWord(tc.name, table); read != word {
					t.Fatalf("script read %q: %t", tc.name, read)
				}
				got, read := mapload.ItemByWord(cell, table)
				if read != word {
					t.Fatalf("script read %q: %t", cell, read)
				}
				if read {
					check(got, tc.want)
				}
				for _, gear := range []mod.RowGear{{Wear: []string{cell}}, {Weapon: &cell}} {
					p := identityHero()
					gear.Pack = []string{cell}
					if spill, err := adjustMember(&p, mod.Adjustment{RowGear: gear}, table); err != nil || len(spill) != 0 {
						t.Fatalf("%q: spill %v, error %v", cell, spill, err)
					}
					bag := mapload.MemberCarriedItems(p, table)
					if len(bag) != 1 {
						t.Fatal(cell, bag)
					}
					check(bag[0], tc.want)
					worn := mapload.MemberItemEquipment(p, table)[0]
					check(worn, tc.want)
					raised, _ := book.Enchant(worn, wish)
					word := mapload.ItemWord(&raised, table)
					if word == "" || !slices.Equal(mapload.ItemBonuses(raised), []sim.ItemEffect{{Kind: 2, Operand: 4}}) {
						t.Fatal(cell, word, raised)
					}
					script, _ := mapload.ItemByWord(word, table)
					named, _ := mapload.ItemByModName(word, table)
					check(script, raised)
					check(named, raised)
				}
			}
			for tail, reason := range map[string]string{
				" {body=3,unknown=1}": `"unknown=1" names no effect or no spell of this game`,
				" {body=abc}":         `operand "abc"`,
			} {
				bad := tc.name + tail
				if _, read := mapload.ItemByWord(bad, table); read {
					t.Fatal(bad)
				}
				for _, gear := range []mod.RowGear{{Wear: []string{bad}}, {Weapon: &bad}, {Pack: []string{bad}}} {
					p := identityHero()
					cells, worn, pack := rowGear(gear, table)
					_, err := adjustMember(&p, mod.Adjustment{RowGear: gear}, table)
					for _, got := range []error{err, checkGear(table, cells, worn, pack)} {
						if got == nil || !strings.Contains(got.Error(), reason) {
							t.Fatalf("%q in %+v: %v", bad, gear, got)
						}
					}
				}
			}
		}
	})
	t.Run("implied words", func(t *testing.T) {
		table, fix := enchantTable(), fixtureItemTable(4, 2, 2)
		table.Armors, table.Shields, table.Weapons = fix.Armors, fix.Shields, fix.Weapons
		table.Materials = fixtureScale{names: []string{"Iron", "Leather", "Wood"},
			doubles: [][]float64{unitScale(1).EntryDoubles(0), unitScale(1).EntryDoubles(1), unitScale(1).EntryDoubles(2)}}
		table.Armors.(*fixtureCollection).names[1] = "Wooden Mail"
		table.Armors.(*fixtureCollection).names[2] = "Soft Cap"
		table.Shields.(*fixtureCollection).names[1] = "Wooden Buckler"
		table.Weapons.(*fixtureCollection).names[1] = "Wooden Staff"
		for _, piece := range []struct{ material, slot, row int }{{2, 7, 1}, {1, 6, 2}, {2, 2, 1}, {2, 1, 1}} {
			for shape := range table.Shapes.Len() {
				code := data.ComposeItemCode(piece.material, piece.slot, shape, piece.row)
				name := mapload.FullItemName(table, code)
				if got, ok := mapload.ItemByModName(name, table); !ok || mapload.CodeOf(got) != code {
					t.Errorf("%#04x: %q reads %t %#04x", uint16(code), name, ok, uint16(mapload.CodeOf(got)))
				}
			}
		}
		code := data.ComposeItemCode(1, 6, 0, 2)
		table.Names = data.ItemNames{code: "Shown Cap"}
		for _, cell := range []string{"Shown Cap", "Shown Cap {body=2}"} {
			p := identityHero()
			if spill, err := adjustMember(&p, mod.Adjustment{RowGear: mod.RowGear{Wear: []string{cell}}}, table); err != nil || len(spill) != 0 {
				t.Fatalf("%q: spill %v, error %v", cell, spill, err)
			}
			worn := mapload.MemberItemEquipment(p, table)[5]
			body := slices.ContainsFunc(worn.Effects, func(e sim.ItemEffect) bool { return e.Kind == 2 && e.Operand == 2 })
			if mapload.CodeOf(worn) != code || body != strings.Contains(cell, "{") {
				t.Fatalf("%q: worn %+v", cell, worn)
			}
		}
	})
	changed, _ := book.Enchant(original, rules.Enchantment{Effect: 15, Amount: 3, Replace: 2})
	word := mapload.ItemWord(&changed, f.Table)
	copyOf, read := mapload.ItemByWord(word, f.Table)
	if !ok || !read || mapload.ItemFace(f.Table, changed) != thing.Face || !reflect.DeepEqual(copyOf.Effects, changed.Effects) || copyOf.Price != changed.Price || len(mapload.ItemBonuses(changed)) != 1 {
		t.Fatal(word, original, changed, copyOf)
	}
	again, _ := book.Enchant(changed, rules.Enchantment{Effect: 15, Amount: 1})
	if len(again.Effects) != 2 || again.Effects[0].Operand != 4 || mapload.ItemFace(f.Table, again) != thing.Face {
		t.Fatal(again)
	}
	f.Table.Mods.Things = nil
	delete(f.Table.Names, thing.Face)
	plain := again.Clone()
	plain.Effects = plain.Effects[:1]
	lines := itemInstanceInfoLines(plain, f.Table)
	if got := itemInstanceInfoLines(again, f.Table); !reflect.DeepEqual(got, lines) {
		t.Fatal("mark shown without its mod", got)
	}
	plain.Effects = append(plain.Effects, sim.ItemEffect{Kind: sim.ItemEffectEmpty, Operand: 1})
	if got := itemInstanceInfoLines(plain, f.Table); len(got) != len(lines)+1 {
		t.Fatal("ordinary empty effect hidden", got)
	}
	ref := rules.ItemRef{Unit: 1, Worn: true, Change: wish}
	act := s.ModAct()
	seen := act.Units()
	target := rules.Target{Recipient: rules.Recipient{ID: 1}, Member: f.Carried[0].ID}
	other := target
	other.ID = 2
	if act.EnchantItem(other, ref, seen) {
		t.Fatal("other hero")
	}
	carry := f.Carried[0].Carry
	carry.Equipped[0], carry.EquippedItems[0] = 0, sim.ItemInstance{}
	if act.EnchantItem(target, ref, seen) {
		t.Fatal("removed")
	}
	carry.Equipped[0], carry.EquippedItems[0] = piece.Code, piece
	carry.Items, carry.ItemInstances = []uint16{piece.Code}, []sim.ItemInstance{piece}
	for _, source := range []string{`hero.worn[0],"defence",7`, `hero.pack[0],"body",1`} {
		before := mapload.CloneParty(f.Carried)
		if msg := enchantPress(t, s, 0, "rom1-en", "enchant_item(hero,"+source+")\npay(1)"); msg != "mods.act.enchant" || f.Town.Gold() != 500 || !reflect.DeepEqual(before, f.Carried) {
			t.Fatal(source, msg)
		}
	}
	for _, body := range []string{
		`enchant_item(hero,hero.worn[0],"body",2)`,
		`x = hero.worn[0]
if enchant_choices(x)[0].value != 2 or enchant_choices(x)[0].limit != 3: fail("raise")
enchant_item(hero,x,"body",3)`,
		`x = hero.worn[0]
if enchanted(x,"body",1) or not enchanted(x,"defence",6,replace="body"): fail("replace")
enchant_item(hero,x,"defence",6,replace="body")`,
	} {
		if msg := enchantPress(t, s, 0, "rom1-en", body); msg != "" {
			t.Fatal(body, msg)
		}
		if act.EnchantItem(target, ref, seen) {
			t.Fatal("changed item")
		}
	}
	end := s.memberValues(f.Carried[0], 0)
	got := mapload.MemberItemEquipment(f.Carried[0], f.Table)[0]
	if len(got.Effects) != 1 || got.Effects[0].Kind != 15 || got.Effects[0].Operand != 6 || start.Hero.HP != end.Hero.HP || start.Hero.Mana != end.Hero.Mana {
		t.Fatal(got, end.Hero)
	}
	f, s = enchantTown(t)
	f.Table.Mods.Items = []mapload.ModItem{{Code: 0x0703, Key: "Chain Mail", Position: mod.WearPosition{Key: "lining", Slot: 18}}}
	lining := mapload.MakeItem(0x0703, f.Table)
	lining.Effects = []sim.ItemEffect{{Kind: 15, Operand: 2}}
	lining.Price = mapload.RepriceItemInstance(lining, f.Table)
	f.Carried[0].Positions = []sim.Position{{Key: "lining", Slot: 18, Item: lining}}
	msg := enchantPress(t, s, 0, "rom1-en", `piece = hero.worn[1]
if not [x for x in enchant_choices(piece) if x.word == "defence" and x.minimum == 1]: fail("raise minimum")
if enchanted(piece,"defence",1).worn != 18: fail("place")
enchant_item(hero,piece,"defence",1)`)
	got = sim.Positioned(f.Carried[0].Positions, 18)
	if msg != "" || len(got.Effects) != 1 || got.Effects[0].Operand != 3 {
		t.Fatal(msg, got)
	}
}

func TestTownSaveKeepsBoughtEnchantment(t *testing.T) {
	for _, tc := range []struct {
		base string
		bag  bool
	}{
		{"rom1-en", false}, {"rom2-en", false}, {"rom2-en", true},
	} {
		base := tc.base
		name := base
		if tc.bag {
			name += "/named item in bag"
		}
		t.Run(name, func(t *testing.T) {
			f := townSaveFixture(t, base)
			table := enchantTable()
			f.Table.Shapes, f.Table.Materials, f.Table.Weapons, f.Table.Magic = table.Shapes, table.Materials, table.Weapons, table.Magic
			f.Table.Shields, f.Table.Armors = table.Shields, table.Armors
			s := f.TownScreen().(*townScreen)
			i, _ := s.modMember()
			if i < 0 {
				t.Fatal("no hero")
			}
			shop := s.memberShop(i)
			item, ok := mapload.ItemByWord("Iron Dagger", f.Table)
			if !ok {
				t.Fatal("no weapon")
			}
			var thing mapload.Thing
			if tc.bag {
				thing = emberThing(t, f.Table, item)
				item, ok = mapload.ItemByWord(thing.Key, f.Table)
				if !ok {
					t.Fatal(thing.Key)
				}
			}
			definition := sim.SourceWeaponDefinition{Present: true, AttackType: 1, Hands: 1, Charge: 8, Relax: 4}
			item.SourceEquipment.Definition = definition
			if carry := f.Carried[i].Carry; carry != nil && !carry.EquippedItems[0].Empty() {
				carry.EquippedItems[0].SourceEquipment.Definition = definition
			}
			if result := shop.shopWearItemInto(1, item); result.Msg != "" {
				t.Fatal(result.Msg)
			}
			worn := mapload.MemberItemEquipment(f.Carried[i], f.Table)[0]
			if mapload.CodeOf(worn) != mapload.CodeOf(item) || !slices.Equal(worn.Effects, item.Effects) {
				t.Fatal("dagger not equipped", worn)
			}
			gold := f.Town.Gold()
			if msg := enchantPress(t, s, i, base, `x = hero.worn[0]
if not enchanted(x,"body",1): fail("no room")
pay(1)
enchant_item(hero,x,"body",1)`); msg != "" {
				t.Fatal(msg)
			}
			before := mapload.MemberItemEquipment(f.Carried[i], f.Table)[0]
			if tc.bag {
				if result := shop.shopUnequipDoll(1, 0); !result.Info {
					t.Fatal(result.Msg)
				}
				word := mapload.ItemWord(&before, f.Table)
				if word == "" || len(before.Effects) != 2 || before.Effects[0] != (sim.ItemEffect{Kind: 2, Operand: 3}) {
					t.Fatal(word, before)
				}
				for _, state := range []*FrontEnd{f, cityShopColdLoad(t, f)} {
					bag := *state.Town.second.heroBag()
					if len(bag) == 0 || !mapload.MemberItemEquipment(state.Carried[i], state.Table)[0].Empty() {
						t.Fatal("item not taken off into the bag")
					}
					got := bag[0]
					face := mapload.ItemFace(state.Table, got)
					if face != thing.Face || itemName(face, state.Table) != thing.Name || mapload.ItemWord(&got, state.Table) != word ||
						!reflect.DeepEqual(got.Effects, before.Effects) || got.Price != before.Price || state.Town.Gold() != gold-1 {
						t.Fatal(word, before, got, face)
					}
				}
				return
			}
			cold := cityShopColdLoad(t, f)
			j, _ := cold.TownScreen().(*townScreen).modMember()
			if j < 0 {
				t.Fatal("no loaded hero")
			}
			got := mapload.MemberItemEquipment(cold.Carried[j], cold.Table)[0]
			if cold.Town.Gold() != gold-1 || got.Code != item.Code || got.Price != before.Price || len(got.Effects) != 1 || got.Effects[0] != (sim.ItemEffect{Kind: 2, Operand: 1}) {
				t.Fatal(before, got, cold.Town.Gold())
			}
		})
	}
}

func TestEnchantExample(t *testing.T) {
	mods, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"enchant"})
	if err != nil {
		t.Fatal(err)
	}
	for _, base := range []string{"rom1-en", "rom2-ru"} {
		run, err := modrt.Load(mods, base, nil, modrt.Options{})
		if err != nil || len(run.PageErrors) != 0 || len(run.Views) != 1 {
			t.Fatal(base, err, run.PageErrors)
		}
		entry := run.Views[0]
		if entry.Town != "" || entry.Place != "town" || entry.At == nil || entry.At.X != 226 || entry.At.Y != 406 {
			t.Fatal(entry.Name)
		}
		f, s := enchantTown(t)
		local := map[string]int{}
		view := func() modui.View {
			snap, _ := s.memberSnapshot(0)
			return modui.View{Snapshot: snap, Local: local}
		}
		fill := func() map[string]modui.Row {
			t.Helper()
			page, err := entry.Fill(view())
			if err != nil || page.Kind != "room" {
				t.Fatal(base, page, err)
			}
			return roomControls(page)
		}
		first := fill()
		if len(first["piece"].Labels) != 1 || len(first["effect"].Labels) != 3 || len(first["amount"].Labels) != 5 {
			t.Fatal(first)
		}
		local["effect"] = 1
		page := fill()
		card := page["item"].Cells
		if len(card) != 1 || card[0].Name == "" || len(page["details"].Labels) == 0 {
			t.Fatal(page)
		}
		if amounts := page["amount"]; !reflect.DeepEqual(amounts.Labels, []string{"2", "3", "4", "5", "6"}) || len(amounts.Values) != 0 {
			t.Fatal(amounts)
		}
		price, err := strconv.Atoi(page["value"].Labels[0])
		if err != nil || price <= 0 || price > 500 {
			t.Fatal(price, err)
		}
		buy := func() string {
			t.Helper()
			result, err := entry.Press(view(), page["buy"], -1, modui.Press{State: s.ModAct(), Word: func(key string) string {
				if key == "mods.act.pay" {
					return "need %d"
				}
				return key
			}})
			if err != nil {
				t.Fatal(err)
			}
			return strings.Join(result.Messages, "")
		}
		f.Town.gold = price - 1
		before := mapload.CloneParty(f.Carried)
		if msg := buy(); msg != "need "+strconv.Itoa(price) || f.Town.Gold() != price-1 || !reflect.DeepEqual(before, f.Carried) {
			t.Fatal(msg)
		}
		f.Town.gold = 500
		if msg := buy(); msg != "" || f.Town.Gold() != 500-price {
			t.Fatal(msg, f.Town.Gold())
		}
		piece := mapload.MemberItemEquipment(f.Carried[0], f.Table)[0]
		if len(piece.Effects) != 1 || piece.Effects[0] != (sim.ItemEffect{Kind: 15, Operand: 2}) || int(piece.Price) != price+100 {
			t.Fatal(piece)
		}
		local["old"], local["effect"], local["amount"] = 1, 0, 2
		replace := fill()
		if len(replace["old"].Labels) != 2 || replace["old"].Labels[1] != page["effect"].Labels[1] || len(replace["effect"].Labels) != 2 || len(replace["details"].Labels) == 0 {
			t.Fatal(replace)
		}
	}
}
