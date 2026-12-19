package game

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mod"
)

// With a mod open, checkItem accepts a pair the mod's [[material]] allows on a
// shipped row, refuses a pair no table names, and without a mod refuses both.
func TestCheckItemAcceptsAPairTheOpenModAllows(t *testing.T) {
	tab := fixtureItemTable(10, 5, 5)
	err := itemFront(tab).SetModItems(mod.ItemData{Rows: []mod.ItemRow{
		{Kind: mod.ItemMaterial, Mod: "m", File: "data/items.toml", Line: 2, Item: "Chain Mail", Tier: "Rare", Material: "Hard Leather", Allow: true},
	}})
	if err != nil {
		t.Fatal(err)
	}
	allowed := int64(data.ComposeItemCode(2, 7, 1, 3))
	unnamed := int64(data.ComposeItemCode(1, 7, 1, 3))
	x := &MapInspector{table: tab, mod: &editorMod{}}
	if err := x.checkItem(allowed); err != nil {
		t.Fatalf("the allowed pair %d: %v", allowed, err)
	}
	if err := x.checkItem(unnamed); err == nil {
		t.Fatalf("code %d no table names was accepted", unnamed)
	}
	x.mod = nil
	if err := x.checkItem(allowed); err == nil {
		t.Fatalf("with no mod open code %d was accepted", allowed)
	}
}

// The mod load's map check (an inspector with no open mod but the loaded mods'
// table) names the same pair, and still refuses a code no table names.
func TestCheckItemOnModLoadAcceptsTheLoadedModsPair(t *testing.T) {
	tab := fixtureItemTable(10, 5, 5)
	if err := itemFront(tab).SetModItems(mod.ItemData{Rows: []mod.ItemRow{
		{Kind: mod.ItemMaterial, Mod: "m", File: "data/items.toml", Line: 2, Item: "Chain Mail", Tier: "Rare", Material: "Hard Leather", Allow: true},
	}}); err != nil {
		t.Fatal(err)
	}
	allowed := int64(data.ComposeItemCode(2, 7, 1, 3))
	x := &MapInspector{table: tab, modTable: true}
	if err := x.checkItem(allowed); err != nil {
		t.Fatalf("the loaded mod's pair %d: %v", allowed, err)
	}
	if !x.modItemPair(data.ItemCode(allowed)) {
		t.Fatalf("the data summary would warn on pair %d", allowed)
	}
	if err := x.checkItem(int64(data.ComposeItemCode(1, 7, 1, 3))); err == nil {
		t.Fatal("a code no table names was accepted")
	}
}
