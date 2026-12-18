package game

import (
	"bytes"
	"image/color"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// installItemsPage is the items page of a new mod folder over the install at
// root, as the editor opens it.
func installItemsPage(t *testing.T, root string) (*MapInspector, *mapInspectionEdits) {
	t.Helper()
	x, err := NewMapInspector(root)
	if err != nil {
		t.Fatal(err)
	}
	e := x.Editor()
	if err := e.Key("new"); err != nil {
		t.Fatal(err)
	}
	_ = e.Key("clear")
	e.TextInput("40x56")
	for range 2 {
		if err := e.Key("enter"); err != nil {
			t.Fatal(err)
		}
	}
	x.setEditorMod(nil)
	dir := filepath.Join(t.TempDir(), "authored-map")
	d, err := e.Document().Edits.(*mapInspectionEdits).SetWorkspaceField("package", "folder", dir)
	if err != nil || d == nil {
		t.Fatalf("make %s: %v", dir, err)
	}
	return x, d.Edits.(*mapInspectionEdits)
}

// Every install item the items page offers is accepted, in each language of
// install: its name is the game's own, in UTF-8, and no weapon is named by a
// code.
func TestItemsPageOffersEveryInstallItemByTheGamesName(t *testing.T) {
	assets := os.Getenv("AGAINROM_ASSETS")
	if assets == "" {
		t.Skip("no AGAINROM_ASSETS: needs lawful install")
	}
	x, _ := installItemsPage(t, assets)
	items := x.installItems()
	if len(items) == 0 {
		t.Fatal("the install offers no item")
	}
	cyrillic := 0
	for _, it := range items {
		if !utf8.ValidString(it.shown) || it.shown == "" || strings.Contains(it.shown, "0x") || strings.Contains(it.shown, "?") {
			t.Errorf("item %q is shown as %q", it.name, it.shown)
		}
		if strings.IndexFunc(it.shown, unicode.IsUpper) >= 0 && strings.IndexFunc(it.shown, func(r rune) bool { return r > 0x400 && r < 0x500 }) >= 0 {
			cyrillic++
		}
	}
	t.Logf("%s: %d items, %d with Cyrillic names", assets, len(items), cyrillic)
	offered := 0
	for _, key := range []string{itemsNewArmour, itemsNewWeapon} {
		_, page := installItemsPage(t, assets)
		f, ok := itemsField(page, key)
		if !ok {
			t.Fatalf("no %s field", key)
		}
		for _, c := range f.Choices {
			if c.Value == 0 {
				continue
			}
			offered++
			if strings.Contains(c.Label, "?") {
				t.Errorf("%s choice %q shows a question mark", key, c.Label)
			}
			_, page := installItemsPage(t, assets)
			if _, err := page.SetWorkspaceField(ui.ModItemsScope, key, strconv.FormatInt(c.Value, 10)); err != nil {
				t.Errorf("%s choice %q is refused: %v", key, c.Label, err)
			}
		}
	}
	want := 0
	for _, it := range items {
		if weaponBase(it) || armourBase(it) {
			want++
		}
	}
	if offered != want || offered == 0 {
		t.Fatalf("offered %d choices of %d items", offered, want)
	}
}

// On each install, a pair a mod adds to an install row is drawn by the
// hero's doll with the figure sheets of the row's first pair on each figure
// (HERO-APPEAR-051), the second sheet too where its slot has one; the items
// page opens every empty cell, and a picture makes one an item.
func TestItemsPageNewPairOfAnInstallRowIsDrawnWithItsRowsSheets(t *testing.T) {
	assets := os.Getenv("AGAINROM_ASSETS")
	if assets == "" {
		t.Skip("no AGAINROM_ASSETS: needs lawful install")
	}
	x, s := installItemsPage(t, assets)
	tab := x.contextBase().table
	tiers, materials := itemGridSize(tab)
	type pair struct {
		row         installItem
		cell        int
		code, first data.ItemCode
	}
	var pairs []pair
	var rows []mod.ItemRow
	for _, it := range x.installItems() {
		if it.empty {
			continue
		}
		cell := 0
		for v := 1; v <= tiers*materials*2 && cell == 0; v++ {
			if sh, m := itemCellOf(v); sh < tiers && m < materials && it.masks[sh]&(1<<uint(m)) == 0 {
				cell = v
			}
		}
		if cell == 0 {
			continue
		}
		sh, m := itemCellOf(cell)
		pairs = append(pairs, pair{it, cell, data.ComposeItemCode(m, it.class, sh, it.row), data.ItemCode(it.code)})
		rows = append(rows, mod.ItemRow{Kind: mod.ItemMaterial, Mod: "m", File: mod.ItemsFile, Line: len(rows) + 1, Item: it.name,
			Tier: tab.Shapes.EntryName(sh), Material: tab.Materials.EntryName(m), Allow: true, Sprite: "assets/items/pair.png"})
	}
	f, err := NewFrontEnd(assets)
	if err != nil {
		t.Fatal(err)
	}
	cleanupFrontAudio(t, f)
	png := fixturePNG(t, 24, 24, func(int, int) color.NRGBA { return color.NRGBA{40, 60, 200, 255} })
	if err := f.SetModItems(mod.ItemData{Rows: rows, Pictures: map[string][]byte{"assets/items/pair.png": png}}); err != nil {
		t.Fatal(err)
	}
	fs, drawn := f.Archives.Containers, 0
	for _, p := range pairs {
		layers := []func(data.FigureDir, data.ItemCode) string{data.ItemFigureLayerPath}
		if data.HasItemFigureSecondaryLayer(p.row.class) {
			layers = append(layers, data.ItemFigureSecondaryLayerPath)
		}
		for _, dir := range []data.FigureDir{data.FigureDirManFighter, data.FigureDirManMage, data.FigureDirWomanFighter, data.FigureDirWomanMage} {
			for _, layer := range layers {
				want, werr := fs.ReadFile(graphicsPrefix + layer(dir, p.first))
				got, err := fs.ReadFile(graphicsPrefix + layer(dir, p.code))
				if (werr == nil) != (err == nil) || !bytes.Equal(want, got) {
					t.Errorf("%s %s: the new pair's sheet (%v) is not the first pair's (%v)", p.row.name, layer(dir, p.code), err, werr)
				}
				if err == nil {
					drawn++
				}
			}
		}
	}
	t.Logf("%s: %d rows take a new pair, %d sheets served", assets, len(pairs), drawn)
	if len(pairs) == 0 || drawn == 0 {
		t.Fatal("no new pair is drawn")
	}
	s.chooseItemBase("install:"+pairs[0].row.name, 0)
	if grid := shownItemsField(t, s, itemsGridKey); len(grid.Shut) != 0 {
		t.Fatalf("shut cells %v", grid.Shut)
	}
	s.chooseItemBase("install:"+pairs[0].row.name, pairs[0].cell)
	if _, err := s.SetWorkspaceField(ui.ModItemsScope, itemsCellSprite, facePNGSized(t, 32, 32)); err != nil {
		t.Fatalf("a picture for %s: %v", pairs[0].row.name, err)
	}
}
