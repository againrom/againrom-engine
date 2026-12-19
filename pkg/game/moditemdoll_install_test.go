package game

import (
	"bytes"
	"image/color"
	"os"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/vfs"
)

// On each install, the chain boots a mod allows in a new tier and material are
// drawn on a fighter with the layer of a shipped pair of the row, and with the
// mod's own layer on each figure its doll_ key names; a figure it names none
// for keeps the borrowed layer, and a figure the install holds none for stays
// bare.
func TestModPairOwnDollLayerReplacesTheBorrowedOne(t *testing.T) {
	assets := os.Getenv("AGAINROM_ASSETS")
	if assets == "" {
		t.Skip("no AGAINROM_ASSETS: needs lawful install")
	}
	read := func(extra string) *vfs.FS {
		f, err := NewFrontEnd(assets)
		if err != nil {
			t.Fatal(err)
		}
		cleanupFrontAudio(t, f)
		toml := "[[material]]\nitem = \"Chain Boots\"\ntier = \"Rare\"\nmaterial = \"Meteoric\"\nallow = true\nsprite = \"assets/items/boots.png\"\n" + extra
		items, err := mod.ParseItems("m", mod.ItemsFile, []byte(toml), nil, "en")
		if err != nil {
			t.Fatal(err)
		}
		items.Pictures = map[string][]byte{
			"assets/items/boots.png": fixturePNG(t, 24, 24, func(int, int) color.NRGBA { return color.NRGBA{40, 60, 200, 255} }),
			"assets/items/own.png": fixturePNG(t, data.PortraitW, data.PortraitH, func(x, y int) color.NRGBA {
				if x > 60 && x < 100 && y > 200 {
					return color.NRGBA{200, 30, 30, 255}
				}
				return color.NRGBA{}
			}),
		}
		if err := f.SetModItems(items); err != nil {
			t.Fatal(err)
		}
		return f.Archives.Containers
	}
	tab, err := NewFrontEnd(assets)
	if err != nil {
		t.Fatal(err)
	}
	cleanupFrontAudio(t, tab)
	row, shape, material := -1, -1, -1
	for i := 0; i < tab.Table.Armors.Len(); i++ {
		if tab.Table.Armors.EntryName(i) == "Chain Boots" {
			row = i
		}
	}
	for i := 0; i < data.ShopShapes; i++ {
		if tab.Table.Shapes.EntryName(i) == "Rare" {
			shape = i
		}
	}
	for i := 0; i < data.ShopMaterials; i++ {
		if tab.Table.Materials.EntryName(i) == "Meteoric" {
			material = i
		}
	}
	class := data.ArmorShopClass(tab.Table.Armors.EntryParams(row))
	code := data.ComposeItemCode(material, class, shape, row)
	layer := func(fs *vfs.FS, dir data.FigureDir) []byte {
		b, _ := fs.ReadFile(graphicsPrefix + data.ItemFigureLayerPath(dir, code))
		return b
	}
	borrowed := read("")
	own := read("doll_mfighter = \"assets/items/own.png\"\ndoll_fmage = \"assets/items/own.png\"\n")
	sheet, err := encodeDollSheet(fixturePNG(t, data.PortraitW, data.PortraitH, func(x, y int) color.NRGBA {
		if x > 60 && x < 100 && y > 200 {
			return color.NRGBA{200, 30, 30, 255}
		}
		return color.NRGBA{}
	}))
	if err != nil {
		t.Fatal(err)
	}
	if len(layer(borrowed, data.FigureDirManFighter)) == 0 || len(layer(borrowed, data.FigureDirWomanFighter)) == 0 {
		t.Fatal("without the key the boots draw no borrowed layer on a fighter")
	}
	if len(layer(borrowed, data.FigureDirWomanMage)) != 0 {
		t.Fatal("a figure the install holds no boots layer for gained one without the key")
	}
	if !bytes.Equal(layer(own, data.FigureDirManFighter), sheet) || bytes.Equal(layer(own, data.FigureDirManFighter), layer(borrowed, data.FigureDirManFighter)) {
		t.Error("the mod's layer is not what the man fighter draws")
	}
	if !bytes.Equal(layer(own, data.FigureDirWomanMage), sheet) {
		t.Error("the mod's layer is not what the woman mage draws")
	}
	if !bytes.Equal(layer(own, data.FigureDirWomanFighter), layer(borrowed, data.FigureDirWomanFighter)) {
		t.Error("a figure with no doll key lost the borrowed layer")
	}
	if len(layer(own, data.FigureDirManMage)) != 0 {
		t.Error("a figure with no doll key and no install layer drew one")
	}
}
