package game

import (
	"os"
	"path/filepath"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/secondshop"
	"againrom/pkg/ui"
)

// TestReleaseSecondShopStocksUnderModItems: under a mod's item change and
// weapon row the second game's first town shop is stocked, and the mod's
// weapon row is on no shelf of it.
func TestReleaseSecondShopStocksUnderModItems(t *testing.T) {
	f := secondGameFront(t)
	dir := t.TempDir()
	for rel, body := range map[string]string{
		"mod.toml":             "id = \"dearer\"\ntitle = \"T\"\nversion = \"1.0\"\ndescription = \"D\"\napplies-to = [\"rom2\"]\n",
		"data/items.toml":      "[[change]]\nitem = \"Long Sword\"\nprice = 77\n\n[[weapon]]\nkey = \"glaive\"\nname = \"n\"\nbase = \"Long Sword\"\n",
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
	app := f.App("mod shop")
	app.Layout(1024, 768)
	if err := app.HeadlessActivate("new game"); err != nil || app.Screen() != ui.ScreenTown {
		t.Fatal("new game", err, app.Screen())
	}
	secondShopActivate(t, f, app, "SHOP")
	if n := len(f.Town.second.shop.shelves[0]); n == 0 {
		t.Fatal("the first town's shop is empty")
	}
	tables, ok := secondShopTables(f.Table)
	if !ok || tables.ModWeaponRow == 0 {
		t.Fatalf("shop tables %v, first mod weapon row %d", ok, tables.ModWeaponRow)
	}
	offered := func(tables secondshop.Tables) (n int) {
		for _, record := range secondshop.NewGameRecords[1] {
			for _, it := range tables.Candidates(record, nil) {
				if it.Table == secondshop.Weapon && it.Row >= f.Table.Weapons.Len()-1 {
					n++
				}
			}
		}
		return n
	}
	without := tables
	without.ModWeaponRow = 0
	if got, control := offered(tables), offered(without); got != 0 || control == 0 {
		t.Fatalf("the mod's row is offered %d times, %d without the bound", got, control)
	}
}
