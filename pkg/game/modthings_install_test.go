package game

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/secondshop"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// thingFront is a front end on the install under a mod of three things, a
// weapon, an armour and that armour with no magic. Its shops always have the
// weapon and, once mission 20 is won, the armour.
func thingFront(t *testing.T) *FrontEnd {
	t.Helper()
	f := releaseFront(t)
	f.SetDeterministicFrames(true)
	first := func(c data.Collection, class func([]int32) int) (name, tier, material string) {
		for r := range data.CatalogueRows(c, class) {
			if r.Masks == [data.ShopShapes]uint16{} {
				continue
			}
			code := r.Code(r.FirstPair())
			return r.Name, f.Table.Shapes.EntryName(code.C()), f.Table.Materials.EntryName(code.A())
		}
		t.Fatal("the install has no row to make a thing of")
		return
	}
	dir := t.TempDir()
	write := func(name, body string) {
		path := filepath.Join(dir, "things", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	weapon, tier, material := first(f.Table.Weapons, data.WeaponShopClass)
	armour, armourTier, armourMaterial := first(f.Table.Armors, data.ArmorShopClass)
	write("mod.toml", "id = \"things\"\ntitle = \"Things\"\nversion = \"1.0.0\"\nauthor = \"Test\"\ndescription = \"Two things.\"\napi = 1\napplies-to = [\"rom1\", \"rom2\"]\n")
	write("text/en/strings.toml", "\"thing.blade\" = \"Stormcaller\"\n\"thing.coat\" = \"Wardcoat\"\n\"thing.plain\" = \"Old coat\"\n")
	write("text/ru/strings.toml", "\"thing.blade\" = \"Громобой\"\n\"thing.coat\" = \"Оберег\"\n\"thing.plain\" = \"Старьё\"\n")
	write("data/items.toml", fmt.Sprintf(`[[thing]]
key = "stormcaller"
name = "thing.blade"
base = %q
tier = %q
material = %q
bonus = "body=3, tohit=15"
spell = %q
power = 20
chance = 30
price = 12345

[[thing]]
key = "wardcoat"
name = "thing.coat"
base = %q
tier = %q
material = %q
bonus = "protectionfire=20"
number = 1

[[thing]]
key = "oldcoat"
name = "thing.plain"
base = %q
tier = %q
material = %q
price = 777
number = 2
`, weapon, tier, material, f.Table.Spells.EntryName(1), armour, armourTier, armourMaterial, armour, armourTier, armourMaterial))
	write("data/towns.toml", "[[shop]]\nthings = [\"stormcaller\"]\n\n[[shop]]\nthings = [\"wardcoat\"]\nwon = [20]\n")
	entries, err := mod.Resolve(dir, []string{"things"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := modrt.Load(entries, BaseID(InspectInstall(os.Getenv("AGAINROM_ASSETS"))), nil, modrt.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.SetMods(res.Rules, res.Set, false); err != nil {
		t.Fatal(err)
	}
	if _, err := f.SetModData(res.Data); err != nil {
		t.Fatal(err)
	}
	return f
}

// A finished thing is one item by its key, by its name and by the number a map
// holds, in dress as in a list: its base with its own magic, price, name and
// pictures. One with no magic is sold at its author's price. The shop of the
// first town has one unit of it at every entry, not the thing whose mission is
// not won, and none once its row does not hold; a town save under the mod
// brings the bought one back. A bonus past its bound and two things of one
// number are refused in words.
func TestANamedThingIsOneThingWhereverItIsNamed(t *testing.T) {
	f := thingFront(t)
	second := f.Archives.Game() == base.GameROM2
	things := f.Table.Mods.Things.List()
	if len(things) != 3 {
		t.Fatalf("things %+v", things)
	}
	blade, ok := mapload.ItemByModName("stormcaller", f.Table)
	if !ok || blade.Price != 12345 || blade.CastChance() != 30 || len(blade.Effects) != 3 || blade.Code != uint16(things[0].Code) {
		t.Fatalf("the key gives %+v", blade)
	}
	same := func(i sim.ItemInstance) bool {
		return i.Code == blade.Code && i.Price == blade.Price && slices.Equal(i.Effects, blade.Effects)
	}
	shown, _ := f.Table.Names.NameFor(things[0].Face)
	name := "Stormcaller"
	if ru := "Громобой"; shown == EncodeInstallText(ru, f.textSelector()) {
		name = ru
	} else if shown != name {
		t.Fatalf("shown as %q", shown)
	}
	named, ok := mapload.ItemByModName(name, f.Table)
	placed := mapload.ItemInstanceFromCode(uint16(things[0].Face), f.Table)
	if !ok || !same(named) || !same(placed) || mapload.ItemFace(f.Table, placed) != things[0].Face {
		t.Fatalf("the name gives %+v, the map's number %+v", named, placed)
	}
	if cells, rest := mapload.PartyItemCells([]string{name}, f.Table); cells[data.HumanCellWeapon] != name || len(rest) != 0 {
		t.Fatalf("worn by its name as %v, in the pack %q", cells, rest)
	}
	if err := checkGear(f.Table, map[int]string{data.HumanCellWeapon: "nothing of this name"}, nil, nil); err == nil {
		t.Fatal("dress takes a name no item has")
	}
	if text := strings.Join(itemInstanceInfoLines(blade, f.Table), "\n"); !strings.Contains(text, shown) || !strings.Contains(text, "30") {
		t.Fatalf("the item's lines are %q", text)
	}
	if _, _, ok := mageCardDamage(mapload.SpellGameOf(f.Table), blade, mapload.TableRules(f.Table), mapload.SpellRules(f.Table)); ok {
		t.Fatal("a mage's card shows the spell of a weapon he strikes with")
	}
	carried := f.Carried
	holder := mapload.PartyMember{ID: "holder", Name: "Holder"}
	holder.Worn[0], holder.WornItems[0] = blade.Code, blade
	f.Carried = []mapload.PartyMember{holder}
	if m := f.HeadlessSnapshot(ui.ScreenMenu).Members[0]; len(m.Worn) != 1 || m.Worn[0].Name != shown ||
		!slices.Equal(m.Worn[0].Info, itemInstanceInfoLines(blade, f.Table, f.Words)) || m.Weapon != nil && m.Weapon.Name != shown {
		t.Fatalf("a capture names the worn thing %+v, weapon %+v", m.Worn, m.Weapon)
	}
	f.Carried = carried
	plain := mapload.ItemInstanceFromCode(uint16(things[2].Code), f.Table)
	if tables, ok := secondShopTables(f.Table); second && ok {
		it, _ := secondshop.FromInstance(plain)
		plain.Price = tables.ShownPrice(it)
	}
	if plain.Price != 777 {
		t.Fatalf("a thing with no magic costs %d", plain.Price)
	}
	var pair mapload.Things
	unused := func(data.ItemCode) bool { return true }
	if _, err := pair.Add(things[0], 7, unused); err != nil {
		t.Fatal(err)
	}
	if _, err := pair.Add(mapload.Thing{Key: "twin", Code: things[0].Code}, 7, unused); err == nil ||
		!strings.Contains(err.Error(), "\"twin\" and \"stormcaller\"") || !strings.Contains(err.Error(), "write number = ") {
		t.Fatalf("two things of one number answer %v", err)
	}
	if b, err := f.Archives.Containers.ReadFile(graphicsPrefix + data.ItemIconPath(things[1].Face)); err != nil || len(b) == 0 {
		t.Fatalf("no picture: %v", err)
	}
	if _, err := mapload.ThingEffects("body=101", "", 0, 0, f.Table); err == nil || !strings.Contains(err.Error(), "from -100 to 100") {
		t.Fatalf("a bonus of 101 answers %v", err)
	}

	s := f.TownScreen().(*townScreen)
	shop := func() *Shop { return s.campaignTown().townShop() }
	enter := func() { s.fillShopOnEntry() }
	var potion uint16
	var potionShelf int
	if second {
		app := f.App("things")
		app.Layout(640, 480)
		app.SetTown(s)
		if err := app.HeadlessActivate("new game"); err != nil {
			t.Fatal(err)
		}
		enter = func() { secondShopOpen(s, "") }
		enter()
		stock := shop()
		if stock == nil || stock.records[stock.filled] == nil || len(s.townBook().goods) == 0 {
			t.Fatal("the first shop has no stock record or goods row")
		}
		for row := 1; row < f.Table.MagicItems.Len(); row++ {
			name := f.Table.MagicItems.EntryName(row)
			item, ok := mapload.ItemByModName(name, f.Table)
			if !ok || !sim.UsablePotion(item) || len(item.Effects) == 0 {
				continue
			}
			unit := secondshop.Unit(item)
			it, ok := secondshop.FromInstance(unit)
			if !ok || it.Table != secondshop.Magic || slices.ContainsFunc(stock.shelves[:], func(items []ShopItem) bool {
				return heldOnShelf(items, unit)
			}) {
				continue
			}
			potion, potionShelf = unit.Code, secondshop.Place(*stock.records[stock.filled], it)
			goods := &s.townBook().goods[0]
			goods.Things = append(goods.Things, name)
			break
		}
		if potion == 0 {
			t.Fatal("no potion with effects outside the drawn stock")
		}
	} else {
		f.Carried = f.ChargenParty(ui.ChargenResult{Name: "Things", Choices: []int{1, 0, 0}, Stats: []int{31, 27, 24, 29}})
		f.Town.Arrive()
		f.Town.open = true
		f.Shop = NewShop(1000)
	}
	for visit, want := range []int32{1, 1, 1, 0} {
		if want == 0 {
			s.townBook().goods = nil // no row holds now
		}
		enter()
		units, coats, stock := int32(0), 0, 0
		var potions int32
		for k := range shop().shelves {
			for _, i := range shop().shelves[k] {
				stock++
				if same(i.Instance()) {
					units += i.Count
				}
				if second && uint16(i.Code) == potion {
					if k != potionShelf || len(i.Effects) != 0 {
						t.Fatalf("potion on shelf %d, want %d, effects %v", k, potionShelf, i.Effects)
					}
					potions += i.Count
				}
				if uint16(i.Code) == uint16(things[1].Code) && slices.Equal(i.Effects, things[1].Effects) {
					coats++
				}
			}
		}
		if units != want || coats != 0 || stock < 2 {
			t.Fatalf("the shop holds %d blades, want %d, and %d coats among %d lots", units, want, coats, stock)
		}
		if second && potions != want {
			t.Fatalf("visit %d holds %d potions, want %d", visit+1, potions, want)
		}
	}

	bag := &f.Carried[0].CarriedItems
	if second {
		bag = f.Town.second.heroBag()
	}
	*bag = append(*bag, sim.ItemInstance{Code: blade.Code, Kind: blade.Kind, Effects: blade.Effects, Price: blade.Price})
	defer recordOnSquare(f)()
	raw, err := exportTownRecord(f)
	if err != nil {
		t.Fatal(err)
	}
	g := thingFront(t)
	if _, town, err := g.RestoreOriginal(raw); err != nil || !town {
		t.Fatal("cold town LOAD", town, err)
	}
	back := g.Carried[0].CarriedItems
	if c := g.Carried[0].Carry; c != nil {
		back = append(slices.Clone(back), c.ItemInstances...)
	}
	if second {
		back = *g.Town.second.heroBag()
	}
	if !slices.ContainsFunc(back, same) {
		t.Fatalf("the LOAD gives %+v", back)
	}
}
