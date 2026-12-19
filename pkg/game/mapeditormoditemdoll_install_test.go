package game

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// The chosen pair's card shows a picture field for each figure's own doll
// layer, empty while the pair borrows the game's layer: a 160x240 PNG set on
// one figure goes into the pair's [[material]] record as that figure's doll_
// key and shows a look, and emptying the field takes the key out again.
func TestItemsPageCardSetsAndClearsOneFiguresDollLayer(t *testing.T) {
	assets := os.Getenv("AGAINROM_ASSETS")
	if assets == "" {
		t.Skip("no AGAINROM_ASSETS: needs lawful install")
	}
	x, s := installItemsPage(t, assets)
	tiers, materials := itemGridSize(x.contextBase().table)
	for _, it := range x.installItems() {
		cell := 0
		for v := 1; v <= tiers*materials*2 && cell == 0 && !it.empty; v++ {
			if sh, m := itemCellOf(v); sh < tiers && m < materials && it.masks[sh]&(1<<uint(m)) != 0 {
				cell = v
			}
		}
		if cell == 0 {
			continue
		}
		s.chooseItemBase("install:"+it.name, cell)
		break
	}
	key := itemsCellPrefix + mod.DollKey(0)
	for i := range mod.DollFigures {
		if f := shownItemsField(t, s, itemsCellPrefix+mod.DollKey(i)); f.TextValue != "" {
			t.Fatalf("figure %d shows %q before any is set", i, f.TextValue)
		}
	}
	layer := filepath.Join(t.TempDir(), "layer.png")
	if err := os.WriteFile(layer, fixturePNG(t, data.PortraitW, data.PortraitH, func(int, int) color.NRGBA { return color.NRGBA{200, 40, 40, 255} }), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField(ui.ModItemsScope, key, layer); err != nil {
		t.Fatalf("set the layer: %v", err)
	}
	src := string(s.workspace.Project.Files[mod.ItemsFile])
	if !strings.Contains(src, "doll_mfighter = \"assets/items/layer.png\"") || strings.Contains(src, "doll_mmage") {
		t.Fatalf("the items file does not hold only the male fighter's layer:\n%s", src)
	}
	if f := shownItemsField(t, s, key); f.TextValue != "assets/items/layer.png" {
		t.Fatalf("the field shows %q", f.TextValue)
	}
	if f := shownItemsField(t, s, key+"look"); f.Picture == nil {
		t.Fatal("the set layer shows no look")
	}
	if _, err := s.SetWorkspaceField(ui.ModItemsScope, key, ""); err != nil {
		t.Fatalf("clear the layer: %v", err)
	}
	if strings.Contains(string(s.workspace.Project.Files[mod.ItemsFile]), "doll_") {
		t.Fatal("an emptied layer stays in the file")
	}
}
