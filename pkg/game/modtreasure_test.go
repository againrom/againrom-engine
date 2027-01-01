package game

import (
	"image/color"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/modui"
)

// treasureMagicItems is a carried item table of 28 rows, the last a scroll,
// so the first free row is the one the documents gate reads.
func treasureMagicItems() data.Collection {
	return data.NewRowOverlay(nil, map[int]data.OverlayRow{1: {Name: "Potion_Healing", Params: []int32{40}}, 27: {Name: "Scroll_Light", Params: []int32{10}}})
}

func testTreasure(t *testing.T, modID, key string, price int32) (mod.ItemRow, map[string][]byte) {
	t.Helper()
	rel := "assets/items/" + key + ".png"
	return mod.ItemRow{Kind: mod.ItemTreasure, Mod: modID, File: "data/items.toml", Line: 30, Key: key, NameKey: "item." + key, Name: "Gold Cup", NameLine: 32,
		Price: price, Sprite: rel, SpriteLine: 34}, map[string][]byte{rel: assetPNG(t, 40, 40, color.RGBA{220, 180, 40, 255})}
}

// A treasure takes the first free carried row past the documents row, with
// its name, its price and its picture; it is no equipment and no usable
// item, a shop pays half its price rounded up and shelves it nowhere, and a
// full table is refused naming the mod, the file and the line. The example
// bones gives a ring for five of its treasure and nothing for four.
func TestATreasureIsSoldForHalfAndNeverWornOrShelved(t *testing.T) {
	tab := fixtureItemTable(10, 5, 5)
	tab.MagicItems = treasureMagicItems()
	f := itemFrontWithIcons(t, tab)
	row, pictures := testTreasure(t, "m", "gold_cup", 1501)
	if err := f.SetModItems(mod.ItemData{Rows: []mod.ItemRow{row}, Pictures: pictures}); err != nil {
		t.Fatal(err)
	}
	// Row 28 is the documents row (0x0e1c), so the treasure takes row 29.
	const code = data.ItemCode(0x0e1d)
	if name, ok := tab.Names.NameFor(code); !ok || name != "Gold Cup" {
		t.Fatalf("name %q %v", name, ok)
	}
	i := slices.IndexFunc(tab.Mods.Items, func(m mapload.ModItem) bool { return m.Key == "gold_cup" })
	if i < 0 || tab.Mods.Items[i] != (mapload.ModItem{Mod: "m", Key: "gold_cup", Code: uint16(code), Row: 0x1d, StandInCode: uint16(code), Price: 1501, Treasure: true}) {
		t.Fatalf("mod items %+v", tab.Mods.Items)
	}
	item := mapload.ItemInstanceFromCode(uint16(code), tab)
	if item.Price != 1501 || item.Kind != 0 || len(item.Effects) != 0 {
		t.Fatalf("the instance %+v", item)
	}
	if _, ok := EquipTarget(code, tab); ok || data.RaisesDocuments(code) {
		t.Fatal("a treasure is worn or opens the documents panel")
	}
	if icon, err := f.Archives.Containers.ReadFile(graphicsPrefix + data.ItemIconPath(code)); err != nil || len(icon) == 0 {
		t.Fatalf("no inventory picture: %v", err)
	}

	potion := mapload.ItemInstanceFromCode(0x0e01, tab)
	shop := NewShop(1000)
	shop.tbl = tab
	if !shop.PutOnTable(shopItemFromInstance(item, 1)) || !shop.PutOnTable(shopItemFromInstance(potion, 1)) {
		t.Fatal("the table refuses the customer's items")
	}
	if got := shop.SellPayout(); got != 751+20 {
		t.Fatalf("payout %d, want 751 for the treasure and 20 for the potion", got)
	}
	if paid, ok := shop.Sell(); !ok || paid != 771 {
		t.Fatalf("sold for %d %v", paid, ok)
	}
	var shelved []data.ItemCode
	for s := range ShopShelf(shopShelfCount) {
		for _, it := range shop.Shelf(s) {
			shelved = append(shelved, it.Code)
		}
	}
	if slices.Contains(shelved, code) || !slices.Contains(shelved, data.ItemCode(0x0e01)) {
		t.Fatalf("shelves %v: the treasure is shelved or the potion is not", shelved)
	}

	full := fixtureItemTable(10, 5, 5)
	full.MagicItems = data.NewRowOverlay(nil, map[int]data.OverlayRow{maxTreasureRow: {Name: "Potion_Last", Params: []int32{1}}})
	err := itemFrontWithIcons(t, full).SetModItems(mod.ItemData{Rows: []mod.ItemRow{row}, Pictures: pictures})
	if want := `mod "m": data/items.toml:30: no free row`; err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Fatalf("a full carried table: %v", err)
	}

	bones, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"bones"})
	if err != nil {
		t.Fatal(err)
	}
	for _, base := range []string{"rom1-en", "rom2-en"} {
		run, err := modrt.Load(bones, base, nil, modrt.Options{Report: func(s string) { t.Error(s) }})
		if err != nil || len(run.PageErrors) != 0 || len(run.Views) != 1 {
			t.Fatal(base, err, run.PageErrors)
		}
		for _, n := range []int{4, 5} {
			f, town := shopRoom(t, slices.Repeat([]uint16{uint16(code)}, n))
			tab := forgeTable()
			tab.Shapes.(fixtureScale).names[1], tab.Materials.(fixtureScale).names[2] = "Uncommon", "Silver"
			tab.Weapons.(*fixtureCollection).names[1] = "Ring"
			tab.MagicItems = treasureMagicItems()
			f.Table, f.Archives = tab, itemFrontWithIcons(t, tab).Archives
			if err := f.SetModItems(run.Items); err != nil {
				t.Fatal(base, err)
			}
			if _, err := f.CheckModPages(run); err != nil {
				t.Fatal(base, err)
			}
			townPotionMember(&f.Carried[0], tab)
			view := modui.View{Snapshot: town.memberValues(f.Carried[0], 0).Snapshot}
			page, err := run.Views[0].Fill(view)
			if err != nil {
				t.Fatal(base, err)
			}
			answer, err := run.Views[0].Press(view, roomControls(page)["trade"], -1, modui.Press{State: town.ModAct(), Word: func(key string) string { return key }})
			left, _ := town.memberUnits().CountItem(1, "bone")
			rings, _ := town.memberUnits().CountItem(1, "Uncommon Silver Ring")
			if err != nil || n == 4 && (left != 4 || rings != 0 || strings.Join(answer.Messages, "") != "mods.act.pack") ||
				n == 5 && (left != 0 || rings != 1 || len(answer.Messages) != 0) {
				t.Fatal(base, n, "bones, left", left, "rings", rings, answer.Messages, err)
			}
		}
	}
}
