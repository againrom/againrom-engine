package game

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
)

// The check names the file, the line and the materials there are of a thing
// whose base has no item of its tier and material.
func TestReleaseModCheckTellsATierItsBaseLacks(t *testing.T) {
	f := releaseFront(t)
	var name, tier, material, there string
	for r := range data.CatalogueRows(f.Table.Armors, data.ArmorShopClass) {
		pairs := map[[2]int]bool{}
		for s, m := range r.Pairs() {
			pairs[[2]int{s, m}] = true
		}
		for s, m := range r.Pairs() {
			for other := range data.ShopMaterials {
				if n := f.Table.Materials.EntryName(other); name == "" && n != "" && !pairs[[2]int{s, other}] {
					name, tier, material, there = r.Name, f.Table.Shapes.EntryName(s), n, f.Table.Materials.EntryName(m)
				}
			}
		}
		if name != "" {
			break
		}
	}
	white := image.NewNRGBA(image.Rect(0, 0, 80, 80))
	for i := range white.Pix {
		white.Pix[i] = 255
	}
	dir := t.TempDir()
	for path, body := range map[string]string{
		"mod.toml":             "id = \"odd\"\ntitle = \"Odd\"\nversion = \"1.0.0\"\nauthor = \"Test\"\ndescription = \"One thing.\"\napi = 1\napplies-to = [\"rom1\", \"rom2\"]\n",
		"data/items.toml":      "[[thing]]\nkey = \"seal\"\nname = \"thing.seal\"\nbase = \"" + name + "\"\ntier = \"" + tier + "\"\nmaterial = \"" + material + "\"\nprice = 3\nsprite = \"seal.png\"\n",
		"text/en/strings.toml": "\"thing.seal\" = \"Seal\"\n",
		"seal.png":             string(encodePNG(t, white)),
	} {
		path = filepath.Join(dir, "odd", filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := mod.Resolve(dir, []string{"odd"})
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
	report, err := f.SetModData(res.Data)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(report.Warnings, func(w string) bool {
		return strings.Contains(w, "data/items.toml:") && strings.Contains(w, material) && strings.Contains(w, there)
	}) {
		t.Errorf("%s of %s %s: warnings %q name no material that is there (%s)", name, tier, material, report.Warnings, there)
	}
}
