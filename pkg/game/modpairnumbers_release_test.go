package game

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// A [[material]] states the numbers of its own pair: the pair's price and
// defence read through the one derivation as the shop, the inventory and the
// editor read them, a pair that states none keeps the derived numbers, and a
// pair with shop = false is never rolled by a shop.
func TestReleaseModMaterialPairStatesItsOwnNumbers(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	plain := releaseFront(t)
	row := weaponRowNamed(t, plain.Table, "Pike")
	var pairs [][2]int
	for r := range data.CatalogueRows(plain.Table.Weapons, data.WeaponShopClass) {
		if r.Row == row {
			for s, m := range r.Pairs() {
				pairs = append(pairs, [2]int{s, m})
			}
		}
	}
	if len(pairs) < 3 {
		t.Fatalf("the Pike has %d pairs", len(pairs))
	}
	name := func(p [2]int) string {
		return "tier = \"" + plain.Table.Shapes.EntryName(p[0]) + "\"\nmaterial = \"" + plain.Table.Materials.EntryName(p[1]) + "\"\nallow = true\n"
	}
	dir := t.TempDir()
	itemRowsMod(t, dir, "pair-numbers", map[string]string{"data/items.toml": "[[material]]\nitem = \"Pike\"\n" + name(pairs[0]) + "price = 4321\ndefence = 77\n" +
		"[[material]]\nitem = \"Pike\"\n" + name(pairs[2]) + "shop = false\n"})
	f := modRowsFront(t, dir, false, "pair-numbers")
	tab := f.Table
	code := func(p [2]int) data.ItemCode {
		return data.ComposeItemCode(p[1], data.WeaponShopClass(nil), p[0], row)
	}
	w, err := data.WeaponFromCode(code(pairs[0]), tab.Shapes, tab.Materials, tab.Weapons)
	if err != nil || w.Defence != 77 {
		t.Fatalf("the pair's defence %d: %v", w.Defence, err)
	}
	if got := mapload.ItemInstanceFromCode(uint16(code(pairs[0])), tab).Price; got != 4321 {
		t.Fatalf("the inventory prices the pair at %d", got)
	}
	var shop *data.ShopCandidate
	for _, c := range shopWeaponPool(tab, 1<<30) {
		if c.Code == code(pairs[0]) {
			shop = &c
		}
	}
	if shop == nil || shop.Price != 4321 {
		t.Fatalf("the shop's candidate of the pair: %+v", shop)
	}
	// The pair that states nothing keeps the derived numbers.
	same := func(p [2]int) bool {
		a, _ := data.WeaponFromCode(code(p), plain.Table.Shapes, plain.Table.Materials, plain.Table.Weapons)
		b, _ := data.WeaponFromCode(code(p), tab.Shapes, tab.Materials, tab.Weapons)
		return a == b && mapload.ItemInstanceFromCode(uint16(code(p)), plain.Table).Price == mapload.ItemInstanceFromCode(uint16(code(p)), tab).Price
	}
	if !same(pairs[1]) {
		t.Fatal("a pair that states no number changed")
	}
	// A pair with shop = false stays a real item and is never rolled.
	hidden := code(pairs[2])
	if !slices.Contains(weaponPoolCodes(plain.Table), hidden) || slices.Contains(weaponPoolCodes(tab), hidden) {
		t.Fatal("the pair with shop = false is still a shop candidate, or never was one")
	}
	if !same(pairs[2]) {
		t.Fatal("shop = false changed the pair's numbers")
	}
	for seed := int64(1); seed <= 128; seed++ {
		s := NewShop(1 << 30)
		s.Generate(tab, seed)
		if shelfHolds(s, ShelfWeapons, uint16(hidden)) {
			t.Fatalf("seed %d: a shop rolled the pair with shop = false", seed)
		}
	}
	// A number out of its bound, or on a pair that is not the item's kind, is
	// refused naming the file and the line.
	bad := t.TempDir()
	itemRowsMod(t, bad, "pair-bad", map[string]string{"data/items.toml": "[[material]]\nitem = \"Pike\"\n" + name(pairs[0]) + "absorption = 3\n"})
	if _, err := modRowsFrontErr(t, bad, false, "pair-bad"); err == nil || !strings.Contains(err.Error(), "items.toml") || !strings.Contains(err.Error(), "absorption") {
		t.Fatalf("absorption on a weapon pair: %v", err)
	}
	itemRowsMod(t, bad, "pair-big", map[string]string{"data/items.toml": "[[material]]\nitem = \"Pike\"\n" + name(pairs[0]) + "to-hit = 1000000001\n"})
	if _, err := modRowsFrontErr(t, bad, false, "pair-big"); err == nil || !strings.Contains(err.Error(), "items.toml") || !strings.Contains(err.Error(), "to-hit") {
		t.Fatalf("to-hit past its bound: %v", err)
	}
}

// The items page shows each number of the chosen pair as a field, empty while
// the game derives it, and a typed number or the shop choice goes into the
// pair's [[material]] record; a number the reader refuses is refused.
func TestItemsPagePairNumbersAreEditableFields(t *testing.T) {
	_, s, _ := itemsPage(t)
	var base ui.InspectionField
	at := -1
	for _, sl := range shownItemsField(t, s, itemsSlotKey).Choices {
		setItems(t, s, itemsSlotKey, strconv.FormatInt(sl.Value, 10))
		base = shownItemsField(t, s, itemsBaseKey)
		if at = slices.IndexFunc(base.Choices, func(c ui.InspectionChoice) bool { return strings.HasPrefix(c.Label, "Soft armour") }); at >= 0 {
			break
		}
	}
	setItems(t, s, itemsBaseKey, strconv.FormatInt(base.Choices[at].Value, 10))
	grid := shownItemsField(t, s, itemsGridKey)
	var game int64
	for _, c := range grid.Choices {
		if grid.Icons[c.Value] != nil {
			game = c.Value
			break
		}
	}
	setItems(t, s, itemsGridKey, strconv.FormatInt(game, 10))
	if f := shownItemsField(t, s, itemsCellNum+"price"); f.TextValue != "" {
		t.Fatalf("a pair that states no price shows %q", f.TextValue)
	}
	for _, f := range s.WorkspaceFields(ui.ModItemsScope) {
		if f.Key == itemsCellNum+"to-hit" {
			t.Fatal("an armour pair offers to-hit")
		}
	}
	setItems(t, s, itemsCellNum+"price", "123")
	setItems(t, s, itemsCellNum+"defence", "9")
	setItems(t, s, itemsCellShop, "1")
	src := string(s.workspace.Project.Files[mod.ItemsFile])
	for _, want := range []string{"[[material]]\nitem = \"Soft Mail\"", "allow = true", "shop = false", "price = 123", "defence = 9"} {
		if !strings.Contains(src, want) {
			t.Fatalf("the items file lacks %q:\n%s", want, src)
		}
	}
	if f := shownItemsField(t, s, itemsCellNum+"price"); f.TextValue != "123" {
		t.Fatalf("the price field shows %q", f.TextValue)
	}
	if _, err := s.SetWorkspaceField(ui.ModItemsScope, itemsCellNum+"price", "many"); err == nil {
		t.Fatal("a price in words was taken")
	}
	setItems(t, s, itemsCellNum+"price", "")
	if strings.Contains(string(s.workspace.Project.Files[mod.ItemsFile]), "price = 123") {
		t.Fatal("an emptied price stays in the file")
	}
}
