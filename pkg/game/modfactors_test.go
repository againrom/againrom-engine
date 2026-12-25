package game

import (
	"slices"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/secondshop"
)

// wholeScale is a scale as the whole collection the install holds it in.
type wholeScale struct{ fixtureScale }

func (wholeScale) EntryParams(int) []int32   { return nil }
func (wholeScale) EntryStrings(int) []string { return nil }
func (wholeScale) EntryRaw(int) []byte       { return nil }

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
	mail := secondshop.Item{Table: secondshop.Armor, Row: 3, Material: leather}
	mail.Price = int32(shop.Price(mail))
	if got := shop.ShownPrice(mail); got != 340 {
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
		"[[factor]]\nmaterial = \"Iron\"\nprice = 1\ndamage = 100\n":  "Fire Rod",
		"[[factor]]\ntier = \"Common\"\nprice = 1\ndamage = 100\n":    "Fire Rod",
		"[[factor]]\nmaterial = \"Iron\"\nprice = 1\nweight = 1000\n": "at most 30000",
		"[[factor]]\ntier = \"Common\"\nprice = 1\nmana = 40000\n":    "at most 30000",
	} {
		if _, err := apply(factors, mod.ItemData{}); err == nil || !strings.Contains(err.Error(), mod.FactorsFile+":4:") || !strings.Contains(err.Error(), says) {
			t.Errorf("%q: %v; want a refusal at line 4 with %q", factors, err, says)
		}
	}
}
