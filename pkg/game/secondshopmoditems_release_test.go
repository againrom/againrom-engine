package game

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/random"
	"againrom/pkg/secondshop"
	"againrom/pkg/ui"
)

// TestReleaseSecondShopStocksUnderModItems: under a mod's item change and
// weapon rows the second game's shops roll an added row by its price as a
// shipped one, never one of shop = false or past every town's range, and the
// weapon bought there survives a town SAVE and a LOAD.
func TestReleaseSecondShopStocksUnderModItems(t *testing.T) {
	dir := t.TempDir()
	for rel, body := range map[string]string{
		"mod.toml": "id = \"dearer\"\ntitle = \"T\"\nversion = \"1.0\"\ndescription = \"D\"\napplies-to = [\"rom2\"]\n",
		"data/items.toml": "[[change]]\nitem = \"Long Sword\"\nprice = 77\n\n" +
			"[[weapon]]\nkey = \"glaive\"\nname = \"n\"\nbase = \"Long Sword\"\nprice = 5\n\n" +
			"[[weapon]]\nkey = \"hidden\"\nname = \"n\"\nbase = \"Long Sword\"\nprice = 5\nshop = false\n\n" +
			"[[weapon]]\nkey = \"dear\"\nname = \"n\"\nbase = \"Long Sword\"\nprice = 10000000\n",
		"text/en/strings.toml": "n = \"Glaive\"\n",
		"text/ru/strings.toml": "n = \"Glaive\"\n",
	} {
		path := filepath.Join(dir, "dearer", filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	modded := func() *FrontEnd {
		f := secondGameFront(t)
		entries, err := mod.Resolve(dir, []string{"dearer"})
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
	f := modded()
	app := f.App("mod shop")
	app.Layout(1024, 768)
	if err := app.HeadlessActivate("new game"); err != nil || app.Screen() != ui.ScreenTown {
		t.Fatal("new game", err, app.Screen())
	}
	secondShopActivate(t, f, app, "SHOP")
	tables, ok := secondShopTables(f.Table)
	if !ok {
		t.Fatal("no shop tables")
	}
	glaive, hidden, dear := weaponRowNamed(t, f.Table, "glaive"), weaponRowNamed(t, f.Table, "hidden"), weaponRowNamed(t, f.Table, "dear")
	for town := 1; town <= 2; town++ {
		offered := map[int]bool{}
		for _, record := range secondshop.NewGameRecords[town] {
			for _, it := range tables.Candidates(record, nil) {
				if it.Table == secondshop.Weapon {
					offered[it.Row] = true
				}
			}
		}
		if !offered[glaive] || offered[hidden] {
			t.Fatalf("town %d offers glaive %v, hidden %v", town, offered[glaive], offered[hidden])
		}
	}
	shop := &f.Town.second.shop
	isGlaive := func(it secondshop.Item) bool { return it.Table == secondshop.Weapon && it.Row == glaive }
	rng := &random.MSVC{State: 1}
	roll := func() { shop.generate(f.Table, secondshop.Rand(func() int { return int(rng.Rand()) })) }
	for range 200 {
		roll()
		for _, list := range shop.stock() {
			if slices.ContainsFunc(list, func(it secondshop.Item) bool {
				return it.Table == secondshop.Weapon && (it.Row == hidden || it.Row == dear)
			}) {
				t.Fatal("a fill shelved the shop = false weapon or the one past the price range")
			}
		}
	}
	shelf := -1
	for n := 0; n < 200 && shelf < 0; n++ {
		roll()
		for k, list := range shop.stock() {
			if slices.ContainsFunc(list, isGlaive) {
				shelf = k
			}
		}
	}
	if shelf < 0 {
		t.Fatal("200 fills put the mod's weapon on no shelf")
	}
	shop.shelves[0] = []ShopItem{shop.shelves[shelf][slices.IndexFunc(shop.stock()[shelf], isGlaive)]}
	f.Town.gold = 1000000
	secondShopActivate(t, f, app, "ITEM 1", "BUY", "EXIT")
	if !slices.ContainsFunc(f.Town.second.heroItems(), isGlaive) {
		t.Fatal("the bought weapon is not in the hero's pack")
	}
	saves := t.TempDir()
	if err := os.WriteFile(filepath.Join(saves, "town.sav"), currentTownSave(t, f), 0o644); err != nil {
		t.Fatal(err)
	}
	g := modded()
	_, _, load := g.SaveSeams(SaveStore{Dir: t.TempDir()}, OriginalStore{Dir: saves}, nil)
	if _, town, err := load("town.sav"); err != nil || !town || !slices.ContainsFunc(g.Town.second.heroItems(), isGlaive) {
		t.Fatalf("LOAD under the mod: town %v, %v", town, err)
	}
	_, _, load = secondGameFront(t).SaveSeams(SaveStore{Dir: t.TempDir()}, OriginalStore{Dir: saves}, nil)
	if _, _, err := load("town.sav"); !errors.Is(err, ErrModMark) {
		t.Fatalf("LOAD without the mod: %v", err)
	}
}
