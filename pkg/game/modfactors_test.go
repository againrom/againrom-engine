package game

import (
	"math"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/secondshop"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// wholeScale is a scale as the whole collection the install holds it in.
type wholeScale struct{ fixtureScale }

func (wholeScale) EntryParams(int) []int32   { return nil }
func (wholeScale) EntryStrings(int) []string { return nil }
func (wholeScale) EntryRaw(int) []byte       { return nil }

func TestAddedMaterialKeepsTheBasePairsAcrossItemEdits(t *testing.T) {
	tab := fixtureItemTable(10, 5, 5)
	tab.Materials = wholeScale{tab.Materials.(fixtureScale)}
	tiers := tab.Shapes.(fixtureScale)
	for _, name := range []string{"Fine", "Good", "Great", "High", "Highest"} {
		tiers.names = append(tiers.names, name)
		tiers.doubles = append(tiers.doubles, tiers.doubles[0])
	}
	tab.Shapes = wholeScale{tiers}
	rows := tab.Armors.(*fixtureCollection)
	rows.raw[3] = append(mask(0), 1, 0, 3, 0)
	factors, err := mod.ParseFactors("mine", mod.FactorsFile, []byte("[[factor]]\nkey = \"ore\"\nname = \"metal\"\nbase = \"Iron\"\nprice = 2\n"))
	if err != nil {
		t.Fatal(err)
	}
	factors.Rows[0].Words = []string{"Bright"}
	items := mod.ItemData{Rows: []mod.ItemRow{
		testRow("mail", "body", "Soft Mail"),
		testMaterial("m", "Chain Mail", "Common", "Iron", false),
	}}
	if _, err := itemFront(tab).SetModData(mod.Data{Factors: factors, Items: items}); err != nil {
		t.Fatal(err)
	}
	raw := maskTable(tab.Armors).EntryRaw(3)
	if data.MaskOf(raw, 0) != 0 || data.MaskOf(raw, 5) != 1 || data.MaskOf(raw, 6) != 3 {
		t.Fatalf("edited masks %x", raw)
	}
	ore := data.OwnMaterial(1, 0)
	for _, p := range []struct {
		row, tier int
		want      bool
	}{{3, 0, false}, {3, 5, true}, {3, 6, true}, {10, 0, true}} {
		if got := data.OwnMaterialsOf(tab.Armors, p.row, p.tier); slices.Contains(got, ore) != p.want {
			t.Errorf("row %d tier %d takes %v, want ore %v", p.row, p.tier, got, p.want)
		}
	}
}

// Every row that takes a material takes one a mod starts from it, but for the
// pair a record forbids: the item has its own name, numbers and place in the
// shop, a gear name and a map's record give it. It shows the base pair's
// picture. A save of a town and of a mission writes the base's item with the
// material named beside it: the LOAD gives the item back under the number the
// material has now, and without the material the base's item and its name.
func TestAnItemOfAnAddedMaterial(t *testing.T) {
	const iron, leather, common = 0, 1, 0
	apply := func(factors string, items mod.ItemData) *FrontEnd {
		t.Helper()
		tab := fixtureItemTable(10, 5, 5)
		tab.Materials, tab.Shapes = wholeScale{tab.Materials.(fixtureScale)}, wholeScale{tab.Shapes.(fixtureScale)}
		tab.Names[data.ComposeItemCode(iron, 7, common, 3)] = "Iron Chain Mail"
		tab.Names[data.ComposeItemCode(iron, 6, common, 2)] = "Iron Cap"
		d, err := mod.ParseFactors("m", mod.FactorsFile, []byte(factors))
		if err != nil {
			t.Fatal(err)
		}
		for i := range d.Rows {
			d.Rows[i].Words = []string{"Bright"}
		}
		f := itemFrontWithIcons(t, tab, data.ComposeItemCode(iron, 7, common, 3), data.ComposeItemCode(iron, 6, common, 2), data.ComposeItemCode(iron, 2, common, 1),
			data.ComposeItemCode(iron, 1, common, 1), data.ComposeItemCode(leather, 7, common, 1))
		rows, _, err := f.setModFactors(d)
		if err == nil {
			_, err = f.setModItems(items, d.AddedMaterials()...)
		}
		if err == nil {
			err = f.settleFactors(rows)
		}
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	const damascus = "[[factor]]\nkey = \"damascus\"\nname = \"n\"\nbase = \"Iron\"\nprice = 4\nweight = 0.5\n"
	f := apply(damascus, mod.ItemData{Rows: []mod.ItemRow{testMaterial("m", "Cap", "Common", "damascus", false)}})
	tab := f.Table
	own := data.OwnMaterial(1, iron)
	mail, limp := data.ComposeItemCode(own, 7, common, 3), data.ComposeItemCode(own, 6, common, 2)
	if mail.Word() != data.ComposeItemCode(iron, 7, common, 3).Word() || mail.A() != own {
		t.Fatalf("the code %#x does not name the pair of the base", uint32(mail))
	}

	if name := tab.Names[mail]; name != "Bright Chain Mail" {
		t.Errorf("the mail is called %q", name)
	}
	if !installHas(f.Archives.Containers, graphicsPrefix+data.ItemIconPath(mail)) {
		t.Error("the mail has no picture")
	}
	item := mapload.MakeItem(mail, tab)
	if item.Own != 1 || item.Code != mail.Word() || item.Price != 680 || !item.WeightPresent || item.Weight != 20 {
		t.Errorf("the mail is %+v; want a price of 680 and a weight of 20", item)
	}
	if a, err := data.ResolveArmor("damascus Chain Mail", tab.Shapes, tab.Materials, tab.Armors); err != nil || a.Code != mail {
		t.Errorf("a gear list's mail is %#x, %v", uint32(a.Code), err)
	}
	if got := mapload.LootCode(alm.LootElement{Code: uint32(mail)}, tab); got != mail {
		t.Errorf("a map's record gives %#x", uint32(got))
	}
	if got := mapload.ScriptItemCode(mapload.ScriptItemValue(mail)); got != mail {
		t.Errorf("a script's number gives %#x", uint32(got))
	}
	sold := func(tab *mapload.Table, code data.ItemCode) bool {
		return slices.ContainsFunc(data.ShopPool(maskTable(tab.Armors), data.ArmorShopClass, tab.Shapes, tab.Materials, 1000), func(c data.ShopCandidate) bool { return c.Code == code })
	}
	if !sold(tab, mail) || sold(tab, limp) || !sold(tab, data.ItemCode(limp.Word())) {
		t.Error("the shop's pool has not the mail, or has the forbidden cap")
	}

	// An added material may take an item past a word: the item, the item read
	// from a record that holds the word's end, and its capacity stay whole.
	heavy := apply("[[factor]]\nkey = \"lead\"\nname = \"n\"\nbase = \"Iron\"\nweight = 20000\nmana = 400000\n", mod.ItemData{}).Table
	made := mapload.MakeItem(mail, heavy)
	word := made.Clone()
	word.Weight = math.MaxInt16
	if back := mapload.LiftItemNumbers(word, heavy); made.Weight != 800000 || back.Weight != made.Weight || back.Own != 1 {
		t.Errorf("the lead mail weighs %d and %d from a record, want 800000", made.Weight, back.Weight)
	}
	if got := mapload.NewItemCapacity(mail, heavy); got != 400000 {
		t.Errorf("the lead mail holds %d of magic, want 400000", got)
	}

	set := mod.Set{Base: "rom1-en", Mods: []mod.SetEntry{{ID: "m", Version: "1.0.0", Digest: "abc", Rest: mod.NoRest, Materials: true}}}
	materials := []mapload.ModItem{{Mod: "m", Key: "damascus", Own: 1}}
	under := func(f *FrontEnd, set mod.Set, items []mapload.ModItem) {
		t.Helper()
		f.Table.Mods.Items = items
		if err := f.SetMods(f.Table.Rules, set, false); err != nil {
			t.Fatal(err)
		}
	}
	city, _ := shopRoom(t, nil)
	city.Town.open = true
	hero := &city.Carried[0]
	hero.ID, hero.Name, hero.StartingHero, hero.PlayerCharacter, hero.Profile.Fighter = "hero", "Hero", true, true, true
	hero.Hero = data.NewHero(data.Spread{Body: 25, Reaction: 25, Mind: 25, Spirit: 25}, 1)
	helm := city.Shop.Shelf(ShelfArmour)[shopWearableShelfIndex(t, city, ShelfArmour)].Instance()
	helm.Own = 1
	cityShopSetTestPack(t, city, 0, sim.StackItem(helm, 1))
	cityShopGraph(t, city)
	under(city, set, materials)

	m := firstWeaponMemoryMission(t)
	sword, great := m.held, m.other
	sword.Own, great.Own = 1, 1
	stock := sim.Stock{ID: m.id, ItemInstances: []sim.ItemInstance{great}}
	stock.EquippedItems[0] = sword
	if !m.f.live.world.ReplaceStock(stock) {
		t.Fatal("the fixture member has no stock")
	}
	under(m.f, set, materials)

	for _, place := range []struct {
		name string
		raw  []byte
		want []uint16
		// open is a cold game over the same install, and held what its LOAD
		// of the save gives the member.
		open func() *FrontEnd
		held func(*FrontEnd, ui.MapOpener) []sim.ItemInstance
	}{
		{"town", cityProjectionSave(t, city), []uint16{helm.Code},
			func() *FrontEnd { return modTownFront(t, city, nil, mod.Set{}, city.Table.Rules) },
			func(f *FrontEnd, _ ui.MapOpener) []sim.ItemInstance {
				return mapload.MemberCarriedItems(f.Carried[0], f.Table)
			}},
		{"mission", m.save(t, m.f), []uint16{sword.Code, great.Code},
			func() *FrontEnd { return itemMutationFront(t, 1) },
			func(f *FrontEnd, open ui.MapOpener) []sim.ItemInstance {
				if err := f.App("own material").OpenMission(open); err != nil {
					t.Fatal(err)
				}
				worn, _ := f.live.world.EquippedItems(m.id)
				pack, _ := f.live.world.CarriedItems(m.id)
				return append(worn[:1:1], pack...)
			}},
	} {
		if mark := modTownMark(t, place.raw); len(mark.Items) != len(place.want) || mark.Items[0].Material != "damascus" {
			t.Errorf("%s: the save marks %+v", place.name, mark.Items)
		}
		lost := []ui.ModMismatchRow{{Kind: ui.ModMismatchMaterial, Mod: "m", What: "damascus"}}
		kept := []ui.ModMismatchRow{{Kind: ui.ModMismatchMaterial, Fate: ui.ModFateKept, Mod: "m", What: "damascus"}}
		for _, now := range []struct {
			name  string
			set   mod.Set
			items []mapload.ModItem
			own   uint16
			lost  []ui.ModMismatchRow
		}{
			{"the same mod", set, materials, 1, nil},
			{"a material before it", modFilesEdited(set), []mapload.ModItem{{Mod: "m", Key: "glass", Own: 1}, {Mod: "m", Key: "damascus", Own: 2}}, 2, nil},
			{"the mod without the material", modFilesEdited(set), nil, 0, lost},
			{"no mod", mod.Set{Base: set.Base}, nil, 0, kept},
		} {
			cold := place.open()
			under(cold, now.set, now.items)
			open, town, err := cold.RestoreOriginal(place.raw)
			var rows []ui.ModMismatchRow
			if err != nil {
				rows = modLoadRows(t, err)
			}
			if town != (place.name == "town") || !slices.Equal(rows, now.lost) {
				t.Fatalf("%s, %s: town %v, the list %+v", place.name, now.name, town, rows)
			}
			held := place.held(cold, open)
			if len(held) != len(place.want) {
				t.Fatalf("%s, %s: the member holds %+v", place.name, now.name, held)
			}
			for i, item := range held {
				if item.Code != place.want[i] || item.Own != now.own {
					t.Errorf("%s, %s: item %d is %#x of material %d, want %#x of %d", place.name, now.name, i, item.Code, item.Own, place.want[i], now.own)
				}
			}
		}
	}
}

// One changed factor moves every item of its material or tier and none of
// another, in the readers of both games; a changed row keeps counting from the
// install's iron, a pair's own number stands, and an item past what the game
// can hold is refused at the factor.
func TestAChangedFactorMovesEveryItemOfIt(t *testing.T) {
	const iron, leather, common, rare = 0, 1, 0, 1
	apply := func(factors string, items mod.ItemData) (*mapload.Table, error) {
		t.Helper()
		tab := fixtureItemTable(10, 5, 5)
		tab.Materials, tab.Shapes = wholeScale{tab.Materials.(fixtureScale)}, wholeScale{tab.Shapes.(fixtureScale)}
		// Row 2 strikes with fire, 20 to 60, in common iron alone.
		weapons := tab.Weapons.(*fixtureCollection)
		weapons.names[2], weapons.raw[2] = "Fire Rod", mask(iron)
		weapons.params[2][5], weapons.params[2][6], weapons.params[2][7] = 11, 20, 60
		d, err := mod.ParseFactors("m", mod.FactorsFile, []byte(factors))
		if err != nil {
			t.Fatal(err)
		}
		f := itemFront(tab)
		_, err = f.SetModData(mod.Data{Factors: d, Items: items})
		return f.Table, err
	}
	// The numbers of Chain Mail, which costs 170 and weighs 40.
	price := func(tab *mapload.Table, shape, material int) int32 {
		p, _ := data.EquipmentPrice(tab.Armors, 3, shape, material, tab.Shapes, tab.Materials)
		return p
	}
	weight := func(tab *mapload.Table, shape, material int) int32 {
		w, _, err := data.ItemCodeWeight(data.ComposeItemCode(material, 7, shape, 3), tab.Shapes, tab.Materials, tab.Armors, tab.Shields, tab.Weapons)
		if err != nil {
			t.Fatal(err)
		}
		return w
	}

	// The other numbers of common Chain Mail, whose defence is 26, and of the
	// common Dagger, given an absorption of 10 and a to-hit of 20 here.
	numbers, err := apply("[[factor]]\nmaterial = \"Leather\"\nto-hit = 3\ndefence = 8\nabsorption = 5\n", mod.ItemData{})
	if err != nil {
		t.Fatal(err)
	}
	numbers.Armors.EntryParams(3)[10], numbers.Weapons.EntryParams(1)[8] = 10, 20
	mail, errMail := data.ArmorFromCode(data.ComposeItemCode(leather, 7, common, 3), numbers.Shapes, numbers.Materials, numbers.Armors)
	dagger, errDagger := data.WeaponFromCode(data.ComposeItemCode(leather, 1, common, 1), numbers.Shapes, numbers.Materials, numbers.Weapons)
	if errMail != nil || errDagger != nil || mail.Defence != 52 || mail.Absorption != 50 || dagger.ToHit != 60 {
		t.Errorf("leather has defence %d, absorption %d and to-hit %d, want 52, 50 and 60 (%v, %v)", mail.Defence, mail.Absorption, dagger.ToHit, errMail, errDagger)
	}

	tab, err := apply("[[factor]]\nmaterial = \"Leather\"\nprice = 2\nweight = 0.5\n[[factor]]\ntier = \"Rare\"\nprice = 3\n", mod.ItemData{})
	if err != nil {
		t.Fatal(err)
	}
	if p, w := price(tab, common, leather), weight(tab, common, leather); p != 340 || w != 20 {
		t.Errorf("common leather costs %d and weighs %d, want 340 and 20", p, w)
	}
	if p, w := price(tab, common, iron), weight(tab, common, iron); p != 170 || w != 40 {
		t.Errorf("common iron costs %d and weighs %d, want the install's 170 and 40", p, w)
	}
	if i, l := price(tab, rare, iron), price(tab, rare, leather); i != 510 || l != 1020 {
		t.Errorf("the rare tier costs %d in iron and %d in leather, want 510 and 1020", i, l)
	}
	if got := data.Factor(tab.Materials, leather, 4); got != 0.3 {
		t.Errorf("the defence factor no mod states is %v, want the install's 0.3", got)
	}
	// Soft Mail, of base price 10, is shipped in leather.
	pool := data.ShopPool(maskTable(tab.Armors), data.ArmorShopClass, tab.Shapes, tab.Materials, 1000)
	if !slices.ContainsFunc(pool, func(c data.ShopCandidate) bool {
		return c.Code == data.ComposeItemCode(leather, 7, common, 1) && c.Price == 20
	}) {
		t.Error("the shop's pool has no leather Soft Mail at 20")
	}
	shop := secondshop.Tables{Shapes: tab.Shapes.(secondshop.Collection), Materials: tab.Materials.(secondshop.Collection), Armors: data.NewRowOverlay(tab.Armors, nil)}
	cell := secondshop.Item{Table: secondshop.Armor, Row: 3, Material: leather}
	cell.Price = int32(shop.Price(cell))
	if got := shop.ShownPrice(cell); got != 340 {
		t.Errorf("the second game's cell shows %d, want the deal's 340", got)
	}

	// Iron at a tenth: the changed row's leather item stays where the change
	// alone puts it, and the iron one follows its factor.
	dear := int32(200)
	change := mod.ItemChange{Mod: "m", File: mod.ItemsFile, Line: 2, Item: "Chain Mail", Price: &dear}
	tab, err = apply("[[factor]]\nmaterial = \"Iron\"\nprice = 0.1\n", mod.ItemData{Changes: []mod.ItemChange{change}})
	if err != nil {
		t.Fatal(err)
	}
	if i, l := price(tab, common, iron), price(tab, common, leather); i != 20 || l != 100 {
		t.Errorf("the changed row costs %d in iron and %d in leather, want 20 and 100", i, l)
	}

	own := int32(77)
	pair := data.PairNumbers{Price: &own}
	tab.Armors = data.NewRowOverlay(tab.Armors, map[int]data.OverlayRow{3: {Name: "Chain Mail", Params: tab.Armors.EntryParams(3),
		Pairs: map[data.PairKey]data.PairNumbers{{Shape: common, Material: iron}: pair}}})
	if got := price(tab, common, iron); got != 77 {
		t.Errorf("the pair's own price is %d, want 77", got)
	}

	// The common tier takes the rod's 20 to 60 by 0.2: both halves fit their
	// byte at 9 and leave it at 100.
	if _, err := apply("[[factor]]\nmaterial = \"Iron\"\ndamage = 9\n", mod.ItemData{}); err != nil {
		t.Errorf("a damage within the byte is refused: %v", err)
	}
	for factors, says := range map[string]string{
		"[[factor]]\nmaterial = \"Iron\"\nprice = 1\ndamage = 100\n":    "Fire Rod",
		"[[factor]]\ntier = \"Common\"\nprice = 1\ndamage = 100\n":      "Fire Rod",
		"[[factor]]\nmaterial = \"Iron\"\nprice = 1\nweight = 100000\n": "at most 1000000",
		"[[factor]]\ntier = \"Common\"\nprice = 1\nmana = 4000000\n":    "at most 1000000",
	} {
		if _, err := apply(factors, mod.ItemData{}); err == nil || !strings.Contains(err.Error(), mod.FactorsFile+":4:") || !strings.Contains(err.Error(), says) {
			t.Errorf("%q: %v; want a refusal at line 4 with %q", factors, err, says)
		}
	}
}
